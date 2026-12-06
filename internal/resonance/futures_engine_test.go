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
