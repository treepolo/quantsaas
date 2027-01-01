//go:build stage4capacity

package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	v "quantsaas/internal/universe"
	u "quantsaas/internal/universe/structure"
	f "quantsaas/internal/universe/twbatch"
)

func terms4() f.Terms {
	return f.Terms{Buy: u.Commission, Sell: u.Commission, Tax: u.Tax, Slip: u.Slip}
}

type oracle4 struct {
	old   [f.Lanes]*v.Capacity4Ledger
	rows  []v.Price
	goals map[string]float64
}

func newOracle4() *oracle4 {
	x := &oracle4{goals: map[string]float64{}}
	for i := range x.old {
		account, e := v.NewCapacity4Ledger(budget4(0))
		must(e)
		x.old[i] = account
	}
	return x
}

// For each lane take exactly the securities targeted or still held by that
// account. Use the reference book's sorted execution order, including gaps.
func (x *oracle4) check(day int, names []string, quotes []v.Price, expected []f.Order, b *f.Book) {
	for lane, old := range x.old {
		clear(x.goals)
		x.rows = x.rows[:0]
		for k := range expected {
			id := expected[k].Index
			code := names[id]
			weight := expected[k].Weight[lane]
			if weight == 0 && old.Units(code) == 0 {
				continue
			}
			x.goals[code] = weight
			if quotes[id].Close > 0 {
				x.rows = append(x.rows, quotes[id])
			}
		}
		eq, e := old.Day(x.rows, x.goals)
		must(e)
		cash, fees, trades := old.State()
		if cash != b.Cash[lane] || eq != b.Equity[lane] || fees != b.Fees[lane] || int64(trades) != b.Trades[lane] {
			panic(fmt.Sprintf("day %d lane %d mismatch cash=%t eq=%t fees=%t trades=%t", day, lane, cash != b.Cash[lane], eq != b.Equity[lane], fees != b.Fees[lane], int64(trades) != b.Trades[lane]))
		}
		for i := range expected {
			id := expected[i].Index
			if old.Units(names[id]) != b.Units(id)[lane] {
				panic(fmt.Sprintf("day %d lane %d units differ", day, lane))
			}
		}
	}
}

func TestSpeed4Small(t *testing.T) {
	defer protect()()
	checkJumps4()
	const width = 71
	terms := terms4()
	b, e := f.New(width, terms, 1e6)
	must(e)
	rng := rand.New(rand.NewPCG(73, 41))
	oracle := newOracle4()
	names := make([]string, width)
	for j := range names {
		names[j] = fmt.Sprintf("%04d", j+1000)
	}
	last := make([]float64, width)
	market := make([]f.Session, width)
	quotes := make([]v.Price, width)
	var orders []f.Order
	for d := 0; d < 160; d++ {
		clear(market)
		clear(quotes)
		var target [2]uint64
		for j, name := range names {
			if d%19 != 17 && rng.IntN(5) < 2 {
				target[j/64] |= 1 << (j % 64)
			}
			if d != 0 && rng.IntN(25) == 0 {
				continue
			}
			p := last[j]
			if p == 0 {
				p = 10 + 500*rng.Float64()
			}
			q := v.Price{Market: "TW", Symbol: name, Upper: p * 1.1, Lower: p * .9, FX: 1, Volume: 1_000_007, Tradable: true}
			q.Open = p * (.97 + .06*rng.Float64())
			q.Close = p * (.97 + .06*rng.Float64())
			q.Low = q.Lower
			q.High = q.Upper
			switch rng.IntN(19) {
			case 0:
				q.Volume = 7
			case 1:
				q.Volume = 53
			case 2:
				q.Open = q.Upper
				q.Low = q.Upper
				q.Close = q.Upper
			case 3:
				q.Open = q.Lower
				q.High = q.Lower
				q.Close = q.Lower
			case 4:
				q.Open = q.Lower
			case 5:
				q.Open = q.Upper
			case 6:
				q.Split = 1.05
				q.Dividend = .31
			case 7:
				q.Dividend = 1.07
			}
			last[j] = q.Close
			quotes[j] = q
			market[j] = terms.Prepare(q.Open, q.Close, q.Upper, q.Lower, q.Split, q.Dividend, math.Floor(float64(q.Volume)/10), q.Low >= q.Upper, q.High <= q.Lower)
		}
		orders = b.Merge(orders, target[:])
		for i := range f.Lanes {
			sum := 0.
			for k := range orders {
				id := orders[k].Index
				if target[id/64]&(1<<(id%64)) != 0 && rng.IntN(3) > 0 {
					orders[k].Weight[i] = rng.Float64()
					sum += orders[k].Weight[i]
				}
			}
			if sum > 0 {
				for k := range orders {
					orders[k].Weight[i] /= sum
				}
			}
		}
		copyOrders := append([]f.Order(nil), orders...)
		must(b.Step(market, orders))
		oracle.check(d, names, quotes, copyOrders, b)
	}
	fmt.Printf("account check: days=%d lanes=%d instruments=%d kernel=%s\n", 160, f.Lanes, width, f.Kernel)
}
