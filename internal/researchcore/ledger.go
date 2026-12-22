package researchcore

import (
	"fmt"
	"math"
	"slices"
)

func (z *piece) add(v lot) {
	if v.qty <= 0 {
		return
	}
	for j, a := range z.lots {
		if a.cost == v.cost && a.reference == v.reference && a.peak == v.peak && a.since == v.since {
			z.lots[j].qty += v.qty
			return
		}
	}
	z.lots = append(z.lots, v)
}
func (f *portfolio) groupValue(g pool, price float64) float64 {
	total := 0.
	for _, j := range g.owners {
		total += f.positions[j].units() * price
	}
	return total
}
func (g pool) weight(target []float64) float64 {
	sum := 0.
	for _, j := range g.owners {
		sum += target[j]
	}
	return sum
}
func cost(p Plan, v float64) float64 {
	slip := math.Copysign(p.Slippage, v)
	return math.Abs(v) * (p.Slippage + (1+slip)*p.FeeRate)
}

// Budget all markets simultaneously. Internal handovers do not consume cash.
// Solve the post-cost balance first, then execute net sales before purchases.
func (f *portfolio) allocate(p Plan, r *Result, t int64, bench float64, target []float64, open bool, reason string) {
	total := f.value(open)
	if total <= 0 {
		return
	}
	lo, hi := 0., total
	for k := 0; k < 55; k++ {
		mid := (lo + hi) / 2
		spend := mid
		for _, g := range f.groups {
			price := g.price(open)
			if price > 0 {
				spend += cost(p, mid*g.weight(target)-f.groupValue(g, price))
			}
		}
		if spend > total {
			hi = mid
		} else {
			lo = mid
		}
		if lo == hi {
			break
		}
	}
	for _, sell := range []bool{true, false} {
		for _, g := range f.groups {
			px := g.price(open)
			if px <= 0 {
				continue
			}
			start := f.groupValue(g, px)
			delta := lo*g.weight(target) - start
			if (delta < 0) != sell {
				continue
			}
			if math.Abs(delta) < 1e-14*total {
				delta = 0
			}
			changes := make([]float64, len(target))
			buy, release := 0., 0.
			for _, j := range g.owners {
				v := target[j]*lo - f.positions[j].units()*px
				if math.Abs(v) < 1e-14*total {
					continue
				}
				changes[j] = v
				buy += max(0, v)
				release += max(0, -v)
			}
			transfer := min(buy, release)
			fill := px * (1 + math.Copysign(p.Slippage, delta))
			fee := math.Abs(delta) * fill / px * p.FeeRate
			var poolLots []lot
			for _, j := range g.owners {
				if changes[j] >= 0 {
					continue
				}
				z := &f.positions[j]
				fraction := min(1, -changes[j]/(z.units()*px))
				if target[j] == 0 {
					fraction = 1
				}
				internal := changes[j] * transfer / release
				z.ledger.Transfer += internal
				z.ledger.CashFlow -= changes[j]
				if delta < 0 {
					part := -changes[j] / release
					z.ledger.Fee += fee * part
					z.ledger.CashFlow -= part * cost(p, delta)
				}
				for k, v := range z.lots {
					z.lots[k].qty *= 1 - fraction
					v.qty *= fraction * transfer / release
					if v.qty > 0 {
						poolLots = append(poolLots, v)
					}
				}
				if fraction == 1 {
					z.lots = nil
				}
			}
			for _, j := range g.owners {
				if changes[j] <= 0 {
					continue
				}
				z := &f.positions[j]
				part := changes[j] / buy
				z.ledger.Transfer += part * transfer
				z.ledger.CashFlow -= changes[j]
				for _, v := range poolLots {
					v.qty *= part
					if p.Handoff == "reset" {
						v.reference = px
						v.peak = px
					}
					z.add(v)
				}
				if delta > 0 {
					z.ledger.Fee += part * fee
					z.ledger.CashFlow -= part * cost(p, delta)
					z.add(lot{delta * part / px, fill, fill, fill, t})
				}
			}
			if delta != 0 {
				before := f.value(open) - delta
				f.cash -= delta + cost(p, delta)
				after := before - cost(p, delta)
				sign := math.Copysign(1, g.lev)
				to := 0.
				if after > 0 {
					to = sign * max(0, start+delta) / after
				}
				r.Events = append(r.Events, Event{before, after, bench, t, fill, sign * start / before, to, fee, reason})
				r.Trades++
			}
		}
	}
	if f.cash < 0 && f.cash > -1e-12*total {
		f.cash = 0
	}
}

