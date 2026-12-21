package researchcore

import (
	"fmt"
	"math"
)

// FullFill trades the entire balance per signal, charging each leg separately.
// With no inverse instrument, the negative side is a direct price-difference short.
type FullFill struct {
	ATRPeriod   int     `json:"atrPeriod"`
	ATRMultiple float64 `json:"atrMultiple"`
	StopLoss    float64 `json:"stopLoss"`
	TakeProfit  float64 `json:"takeProfit"`
	Trailing    float64 `json:"trailing"`
}

func (f FullFill) validate(p Plan) error {
	if p.Balance != nil || p.Behavior.Allocation != 1 || p.Behavior.Direction == "short" || p.Behavior.TakeProfit+p.Behavior.StopLoss+p.Behavior.Trailing != 0 || p.CommonCap != nil || len(p.Models) != 1 || len(p.Sizing) > 0 || !among(p.Models[0].Mode, "and", "or", "majority", "") {
		return fmt.Errorf("全額成交需要單一整體方向及獨立的退出條件")
	}
	if f.ATRPeriod < 1 || !finite(f.ATRMultiple) || f.ATRMultiple < 0 || !validShare(f.Trailing) || !validShare(f.StopLoss) || !finite(f.TakeProfit) || f.TakeProfit < 0 {
		return fmt.Errorf("全額成交風控無效")
	}
	return nil
}

type vehicle struct {
	bars []Bar
	atr  []float64
}

func prices(bars []Bar, p *Product, lev float64, n int) vehicle {
	v := vehicle{bars, make([]float64, len(bars))}
	if p != nil {
		v.bars = make([]Bar, len(bars))
		nav := p.Base
		for i, b := range bars {
			prev := b.Open
			if i > 0 {
				prev = bars[i-1].Close
			}
			b.Open, b.High, b.Low, b.Close = p.prices(nav, b, prev, lev)
			v.bars[i] = b
			nav = b.Close
		}
	}
	sum := 0.
	for i, b := range v.bars {
		tr := b.High - b.Low
		if i > 0 {
			prev := v.bars[i-1].Close
			tr = max(tr, math.Abs(b.High-prev), math.Abs(b.Low-prev))
		}
		if i < n {
			sum += tr
			v.atr[i] = sum / float64(i+1)
		} else {
			v.atr[i] = (v.atr[i-1]*float64(n-1) + tr) / float64(n)
		}
	}
	return v
}

type entire struct {
	long, short       vehicle
	direction         int
	cash, entry, peak float64
}

func (a *entire) init(p Plan, bars []Bar) {
	a.cash = p.Initial
	a.long = prices(bars, p.Product, p.Behavior.Leverage, p.Full.ATRPeriod)
	a.short = prices(bars, p.Inverse, -p.InverseLeverage, p.Full.ATRPeriod)
}
func (a *entire) side(p Plan) float64 {
	if a.direction < 0 && p.Inverse == nil {
		return -1
	}
	return 1
}
func (a *entire) asset(direction int) vehicle {
	if direction < 0 {
		return a.short
	}
	return a.long
}
func (a *entire) value(p Plan, raw float64) float64 {
	if a.direction == 0 {
		return a.cash
	}
	return max(0, a.cash*(1+a.side(p)*(raw-a.entry)/a.entry))
}
func (a *entire) exit(r *Result, p Plan, t int64, raw, bench float64, reason string) {
	before := a.value(p, raw)
	fill := raw * (1 - a.side(p)*p.Slippage)
	gross := 1 + a.side(p)*(fill-a.entry)/a.entry
	net := a.cash * max(0, gross*(1-p.FeeRate))
	fee := max(0, a.cash*gross*p.FeeRate)
	r.Events = append(r.Events, Event{before, net, bench, t, fill, float64(a.direction), 0, fee, reason})
	r.Trades++
	a.direction = 0
	a.cash = net
}
func (a *entire) change(r *Result, p Plan, i int, t int64, target int, open bool, bench float64, reason string) {
	if a.direction == target {
		return
	}
	px := func(d int) float64 {
		b := a.asset(d).bars[i]
		if open {
			return b.Open
		}
		return b.Close
	}
	if a.direction != 0 {
		a.exit(r, p, t, px(a.direction), bench, reason)
	}
	if target == 0 || a.cash <= 0 {
		return
	}
	a.direction = target
	before := a.cash
	a.cash *= 1 - p.FeeRate
	raw := px(target)
	a.entry = raw * (1 + a.side(p)*p.Slippage)
	a.peak = raw
	r.Events = append(r.Events, Event{before, a.value(p, raw), bench, t, a.entry, 0, float64(target), before * p.FeeRate, reason})
	r.Trades++
}
func (a *entire) checkStops(r *Result, p Plan, i int, bars []Bar, first int) {
	if a.direction == 0 {
		return
	}
	f := p.Full
	vehicle := a.asset(a.direction)
	b := vehicle.bars[i]
	sign := a.side(p)
	best := math.Inf(-1)
	why := ""
	protect := func(v float64, label string) {
		if sign*v > best {
			best = sign * v
			why = label
		}
	}
	if f.StopLoss > 0 {
		protect(a.entry*(1-sign*f.StopLoss), "stopLoss")
	}
	if f.Trailing > 0 {
		protect(a.peak*(1-sign*f.Trailing), "trailing")
	}
	if f.ATRMultiple > 0 && i > 0 && vehicle.atr[i-1] > 0 {
		protect(a.peak-sign*f.ATRMultiple*vehicle.atr[i-1], "atr")
	}
	low, high := min(sign*b.High, sign*b.Low), max(sign*b.High, sign*b.Low)
	take := sign * a.entry * (1 + sign*f.TakeProfit)
	var price float64
	if low <= best {
		price = sign * min(sign*b.Open, best)
	} else if f.TakeProfit > 0 && high >= take {
		price = sign * max(sign*b.Open, take)
		why = "takeProfit"
	} else {
		a.peak = sign * max(sign*a.peak, high)
		return
	}
	raw := price
	if price == b.Open {
		raw = bars[i].Open
	} else if i > 0 {
		product, lev := p.Product, p.Behavior.Leverage
		if a.direction < 0 {
			product, lev = p.Inverse, -p.InverseLeverage
		}
		if product != nil {
			raw = bars[i-1].Close * (1 + (price/vehicle.bars[i-1].Close-1-product.carry(lev))/lev)
		}
	}
	a.exit(r, p, b.Time, price, p.Initial*raw/bars[first].Close, why)
}
