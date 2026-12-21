package research

import (
	"math"
	core "quantsaas/internal/researchcore"
	"reflect"
	"testing"
)

func TestThreeViewsAndForward(t *testing.T) {
	obs := core.Cond{Left: core.Input{Kind: "close"}, Op: ">", Right: core.Input{Kind: "value", Value: 100}}
	plan := core.Plan{Observers: []core.Cond{obs, obs}, Execution: "nextOpen"}
	var bars []core.Bar
	var r core.Result
	for i, x := range []float64{110, 90, 120, 90, 110, 120, 130} {
		ts := int64(i+1) * 86400
		bars = append(bars, core.Bar{Time: ts, Open: x, High: x, Low: x, Close: x})
		r.Points = append(r.Points, core.Point{Time: ts, Equity: 100 + float64(i), Benchmark: x})
	}
	r.Events = []core.Event{
		{Time: bars[1].Time, To: 1, Reason: "signal", EquityBefore: 100, EquityAfter: 100, Benchmark: 90},
		{Time: bars[2].Time, From: 1, To: 0, Reason: "signal", EquityBefore: 102, EquityAfter: 102, Benchmark: 120},
	}
	a, err := analyze(plan, bars, r, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	var contribution float64
	var checked int
	for _, g := range a.Groups {
		if g.View == "segment" && g.Exclusive {
			if g.LogExcess == nil {
				t.Fatal(g)
			}
			contribution += *g.LogExcess
		}
		if g.View == "entry" && g.State == "狀態 1" || g.View == "exit" && g.State == "組合 未命中" {
			if math.Abs(g.Returns-.02) > 1e-9 || g.Days != 1 || g.Count != 1 || math.Abs(g.Benchmark-1./3) > 1e-9 {
				t.Fatal(g)
			}
			checked++
		}
	}
	if checked != 2 || math.Abs(contribution-math.Log(1.04)) > 1e-9 {
		t.Fatal(a)
	}
	if len(a.Forward) != 1 || a.Holdout == nil || a.Holdout.Cut != bars[4].Time*1000 || a.Forward[0].End != a.Holdout.Cut {
		t.Fatal(a)
	}
	r.Points[6].Equity = 90
	b, err := analyze(plan, bars, r, 3, 2)
	if err != nil || !reflect.DeepEqual(a.Forward, b.Forward) || !reflect.DeepEqual(a.Groups, b.Groups) || b.Holdout.Test == a.Holdout.Test {
		t.Fatal("holdout contaminated training", err)
	}
}
func TestExhaustedAnalysis(t *testing.T) {
	r := core.Result{Points: []core.Point{{Time: 86400, Equity: 100, Benchmark: 100}, {Time: 172800, Equity: 0, Benchmark: 110}, {Time: 259200, Equity: 0, Benchmark: 120}}}
	bars := []core.Bar{{Time: 86400}, {Time: 172800}, {Time: 259200}}
	a, err := analyze(core.Plan{}, bars, r, 2, 0)
	if err != nil || a.Unavailable == 0 || len(a.Groups) != 1 || a.Groups[0].LogExcess != nil || a.Groups[0].Returns != -1 {
		t.Fatal(a, err)
	}
}
