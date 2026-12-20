package resonance

import (
	"testing"
	"time"
)

func TestFuturesEngineDiscreteAndMarginCallCheck(t *testing.T) {
	// Build a synthetic 260-bar uptrend with ONE sudden -10% limit-down crash bar at bar 250
	bars := make([]FuturesBar, 260)
	baseT := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	px := 20000.0
	for i := 0; i < 260; i++ {
		if i == 250 {
			// -10% limit-down gap crash!
			o := px * 0.90
			bars[i] = FuturesBar{
				TimeMs: baseT + int64(i)*86400*1000,
				Open:   o, High: o, Low: o, Close: o,
			}
			px = o
		} else {
			o := px
			c := px * 1.0015
			bars[i] = FuturesBar{
				TimeMs: baseT + int64(i)*86400*1000,
				Open:   o, High: c * 1.002, Low: o * 0.998, Close: c,
			}
			px = c
		}
	}

	// 1. Over-leveraged (10x) MUST trigger MarginCallDays > 0 and BlownUp on -10% gap
	spec := SpecMicroTX(1_000_000, FuturesExecNextDayOpen)
	pHigh := FuturesModelParams{
		FastMA: 5, MidMA: 15, SlowMA: 50, RSIPeriod: 14, RSILongMin: 45,
		ATRPeriod: 14, TrailATRMult: 3.0, ExitConfirmDays: 2,
		VolLookback: 20, TargetVolPct: 120, MaxLongLev: 10.0, RebalDeadband: 0.2,
	}
	resHigh, err := RunFuturesBacktest(bars, spec, pHigh, true)
	if err != nil {
		t.Fatalf("high lev backtest: %v", err)
	}
	if resHigh.Summary.MarginCallDays == 0 {
		t.Fatalf("expected margin call on 10x leverage with -10%% gap, got MarginCallDays=0 (MinMaintRatio=%.2f)", resHigh.Summary.MinMaintRatio)
	}

	// 2. Safe floating leverage (3x) MUST survive -10% gap with ZERO margin calls (Option B: MinMaintRatio >= 1.0)
	pSafe := pHigh
	pSafe.MaxLongLev = 3.0
	pSafe.TargetVolPct = 30
	resSafe, err := RunFuturesBacktest(bars, spec, pSafe, true)
	if err != nil {
		t.Fatalf("safe lev backtest: %v", err)
	}
	if resSafe.Summary.MarginCallDays != 0 || resSafe.Summary.BlownUp {
		t.Fatalf("expected ZERO margin calls at 3x, got calls=%d blown=%v minMR=%.2f",
			resSafe.Summary.MarginCallDays, resSafe.Summary.BlownUp, resSafe.Summary.MinMaintRatio)
	}
	if resSafe.Summary.MinMaintRatio < 1.0 {
		t.Fatalf("expected MinMaintRatio >= 1.0, got %.2f", resSafe.Summary.MinMaintRatio)
	}
}

