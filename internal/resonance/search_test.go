package resonance

import (
	"math"
	"testing"
)

func makeSyntheticBars(n int) []Bar {
	bars := make([]Bar, n)
	price := 100.0
	baseTime := int64(1700000000000)
	for i := 0; i < n; i++ {
		wave := math.Sin(float64(i)/12.0)*0.025 + math.Cos(float64(i)/37.0)*0.015 + 0.0005
		open := price
		closeP := price * (1 + wave)
		if closeP < 5 {
			closeP = 5
		}
		high := math.Max(open, closeP) * 1.01
		low := math.Min(open, closeP) * 0.99
		bars[i] = Bar{
			TimeMs: baseTime + int64(i)*86400*1000,
			Open:   open,
			High:   high,
			Low:    low,
			Close:  closeP,
			Volume: 100000,
		}
		price = closeP
	}
	return bars
}

func TestSearchGenerateAndEvaluate(t *testing.T) {
	bars := makeSyntheticBars(500)
	cfg := DefaultSearchConfig()
	cfg.MaxSamples = 25
	cfg.MinTrades = 1

	cands, err := GenerateCandidates(cfg)
	if err != nil {
		t.Fatalf("GenerateCandidates failed: %v", err)
	}
	if len(cands) < 10 || len(cands) > 25 {
		t.Fatalf("unexpected candidate count: %d", len(cands))
	}

	splitIdx := SplitBarIndex(len(bars), cfg.TrainRatio)
	if splitIdx != 350 {
		t.Fatalf("expected splitIdx=350, got %d", splitIdx)
	}

	results := make([]CandidateResult, 0, len(cands))
	for _, p := range cands {
		res, err := EvaluateCandidate(bars, splitIdx, p, cfg.Objective, cfg.MinTrades, cfg.MaxDrawdownLimitPct)
		if err != nil {
			t.Fatalf("EvaluateCandidate failed: %v", err)
		}
		if res.Test == nil {
			t.Fatalf("expected out-of-sample test summary when splitIdx > 0")
		}
		results = append(results, res)
	}

	ranked := RankCandidates(results, 10)
	if len(ranked) != 10 {
		t.Fatalf("expected top 10, got %d", len(ranked))
	}
	if ranked[0].Rank != 1 {
		t.Fatalf("expected rank 1, got %d", ranked[0].Rank)
	}
}

func TestTrailingAndATRStopsAndWeights(t *testing.T) {
	bars := makeSyntheticBars(300)

	// Trailing stop should trigger at least once (counted as TakeProfit when closing in profit, StopLoss when in loss)
	pTrail := DefaultParams()
	pTrail.TrailingStopPct = 3.0
	resTrail, err := RunBacktest(bars, pTrail)
	if err != nil {
		t.Fatalf("RunBacktest trailing stop failed: %v", err)
	}
	if resTrail.Summary.StopLossCount+resTrail.Summary.TakeProfitCount == 0 {
		t.Fatalf("expected trailing stop to trigger at least once")
	}
	for _, tr := range resTrail.Trades {
		if tr.ReturnPct > 0 && tr.ExitReason == "移動停損" {
			t.Fatalf("profitable trailing exit should be labeled 移動停利, got %s (ret=%.2f%%)", tr.ExitReason, tr.ReturnPct)
		}
	}

	// ATR stop should trigger cleanly
	pATR := DefaultParams()
	pATR.ATRPeriod = 14
	pATR.ATRStopMult = 1.5
	resATR, err := RunBacktest(bars, pATR)
	if err != nil {
		t.Fatalf("RunBacktest ATR stop failed: %v", err)
	}
	if resATR.Summary.StopLossCount+resATR.Summary.TakeProfitCount == 0 {
		t.Fatalf("expected ATR stop to trigger at least once")
	}
	for _, tr := range resATR.Trades {
		if tr.ReturnPct > 0 && tr.ExitReason == "ATR停損" {
			t.Fatalf("profitable ATR exit should be labeled ATR停利, got %s (ret=%.2f%%)", tr.ExitReason, tr.ReturnPct)
		}
	}

	// Disabling all weights except MA + Divergence should still run cleanly
	pW := DefaultParams()
	pW.WeightMA = 2
	pW.WeightRSI = 0
	pW.WeightMACD = 0
	pW.WeightKDJ = 0
	pW.WeightBOLL = 0
	pW.WeightDivergence = 2
	pW.LeftMinScore = 2
	pW.RightMinScore = 2
	if _, err := RunBacktest(bars, pW); err != nil {
		t.Fatalf("RunBacktest custom weights failed: %v", err)
	}
}

