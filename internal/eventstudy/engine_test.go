package eventstudy

import (
	"math"
	"testing"
)

func makeBarsFromCloses(closes []float64) []Bar {
	bars := make([]Bar, len(closes))
	for i, c := range closes {
		bars[i] = Bar{
			TimeMs: int64(i+1) * 86400 * 1000,
			Open:   c,
			High:   c,
			Low:    c,
			Close:  c,
		}
	}
	return bars
}

func TestEdgeTriggerDeduplicationAndWaveOutcomes(t *testing.T) {
	// Event 1: index 0=100, index 2=70 (-30% over 2 bars), index 3=68 (still <= -30%, MUST NOT double count!),
	// index 4=65 (down -7.1% from 70, hits -5% down threshold), index 5=60 (trough -14.29%),
	// index 6=66 (rebounds +10% from 60 -> wave ends), index 7=72 (recovers trigger 70), index 8=102 (recovers window high 100).
	// State clears when 2-bar return > -30%.
	// Event 2: index 10=100, index 12=70 (-30%), index 13=78 (hits +10% up threshold), index 14=90 (+28.57% peak), index 15=80 (reverses -11.1% >= 10% -> wave ends).
	closes := []float64{
		100, 90, 70, 68, 65, 60, 66, 72, 102, 100,
		100, 90, 70, 78, 90, 80,
	}
	bars := makeBarsFromCloses(closes)

	res, err := Analyze(bars, Request{
		Trigger: TriggerCondition{
			Kind:         TriggerWindowReturn,
			WindowBars:   2,
			Direction:    DirectionDown,
			ThresholdPct: 30,
		},
		Outcome: OutcomeConfig{
			UpThresholdPct:   10,
			DownThresholdPct: 5,
			ReversalPct:      10,
		},
	})
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}

	if res.Current.SampleCount != 2 {
		t.Fatalf("SampleCount = %d, want 2 (edge deduplication failed)", res.Current.SampleCount)
	}
	if res.Current.Down.Count != 1 || res.Current.Up.Count != 1 {
		t.Fatalf("Up=%d Down=%d, want 1 and 1", res.Current.Up.Count, res.Current.Down.Count)
	}

	ev1 := res.Events[0]
	if ev1.AnchorIndex != 2 || ev1.Scenario != ScenarioDown {
		t.Fatalf("ev1 = %+v, want anchor=2 scenario=down", ev1)
	}
	if ev1.ExtremeBars != 3 { // index 5 - index 2
		t.Fatalf("ev1 trough bars = %d, want 3", ev1.ExtremeBars)
	}
	if !ev1.RecoveredTrigger || ev1.RecoverTriggerBars != 5 { // index 7 - index 2
		t.Fatalf("ev1 trigger recovery = (%v, %d), want (true, 5)", ev1.RecoveredTrigger, ev1.RecoverTriggerBars)
	}
	if !ev1.RecoveredWindowHigh || ev1.RecoverWindowHighBars != 6 { // index 8 - index 2
		t.Fatalf("ev1 window high recovery = (%v, %d), want (true, 6)", ev1.RecoveredWindowHigh, ev1.RecoverWindowHighBars)
	}

	ev2 := res.Events[1]
	if ev2.AnchorIndex != 12 || ev2.Scenario != ScenarioUp {
		t.Fatalf("ev2 = %+v, want anchor=12 scenario=up", ev2)
	}
	if ev2.ExtremeBars != 2 || math.Abs(ev2.ExtremeMovePct-28.57) > 0.05 {
		t.Fatalf("ev2 peak = (bars=%d, pct=%.2f), want (2, 28.57)", ev2.ExtremeBars, ev2.ExtremeMovePct)
	}
	if !ev2.WaveCompleted {
		t.Fatalf("expected ev2 wave completed after reversal")
	}
}

func TestConditionalBranchingAndDrilldownPath(t *testing.T) {
	// Two drawdown-from-high events (-20%):
	// Event A at idx 2 (price 80): drops another 10% at idx 4 (price 72), then rises +20% to 88 at idx 6.
	// Event B at idx 10 (price 80): bounces +10% at idx 12 (price 88), then drops -15% to 74 at idx 14.
	closes := []float64{
		100, 95, 80, 76, 72, 79, 88, 78, 100, 95,
		80, 84, 88, 82, 74, 82,
	}
	bars := makeBarsFromCloses(closes)

	req := Request{
		Trigger: TriggerCondition{
			Kind:         TriggerDrawdownFromHigh,
			WindowBars:   2,
			Direction:    DirectionDown,
			ThresholdPct: 20,
		},
		Outcome: OutcomeConfig{
			UpThresholdPct:   10,
			DownThresholdPct: 10,
			ReversalPct:      8,
		},
		Branches: []BranchRule{
			{WindowBars: 3, Direction: DirectionDown, ThresholdPct: 10},
			{WindowBars: 3, Direction: DirectionUp, ThresholdPct: 10},
		},
	}

	res, err := Analyze(bars, req)
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}
	if res.Current.SampleCount != 2 {
		t.Fatalf("root samples = %d, want 2", res.Current.SampleCount)
	}
	if len(res.Branches) != 2 {
		t.Fatalf("branches len = %d, want 2", len(res.Branches))
	}
	// Branch 0 (drop another 10%) matches Event A, which then rallies (+10%+)
	if res.Branches[0].Summary.SampleCount != 1 || res.Branches[0].Summary.Up.Count != 1 {
		t.Fatalf("branch 0 = %+v, want 1 sample with 1 up", res.Branches[0].Summary)
	}
	// Branch 1 (bounce 10%) matches Event B, which then drops (-10%+)
	if res.Branches[1].Summary.SampleCount != 1 || res.Branches[1].Summary.Down.Count != 1 {
		t.Fatalf("branch 1 = %+v, want 1 sample with 1 down", res.Branches[1].Summary)
	}

	// Drill down into branch 0 via Path
	req.Path = []BranchRule{req.Branches[0]}
	req.Branches = nil
	drilled, err := Analyze(bars, req)
	if err != nil {
		t.Fatalf("drilled Analyze failed: %v", err)
	}
	if drilled.Current.SampleCount != 1 || drilled.Current.Up.Count != 1 {
		t.Fatalf("drilled = %+v, want 1 sample with 1 up", drilled.Current)
	}
}
