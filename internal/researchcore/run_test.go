package researchcore

import (
	"math"
	"testing"
)

func price(op string, value float64) Cond {
	return Cond{Left: Input{Kind: "close"}, Op: op, Right: Input{Kind: "value", Value: value}}
}
func trial() Plan {
	return Plan{Behavior: Behavior{Leverage: 1, Allocation: 1}, Models: []Model{{Engines: []Engine{{Factors: []Factor{{Entry: price(">", 90), Exit: price("<", 90)}}}}}}}
}
func daily(xs ...float64) []Bar {
	var bars []Bar
	for i, x := range xs {
		bars = append(bars, Bar{Time: 1600000000 + 86400*int64(i), Open: x, High: x, Low: x, Close: x})
	}
	return bars
}
func TestDailyReset(t *testing.T) {
	p := trial()
	p.Behavior.Leverage = 2
	r, e := Run(p, daily(100, 110, 100))
	if e != nil || math.Abs(r.Total-(1.2*(1-2./11)-1)) > 1e-10 || r.Trades != 1 {
		t.Fatal(r, e)
	}
	p.Behavior.Allocation = .5
	r, e = Run(p, daily(100, 45, 140, 200))
	if e != nil || r.Total != -.5 || r.Points[3].Exposure != 0 {
		t.Fatal(r, e)
	}
}
func TestExitResume(t *testing.T) {
	p := trial()
	b := daily(100, 95, 100, 101, 102)
	b[1].Low = 80
	p.Behavior.StopLoss = .1
	p.Behavior.Path = "conservative"
	p.Behavior.Cooldown = 2
	for _, resume := range []string{"state", "event"} {
		p.Behavior.Resume = resume
		r, e := Run(p, b)
		if e != nil || len(r.Events) < 2 || r.Events[1].Price != .9 || r.Events[1].Reason != "stopLoss" {
			t.Fatal(r, e)
		}
		if resume == "state" && (r.Trades != 3 || r.Events[2].Time != b[3].Time) || resume == "event" && r.Trades != 2 {
			t.Fatal(r)
		}
	}
}
func TestConflicts(t *testing.T) {
	p := trial()
	f := &p.Models[0].Engines[0].Factors[0]
	f.Entry = price("<", 30)
	f.Exit = price("<", 50)
	if Validate(p) == nil {
		t.Fatal("contained rules")
	}
	f.Exit = price(">=", 30)
	if e := Validate(p); e != nil {
		t.Fatal(e)
	}
	f.Exit = price("<", 30)
	if Validate(p) == nil {
		t.Fatal("identical rules")
	}
}
func TestTransitions(t *testing.T) {
	p := trial()
	p.Trace = true
	p.Models[0].Engines[0] = Engine{Transitions: []Transition{
		{From: 1, To: 0, When: price(">", 101), Continue: true},
		{From: 0, To: 1, When: price(">", 90)},
	}}
	r, e := Run(p, daily(100, 102, 100))
	if e != nil || len(r.Changes) != 3 || r.Changes[1].To != 0 || r.Changes[2].To != 1 || r.Trades != 1 {
		t.Fatal(e, r)
	}
}
func TestSharedCapital(t *testing.T) {
	p := trial()
	m := &p.Models[0]
	m.Engines = append(m.Engines, Engine{Factors: []Factor{{Entry: price(">", 110), Exit: price("<", 110)}}})
	for _, tc := range []struct {
		mode  string
		first float64
	}{{"or", 1}, {"majority", 0}, {"and", 0}, {"equal", .5}} {
		m.Mode = tc.mode
		r, e := Run(p, daily(100, 120, 121))
		if e != nil || r.Points[0].Exposure != tc.first || math.Abs(r.Points[1].Exposure-1) > 1e-10 {
			t.Fatal(tc, e, r)
		}
	}
}
