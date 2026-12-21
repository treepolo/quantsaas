package researchcore

import "math"

type pairAccount struct{ cash, longNAV, shortNAV, longUnits, shortUnits float64 }

func (a *pairAccount) init(p Plan, b Bar) {
	a.cash = p.Initial
	a.longNAV = b.Close
	if p.Product != nil {
		a.longNAV = p.Product.start(b, p.Behavior.Leverage)
	}
	if p.NegativeSignalsOnUnderlying {
		a.shortNAV = b.Close
	} else {
		a.shortNAV = p.Inverse.start(b, -p.InverseLeverage)
	}
}
func (a *pairAccount) advance(p Plan, r *Result, bars []Bar, i, first int, target float64) {
	b := bars[i]
	prev := bars[i-1].Close
	lo := b.Open
	if p.Product == nil {
		a.longNAV = b.Close
	} else {
		lo, _, _, a.longNAV = p.Product.prices(a.longNAV, b, prev, p.Behavior.Leverage)
	}
	var so float64
	if p.NegativeSignalsOnUnderlying {
		so = b.Open
		a.shortNAV = b.Close
	} else {
		so, _, _, a.shortNAV = p.Inverse.prices(a.shortNAV, b, prev, -p.InverseLeverage)
	}
	if first < 0 {
		return
	}
	a.adjust(p, r, b.Time, p.Initial*b.Open/bars[first].Close, lo, so, target, "signal")
}
func (a *pairAccount) adjust(p Plan, r *Result, t int64, bench, lo, so, target float64, reason string) {
	l, s := a.longUnits*lo, a.shortUnits*so
	before := a.cash + l + s
	if before <= 0 {
		return
	}
	old := (l - s) / before
	if math.Abs(target) <= 1e-6 {
		target = 0
	}
	if old*target < 0 && p.SeparateLegCosts {
		a.adjust(p, r, t, bench, lo, so, 0, reason)
		a.adjust(p, r, t, bench, lo, so, target, reason)
		return
	}
	if old == target || old*target > 0 && math.Abs(target-old) < p.Balance.Deadband {
		return
	}
	turnover := math.Abs(max(0, target)*before-l) + math.Abs(max(0, -target)*before-s)
	fee := turnover * (p.FeeRate + p.Slippage)
	net := max(0, before-fee)
	a.longUnits = net * max(0, target) / lo
	a.shortUnits = net * max(0, -target) / so
	a.cash = net - net*math.Abs(target)
	price := lo
	if target < 0 || target == 0 && old < 0 {
		price = so
	}
	if old*target < 0 {
		charge := (l + s) * (p.FeeRate + p.Slippage)
		exit := lo
		if old < 0 {
			exit = so
		}
		r.Events = append(r.Events, Event{before, before - charge, bench, t, exit, old, 0, charge, reason})
		r.Trades++
		old = 0
		before -= charge
		fee -= charge
	}
	r.Events = append(r.Events, Event{before, net, bench, t, price, old, target, fee, reason})
	r.Trades++
}
func (a *pairAccount) close(p Plan, r *Result, b, first Bar, last bool) (float64, float64) {
	bench := p.Initial * b.Close / first.Close
	if last && p.End == "liquidate" {
		a.adjust(p, r, b.Time, bench, a.longNAV, a.shortNAV, 0, "liquidate")
	}
	l, s := a.longUnits*a.longNAV, a.shortUnits*a.shortNAV
	eq := a.cash + l + s
	if eq <= 0 {
		return 0, 0
	}
	weight := (l - s) / eq
	if last && p.End == "settle" && weight != 0 {
		price := a.longNAV
		if weight < 0 {
			price = a.shortNAV
		}
		r.Events = append(r.Events, Event{eq, eq, bench, b.Time, price, weight, weight, 0, "settle"})
	}
	return eq, weight
}
