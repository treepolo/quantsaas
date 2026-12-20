package resonance

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func buildTestMultiEngineBars(n int) []Bar {
	bars := make([]Bar, n)
	px := 100.0
	t0 := time.Date(2010, 1, 4, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		// Deterministic multi-regime wave: bull, sharp crash, V-rebound, chop
		cyc := math.Sin(float64(i)*0.05)*0.014 + math.Cos(float64(i)*0.19)*0.008
		drift := 0.0005
		if i > 260 && i < 320 {
			drift = -0.0045
		} else if i >= 320 && i < 370 {
			drift = 0.0050
		}
		open := px * (1.0 + cyc*0.25)
		closePx := px * (1.0 + drift + cyc)
		if closePx < 5 {
			closePx = 5
		}
		high := math.Max(open, closePx) * 1.012
		low := math.Min(open, closePx) * 0.988
		bars[i] = Bar{
			TimeMs: t0.AddDate(0, 0, i).UnixMilli(),
			Open:   open,
			High:   high,
			Low:    low,
			Close:  closePx,
			Volume: 100000,
		}
		px = closePx
	}
	return bars
}

func TestMultiEngineMatchesDualEngineOR(t *testing.T) {
	bars := buildTestMultiEngineBars(600)
	for _, fast := range []bool{false, true} {
		mode := ModeDualEngineOR
		if fast {
			mode = ModeDualEngineFast
		}
		p := DefaultParams()
		p.FastMA = 5
		p.MidMA = 20
		p.SlowMA = 80
		p.ExitConfirmBars = 3
		p.VolPeriod = 20
		p.CalmVolCapPct = 28
		p.IBSThreshold = 0.15
		p.BearReboundRSI2 = 6
		p.TradeMode = mode
		p.LongLeverage = 3.0
		p.AnnualDragPct = 5.5
		p.DividendYieldPct = 0.8
		p.FeeRate = 0.0002
		p.SlippageRate = 0.0005
		p.RebalanceDeadbandPct = 15
		p.ExecutionMode = ExecNextOpen
		legacySum, legacyCurve, legacyTrades, _ := simulateDualEngineOR(bars, computeIndicators(bars, p), p)
		spec := PresetDualEngineORSpec(fast, 3.0)
		meRes := SimulateMultiEngine(bars, spec)

		if math.Abs(meRes.Summary.TotalReturnPct-legacySum.TotalReturnPct) > 0.05 {
			t.Fatalf("fast=%v TotalReturnPct mismatch: got %.2f want %.2f", fast, meRes.Summary.TotalReturnPct, legacySum.TotalReturnPct)
		}
		if math.Abs(meRes.Summary.MaxDrawdownPct-legacySum.MaxDrawdownPct) > 0.05 {
			t.Fatalf("fast=%v MaxDrawdownPct mismatch: got %.2f want %.2f", fast, meRes.Summary.MaxDrawdownPct, legacySum.MaxDrawdownPct)
		}
		if meRes.Summary.TradeCount != legacySum.TradeCount {
			t.Fatalf("fast=%v TradeCount mismatch: got %d want %d (legacyTrades=%d)", fast, meRes.Summary.TradeCount, legacySum.TradeCount, len(legacyTrades))
		}
		if len(meRes.EquityCurve) != len(legacyCurve) {
			t.Fatalf("fast=%v curve len mismatch: got %d want %d", fast, len(meRes.EquityCurve), len(legacyCurve))
		}
	}
}

func TestMultiEngineZeroDriftIncrementalResume(t *testing.T) {
	bars := buildTestMultiEngineBars(650)
	spec := PresetDualEngineORSpec(true, 3.0)
	spec.Engines = append(spec.Engines, EngineUnitSpec{
		ID:               "engine_3",
		Name:             "引擎 3：快進短波",
		Enabled:          true,
		FastMAPeriod:     TriStateParam{Mode: TriStateFixed, FixedValue: 3},
		MidMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 10},
		SlowMAPeriod:     TriStateParam{Mode: TriStateOff},
		ExitConfirmBars:  TriStateParam{Mode: TriStateFixed, FixedValue: 2},
		IBSThreshold:     TriStateParam{Mode: TriStateFixed, FixedValue: 0.2},
		FastEntryEnabled: true,
	})

	full := SimulateMultiEngine(bars, spec)
	part := SimulateMultiEngine(bars[:580], spec)

	// Round-trip snapshot through JSON to verify DB persistence fidelity.
	rawSnap, err := json.Marshal(part)
	if err != nil {
		t.Fatalf("marshal part: %v", err)
	}
	var restored MultiEngineResult
	if err := json.Unmarshal(rawSnap, &restored); err != nil {
		t.Fatalf("unmarshal part: %v", err)
	}

	resumed := ResumeMultiEngine(restored, bars, spec)

	if len(resumed.EquityCurve) != len(full.EquityCurve) {
		t.Fatalf("curve length mismatch: got %d want %d", len(resumed.EquityCurve), len(full.EquityCurve))
	}
	for i := range full.EquityCurve {
		if resumed.EquityCurve[i].Equity != full.EquityCurve[i].Equity ||
			resumed.EquityCurve[i].WeightPct != full.EquityCurve[i].WeightPct ||
			resumed.EquityCurve[i].DrawdownPct != full.EquityCurve[i].DrawdownPct {
			t.Fatalf("bar %d drift: resumed=%+v full=%+v", i, resumed.EquityCurve[i], full.EquityCurve[i])
		}
	}
	if resumed.Summary.TotalReturnPct != full.Summary.TotalReturnPct ||
		resumed.Summary.TradeCount != full.Summary.TradeCount ||
		resumed.Summary.MaxDrawdownPct != full.Summary.MaxDrawdownPct {
		t.Fatalf("summary drift: resumed=%+v full=%+v", resumed.Summary, full.Summary)
	}
	if len(resumed.Trades) != len(full.Trades) {
		t.Fatalf("trades len drift: got %d want %d", len(resumed.Trades), len(full.Trades))
	}
	for k, v := range full.EngineLitCounts {
		if resumed.EngineLitCounts[k] != v {
			t.Fatalf("engine %s lit count drift: got %d want %d", k, resumed.EngineLitCounts[k], v)
		}
	}
}

func TestMultiEngineFusionModes(t *testing.T) {
	bars := buildTestMultiEngineBars(450)
	base := PresetDualEngineORSpec(false, 1.0)
	base.AnnualDragPct = 0
	base.DividendYieldPct = 0

	orRes := SimulateMultiEngine(bars, base)
	eqSpec := base
	eqSpec.FusionMode = FusionEqualWeight
	eqRes := SimulateMultiEngine(bars, eqSpec)

	andSpec := base
	andSpec.FusionMode = FusionAND
	andRes := SimulateMultiEngine(bars, andSpec)

	if orRes.AvgExposurePct < eqRes.AvgExposurePct {
		t.Fatalf("expected OR exposure (%.2f) >= EqualWeight (%.2f)", orRes.AvgExposurePct, eqRes.AvgExposurePct)
	}
	if eqRes.AvgExposurePct < andRes.AvgExposurePct {
		t.Fatalf("expected EqualWeight exposure (%.2f) >= AND (%.2f)", eqRes.AvgExposurePct, andRes.AvgExposurePct)
	}
}
