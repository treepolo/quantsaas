// Package twbatch evaluates independent, long-only Taiwan accounts in one
// pass over an already ordered market. It has no data access or clock. Unlike
// the full reporting book, the hot path keeps no per-order detail.
package twbatch

import (
	"errors"
	"math"
	"math/bits"
)

// Lanes is a computational block size, not a limit on the search space.
const Lanes = 36

type Vector [Lanes]float64

type Terms struct{ Buy, Sell, Tax, Slip float64 }

// Session is prepared once per security and trading date. Zero value means
// no quote. An available quote with zero capacity still marks the position.
type Session struct {
	Open, Close, Capacity, BuyPrice, SellPrice, Split, Dividend float64
	LateSale                                                    bool
}

// Prepare uses the same pre-slippage cash reservation and daily locked-price
// test as Book.execute. Locked buys still reserve their share of the budget.
func (t Terms) Prepare(open, close, upper, lower, split, dividend, capacity float64, lockedBuy, lockedSell bool) Session {
	buy, sell := open*(1+t.Slip), open*(1-t.Slip)
	if upper > 0 {
		buy = min(buy, upper)
		sell = min(sell, upper)
	}
	if lower > 0 {
		buy = max(buy, lower)
		sell = max(sell, lower)
	}
	if lockedBuy {
		buy = 0
	}
	if lockedSell {
		sell = 0
	}
	return Session{open, close, capacity, buy, sell, split, dividend, lower > 0 && open <= lower}
}

type Order struct {
	Index  int
	Weight Vector
}
type position struct {
	units Vector
	last  float64
}
type Book struct {
	terms              Terms
	positions          []position
	held               []uint64
	active             int
	tolerance          float64
	Cash, Equity, Fees Vector
	Trades             [Lanes]int
}

var (
	errConfig = errors.New("invalid Taiwan batch terms or size")
	errInput  = errors.New("missing holding, duplicate, unordered slot or invalid session")
	errCash   = errors.New("invalid Taiwan account balance")
)

func New(width int, terms Terms, capital float64) (*Book, error) {
	if width < 1 || !(capital > 0) || math.IsInf(capital, 0) || !(terms.Buy >= 0 && terms.Buy < 1 && terms.Sell >= 0 && terms.Tax >= 0 && terms.Sell+terms.Tax < 1 && terms.Slip >= 0 && terms.Slip < 1) {
		return nil, errConfig
	}
	b := &Book{terms: terms, positions: make([]position, width), held: make([]uint64, (width+63)/64)}
	b.Reset(capital)
	return b, nil
}

// Reset starts another independent block without reallocating symbol state.
func (b *Book) Reset(capital float64) {
	*b = Book{terms: b.terms, positions: b.positions, held: b.held, tolerance: 1e-8 * capital}
	clear(b.positions)
	clear(b.held)
	for i := range b.Cash {
		b.Cash[i] = capital
		b.Equity[i] = capital
	}
}
func (b *Book) Units(id int) Vector { return b.positions[id].units }

// Held returns a read-only bitmap for merging with the next target list.
func (b *Book) Held() []uint64 { return b.held }