func TestLeveragedETFExecutionAndMaxDDLimit(t *testing.T) {
	bars := makeSyntheticBars(350)

	p1x := DefaultParams()
	p1x.LongLeverage = 1.0
	p1x.ShortLeverage = 1.0
	res1x, err := RunBacktest(bars, p1x)
	if err != nil {
		t.Fatalf("RunBacktest 1x failed: %v", err)
	}

	p3x := p1x
	p3x.LongLeverage = 3.0
	p3x.ShortLeverage = 3.0
	res3x, err := RunBacktest(bars, p3x)
	if err != nil {
		t.Fatalf("RunBacktest 3x failed: %v", err)
	}

	// Buy & Hold 1x benchmark must remain the underlying asset in both cases, while 3x LevBuyHold > 1x B&H
	if res1x.Summary.BuyHoldReturnPct != res3x.Summary.BuyHoldReturnPct {
		t.Fatalf("expected same 1x underlying B&H benchmark, got 1x=%v 3x=%v",
			res1x.Summary.BuyHoldReturnPct, res3x.Summary.BuyHoldReturnPct)
	}
	if res3x.Summary.LevBuyHoldReturnPct <= res1x.Summary.BuyHoldReturnPct {
		t.Fatalf("expected 3x LevBuyHoldReturnPct > 1x B&H on uptrend, got 1x=%v 3xLev=%v",
			res1x.Summary.BuyHoldReturnPct, res3x.Summary.LevBuyHoldReturnPct)
	}
	if res1x.Summary.TotalReturnPct == res3x.Summary.TotalReturnPct {
		t.Fatalf("expected 3x leveraged ETF execution return to differ from 1x")
	}

	// Verify MaxDrawdownLimitPct filtering and win_rate_trades_dd scoring
	candTight, err := EvaluateCandidate(bars, 0, p3x, ObjectiveWinRateTradesDD, 1, 0.5)
	if err != nil {
		t.Fatalf("EvaluateCandidate failed: %v", err)
	}
	if candTight.Qualified {
		t.Fatalf("expected candidate with maxDD=%.2f%% to fail 0.5%% maxDD limit", candTight.Train.MaxDrawdownPct)
	}
}

func TestLeftSignalEdgeTriggeredReArm(t *testing.T) {
	// Sustained monotonic decline should fire left_buy at most once while remaining oversold,
	// without artificial alternation lock suppressing a separate later wave.
	bars := make([]Bar, 120)
	price := 200.0
	base := int64(1700000000000)
	for i := 0; i < 120; i++ {
		if i < 65 {
			price *= 1.001
		} else {
			price *= 0.975 // sustained crash without recovery
		}
		bars[i] = Bar{
			TimeMs: base + int64(i)*86400*1000,
			Open:   price * 1.005,
			High:   price * 1.01,
			Low:    price * 0.99,
			Close:  price,
		}
	}
	p := DefaultParams()
	p.LeftCooldownBars = 1
	res, err := RunBacktest(bars, p)
	if err != nil {
		t.Fatalf("RunBacktest failed: %v", err)
	}
	leftBuys := 0
	for _, s := range res.Signals {
		if s.Type == SignalLeftBuy {
			leftBuys++
		}
	}
	if leftBuys > 1 {
		t.Fatalf("expected at most 1 left_buy during unbroken oversold crash, got %d", leftBuys)
	}
}