func TestExtractFuturesConviction_ZeroLookaheadAndMaxContracts(t *testing.T) {
	makeSeries := func(n int, crashAfter int) []FuturesBar {
		bars := make([]FuturesBar, n)
		baseT := time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
		px := 10000.0
		for i := 0; i < n; i++ {
			mult := 1.002
			rolled := false
			gap := 0.0
			if i%3 == 0 {
				mult = 0.999
			}
			if crashAfter > 0 && i == crashAfter+1 {
				// Crash -25% with a roll gap immediately after cut!
				mult = 0.75
				rolled = true
				gap = -350.0
			} else if crashAfter > 0 && i > crashAfter+1 {
				mult = 0.96
			}
			o := px * (1 + (mult-1)*0.5)
			c := px * mult
			hi := mathMax(o, c) * 1.003
			lo := mathMin(o, c) * 0.997
			if crashAfter > 0 && i == crashAfter+1 {
				lo = c * 0.95
			}
			bars[i] = FuturesBar{
				TimeMs:  baseT + int64(i)*86400*1000,
				Open:    o,
				High:    hi,
				Low:     lo,
				Close:   c,
				Rolled:  rolled,
				RollGap: gap,
				AHOpen:  o,
				AHHigh:  hi,
				AHLow:   lo,
				AHClose: c,
			}
			px = c
		}
		return bars
	}

	const n = 340
	const cut = 280
	baseBars := makeSeries(n, 0)
	crashBars := makeSeries(n, cut)
	truncBars := makeSeries(cut+1, 0)

	pStop := DefaultParams()
	pStop.FastMA = 3
	pStop.MidMA = 13
	pStop.SlowMA = 48
	pStop.AllowShort = true
	pStop.StopLossPct = 4.0
	pStop.TrailingStopPct = 5.0
	pStop.ATRStopMult = 2.0
	pStop.ExecutionMode = ExecNextOpen

	pOR := DefaultParams()
	pOR.TradeMode = ModeDualEngineOR
	pOR.FastMA = 5
	pOR.MidMA = 20
	pOR.SlowMA = 60

	pWH := pOR
	pWH.TradeMode = ModeWaveHunter

	pWHV := pOR
	pWHV.TradeMode = ModeWaveHunterV

	pDE := pOR
	pDE.TradeMode = ModeDualEngine

	pBS := pOR
	pBS.TradeMode = ModeBearSwing
	pBS.AllowShort = true

	pS2 := pOR
	pS2.TradeMode = ModeSwing2Way
	pS2.AllowShort = true

	pBull := pOR
	pBull.TradeMode = ModeBullAlpha
	pBull.CalmVolCapPct = 30
	pBull.RSIOverbought = 85
	pBull.BiasThresholdPct = 2.0

	pBear := pOR
	pBear.TradeMode = ModeBearSniper
	pBear.AllowShort = true
	pBear.RSIOverbought = 70
	pBear.BearReboundRSI2 = 8

	pChop := pOR
	pChop.TradeMode = ModeChopHarvester
	pChop.AllowShort = true
	pChop.CalmVolCapPct = 40
	pChop.RSIOversold = 20
	pChop.RSIOverbought = 80

	models := []struct {
		name string
		p    Params
	}{
		{"combined_with_intraday_stops", pStop},
		{"dual_engine", pDE},
		{"dual_engine_or", pOR},
		{"wave_hunter", pWH},
		{"wave_hunter_v", pWHV},
		{"bear_swing", pBS},
		{"swing_2way", pS2},
		{"bull_alpha", pBull},
		{"bear_sniper", pBear},
		{"chop_harvester", pChop},
	}

	for _, tc := range models {
		cA, rA, _ := ExtractFuturesConviction(baseBars, tc.p)
		cB, rB, _ := ExtractFuturesConviction(crashBars, tc.p)
		cT, rT, _ := ExtractFuturesConviction(truncBars, tc.p)
		for i := 0; i <= cut; i++ {
			if cA[i] != cB[i] {
				t.Fatalf("%s: lookahead leak vs crash perturbation at bar %d: %.6f vs %.6f", tc.name, i, cA[i], cB[i])
			}
			if rA[i] != rB[i] {
				t.Fatalf("%s: dayRet perturbation at bar %d: %.6f vs %.6f", tc.name, i, rA[i], rB[i])
			}
			if cA[i] != cT[i] || rA[i] != rT[i] {
				t.Fatalf("%s: truncation mismatch at bar %d: conv (%.6f vs %.6f) ret (%.6f vs %.6f)", tc.name, i, cA[i], cT[i], rA[i], rT[i])
			}
		}
	}

	// Verify MaxContracts cap
	cStop, _, warm := ExtractFuturesConviction(baseBars, pStop)
	sz := FuturesSizingParams{
		VolLookback: 20, TargetVolPct: 120, MaxLongLev: 6.0, MaxShortLev: 3.5,
		ShortLevScale: 0.6, PyramidMult: 10, RebalDeadband: 0.15, MaxContracts: 3,
	}
	resCap, err := RunFuturesFromConviction(baseBars, SpecMicroTX(5_000_000, FuturesExecNextDayOpen), cStop, sz, warm, true)
	if err != nil {
		t.Fatalf("RunFuturesFromConviction capped: %v", err)
	}
	for _, pt := range resCap.Equity {
		if pt.Contracts > 3 || pt.Contracts < -3 {
			t.Fatalf("MaxContracts=3 violated: got %d contracts", pt.Contracts)
		}
	}
}

func mathMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func mathMin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func TestFuturesIntradayStopAndUSLead_ZeroLookahead(t *testing.T) {
	const n = 320
	const cut = 260
	baseT := time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC).UnixMilli()

	makeTW := func(crashAfter int) []FuturesBar {
		bars := make([]FuturesBar, n)
		px := 12000.0
		for i := 0; i < n; i++ {
			mult := 1.0025
			if crashAfter > 0 && i > crashAfter {
				mult = 0.78
			}
			o := px
			c := px * mult
			bars[i] = FuturesBar{
				TimeMs: baseT + int64(i)*86400*1000,
				Open:   o, High: mathMax(o, c) * 1.005, Low: mathMin(o, c) * 0.995, Close: c,
			}
			px = c
		}
		return bars
	}
	makeUS := func(crashFromTWIdx int) []Bar {
		bars := make([]Bar, n)
		px := 2000.0
		for i := 0; i < n; i++ {
			mult := 1.003
			// US timestamp 14:30 UTC on same UTC day i -> only strictly BEFORE TW day (i+1)
			if crashFromTWIdx > 0 && i >= crashFromTWIdx {
				mult = 0.72
			}
			o := px
			c := px * mult
			bars[i] = Bar{
				TimeMs: baseT + int64(i)*86400*1000 + 14*3600*1000 + 1800*1000,
				Open:   o, High: mathMax(o, c) * 1.005, Low: mathMin(o, c) * 0.995, Close: c,
			}
			px = c
		}
		return bars
	}

	twA := makeTW(0)
	twB := makeTW(cut)
	usA := makeUS(0)
	// Perturb US bar >= cut (which occurs AFTER TW[cut] opened at 00:45 UTC!)
	usB := makeUS(cut)

	leadA := BuildUSLeadSeries(twA, usA, usA, usA)
	leadB := BuildUSLeadSeries(twB, usB, usB, usB)
	for i := 0; i <= cut; i++ {
		if leadA[i] != leadB[i] {
			t.Fatalf("USLead leaked future US bar at idx %d: %+v vs %+v", i, leadA[i], leadB[i])
		}
	}

	conv := make([]float64, n)
	for i := range conv {
		conv[i] = 1.0
	}
	sz := FuturesSizingParams{
		VolLookback: 20, TargetVolPct: 60, MaxLongLev: 4.0, MaxShortLev: 2.0,
		ShortLevScale: 0.7, PyramidMult: 4, RebalDeadband: 0.15, DnVolBrakeLB: 8, DnVolBrakePct: 45,
		IntradayTrailATRMult: 2.5, IntradayStopPct: 5.0,
		UseUSLead: true, USLeadBoost: 0.35, USCrashCutPct: 2.0,
	}
	spec := SpecMicroTX(1_000_000, FuturesExecNextDayOpen)
	resA, err := RunFuturesFromConvictionWithLead(twA, spec, conv, leadA, sz, 40, true)
	if err != nil {
		t.Fatalf("resA: %v", err)
	}
	resB, err := RunFuturesFromConvictionWithLead(twB, spec, conv, leadB, sz, 40, true)
	if err != nil {
		t.Fatalf("resB: %v", err)
	}
	// Check equity[0..cut-40] is 100% bit-for-bit identical before cut!
	cutEqIdx := cut - 40
	for i := 0; i <= cutEqIdx; i++ {
		if resA.Equity[i].Equity != resB.Equity[i].Equity || resA.Equity[i].Contracts != resB.Equity[i].Contracts {
			t.Fatalf("lookahead leak at eq idx %d: %+v vs %+v", i, resA.Equity[i], resB.Equity[i])
		}
	}

	// Verify USLead crash cut fired cleanly at cut+1 open (before TW intraday crash!)
	if len(resB.Trades) == 0 {
		t.Fatalf("expected USLead exit trade in resB")
	}

	// Now disable USLead to test Intraday Trailing Stop + Gap-Through conservative fill directly
	szStopOnly := sz
	szStopOnly.UseUSLead = false
	resStopA, err := RunFuturesFromConvictionWithLead(twA, spec, conv, nil, szStopOnly, 40, true)
	if err != nil {
		t.Fatalf("resStopA: %v", err)
	}
	resStopB, err := RunFuturesFromConvictionWithLead(twB, spec, conv, nil, szStopOnly, 40, true)
	if err != nil {
		t.Fatalf("resStopB: %v", err)
	}
	for i := 0; i <= cutEqIdx; i++ {
		if resStopA.Equity[i].Equity != resStopB.Equity[i].Equity || resStopA.Equity[i].Contracts != resStopB.Equity[i].Contracts {
			t.Fatalf("stop-only lookahead leak at eq idx %d: %+v vs %+v", i, resStopA.Equity[i], resStopB.Equity[i])
		}
	}
	foundStop := false
	for _, tr := range resStopB.Trades {
		if tr.ExitReason == "盤中移動停損" {
			foundStop = true
			break
		}
	}
	if !foundStop {
		t.Fatalf("expected at least one trade with ExitReason=盤中移動停損, got %+v", resStopB.Trades)
	}

	// Verify gap-down past stopPx fills strictly at execPx (Open), NOT inside the gap
	twGap := makeTW(0)
	gapOpen := twGap[cut].Close * 0.85
	twGap[cut+1] = FuturesBar{
		TimeMs: twGap[cut+1].TimeMs,
		Open:   gapOpen, High: gapOpen, Low: gapOpen * 0.99, Close: gapOpen,
	}
	resGap, err := RunFuturesFromConvictionWithLead(twGap, spec, conv, nil, szStopOnly, 40, true)
	if err != nil {
		t.Fatalf("resGap: %v", err)
	}
	gapFillOK := false
	for _, tr := range resGap.Trades {
		if tr.ExitReason == "盤中移動停損" && tr.ExitTimeMs == twGap[cut+1].TimeMs {
			if tr.ExitPrice != gapOpen {
				t.Fatalf("expected conservative gap fill at Open=%.4f, got %.4f", gapOpen, tr.ExitPrice)
			}
			gapFillOK = true
		}
	}
	if !gapFillOK {
		t.Fatalf("expected gap stop trade at cut+1, got %+v", resGap.Trades)
	}
}

