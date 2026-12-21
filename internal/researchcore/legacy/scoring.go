package legacy

import (
	c "quantsaas/internal/researchcore"
	old "quantsaas/internal/resonance"
)

func scores(p old.Params) *c.ScorePair {
	return &c.ScorePair{
		Reversal: p.TradeMode == old.ModeLeftOnly || p.TradeMode == old.ModeCombined,
		Trend:    p.TradeMode == old.ModeRightOnly || p.TradeMode == old.ModeCombined,
		Short:    p.AllowShort, Filter: p.RegimeFilter,
		Fast: p.FastMA, Mid: p.MidMA, Slow: p.SlowMA,
		RSIPeriod: p.RSIPeriod, RSILow: p.RSIOversold, RSIHigh: p.RSIOverbought,
		MACDFast: p.MACDFast, MACDSlow: p.MACDSlow, Signal: p.MACDSignal,
		Stochastic: p.KDJPeriod, KLow: p.KDJLow, KHigh: p.KDJHigh,
		Band: p.BOLLPeriod, Width: p.BOLLStdDev, Bias: p.BiasThresholdPct, Divergence: p.DivergenceLookback,
		MAWeight: p.WeightMA, RSIWeight: p.WeightRSI, BandWeight: p.WeightBOLL, KWeight: p.WeightKDJ, MACDWeight: p.WeightMACD, DivWeight: p.WeightDivergence,
		ReversalMin: p.LeftMinScore, TrendMin: p.RightMinScore, Interval: p.LeftCooldownBars,
		Slope: p.SlopeFilter, Lag: p.SlopeLookback, Confirm: p.ExitConfirmBars, Exit: p.LongExitRule, Cover: p.ShortCoverRule,
	}
}