func TestFourActionSignalsAndSlopeFilter(t *testing.T) {
	bars := makeSyntheticBars(360)
	p := DefaultParams()
	p.FastMA = 5
	p.MidMA = 10
	p.SlowMA = 20
	p.TradeMode = ModeRightOnly
	p.AllowShort = true
	p.SlopeFilter = SlopeSlow
	p.SlopeLookback = 3
	p.LongExitRule = ExitRuleMidSlow
	p.ShortCoverRule = ExitRuleMidSlow

	res, err := RunBacktest(bars, p)
	if err != nil {
		t.Fatalf("RunBacktest 4-action failed: %v", err)
	}
	if res.Summary.SignalCounts[SignalLongExit] == 0 {
		t.Fatalf("expected long_exit signals with mid_slow exit rule")
	}
	if res.Summary.SignalCounts[SignalShortCover] == 0 {
		t.Fatalf("expected short_cover signals with mid_slow cover rule")
	}
	// Verify flat observation bars exist between trades (not forced 100% reversal)
	flatBars := 0
	for i := 30; i < len(res.Equity); i++ {
		if res.Equity[i].Position == 0 {
			flatBars++
		}
	}
	if flatBars == 0 {
		t.Fatalf("expected flat observation bars with independent long_exit / short_cover signals")
	}
}

func TestGABreedRespectsDisabledStops(t *testing.T) {
	bars := makeSyntheticBars(400)
	cfg := DefaultSearchConfig()
	cfg.Method = SearchMethodGA
	cfg.MaxSamples = 100
	cfg.MinTrades = 1

	pop, gens := GAPlan(cfg.MaxSamples)
	if pop <= 0 || gens < 2 {
		t.Fatalf("unexpected GAPlan(%d) = (%d, %d)", cfg.MaxSamples, pop, gens)
	}

	initCfg := cfg
	initCfg.Method = SearchMethodRandom
	initCfg.MaxSamples = pop
	initCands, err := GenerateCandidates(initCfg)
	if err != nil || len(initCands) == 0 {
		t.Fatalf("initial GA population failed: %v", err)
	}

	splitIdx := SplitBarIndex(len(bars), cfg.TrainRatio)
	pool := make([]CandidateResult, 0, len(initCands))
	seen := make(map[string]struct{}, pop*2)
	for _, p := range initCands {
		seen[ParamKey(p)] = struct{}{}
		res, err := EvaluateCandidate(bars, splitIdx, p, cfg.Objective, cfg.MinTrades, cfg.MaxDrawdownLimitPct)
		if err == nil {
			pool = append(pool, res)
		}
	}

	nextGen := BreedNextGeneration(pool, cfg, pop, 1, gens, 9999, seen)
	if len(nextGen) < pop/2 {
		t.Fatalf("expected bred generation of ~%d, got %d", pop, len(nextGen))
	}
	for _, p := range nextGen {
		if p.StopLossPct != 0 || p.TrailingStopPct != 0 || p.ATRStopMult != 0 || p.TakeProfitPct != 0 {
			t.Fatalf("expected all stops disabled by default in GA offspring, got SL=%.2f Trail=%.2f ATR=%.2f TP=%.2f",
				p.StopLossPct, p.TrailingStopPct, p.ATRStopMult, p.TakeProfitPct)
		}
	}
}

func TestSobolCandidateCoverage(t *testing.T) {
	cfg := DefaultSearchConfig()
	cands := GenerateSobolCandidates(cfg, 60, 20261130, nil)
	if len(cands) < 40 {
		t.Fatalf("expected at least 40 unique Sobol candidates, got %d", len(cands))
	}
	fastSet := map[int]bool{}
	for _, p := range cands {
		fastSet[p.FastMA] = true
		if p.FastMA >= p.MidMA || p.MidMA >= p.SlowMA {
			t.Fatalf("invalid EMA ordering from Sobol: %d/%d/%d", p.FastMA, p.MidMA, p.SlowMA)
		}
	}
	if len(fastSet) < 8 {
		t.Fatalf("expected broad FastMA coverage from Sobol sequence, got only %d distinct values", len(fastSet))
	}
}