// Step executes the prior close's daily targets before marking at today's
// close. Orders must include every still-held slot, sorted by symbol index.
// They are scratch space, and are consumed. Discard the book on input error.
func (b *Book) Step(market []Session, orders []Order) error {
	if len(market) != len(b.positions) {
		return errInput
	}
	if len(orders) == 0 && b.active == 0 {
		b.Equity = b.Cash
		return nil
	}
	left, prior := b.active, -1
	for k := range orders {
		id := orders[k].Index
		if id <= prior || id >= len(market) {
			return errInput
		}
		prior = id
		p := &b.positions[id]
		q := &market[id]
		if p.last != 0 {
			left--
		}
		if q.Open == 0 {
			continue
		}
		if !(q.Open > 0 && q.Close > 0 && q.Capacity >= 0 && q.Split >= 0 && q.Dividend >= 0) {
			return errInput
		}
		if q.Split > 0 {
			for i := range p.units {
				p.units[i] *= q.Split
			}
		}
		if q.Dividend != 0 {
			for i, x := range &p.units {
				b.Cash[i] += float64(x * q.Dividend)
			}
		}
		p.last = q.Open
	}
	if left != 0 {
		return errInput
	}
	nav := b.Cash
	for k := range orders {
		p := &b.positions[orders[k].Index]
		for i, x := range &p.units {
			nav[i] += float64(x * p.last)
		}
	}
	var need, late Vector
	sellRate := b.terms.Sell + b.terms.Tax
	buySlip, buyReserve := 1+b.terms.Slip, 1+b.terms.Buy
	// All targets use the same opening NAV. Sells and budget reservation
	// are independent. A lower-limit open that unlocks pays only at close.
	for k := range orders {
		o := &orders[k]
		p := &b.positions[o.Index]
		q := &market[o.Index]
		if q.Capacity == 0 || q.Open == 0 {
			continue
		}
		settle := &b.Cash
		if q.LateSale {
			settle = &late
		}
		for i, w := range &o.Weight {
			if !(w >= 0 && w <= 1) {
				return errInput
			}
			dx := math.Floor(nav[i]*w/q.Open) - p.units[i]
			if math.Abs(dx) > q.Capacity {
				dx = math.Copysign(q.Capacity, dx)
			}
			if dx > 0 {
				need[i] += float64(dx * q.Open * buySlip * buyReserve)
				o.Weight[i] = dx
			} else {
				o.Weight[i] = 0
				if dx < 0 && q.SellPrice != 0 {
					gross := float64(dx * q.SellPrice)
					fee := -gross * sellRate
					settle[i] -= gross + fee
					p.units[i] += dx
					b.Fees[i] += fee
					b.Trades[i]++
				}
			}
		}
	}
	var scale Vector
	for i, n := range need {
		scale[i] = 1
		if n > b.Cash[i] {
			scale[i] = max(0, b.Cash[i]/n)
		}
	}
	for k := range orders {
		o := &orders[k]
		p := &b.positions[o.Index]
		q := &market[o.Index]
		if q.Capacity == 0 || q.BuyPrice == 0 || q.Open == 0 {
			continue
		}
		for i, delta := range &o.Weight {
			if delta == 0 {
				continue
			}
			dx := math.Floor(delta * scale[i])
			if dx > 0 {
				gross := float64(dx * q.BuyPrice)
				fee := gross * b.terms.Buy
				b.Cash[i] -= gross + fee
				p.units[i] += dx
				b.Fees[i] += fee
				b.Trades[i]++
			}
		}
	}
	for i := range b.Cash {
		if b.Cash[i] < -b.tolerance {
			return errCash
		}
		b.Cash[i] += late[i]
	}
	clear(b.held)
	b.active = 0
	b.Equity = b.Cash
	for k := range orders {
		id := orders[k].Index
		p := &b.positions[id]
		if close := market[id].Close; close != 0 {
			p.last = close
		}
		var anyUnits float64
		for i, x := range &p.units {
			b.Equity[i] += float64(x * p.last)
			anyUnits += x
		}
		if anyUnits == 0 {
			p.last = 0
		} else {
			b.held[id/64] |= 1 << (id % 64)
			b.active++
		}
	}
	for _, equity := range b.Equity {
		if !(equity > 0) || math.IsInf(equity, 0) {
			return errCash
		}
	}
	return nil
}

// Merge returns the ordered union of holdings and targets. A previously
// targeted symbol which is no longer eligible has zero weight, even when its
// previous order was unfilled. A missing quote leaves the position untouched.
func (b *Book) Merge(dst []Order, target []uint64) []Order {
	dst = dst[:0]
	for w, m := range b.held {
		for m |= target[w]; m != 0; m &= m - 1 {
			id := w*64 + bits.TrailingZeros64(m)
			dst = append(dst, Order{Index: id})
		}
	}
	return dst
}
