package legacy

import (
	c "quantsaas/internal/researchcore"
	old "quantsaas/internal/resonance"
)

// Express each ratio against max(5, long volatility) as two disjoint regions.
// Trend, oversold and fast decisions retain their own state across a veto.
func bull(p old.Params, plan c.Plan) (c.Plan, error) {
	calm, panicLevel, mult := .90, 1.45, 1.20
	if p.CalmVolCapPct > 0 {
		calm = min(1.45, max(.65, .50+(p.CalmVolCapPct/50)*.80))
	}
	if p.PanicVolCapPct >= 80 && p.PanicVolCapPct <= 250 {
		panicLevel = p.PanicVolCapPct / 100
	}
	if b := p.BiasThresholdPct; b >= 1 && b <= 2.5 {
		mult = b
	} else if b >= 10 && b <= 25 {
		mult = b / 10
	}
	ibsLevel, rsiLevel := p.IBSThreshold, p.BearReboundRSI2
	if ibsLevel <= 0 || ibsLevel > .45 {
		ibsLevel = .22
	}
	if rsiLevel <= 0 {
		rsiLevel = 12
	}
	fast, mid := ind("ema", p.FastMA), ind("ema", p.MidMA)
	slow, macro := ind("sma", p.SlowMA), ind("sma", 200)
	dn, short, long := ind("downside", p.VolPeriod), ind("volatility", 10), ind("volatility", 120)
	close := node{Kind: "close"}
	scaled := func(n node, k float64) node { n.Scale = k; return n }
	ratio := func(op string, k float64) rule {
		return anyOf(all(cmp(long, "<=", val(5)), cmp(dn, op, val(5*k))), all(cmp(long, ">", val(5)), cmp(dn, op, scaled(long, k))))
	}
	below := func(line node) rule { q := cmp(close, "<", line); q.Consecutive = max(1, p.ExitConfirmBars); return q }
	breakout := cmp(close, ">", node{Kind: "high", Lag: 1})
	rebound := func(line node, block int) c.Engine {
		e := entry(all(cmp(node{Kind: "ibs"}, "<", val(ibsLevel)), anyOf(cmp(close, ">", line), cmp(ind("rsi", 2), "<", val(rsiLevel)))), breakout)
		e.BlockedBy = []int{block}
		return e
	}
	trend := entry(all(cmp(close, ">", slow), cmp(fast, ">", mid), ratio("<", calm)), anyOf(below(slow), all(cmp(fast, "<", mid), cmp(close, "<", mid)), ratio(">=", calm)))
	high := all(cmp(long, ">", val(1)), cmp(short, ">", scaled(long, mult)))
	quiet := anyOf(cmp(long, "<=", val(1)), cmp(short, "<=", scaled(long, mult)))
	secular := entry(all(cmp(close, ">", macro), anyOf(quiet, cmp(close, ">", mid))), anyOf(below(macro), all(high, cmp(close, "<", mid))))
	surge := entry(all(cmp(close, ">", fast), breakout, ratio("<", panicLevel)), anyOf(cmp(close, "<", fast), ratio(">", panicLevel)))
	brake := signal(all(cmp(close, "<", slow), ratio(">", panicLevel)))
	plan.Models = []c.Model{{Mode: "or", Engines: []c.Engine{trend, rebound(slow, 0), secular, rebound(macro, 2), surge, brake}, Veto: []int{5}, Exempt: []int{1, 3}}}
	plan.Balance.VolTarget = 0
	plan.Warmup = max(205, p.SlowMA+5, p.VolPeriod+5)
	return plan, c.Validate(plan)
}