func TestDisabledIndicatorWeightsNeverLeak(t *testing.T) {
	bars := makeSyntheticBars(320)
	cfg := DefaultSearchConfig()
	cfg.BaseParams = DefaultParams() // BaseParams has all 6 weights = 1
	cfg.Space.WeightMAs = []int{1, 2}
	cfg.Space.WeightRSIs = []int{0}
	cfg.Space.WeightMACDs = []int{0}
	cfg.Space.WeightKDJs = []int{0}
	cfg.Space.WeightBOLLs = []int{0}
	cfg.Space.WeightDivergences = []int{0}

	sobolCands := GenerateSobolCandidates(cfg, 40, 12345, nil)
	if len(sobolCands) == 0 {
		t.Fatalf("expected sobol candidates")
	}
	pool := make([]CandidateResult, 0, len(sobolCands))
	seen := make(map[string]struct{}, 80)
	def := DefaultParams()
	for _, p := range sobolCands {
		if p.WeightRSI != 0 || p.WeightMACD != 0 || p.WeightKDJ != 0 || p.WeightBOLL != 0 || p.WeightDivergence != 0 {
			t.Fatalf("disabled indicator weight leaked into Sobol Gen 0: %+v", p)
		}
		if p.RSIPeriod != def.RSIPeriod || p.MACDFast != def.MACDFast || p.KDJPeriod != def.KDJPeriod || p.BOLLPeriod != def.BOLLPeriod || p.DivergenceLookback != def.DivergenceLookback {
			t.Fatalf("disabled indicator params participated in search: RSI=%d MACD=%d KDJ=%d BOLL=%d Div=%d",
				p.RSIPeriod, p.MACDFast, p.KDJPeriod, p.BOLLPeriod, p.DivergenceLookback)
		}
		seen[ParamKey(p)] = struct{}{}
		res, err := EvaluateCandidate(bars, 220, p, cfg.Objective, 1, 0)
		if err == nil {
			pool = append(pool, res)
		}
	}

	bred := BreedNextGeneration(pool, cfg, 40, 1, 5, 54321, seen)
	for _, p := range bred {
		if p.WeightRSI != 0 || p.WeightMACD != 0 || p.WeightKDJ != 0 || p.WeightBOLL != 0 || p.WeightDivergence != 0 {
			t.Fatalf("disabled indicator weight leaked into GA offspring: %+v", p)
		}
	}

	elites := []Params{sobolCands[0]}
	refined := GenerateRefinedCandidates(elites, cfg, 30, 99999, seen)
	for _, p := range refined {
		if p.WeightRSI != 0 || p.WeightMACD != 0 || p.WeightKDJ != 0 || p.WeightBOLL != 0 || p.WeightDivergence != 0 {
			t.Fatalf("disabled indicator weight leaked into refined candidate: %+v", p)
		}
	}
}

func TestDebFeasibilityRanksLowViolationOverHighDrawdownReturn(t *testing.T) {
	cands := []CandidateResult{
		{
			Params:              DefaultParams(),
			Score:               3500.0, // huge return, terrible -80% drawdown
			Qualified:           false,
			ConstraintViolation: 50.0,
			Train:               Summary{TotalReturnPct: 3500, MaxDrawdownPct: -80, TradeCount: 20},
		},
		{
			Params:              DefaultParams(),
			Score:               45.0, // modest return, -32% drawdown (almost passes 30% limit!)
			Qualified:           false,
			ConstraintViolation: 2.0,
			Train:               Summary{TotalReturnPct: 45, MaxDrawdownPct: -32, TradeCount: 20},
		},
		{
			Params:              DefaultParams(),
			Score:               25.0, // feasible! -24% drawdown
			Qualified:           true,
			ConstraintViolation: 0,
			Train:               Summary{TotalReturnPct: 25, MaxDrawdownPct: -24, TradeCount: 20},
		},
	}
	ranked := RankCandidates(cands, 3)
	if !ranked[0].Qualified || ranked[0].Train.MaxDrawdownPct != -24 {
		t.Fatalf("expected feasible model ranked #1, got %+v", ranked[0])
	}
	if ranked[1].Train.MaxDrawdownPct != -32 {
		t.Fatalf("expected lowest-violation infeasible model (-32%% DD) ranked #2 over -80%% DD, got %.1f%%", ranked[1].Train.MaxDrawdownPct)
	}
}