func TestTriRegimeStrategy_ZeroLookahead(t *testing.T) {
	makeSeries := func(n int, crashAfter int) []FuturesBar {
		bars := make([]FuturesBar, n)
		baseT := time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
		px := 10000.0
		for i := 0; i < n; i++ {
			mult := 1.002
			rolled := false
			gap := 0.0
			if i%3 == 0 {
				mult = 0.999
			}
			if crashAfter > 0 && i == crashAfter+1 {
				mult = 0.75
				rolled = true
				gap = -350.0
			} else if crashAfter > 0 && i > crashAfter+1 {
				mult = 0.96
			}
			o := px * (1 + (mult-1)*0.5)
			c := px * mult
			hi := mathMax(o, c) * 1.003
			lo := mathMin(o, c) * 0.997
			if crashAfter > 0 && i == crashAfter+1 {
				lo = c * 0.95
			}
			bars[i] = FuturesBar{
				TimeMs:  baseT + int64(i)*86400*1000,
				Open:    o,
				High:    hi,
				Low:     lo,
				Close:   c,
				Rolled:  rolled,
				RollGap: gap,
				AHOpen:  o,
				AHHigh:  hi,
				AHLow:   lo,
				AHClose: c,
			}
			px = c
		}
		return bars
	}
	makeUS := func(n int, crashAfter int) []Bar {
		bars := make([]Bar, n)
		baseT := time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
		px := 2000.0
		for i := 0; i < n; i++ {
			mult := 1.0025
			if crashAfter > 0 && i >= crashAfter {
				mult = 0.78
			}
			o := px
			c := px * mult
			bars[i] = Bar{
				TimeMs: baseT + int64(i)*86400*1000 + 14*3600*1000,
				Open:   o, High: mathMax(o, c) * 1.004, Low: mathMin(o, c) * 0.996, Close: c,
			}
			px = c
		}
		return bars
	}

	const n = 340
	const cut = 280
	baseBars := makeSeries(n, 0)
	crashBars := makeSeries(n, cut)
	truncBars := makeSeries(cut+1, 0)

	pA := DefaultParams()
	pA.TradeMode = ModeBullAlpha
	pA.FastMA, pA.MidMA, pA.SlowMA = 6, 12, 45
	pA.BiasThresholdPct = 12.5
	pA.IBSThreshold = 0.18
	pA.VolPeriod = 14
	pA.CalmVolCapPct = 40
	pA.PanicVolCapPct = 125
	pA.BearReboundRSI2 = 8
	pA.AllowShort = false
	pA.RegimeFilter = true
	pA.ExitConfirmBars = 2

	pB := DefaultParams()
	pB.TradeMode = ModeBearSniper
	pB.FastMA, pB.MidMA, pB.SlowMA = 3, 30, 70
	pB.RSIOverbought = 65
	pB.IBSThreshold = 0.12
	pB.BearReboundRSI2 = 6
	pB.AllowShort = true
	pB.RegimeFilter = true
	pB.ExitConfirmBars = 3

	pC := DefaultParams()
	pC.TradeMode = ModeChopHarvester
	pC.FastMA, pC.MidMA, pC.SlowMA = 5, 18, 35
	pC.RSIOversold = 28
	pC.RSIOverbought = 64
	pC.BOLLPeriod = 28
	pC.BiasThresholdPct = 34
	pC.IBSThreshold = 0.28
	pC.VolPeriod = 16
	pC.CalmVolCapPct = 36
	pC.AllowShort = true
	pC.RegimeFilter = false
	pC.ExitConfirmBars = 3

	for _, bom := range []int{0, 1, 2} {
		bp := DefaultTriRegimeBlendParams()
		bp.BearOverrideMode = bom

		sz := FuturesSizingParams{
			VolLookback: 20, TargetVolPct: 55, MaxLongLev: 4.0, MaxShortLev: 2.5,
			ShortLevScale: 0.7, PyramidMult: 4, RebalDeadband: 0.15, DnVolBrakeLB: 8, DnVolBrakePct: 45,
			IntradayTrailATRMult: 3.5, IntradayStopPct: 5.5,
			UseUSLead: true, USLeadBoost: 0.30, USCrashCutPct: 2.0,
		}
		const warmup = 160
		spec := SpecMicroTX(1_000_000, FuturesExecNextDayOpen)

		runOne := func(fb []FuturesBar, usLen int, usCrash int) ([]float64, TriRegimeDiagnostics, FuturesBacktestResult) {
			cA, rA, _ := ExtractFuturesConviction(fb, pA)
			cB, rB, _ := ExtractFuturesConviction(fb, pB)
			cC, rC, _ := ExtractFuturesConviction(fb, pC)
			std := FuturesBarsToStdBars(fb)
			conv, diag := BlendTriRegimeCausal(std, cA, cB, cC, rA, rB, rC, bp)
			us := makeUS(usLen, usCrash)
			lead := BuildUSLeadSeries(fb, us, us, us)
			res, err := RunFuturesFromConvictionWithLead(fb, spec, conv, lead, sz, warmup, true)
			if err != nil {
				t.Fatalf("bom=%d: RunFuturesFromConvictionWithLead failed: %v", bom, err)
			}
			return conv, diag, res
		}

		convA, diagA, resA := runOne(baseBars, n, 0)
		convB, diagB, resB := runOne(crashBars, n, cut)
		convT, diagT, resT := runOne(truncBars, cut+1, 0)

		for i := 0; i <= cut; i++ {
			if convA[i] != convB[i] || convA[i] != convT[i] {
				t.Fatalf("bom=%d: tri-regime conviction lookahead at bar %d: base=%.8f crash=%.8f trunc=%.8f", bom, i, convA[i], convB[i], convT[i])
			}
			if diagA.PBull[i] != diagB.PBull[i] || diagA.PBull[i] != diagT.PBull[i] ||
				diagA.PBear[i] != diagB.PBear[i] || diagA.PBear[i] != diagT.PBear[i] ||
				diagA.PChop[i] != diagB.PChop[i] || diagA.PChop[i] != diagT.PChop[i] {
				t.Fatalf("bom=%d: tri-regime diag lookahead at bar %d", bom, i)
			}
		}
		cutEqIdx := cut - warmup
		for i := 0; i <= cutEqIdx; i++ {
			if resA.Equity[i].Equity != resB.Equity[i].Equity || resA.Equity[i].Contracts != resB.Equity[i].Contracts ||
				resA.Equity[i].Equity != resT.Equity[i].Equity || resA.Equity[i].Contracts != resT.Equity[i].Contracts {
				t.Fatalf("bom=%d: tri-regime equity lookahead at eq idx %d: base=%+v crash=%+v trunc=%+v", bom, i, resA.Equity[i], resB.Equity[i], resT.Equity[i])
			}
		}
	}
}
