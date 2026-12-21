// Package legacy expands normalized saved settings into serializable research
// components. The resulting plan contains no saved IDs or mode dispatch.
package legacy

import (
	"fmt"
	c "quantsaas/internal/researchcore"
	old "quantsaas/internal/resonance"
)

type node = c.Input
type rule = c.Cond

func val(n float64) node                 { return node{Kind: "value", Value: n} }
func ind(k string, n int) node           { return node{Kind: k, Period: n} }
func cmp(x node, op string, y node) rule { return rule{Left: x, Op: op, Right: y} }
func all(a ...rule) rule                 { return rule{All: a} }
func anyOf(a ...rule) rule               { return rule{Any: a} }
func entry(a, b rule) c.Engine {
	return c.Engine{Transitions: []c.Transition{{From: 1, To: 0, When: b, Continue: true}, {From: 0, To: 1, When: a}}}
}
func signal(a rule) c.Engine { return entry(a, cmp(val(1), ">", val(0))) }
func Import(raw old.Params) (c.Plan, error) {
	p, err := old.NormalizeAndValidate(raw)
	if err != nil {
		return c.Plan{}, err
	}
	switch p.TradeMode {
	case old.ModeAdaptiveSwing, old.ModeCombined, old.ModeLeftOnly, old.ModeRightOnly, old.ModeBullAlpha, old.ModeBearSniper, old.ModeChopHarvester, old.ModeBearSwing, old.ModeSwing2Way, old.ModeUniversalShield, old.ModeDualEngine, old.ModeDualEngineOR, old.ModeDualEngineFast, old.ModeDualEngineMaxWave, old.ModeWaveHunter, old.ModeWaveHunterV, old.ModeDualEngineV2, old.ModeTriCore, old.ModeDualEngineShield:
	default:
		return c.Plan{}, fmt.Errorf("尚未驗證該交易組合的轉換")
	}
	dead := p.RebalanceDeadbandPct / 100
	if dead <= 0 {
		dead = .15
	}
	plan := c.Plan{Initial: 1, Execution: "nextOpen", FeeRate: p.FeeRate, Slippage: p.SlippageRate, End: "settle", Warmup: max(205, p.SlowMA+5), Behavior: c.Behavior{Allocation: 1, Leverage: p.LongLeverage}, Balance: &c.Balance{Deadband: dead, VolWindow: 20, VolTarget: p.TargetVolPct, VolGate: 1, MinCap: .05}}
	plan.PriceOnlyBenchmark = p.TradeMode == old.ModeTriCore || p.TradeMode == old.ModeDualEngineShield || p.TradeMode == old.ModeUniversalShield || p.TradeMode == old.ModeSwing2Way
	if p.LongLeverage != 1 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0 {
		plan.Product = &c.Product{Base: 10000, Floor: .0001, Dividend: p.DividendYieldPct / 100, Drag: p.AnnualDragPct / 100}
	}
	close, ibs, prior := node{Kind: "close"}, node{Kind: "ibs"}, node{Kind: "high", Lag: 1}
	fast, mid := ind("ema", p.FastMA), ind("ema", p.MidMA)
	a, b := ind("sma", p.SlowMA), ind("sma", 200)
	dn := ind("downside", p.VolPeriod)
	hv := ind("volatility", 120)
	scaled := hv
	scaled.Scale = 1.25
	gate := 1.
	if p.TradeMode == old.ModeDualEngineV2 || p.TradeMode == old.ModeTriCore || p.TradeMode == old.ModeDualEngineShield {
		gate = .000001
	}
	high := all(cmp(hv, ">", val(gate)), cmp(ind("volatility", 10), ">", scaled))
	low := anyOf(cmp(hv, "<=", val(gate)), cmp(ind("volatility", 10), "<=", scaled))
	below := func(line node) rule { q := cmp(close, "<", line); q.Consecutive = p.ExitConfirmBars; return q }
	breakout := cmp(close, ">", prior)
	dip := func(line node, j int) c.Engine {
		q := entry(all(cmp(ibs, "<", val(p.IBSThreshold)), anyOf(cmp(close, ">", line), cmp(ind("rsi", 2), "<", val(p.BearReboundRSI2)))), breakout)
		q.BlockedBy = []int{j}
		return q
	}
	first := entry(all(cmp(close, ">", a), cmp(fast, ">", mid), cmp(dn, "<", val(p.CalmVolCapPct))), anyOf(below(a), all(cmp(fast, "<", mid), cmp(close, "<", mid)), cmp(dn, ">=", val(p.CalmVolCapPct))))
	second := entry(all(cmp(close, ">", b), anyOf(low, cmp(close, ">", mid))), anyOf(below(b), all(high, cmp(close, "<", mid))))
	m := c.Model{Mode: "or", Engines: []c.Engine{first, dip(a, 0), second, dip(b, 2)}}
	switch p.TradeMode {
	case old.ModeBearSniper, old.ModeChopHarvester, old.ModeBearSwing, old.ModeSwing2Way, old.ModeUniversalShield:
		return specialty(p, plan)
	case old.ModeBullAlpha:
		return bull(p, plan)
	case old.ModeAdaptiveSwing, old.ModeCombined, old.ModeLeftOnly, old.ModeRightOnly:
		plan.End = "liquidate"
		if p.TargetVolPct <= 0 {
			plan.Balance = nil
			plan.Full = &c.FullFill{ATRPeriod: p.ATRPeriod, ATRMultiple: p.ATRStopMult, StopLoss: p.StopLossPct / 100, TakeProfit: p.TakeProfitPct / 100, Trailing: p.TrailingStopPct / 100}
			if p.ExecutionMode == old.ExecSameClose {
				plan.Execution = "close"
			}
		} else {
			plan.Balance.Deadband = max(0, p.RebalanceDeadbandPct/100)
			plan.Balance.VolGate = 0
			plan.Balance.VolFloor = 8
		}
		plan.InverseLeverage = p.ShortLeverage
		if p.AllowShort && (p.ShortLeverage != 1 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0) {
			plan.Inverse = &c.Product{Base: 10000, Floor: .0001, Dividend: p.DividendYieldPct / 100, Drag: p.AnnualDragPct / 100}
		}
		plan.Warmup = max(p.SlowMA, p.BOLLPeriod, p.MACDSlow+p.MACDSignal, p.RSIPeriod+1, p.KDJPeriod)
		e := c.Engine{}
		if p.TradeMode == old.ModeAdaptiveSwing {
			plan.Warmup = max(p.SlowMA, p.VolPeriod+2)
			slow := ind("ema", p.SlowMA)
			strong := cmp(close, ">", slow)
			weak := cmp(close, "<=", slow)
			if !p.RegimeFilter {
				strong = cmp(val(1), ">", val(0))
				weak = cmp(val(1), "<", val(0))
			}
			calm := all(strong, cmp(fast, ">", mid), cmp(dn, "<", val(p.CalmVolCapPct)))
			fail := anyOf(weak, cmp(fast, "<=", mid), cmp(dn, ">=", val(p.CalmVolCapPct)))
			dipped := cmp(ibs, "<", val(p.IBSThreshold))
			under := weak
			under.Consecutive = p.ExitConfirmBars
			e.Transitions = []c.Transition{
				{From: 0, To: 1, When: anyOf(calm, all(strong, dipped))},
				{From: 0, To: 2, When: all(weak, dipped, cmp(ind("rsi", 2), "<", val(p.BearReboundRSI2)))},
				{From: 2, To: 0, When: breakout}, {From: 2, To: 1, When: strong},
				{From: 1, To: 0, When: anyOf(under, all(fail, breakout))}}
		} else {
			e.Scores = scores(p)
			if plan.Balance != nil {
				plan.SeparateLegCosts = true
				plan.NegativeSignalsOnUnderlying = plan.Inverse == nil
			}
		}
		m.Engines = []c.Engine{e}
	case old.ModeDualEngineV2, old.ModeTriCore, old.ModeDualEngineShield:
		plan.Inverse = &c.Product{Base: 10000, Floor: .0001, Dividend: p.DividendYieldPct / 100, Drag: (p.AnnualDragPct + .5) / 100}
		plan.InverseLeverage = p.ShortLeverage
		if plan.InverseLeverage <= 0 {
			plan.InverseLeverage = p.LongLeverage
		}
		plan.Balance.VolFloor = 8
		plan.Balance.VolGate = 0
		plan.Balance.MinCap = 0
		shield := p.TradeMode == old.ModeDualEngineShield
		third := cmp(ibs, "<", val(.2))
		if p.TradeMode != old.ModeTriCore {
			third = all(third, cmp(close, ">", b))
		}
		overlay := entry(third, breakout)
		if p.AllowShort {
			overlay.Transitions = append(overlay.Transitions, c.Transition{From: 2, To: 0, Continue: true, When: anyOf(cmp(close, "<", node{Kind: "low", Lag: 1}), cmp(close, ">", b))}, c.Transition{From: 0, To: 2, When: all(cmp(close, "<", b), cmp(ind("rsi", 2), ">", val(92)), cmp(ibs, ">", val(.85)))})
		}
		w := .35
		if p.TradeMode == old.ModeTriCore && p.TargetVolPct > 0 && p.TargetVolPct < 90 {
			w = .40
			plan.Balance.OtherWindow = 10
		}
		netShort := -.85 * w
		if p.TradeMode == old.ModeDualEngineV2 {
			netShort = -.30
		}
		m.Engines = append(m.Engines, overlay)
		m.Mode = "net"
		m.Terms = []c.Term{{Engine: 0, Share: .5}, {Engine: 1, Exclude: []int{0}, Share: .5}, {Engine: 2, Share: .5}, {Engine: 3, Exclude: []int{2}, Share: .5}, {Engine: 4, State: 1, Share: w}, {Engine: 4, State: 2, Share: netShort}}
		if shield {
			plan.Warmup = max(225, p.SlowMA+5)
			plan.Balance.OtherWindow = 10
			lag := b
			lag.Lag = 20
			adverse := anyOf(cmp(close, "<=", b), high, cmp(b, "<=", lag))
			plan.Balance.Reduce = &adverse
			plan.Balance.Factor = 30. / 70
			if p.LongLeverage >= 2.5 {
				cap := .67
				plan.CommonCap = &cap
			}
			for j, line := range []node{a, b} {
				test := cmp(close, ">=", line)
				test.Consecutive = 2
				tr := &m.Engines[2*j].Transitions[1]
				tr.When = all(tr.When, test)
				tr.MinBars = 1
				m.Engines = append(m.Engines, signal(cmp(close, "<=", line)))
				m.Terms = append(m.Terms, c.Term{Engine: 1 + 2*j, Exclude: []int{2 * j}, Require: []int{5 + j}, Share: -.25})
			}
		}
	case old.ModeDualEngine:
		m.Mode = "equal"
		m.Groups = [][]int{{0, 1}, {2, 3}}
	case old.ModeDualEngineFast, old.ModeDualEngineMaxWave:
		if p.TradeMode == old.ModeDualEngineMaxWave {
			mid = ind("ema", 10)
			m.Engines = append(m.Engines, entry(cmp(ibs, "<", val(.2)), breakout))
		}
		m.Engines = append(m.Engines, signal(all(cmp(close, ">", mid), cmp(fast, ">", mid))))
	case old.ModeWaveHunter, old.ModeWaveHunterV:
		cap := p.PanicVolCapPct
		if cap <= 0 {
			cap = 44
		}
		safe := cmp(dn, "<", val(cap))
		danger := cmp(dn, ">", val(cap))
		surge := signal(all(cmp(close, ">", fast), cmp(fast, ">", mid), safe))
		if p.TradeMode == old.ModeWaveHunterV {
			surge = entry(all(cmp(close, ">", fast), breakout, safe), anyOf(cmp(close, "<", fast), danger))
		}
		m.Engines = append(m.Engines, surge)
		if p.RegimeFilter {
			m.Veto = []int{len(m.Engines)}
			m.Exempt = []int{1, 3}
			m.Engines = append(m.Engines, signal(all(cmp(close, "<", a), danger)))
		}
	}
	plan.Models = []c.Model{m}
	return plan, c.Validate(plan)
}
