package researchcore

import (
	"fmt"
	"math"
)

const yearSeconds = 365.25 * 86400

type book struct {
	anchorNAV, anchorBench, multiple float64
	cash, units, target, basis, peak float64
	stopped                          int
	blocked                          bool
}

func (a *book) value(price float64) float64 { return a.cash + a.units*price }
func (a *book) exposure(price float64) float64 {
	if a.value(price) <= 0 {
		return 0
	}
	return a.units * price / a.value(price)
}
func (a *book) trade(r *Result, p Plan, t int64, price, target float64, reason string) {
	if p.Balance != nil && price > 0 {
		a.rebalance(r, p, t, price, target, reason)
		return
	}
	if price <= 0 || a.target == target || a.value(price) <= 0 {
		return
	}
	before := a.value(price)
	old := a.exposure(price)
	a.target = target
	delta := a.value(price)*target - a.units*price
	if delta == 0 {
		return
	}
	fill := price * (1 + math.Copysign(p.Slippage, delta))
	// Solve for target share after costs, retaining enough cash for the buy fee.
	side := math.Copysign(1, delta)
	qty := delta / (price + target*(fill*(1+side*p.FeeRate)-price))
	fee := math.Abs(qty) * fill * p.FeeRate
	a.cash = max(0, a.cash-qty*fill-fee)
	if qty > 0 {
		a.basis = (a.basis*a.units + fill*qty) / (a.units + qty)
		a.peak = max(a.peak, fill)
	}
	a.units = max(0, a.units+qty)
	if target == 0 {
		a.units = 0
		a.basis = 0
		a.peak = 0
	}
	r.Events = append(r.Events, Event{before, a.value(price), a.benchmark(price), t, fill, old, target, fee, reason})
	r.Trades++
}
func (a *book) risk(r *Result, p Plan, t int64, i int, o, h, l float64) {
	if a.units == 0 {
		return
	}
	b := p.Behavior
	floor := 0.
	label := "stopLoss"
	if b.StopLoss > 0 {
		floor = a.basis * (1 - b.StopLoss)
	}
	if b.Trailing > 0 {
		if v := a.peak * (1 - b.Trailing); v > floor {
			floor = v
			label = "trailing"
		}
	}
	cap := math.Inf(1)
	if b.TakeProfit > 0 {
		cap = a.basis * (1 + b.TakeProfit)
	}
	var trigger float64
	switch {
	case o <= floor:
		trigger = o
	case o >= cap:
		label = "takeProfit"
		trigger = o
	case h >= cap && (l > floor || b.Path == "optimistic"):
		label = "takeProfit"
		trigger = cap
	case l <= floor:
		trigger = floor
	case b.Trailing > 0 && l <= h*(1-b.Trailing) && b.Path == "conservative":
		trigger = h * (1 - b.Trailing)
		label = "trailing"
	default:
		a.peak = max(a.peak, h)
		return
	}
	if trigger > 0 {
		a.trade(r, p, t, trigger, 0, label)
		a.stopped = i
		a.blocked = true
	}
}