type hit struct {
	price  float64
	reason string
	group  bool
}

func triggerAt(v lot, b Behavior, g pool) hit {
	floor := 0.
	label := "stopLoss"
	if b.StopLoss > 0 {
		floor = v.reference * (1 - b.StopLoss)
	}
	if b.Trailing > 0 && v.peak*(1-b.Trailing) > floor {
		floor = v.peak * (1 - b.Trailing)
		label = "trailing"
	}
	cap := math.Inf(1)
	if b.TakeProfit > 0 {
		cap = v.reference * (1 + b.TakeProfit)
	}
	switch {
	case g.open <= floor:
		return hit{g.open, label, false}
	case g.open >= cap:
		return hit{g.open, "takeProfit", false}
	case g.high >= cap && (g.low > floor || b.Path == "optimistic"):
		return hit{cap, "takeProfit", false}
	case g.low <= floor:
		return hit{floor, label, false}
	case b.Trailing > 0 && g.low <= g.high*(1-b.Trailing) && b.Path == "conservative":
		return hit{g.high * (1 - b.Trailing), "trailing", false}
	case g.low == 0:
		return hit{0, "exhausted", false}
	}
	return hit{}
}
func earliest(a, b hit, g pool, path string) hit {
	if a.reason == "" {
		return b
	}
	if b.reason == "" {
		return a
	}
	if a.price == b.price {
		if a.reason != b.reason {
			a.reason += "+" + b.reason
		}
		a.group = a.group || b.group
		return a
	}
	if a.price == g.open {
		return a
	}
	if b.price == g.open {
		return b
	}
	if (a.price > g.open) == (b.price > g.open) {
		if math.Abs(a.price-g.open) < math.Abs(b.price-g.open) {
			return a
		}
		return b
	}
	if (a.price > b.price) == (path == "optimistic") {
		return a
	}
	return b
}

type stopOrder struct {
	owner int
	qty   float64
	hit
}

