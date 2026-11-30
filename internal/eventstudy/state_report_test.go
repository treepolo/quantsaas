package eventstudy

import (
	"math"
	"testing"
)

func makeEventBars(n int) []Bar {
	bars := make([]Bar, n)
	price := 100.0
	baseTime := int64(1700000000000)
	for i := 0; i < n; i++ {
		// Periodic drawdowns and rallies so historical matching finds multiple samples
		phase := i % 40
		ret := 0.015
		if phase >= 20 && phase < 32 {
			ret = -0.025
		}
		// Force a sharp drawdown at the very end so state report detects it
		if i >= n-10 {
			ret = -0.025
		}
		open := price
		closeP := price * (1 + ret)
		high := math.Max(open, closeP) * 1.008
		low := math.Min(open, closeP) * 0.992
		bars[i] = Bar{
			TimeMs: baseTime + int64(i)*86400*1000,
			Open:   open,
			High:   high,
			Low:    low,
			Close:  closeP,
			Volume: 1000,
		}
		price = closeP
	}
	return bars
}

func TestBuildStateReport(t *testing.T) {
	bars := makeEventBars(320)
	req := DefaultStateReportRequest()
	req.MinMovePct = 3.0

	rep, err := BuildStateReport(bars, req)
	if err != nil {
		t.Fatalf("BuildStateReport failed: %v", err)
	}
	if rep.AsOfIndex != len(bars)-1 {
		t.Fatalf("expected AsOfIndex=%d, got %d", len(bars)-1, rep.AsOfIndex)
	}
	if len(rep.Metrics) != 4 {
		t.Fatalf("expected 4 window metrics, got %d", len(rep.Metrics))
	}
	if rep.ConsecutiveBars >= 0 {
		t.Fatalf("expected negative consecutive down streak, got %d", rep.ConsecutiveBars)
	}
	if len(rep.ActiveScenarios) == 0 {
		t.Fatalf("expected active historical matching scenarios, got 0")
	}
	if !rep.Diagnosis.HasMatch || rep.Diagnosis.SampleCount == 0 {
		t.Fatalf("expected primary diagnosis with matches, got %+v", rep.Diagnosis)
	}
}