// Run consumes one OHLC bar per completed trading day, with Unix-second times.
// Indicators see the prefix. Start sets the first eligible decision and comparison close.
func Run(p Plan, bars []Bar) (Result, error) {
	var empty Result
	if err := Validate(p); err != nil {
		return empty, err
	}
	if len(bars) < 2 {
		return empty, fmt.Errorf("資料不足")
	}
	for i, b := range bars {
		if !finite(b.Open) || !finite(b.Low) || !finite(b.High) || !finite(b.Close) || !finite(b.Volume) || b.Low <= 0 || b.High < max(b.Open, b.Close) || b.Low > min(b.Open, b.Close) || b.Volume < 0 || i > 0 && b.Time <= bars[i-1].Time {
			return empty, fmt.Errorf("第 %d 根行情無效或時間未遞增", i+1)
		}
	}
	s := series{bars: bars, values: map[Input][]float64{}}
	states := s.prepare(p)
	b := p.Behavior
	leverage := b.Leverage
	if b.Direction == "short" {
		leverage = -leverage
	}
	if p.Initial == 0 {
		p.Initial = 100
	}
	if len(p.Sleeves) > 0 {
		return runSleeves(p, bars, states)
	}
	a := book{cash: p.Initial}
	r := Result{Events: []Event{}, Points: make([]Point, 0, len(bars))}
	peak := p.Initial
	first := -1
	previous, pending, nav := 0., 0., 1.
	var vol, other []float64
	var reduced []truth
	var signed pairAccount
	var full entire
	if p.Full != nil {
		full.init(p, bars)
	} else if p.Inverse != nil || p.NegativeSignalsOnUnderlying {
		signed.init(p, bars[0])
	}
	if p.Balance != nil && p.Balance.VolTarget > 0 {
		vol = s.get(Input{Kind: "volatility", Period: p.Balance.VolWindow})
		if p.Balance.RiskInput != nil {
			vol = s.get(*p.Balance.RiskInput)
		}
		if p.Balance.OtherWindow > 0 {
			other = s.get(Input{Kind: "volatility", Period: p.Balance.OtherWindow})
		}
		if p.Balance.Reduce != nil {
			reduced = s.compile(*p.Balance.Reduce)
		}
	}
	if p.Product != nil {
		nav = p.Product.start(bars[0], leverage)
	}
	for i, row := range bars {
		if p.Full != nil {
			if first >= 0 {
				if p.Execution == "nextOpen" {
					full.change(&r, p, i, row.Time, int(pending), true, p.Initial*row.Open/bars[first].Close, "signal")
				}
				full.checkStops(&r, p, i, bars, first)
			}
		} else if p.Inverse != nil || p.NegativeSignalsOnUnderlying {
			if i > 0 {
				signed.advance(p, &r, bars, i, first, pending)
			}
		} else if i > 0 && nav > 0 {
			convert := func(x float64) float64 { return max(0, nav*(1+leverage*(x/bars[i-1].Close-1))) }
			o, h, l, c := convert(row.Open), convert(row.High), convert(row.Low), convert(row.Close)
			if leverage < 0 {
				h, l = l, h
			}
			if p.Product != nil {
				o, h, l, c = p.Product.prices(nav, row, bars[i-1].Close, leverage)
			}
			if first >= 0 {
				a.anchorNAV = nav
				a.anchorBench = p.Initial * bars[i-1].Close / bars[first].Close
				a.multiple = leverage
			}
			if first >= 0 && p.Execution == "nextOpen" {
				a.trade(&r, p, row.Time, o, pending, "signal")
			}
			a.risk(&r, p, row.Time, i, o, h, l)
			if l == 0 {
				if a.units > 0 {
					r.Events = append(r.Events, Event{a.cash, a.cash, a.benchmark(0), row.Time, 0, a.target, 0, 0, "exhausted"})
				}
				a.units = 0
				a.target = 0
				nav = 0
			} else {
				nav = c
			}
		}
		if row.Time < p.Start && p.Start != 0 {
			continue
		}
		if i >= p.Warmup && !ready(states, i) {
			if first >= 0 || p.Start != 0 {
				return empty, fmt.Errorf("第 %d 根指標未就緒", i+1)
			}
			continue
		}
		if first < 0 {
			first = i
			a.anchorNAV = nav
			a.anchorBench = p.Initial
			a.multiple = leverage
		}
		goal := 0.
		var err error
		if i >= p.Warmup {
			if x := p.Models[0].Engines[0].Scores; x != nil {
				pos := full.direction
				if p.Full == nil {
					if signed.longUnits > 0 {
						pos = 1
					} else if signed.shortUnits > 0 {
						pos = -1
					}
				}
				goal = float64(states[0].engines[0].votes[i].target(pos, *x))
			} else {
				goal, err = decide(p, states, i, previous, row.Time, &r)
				logicalGoal := goal
				if p.Full != nil && goal == previous && full.direction == 0 {
					goal = 0
				}
				if p.Full != nil {
					previous = logicalGoal
				}
			}
			if len(vol) > 0 && goal != 0 {
				if !finite(vol[i]) {
					return empty, fmt.Errorf("波動率尚未就緒")
				}
				v := max(p.Balance.VolFloor, vol[i])
				if other != nil {
					v = max(v, other[i])
				}
				if !finite(v) || reduced != nil && reduced[i] == unknown {
					return empty, fmt.Errorf("波動調整尚未就緒")
				}
				if v > p.Balance.VolGate {
					tv := p.Balance.VolTarget
					if reduced != nil && reduced[i] == yes {
						tv *= p.Balance.Factor
					}
					lev := b.Leverage
					if goal < 0 {
						lev = p.InverseLeverage
					}
					if p.Balance.FixedMultiplier > 0 {
						lev = p.Balance.FixedMultiplier
					}
					goal = math.Copysign(min(math.Abs(goal), max(p.Balance.MinCap, tv/(lev*v))), goal)
				}
			}
		}
		if err != nil {
			return empty, err
		}
		fresh := goal > 0 && previous == 0
		if p.Full == nil {
			previous = goal
		}
		if a.blocked {
			if i-a.stopped >= b.Cooldown && (b.Resume == "state" || fresh) {
				a.blocked = false
			} else {
				goal = 0
			}
		}
		pending = goal
		beforeLiquidation := 0.
		if p.Full == nil && p.Inverse == nil && !p.NegativeSignalsOnUnderlying {
			if p.Execution != "nextOpen" {
				a.trade(&r, p, row.Time, nav, goal, "signal")
			}
			if i == len(bars)-1 && p.End == "liquidate" {
				beforeLiquidation = a.value(nav)
				a.trade(&r, p, row.Time, nav, 0, "liquidate")
			}
			if i == len(bars)-1 && p.End == "settle" && a.units > 0 {
				exposure := a.exposure(nav)
				r.Events = append(r.Events, Event{a.value(nav), a.value(nav), a.benchmark(nav), row.Time, nav, exposure, exposure, 0, "settle"})
			}
		}
		equity := a.value(nav)
		actual := a.exposure(nav)
		if p.Full != nil {
			compare := p.Initial * row.Close / bars[first].Close
			if p.Execution != "nextOpen" {
				full.change(&r, p, i, row.Time, int(goal), false, compare, "signal")
			}
			if i == len(bars)-1 && p.End == "liquidate" && full.direction != 0 {
				beforeLiquidation = full.value(p, full.asset(full.direction).bars[i].Close)
				full.change(&r, p, i, row.Time, 0, false, compare, "liquidate")
			}
			equity = full.value(p, full.asset(full.direction).bars[i].Close)
			actual = float64(full.direction)
		} else if p.Inverse != nil || p.NegativeSignalsOnUnderlying {
			if i == len(bars)-1 && p.End == "liquidate" {
				beforeLiquidation, _ = signed.close(p, &r, row, bars[first], false)
			}
			equity, actual = signed.close(p, &r, row, bars[first], i == len(bars)-1)
		}
		bench := p.Initial * row.Close / bars[first].Close
		if p.Product != nil && !p.PriceOnlyBenchmark {
			bench *= math.Pow(1+p.Product.Dividend/252, float64(i-first))
		}
		if !finite(equity) || !finite(bench) || !finite(nav) {
			return empty, fmt.Errorf("商品或權益超出數值範圍")
		}
		peak = max(peak, equity)
		r.MaxDrawdown = max(r.MaxDrawdown, 1-equity/peak)
		r.Points = append(r.Points, Point{beforeLiquidation, goal, row.Time, equity, bench, actual})
	}
	return metrics(r, p.Initial)
}
func metrics(r Result, initial float64) (Result, error) {
	var empty Result
	if len(r.Points) < 2 {
		return empty, fmt.Errorf("暖機後有效比較期間不足")
	}
	last := r.Points[len(r.Points)-1]
	years := (float64(last.Time) - float64(r.Points[0].Time)) / yearSeconds
	r.Total = last.Equity/initial - 1
	r.Annual = math.Pow(last.Equity/initial, 1/years) - 1
	r.Benchmark = math.Pow(last.Benchmark/initial, 1/years) - 1
	r.Excess = r.Annual - r.Benchmark
	if !finite(r.Excess) || !finite(r.Total) {
		return empty, fmt.Errorf("無法計算年化")
	}
	return r, nil
}

func (a *book) benchmark(nav float64) float64 {
	if a.anchorNAV <= 0 || a.multiple == 0 {
		return 0
	}
	return a.anchorBench * (1 + (nav/a.anchorNAV-1)/a.multiple)
}