func TestAdaptiveSwingBacktestAndGA(t *testing.T) {
	bars := makeSyntheticBars(420)
	p := DefaultParams()
	p.TradeMode = ModeAdaptiveSwing
	p.FastMA = 5
	p.MidMA = 10
	p.SlowMA = 60
	p.RegimeFilter = true
	p.ExitConfirmBars = 3
	p.IBSThreshold = 0.30
	p.VolPeriod = 10
	p.CalmVolCapPct = 20.0

	res, err := RunBacktest(bars, p)
	if err != nil {
		t.Fatalf("RunBacktest adaptive_swing failed: %v", err)
	}
	if res.Summary.TradeCount == 0 {
		t.Fatalf("expected adaptive_swing to generate trades on synthetic bars")
	}
	if len(res.Signals) == 0 {
		t.Fatalf("expected adaptive_swing to emit visual signal markers")
	}

	cfg := DefaultSearchConfig()
	cfg.BaseParams = p
	cfg.Space.TradeModes = []string{ModeAdaptiveSwing}
	cfg.Space.Ranges.FastMA = &IntRange{Min: 3, Max: 10, Step: 1}
	cfg.Space.Ranges.MidMA = &IntRange{Min: 8, Max: 25, Step: 1}
	cfg.Space.Ranges.SlowMA = &IntRange{Min: 50, Max: 150, Step: 10}
	cfg.Space.Ranges.IBSThreshold = &FloatRange{Min: 0.20, Max: 0.40, Step: 0.05}
	cfg.Space.Ranges.VolPeriod = &IntRange{Min: 5, Max: 20, Step: 5}
	cfg.Space.Ranges.CalmVolCapPct = &FloatRange{Min: 15, Max: 30, Step: 2}
	cfg.Space.Ranges.ExitConfirmBars = &IntRange{Min: 1, Max: 4, Step: 1}

	cands := GenerateSobolCandidates(cfg, 30, 7777, nil)
	if len(cands) < 20 {
		t.Fatalf("expected at least 20 adaptive_swing Sobol candidates, got %d", len(cands))
	}
	ibsSeen := map[float64]bool{}
	volSeen := map[float64]bool{}
	for _, c := range cands {
		if c.TradeMode != ModeAdaptiveSwing {
			t.Fatalf("expected adaptive_swing mode, got %s", c.TradeMode)
		}
		if c.IBSThreshold < 0.20 || c.IBSThreshold > 0.40 {
			t.Fatalf("IBSThreshold out of range: %.2f", c.IBSThreshold)
		}
		ibsSeen[c.IBSThreshold] = true
		volSeen[c.CalmVolCapPct] = true
	}
	if len(ibsSeen) < 3 || len(volSeen) < 3 {
		t.Fatalf("expected diverse IBS (%d) and CalmVolCapPct (%d) exploration", len(ibsSeen), len(volSeen))
	}

	// Verify multi-market joint evaluation uses maximin robust scoring and populates per-market breakdown
	barsB := makeSyntheticBars(380)
	ds := []MarketDataset{
		{Label: "MKT_A", Bars: bars, SplitIndex: SplitBarIndex(len(bars), 0.7)},
		{Label: "MKT_B", Bars: barsB, SplitIndex: SplitBarIndex(len(barsB), 0.7)},
	}
	multiRes, err := EvaluateCandidateMultiMarket(ds, p, ObjectiveCalmar, 1, 0)
	if err != nil {
		t.Fatalf("EvaluateCandidateMultiMarket failed: %v", err)
	}
	if len(multiRes.Markets) != 2 {
		t.Fatalf("expected 2 per-market breakdown entries, got %d", len(multiRes.Markets))
	}

	// Verify causal next-open dynamic position sizing (TargetVolPct + RebalanceDeadbandPct)
	pDyn := p
	pDyn.LongLeverage = 3.0
	pDyn.TargetVolPct = 30.0
	pDyn.RebalanceDeadbandPct = 15.0
	dynRes, err := RunBacktest(bars, pDyn)
	if err != nil {
		t.Fatalf("RunBacktest dynamic sizing failed: %v", err)
	}
	if dynRes.Summary.TradeCount == 0 {
		t.Fatalf("expected dynamic sizing to execute trades")
	}
	hasPartialWeight := false
	for _, eq := range dynRes.Equity {
		if eq.WeightPct < 0 || eq.WeightPct > 100.01 {
			t.Fatalf("invalid WeightPct: %.2f", eq.WeightPct)
		}
		if eq.WeightPct > 0 && eq.WeightPct < 99.9 {
			hasPartialWeight = true
		}
	}
	if !hasPartialWeight {
		t.Fatalf("expected dynamic sizing to produce partial ETF allocation weights (<100%%)")
	}

	// Verify multi-asset portfolio backtest with quarterly rebalancing
	portCfg := PortfolioConfig{
		Legs: []PortfolioLegSpec{
			{SymbolLabel: "ASSET_A", WeightPct: 50, Params: pDyn},
			{SymbolLabel: "ASSET_B", WeightPct: 50, Params: p},
		},
		RebalanceMode:    RebalanceQuarterly,
		RebalanceFeeRate: 0.0007,
	}
	portRes, err := RunPortfolioBacktest([][]Bar{bars, barsB}, portCfg)
	if err != nil {
		t.Fatalf("RunPortfolioBacktest failed: %v", err)
	}
	if len(portRes.Equity) < 50 || len(portRes.Legs) != 2 || portRes.Summary.RebalanceCount == 0 {
		t.Fatalf("unexpected portfolio result: eq=%d legs=%d rebal=%d", len(portRes.Equity), len(portRes.Legs), portRes.Summary.RebalanceCount)
	}

	// Verify ModeDualEngine (50% adaptive_swing + 50% macro_relvol_200)
	pDual := pDyn
	pDual.TradeMode = ModeDualEngine
	dualRes, err := RunBacktest(bars, pDual)
	if err != nil {
		t.Fatalf("RunBacktest dual_engine failed: %v", err)
	}
	if len(dualRes.Equity) != len(bars) {
		t.Fatalf("expected dual_engine equity len %d, got %d", len(bars), len(dualRes.Equity))
	}

	// Verify ModeDualEngineV2 (V9: Dual-Engine + Bull-Only Dip Boost + Bear Overheat Short)
	pDualV2 := pDual
	pDualV2.TradeMode = ModeDualEngineV2
	pDualV2.AllowShort = true
	dualV2Res, err := RunBacktest(bars, pDualV2)
	if err != nil {
		t.Fatalf("RunBacktest dual_engine_v2 failed: %v", err)
	}
	if len(dualV2Res.Equity) != len(bars) {
		t.Fatalf("expected dual_engine_v2 equity len %d, got %d", len(bars), len(dualV2Res.Equity))
	}

	// Verify Portfolio Idle-Cash Safe-Haven Deployment (Top1 + EW)
	portSHCfg := portCfg
	portSHCfg.IdleCashMode = IdleCashModeSafeHavenTop1
	portSHCfg.SafeHavenSymbols = []string{"GLD", "TLT"}
	portSHCfg.SafeHavenTrendMA = 50
	portSHCfg.SafeHavenMomDays = 30
	shMap := map[string][]Bar{
		"GLD": bars,
		"TLT": barsB,
	}
	portSHRes, err := RunPortfolioBacktestWithSafeHavens([][]Bar{bars, barsB}, shMap, portSHCfg)
	if err != nil {
		t.Fatalf("RunPortfolioBacktestWithSafeHavens(top1) failed: %v", err)
	}
	if len(portSHRes.Equity) != len(portRes.Equity) {
		t.Fatalf("expected safe-haven portfolio equity len %d, got %d", len(portRes.Equity), len(portSHRes.Equity))
	}
	portSHEW := portSHCfg
	portSHEW.IdleCashMode = IdleCashModeSafeHavenEW
	if _, err := RunPortfolioBacktestWithSafeHavens([][]Bar{bars, barsB}, shMap, portSHEW); err != nil {
		t.Fatalf("RunPortfolioBacktestWithSafeHavens(ew) failed: %v", err)
	}
	portSHTop2 := portSHCfg
	portSHTop2.IdleCashMode = IdleCashModeSafeHavenTop2InvVol
	portSHTop2.SafeHavenCashSymbol = "SHY"
	shMap["SHY"] = bars
	if _, err := RunPortfolioBacktestWithSafeHavens([][]Bar{bars, barsB}, shMap, portSHTop2); err != nil {
		t.Fatalf("RunPortfolioBacktestWithSafeHavens(top2_invvol+SHY) failed: %v", err)
	}
	// Verify Multi-Model Inverse-Downside-Vol Risk Parity Switching
	pOR := pDual
	pOR.TradeMode = ModeDualEngineOR
	pBear := pDual
	pBear.TradeMode = ModeBearSwing
	pBear.AllowShort = true
	portMulti := portSHTop2
	portMulti.ModelAllocMode = ModelAllocInvDnVol
	portMulti.ModelPool = []PortfolioModelPoolItem{
		{Label: "U1", PriorWeight: 2.0, Params: pOR},
		{Label: "B2", PriorWeight: 1.0, Params: pBear},
	}
	portMulti.ModelAllocLookback = 30
	portMulti.ModelAllocPower = 2.0
	portMulti.ModelAllocEvery = 5
	if resM, err := RunPortfolioBacktestWithSafeHavens([][]Bar{bars, barsB}, shMap, portMulti); err != nil {
		t.Fatalf("RunPortfolioBacktestWithSafeHavens(inv_dnvol multi-model) failed: %v", err)
	} else if len(resM.Equity) != len(portRes.Equity) {
		t.Fatalf("expected multi-model equity len %d, got %d", len(portRes.Equity), len(resM.Equity))
	}

	// Verify ModeTriCore (S3/S5 Non-Destructive Tri-Core Dual-Engine)
	pTri := pDual
	pTri.TradeMode = ModeTriCore
	pTri.AllowShort = true
	triRes, err := RunBacktest(bars, pTri)
	if err != nil {
		t.Fatalf("RunBacktest tri_core failed: %v", err)
	}
	if len(triRes.Equity) != len(bars) {
		t.Fatalf("expected tri_core equity len %d, got %d", len(bars), len(triRes.Equity))
	}

	// Verify ModeDualEngineShield (Regime-Shield 50%-DD Dual Engine)
	pShield := pDual
	pShield.TradeMode = ModeDualEngineShield
	pShield.TargetVolPct = 70.0
	shieldRes, err := RunBacktest(bars, pShield)
	if err != nil {
		t.Fatalf("RunBacktest dual_engine_shield failed: %v", err)
	}
	if len(shieldRes.Equity) != len(bars) {
		t.Fatalf("expected dual_engine_shield equity len %d, got %d", len(bars), len(shieldRes.Equity))
	}

	// Verify ModeUniversalShield (9-market scale-invariant high-vol bear shield + causal VR-IBS)
	pUni := DefaultParams()
	pUni.TradeMode = ModeUniversalShield
	pUni.LongLeverage = 2.0
	pUni.TargetVolPct = 38.0
	pUni.RebalanceDeadbandPct = 8.0
	pUni.IBSThreshold = 0.20
	pUni.BearReboundRSI2 = 6.0
	pUni.ExitConfirmBars = 2
	pUni.SlowMA = 200
	pUni.RegimeFilter = true
	uniRes, err := RunBacktest(bars, pUni)
	if err != nil {
		t.Fatalf("RunBacktest universal_shield failed: %v", err)
	}
	if len(uniRes.Equity) != len(bars) {
		t.Fatalf("expected universal_shield equity len %d, got %d", len(bars), len(uniRes.Equity))
	}

	// Verify ModeUniversalShield Long-Short (AllowShort = true)
	pUniLS := pUni
	pUniLS.AllowShort = true
	pUniLS.ShortLeverage = 2.0
	pUniLS.TargetVolPct = 42.0
	uniLSRes, err := RunBacktest(bars, pUniLS)
	if err != nil {
		t.Fatalf("RunBacktest universal_shield long-short failed: %v", err)
	}
	if len(uniLSRes.Equity) != len(bars) {
		t.Fatalf("expected universal_shield long-short equity len %d, got %d", len(bars), len(uniLSRes.Equity))
	}
}
