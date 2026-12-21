package legacy

import (
	"math"
	c "quantsaas/internal/researchcore"
	old "quantsaas/internal/resonance"
)

func specialty(p old.Params, plan c.Plan) (c.Plan, error) {
	close, ibs, rsi := node{Kind: "close"}, node{Kind: "ibs"}, ind("rsi", 2)
	up := cmp(close, ">", node{Kind: "high", Lag: 1})
	dn := cmp(close, "<", node{Kind: "low", Lag: 1})
	fast, mid := ind("ema", p.FastMA), ind("ema", p.MidMA)
	sma := ind("sma", p.SlowMA)
	above := func(a node, n float64) rule { return cmp(a, ">", val(n)) }
	below := func(a node, n float64) rule { return cmp(a, "<", val(n)) }
	extreme := func(x, y float64) rule { return all(below(ibs, x), below(rsi, y)) }
	hot := func(x, y float64) rule { return all(above(ibs, x), above(rsi, y)) }
	yes := cmp(val(1), ">", val(0))
	plan.Inverse = &c.Product{Base: 10000, Floor: .0001, Dividend: p.DividendYieldPct / 100, Drag: (p.AnnualDragPct + .5) / 100}
	plan.InverseLeverage = p.ShortLeverage
	if plan.InverseLeverage <= 0 {
		plan.InverseLeverage = p.LongLeverage
	}
	bal := plan.Balance
	bal.VolFloor = 10
	bal.VolGate = 0
	bal.MinCap = 0
	m := c.Model{Mode: "net", Terms: []c.Term{{Engine: 0, State: 1, Share: 1}, {Engine: 0, State: 2, Share: -1}}}
	e := c.Engine{}
	step := func(from, to int, when rule, cont bool) {
		e.Transitions = append(e.Transitions, c.Transition{From: from, To: to, When: when, Continue: cont})
	}
	reb := p.BearReboundRSI2
	lo := p.IBSThreshold
	switch p.TradeMode {
	case old.ModeBearSwing:
		if reb <= 0 {
			reb = 6
		}
		if bal.VolTarget <= 0 {
			bal.VolTarget = 65
		}
		m.Terms[0].Share = .7
		m.Terms[1].Share = -.7
		line := ind("sma", 200)
		step(1, 0, up, true)
		step(2, 0, anyOf(extreme(.2, 10), cmp(close, ">", line), cmp(close, ">=", node{Kind: "highest", Period: 20, Lag: 1})), true)
		step(0, 1, extreme(.2, reb), false)
		step(0, 2, all(cmp(close, "<", line), anyOf(hot(.75, 75), all(cmp(close, "<", mid), cmp(fast, "<", mid), hot(.3, 20)))), false)
	case old.ModeSwing2Way:
		if reb <= 0 {
			reb = 6
		}
		plan.Inverse.Drag = (p.AnnualDragPct + .45) / 100
		m.Terms[1].Share = -.28
		step(1, 0, all(up, above(ibs, .5)), true)
		step(2, 0, all(dn, below(ibs, .5)), true)
		step(0, 1, all(below(ibs, lo), anyOf(cmp(close, ">", sma), below(rsi, reb))), false)
		if p.AllowShort {
			step(0, 2, hot(.92, p.RSIOverbought), false)
		}
		risk := ind("downside", max(10, p.VolPeriod))
		m.Engines = append(m.Engines, signal(all(cmp(fast, ">", mid), cmp(close, ">", mid), below(risk, p.CalmVolCapPct))))
		m.Terms = append(m.Terms, c.Term{Engine: 1, Exclude: []int{0}, Share: .6})
		if p.AllowShort {
			m.Engines = append(m.Engines, signal(all(cmp(close, "<", sma), cmp(close, "<", mid), cmp(fast, "<", mid))))
			m.Terms = append(m.Terms, c.Term{Engine: 2, Exclude: []int{0}, Share: -.1})
		}
		risk.Scale = 1.414
		bal.RiskInput = &risk
		bal.FixedMultiplier = max(1, p.LongLeverage)
	case old.ModeBearSniper:
		plan.Warmup = max(35, p.MidMA+5, p.SlowMA+5)
		bal.VolTarget = 0
		if lo <= 0 || lo > .45 {
			lo = .2
		}
		if reb <= 0 {
			reb = 10
		}
		hi := max(.55, 1-lo)
		if p.RegimeFilter {
			step(1, 0, anyOf(cmp(close, ">", fast), above(ibs, hi)), true)
			step(2, 0, yes, true)
			step(0, 1, all(cmp(close, "<", mid), extreme(lo, reb)), false)
			step(0, 2, all(cmp(close, "<", mid), anyOf(cmp(fast, "<", mid), hot(hi, p.RSIOverbought))), false)
		} else {
			rising := cmp(close, ">", fast)
			rising.Consecutive = max(1, p.ExitConfirmBars)
			step(2, 0, anyOf(cmp(close, ">", mid), extreme(lo, reb)), false)
			step(2, 0, rising, false)
			e.Transitions[1].MinBars = rising.Consecutive
			step(0, 2, all(cmp(close, "<", mid), cmp(fast, "<", mid), above(ibs, lo)), false)
		}
	case old.ModeChopHarvester:
		bal.VolTarget = 0
		erLen, boxLen := max(10, p.VolPeriod), max(10, p.BOLLPeriod)
		plan.Warmup = max(35, erLen+5, boxLen+5)
		if lo <= 0 || lo > .45 {
			lo = .30
		}
		edge := p.BiasThresholdPct / 100
		if edge < .15 || edge > .40 {
			edge = .3
		}
		rangeLow, rangeHigh := cmp(ind("box", boxLen), "<=", val(edge)), cmp(ind("box", boxLen), ">=", val(1-edge))
		ok := yes
		if p.RegimeFilter {
			ok = cmp(ind("efficiency", erLen), "<=", val(min(.55, max(.18, p.CalmVolCapPct/100))))
		}
		for _, state := range []int{1, 2} {
			step(state, 0, yes, false)
			e.Transitions[len(e.Transitions)-1].MinBars = max(3, p.ExitConfirmBars*2+2)
		}
		step(1, 0, anyOf(rangeHigh, hot(.8, 82)), false)
		step(2, 0, anyOf(rangeLow, extreme(.2, 18)), false)
		step(0, 1, all(ok, rangeLow, extreme(lo, p.RSIOversold)), false)
		if p.AllowShort {
			step(0, 2, all(ok, rangeHigh, hot(1-lo, p.RSIOverbought)), false)
		}
	case old.ModeUniversalShield:
		if p.SlowMA < 50 {
			sma = ind("sma", 200)
		}
		plan.Warmup = max(220, sma.Period+5)
		bal.VolFloor = 8
		bal.OtherWindow = 10
		bal.VolTarget = 0
		if p.RebalanceDeadbandPct <= 0 {
			bal.Deadband = .12
		}
		tv := p.TargetVolPct
		if tv <= 0 {
			tv = 55
			if p.LongLeverage <= 1.05 {
				tv = 24
			} else if p.LongLeverage <= 2.2 {
				tv = 45
			}
		}
		share, extra := .55, 20.
		if tv > 65 {
			share, extra = .65, 15
		}
		mr := math.Min(100, tv+extra)
		plan.TermTargets = [][]float64{{tv, mr, mr * .85}}
		line := ind("sma", 100)
		fast = ind("ema", 5)
		mid = ind("ema", 20)
		vol := ind("downside", 20)
		falling := cmp(close, "<", line)
		falling.Consecutive = 3
		trend := entry(all(cmp(close, ">", line), cmp(fast, ">", mid), below(vol, p.CalmVolCapPct)), anyOf(falling, all(cmp(fast, "<", mid), cmp(close, "<", mid)), cmp(vol, ">=", val(p.CalmVolCapPct))))
		step(1, 0, up, true)
		step(0, 1, all(below(ibs, lo), anyOf(cmp(close, ">", line), below(rsi, reb))), false)
		step(2, 0, anyOf(dn, cmp(close, ">", sma)), true)
		if p.AllowShort {
			step(0, 2, all(cmp(close, "<", sma), hot(.85, 92)), false)
		}
		e.BlockedBy = []int{0}
		gate := yes
		if p.RegimeFilter {
			gate = anyOf(cmp(close, ">=", sma), all(cmp(ind("volatility", 10), "<=", val(25)), cmp(ind("volatility", 20), "<=", val(25))))
		}
		m.Engines = []c.Engine{trend, e, signal(gate)}
		m.Terms = []c.Term{{Engine: 2, Share: share}, {Engine: 1, State: 1, Share: 1 - share}, {Engine: 1, State: 2, Share: share - 1}}
		plan.Models = []c.Model{m}
		return plan, c.Validate(plan)
	}
	m.Engines = append([]c.Engine{e}, m.Engines...)
	plan.Models = []c.Model{m}
	return plan, c.Validate(plan)
}