func (f *portfolio) protect(p Plan, r *Result, i int, t int64, priorBenchmark float64) {
	for _, g := range f.groups {
		var orders []stopOrder
		var shared hit
		if controls(p.Behavior) {
			// A common position has one blended reference across all owners.
			var total lot
			for _, j := range g.owners {
				for _, v := range f.positions[j].lots {
					total.qty += v.qty
					total.reference += v.qty * v.reference
					total.peak += v.qty * v.peak
				}
			}
			if total.qty > 0 {
				total.reference /= total.qty
				total.peak /= total.qty
				shared = triggerAt(total, p.Behavior, g)
				shared.group = true
			}
		}
		for _, j := range g.owners {
			z := &f.positions[j]
			b := p.Sleeves[j].Behavior
			keep := z.lots[:0]
			for _, v := range z.lots {
				h := triggerAt(v, b, g)
				if controls(p.Behavior) {
					h = earliest(h, shared, g, p.Behavior.Path)
				}
				if h.reason == "" {
					v.peak = max(v.peak, g.high)
					keep = append(keep, v)
					continue
				}
				if h.price == 0 {
					h.reason = "exhausted"
				}
				orders = append(orders, stopOrder{j, v.qty, h})
				if h.group {
					f.common.active = true
					f.common.after = i + p.Behavior.Cooldown
				}
				z.pause.active = controls(b)
				z.pause.after = i + b.Cooldown
			}
			z.lots = keep
		}
		// Sort touches on the same side by distance to the open. In an
		// ambiguous daily bar the configured adverse/favourable path decides.
		if len(orders) > 1 {
			path := p.Behavior.Path
			if path == "" {
				for _, o := range orders {
					if b := p.Sleeves[o.owner].Behavior; controls(b) {
						path = b.Path
						break
					}
				}
			}
			slices.SortStableFunc(orders, func(a, b stopOrder) int {
				if a.price == b.price {
					return 0
				}
				if earliest(a.hit, b.hit, g, path).price == a.price {
					return -1
				}
				return 1
			})
		}
		for len(orders) > 0 {
			key := orders[0].hit
			rest := orders[:0]
			qty := 0.
			for _, o := range orders {
				if o.price != key.price {
					rest = append(rest, o)
					continue
				}
				z := &f.positions[o.owner]
				fill := key.price * (1 - p.Slippage)
				fee := o.qty * fill * p.FeeRate
				z.ledger.Fee += fee
				z.ledger.CashFlow += o.qty*fill - fee
				z.ledger.Reason = o.reason
				qty += o.qty
			}
			orders = rest
			underlying := max(0, 1+(key.price/g.previous-1)/g.lev)
			before := f.cash
			for _, other := range f.groups {
				price := max(0, other.previous*(1+other.lev*(underlying-1)))
				before += f.groupValue(other, price)
			}
			outstanding := qty
			for _, o := range rest {
				outstanding += o.qty
			}
			before += outstanding * key.price
			fill := key.price * (1 - p.Slippage)
			fee := qty * fill * p.FeeRate
			after := before - qty*(key.price-fill) - fee
			sign := math.Copysign(1, g.lev)
			current := f.groupValue(g, key.price) + outstanding*key.price
			from, to := 0., 0.
			if before > 0 {
				from = sign * current / before
			}
			if after > 0 {
				to = sign * max(0, current-qty*key.price) / after
			}
			f.cash += qty*fill - fee
			r.Events = append(r.Events, Event{before, after, priorBenchmark * underlying, t, fill, from, to, fee, key.reason})
			if key.price > 0 {
				r.Trades++
			}
		}
	}
}
func (f *portfolio) record(r *Result, t int64, eq float64) float64 {
	exposure := 0.
	for _, g := range f.groups {
		for _, j := range g.owners {
			z := &f.positions[j]
			row := z.ledger
			row.Time = t
			row.Sleeve = j
			row.Units = z.units()
			row.Value = g.nav * row.Units
			exposure += row.Value * math.Copysign(1, g.lev)
			for _, v := range z.lots {
				part := v.qty / row.Units
				row.Cost += part * v.cost
				row.Peak = max(row.Peak, v.peak)
				row.Reference += part * v.reference
				if row.Since == 0 || v.since < row.Since {
					row.Since = v.since
				}
			}
			r.Ledgers = append(r.Ledgers, row)
			z.ledger = Ledger{}
		}
	}
	if eq <= 0 {
		return 0
	}
	return exposure / eq
}
func runSleeves(p Plan, bars []Bar, states []modelState) (Result, error) {
	f := setup(p)
	r := Result{Events: []Event{}}
	first := -1
	peak := p.Initial
	var pending []float64
	for i, b := range bars {
		if i > 0 {
			for j := range f.groups {
				f.groups[j].advance(b, bars[i-1].Close)
			}
		}
		if b.Time < p.Start && p.Start != 0 {
			continue
		}
		if i >= p.Warmup && !ready(states, i) {
			if first >= 0 || p.Start != 0 {
				return Result{}, fmt.Errorf("第 %d 根指標未就緒", i+1)
			}
			continue
		}
		if first < 0 {
			first = i
		}
		base := p.Initial / bars[first].Close
		if pending != nil {
			f.allocate(p, &r, b.Time, base*b.Open, pending, true, "signal")
		}
		if i > first {
			f.protect(p, &r, i, b.Time, base*bars[i-1].Close)
		}
		target := make([]float64, len(f.positions))
		if i >= p.Warmup {
			_, err := decide(p, states, i, 0, b.Time, &r)
			if err != nil {
				return Result{}, err
			}
			target, err = f.targets(p, states, i)
			if err != nil {
				return Result{}, err
			}
		}
		next := 0.
		for j, v := range target {
			next += v * math.Copysign(1, signed(p.Sleeves[j].Behavior))
		}
		// A persistent decision holds actual units until a target changes.
		// A handover still executes when its net external quantity is zero.
		pending = nil
		if slices.Equal(target, f.prior) {
		} else if p.Execution == "nextOpen" {
			pending = target
		} else {
			f.allocate(p, &r, b.Time, base*b.Close, target, false, "signal")
		}
		f.prior = slices.Clone(target)
		before := 0.
		if i == len(bars)-1 && p.End == "liquidate" {
			before = f.value(false)
			f.allocate(p, &r, b.Time, base*b.Close, make([]float64, len(target)), false, "liquidate")
		}
		eq := f.value(false)
		if !finite(eq) || f.cash < 0 {
			return Result{}, fmt.Errorf("分帳超出可用資金")
		}
		exposure := f.record(&r, b.Time, eq)
		if i == len(bars)-1 && p.End == "settle" && eq > f.cash {
			r.Events = append(r.Events, Event{eq, eq, base * b.Close, b.Time, b.Close, exposure, exposure, 0, "settle"})
		}
		peak = max(peak, eq)
		r.MaxDrawdown = max(r.MaxDrawdown, 1-eq/peak)
		r.Points = append(r.Points, Point{before, next, b.Time, eq, base * b.Close, exposure})
	}
	return metrics(r, p.Initial)
}
