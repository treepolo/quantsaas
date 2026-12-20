package resonance

import (
	"math"
	"testing"
	"time"
)

func TestSafeHavenOpenTimingAndTurnoverFee(t *testing.T) {
	shSignals := map[string]map[string]safeHavenDayState{
		"GLD": {
			"2020-01-02": {on: true, ret: (1.01 * 1.05) - 1.0, retC2O: 0.01, retO2C: 0.05},
		},
		"TLT": {
			"2020-01-02": {on: true, ret: (0.99 * 1.02) - 1.0, retC2O: -0.01, retO2C: 0.02},
		},
	}
	shGLD := safeHavenResolved{active: "GLD", ret: shSignals["GLD"]["2020-01-02"].ret, retC2O: 0.01, retO2C: 0.05, weights: map[string]float64{"GLD": 1.0}}
	shTLT := safeHavenResolved{active: "TLT", ret: shSignals["TLT"]["2020-01-02"].ret, retC2O: -0.01, retO2C: 0.02, weights: map[string]float64{"TLT": 1.0}}

	// 1) Hold through GLD -> exact C2C, zero fee
	rHold := calcSafeHavenSlotReturn("2020-01-02", 1.0, 1.0, shGLD, shGLD, shSignals, "", nil, 0.001)
	if math.Abs(rHold-shGLD.ret) > 1e-12 {
		t.Fatalf("expected exact C2C %.8f on continuous hold, got %.8f", shGLD.ret, rHold)
	}

	// 2) Stock enters at open (priorIdle=1 -> openIdle=0): earns ONLY overnight +1% minus 0.1% exit fee = +0.9%
	rEntry := calcSafeHavenSlotReturn("2020-01-02", 1.0, 0.0, shGLD, shGLD, shSignals, "", nil, 0.001)
	if math.Abs(rEntry-0.009) > 1e-12 {
		t.Fatalf("expected +0.009 overnight-only return on stock entry day, got %.8f", rEntry)
	}

	// 3) Stock exits at open (priorIdle=0 -> openIdle=1): earns ONLY intraday +5% minus 0.1% entry fee = +4.9%
	rExit := calcSafeHavenSlotReturn("2020-01-02", 0.0, 1.0, shGLD, shGLD, shSignals, "", nil, 0.001)
	if math.Abs(rExit-0.049) > 1e-12 {
		t.Fatalf("expected +0.049 intraday-only return on stock exit day, got %.8f", rExit)
	}

	// 4) Safe haven rotates GLD -> TLT at open: overnight GLD (+1%) + intraday TLT (+2%) - 2-way fee (2*0.1% = 0.2%) = +2.8%
	rRot := calcSafeHavenSlotReturn("2020-01-02", 1.0, 1.0, shGLD, shTLT, shSignals, "", nil, 0.001)
	if math.Abs(rRot-0.028) > 1e-12 {
		t.Fatalf("expected +0.028 on GLD->TLT rotation with double fee, got %.8f", rRot)
	}
}

func TestPortfolioGlobal_ZeroLookahead(t *testing.T) {
	makeLeg := func(n, crashAfter int, base float64) []Bar {
		bars := make([]Bar, n)
		baseT := time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
		px := base
		for i := 0; i < n; i++ {
			mult := 1.0012
			if i%7 == 0 {
				mult = 0.996
			}
			if crashAfter > 0 && i > crashAfter {
				mult = 0.92
			}
			o := px
			c := px * mult
			bars[i] = Bar{
				TimeMs: baseT + int64(i)*86400*1000,
				Open:   o, High: mathMax(o, c) * 1.002, Low: mathMin(o, c) * 0.998, Close: c,
			}
			px = c
		}
		return bars
	}
	const n = 340
	const cut = 280
	pOR := DefaultParams()
	pOR.TradeMode = ModeDualEngineOR
	pOR.FastMA, pOR.MidMA, pOR.SlowMA = 5, 20, 60
	pWH := pOR
	pWH.TradeMode = ModeWaveHunter

	cfg := PortfolioConfig{
		RebalanceFeeRate:   0.0005,
		IdleCashMode:       IdleCashModeSafeHavenTop1,
		SafeHavenSymbols:   []string{"GLD", "TLT"},
		SafeHavenTrendMA:   50,
		SafeHavenMomDays:   20,
		ModelAllocMode:     ModelAllocGlobalInvDnVol,
		ModelAllocLookback: 40,
		ModelAllocPower:    2.5,
		ModelAllocEvery:    5,
		PortfolioTargetVolPct: 75,
		PortfolioMaxLev:       2.0,
		Legs: []PortfolioLegSpec{
			{InstrumentID: "LEG1", SymbolLabel: "LEG1", WeightPct: 50},
			{InstrumentID: "LEG2", SymbolLabel: "LEG2", WeightPct: 50},
		},
		ModelPool: []PortfolioModelPoolItem{
			{Label: "OR", PriorWeight: 1.0, Params: pOR},
			{Label: "WH", PriorWeight: 1.0, Params: pWH},
		},
	}

	shA := map[string][]Bar{"GLD": makeLeg(n, 0, 100), "TLT": makeLeg(n, 0, 120)}
	shB := map[string][]Bar{"GLD": makeLeg(n, cut, 100), "TLT": makeLeg(n, cut, 120)}
	resA, err := RunPortfolioBacktestWithSafeHavens([][]Bar{makeLeg(n, 0, 100), makeLeg(n, 0, 200)}, shA, cfg)
	if err != nil {
		t.Fatalf("resA: %v", err)
	}
	resB, err := RunPortfolioBacktestWithSafeHavens([][]Bar{makeLeg(n, cut, 100), makeLeg(n, cut, 200)}, shB, cfg)
	if err != nil {
		t.Fatalf("resB: %v", err)
	}
	cutMs := makeLeg(n, 0, 100)[cut].TimeMs
	for i := 0; i < len(resA.Equity) && resA.Equity[i].TimeMs <= cutMs; i++ {
		if resA.Equity[i].Equity != resB.Equity[i].Equity {
			t.Fatalf("portfolio lookahead leak at idx %d: %.6f vs %.6f", i, resA.Equity[i].Equity, resB.Equity[i].Equity)
		}
	}
}
