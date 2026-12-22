package researchcore

import (
	"math"
	"testing"
)

func splitPlan() Plan {
	p := trial()
	p.Models[0].Engines = []Engine{
		{Factors: []Factor{{Entry: price("<", 105), Exit: price(">=", 105)}}},
		{Factors: []Factor{{Entry: price(">=", 105), Exit: price("<", 105)}}},
	}
	p.Models[0].Mode = "or"
	a, b := 0, 1
	p.Sleeves = []Sleeve{{Model: 0, Engine: &a, Weight: 1, Behavior: p.Behavior}, {Model: 0, Engine: &b, Weight: 1, Behavior: p.Behavior}}
	p.CapitalMode = "dynamic"
	return p
}
func TestInternalHandoff(t *testing.T) {
	p := splitPlan()
	p.FeeRate = .01
	p.Slippage = .002
	bars := daily(100, 103, 110, 112)
	r, err := Run(p, bars)
	if err != nil {
		t.Fatal(err)
	}
	if r.Trades != 1 || len(r.Ledgers) != 8 {
		t.Fatal(r)
	}
	a, b := r.Ledgers[4], r.Ledgers[5]
	if a.Transfer >= 0 || b.Transfer <= 0 || math.Abs(a.Transfer+b.Transfer) > 1e-10 || a.Fee+b.Fee != 0 || b.Since != bars[0].Time || b.Cost != 1.002 {
		t.Fatal(a, b)
	}
	p.Handoff = "reset"
	r, err = Run(p, bars)
	if err != nil {
		t.Fatal(err)
	}
	c := r.Ledgers[5]
	if c.Reference == b.Reference || c.Cost != b.Cost || c.Since != b.Since {
		t.Fatal(b, c)
	}
}
func TestHandoffRiskReference(t *testing.T) {
	p := splitPlan()
	p.Sleeves[1].Behavior = Behavior{Allocation: .6, Leverage: 1, Trailing: .1, Path: "conservative", Cooldown: 2, Resume: "event"}
	b := daily(100, 100, 110, 106)
	b[3].Open = 110
	b[3].High = 110
	b[1].High = 120
	b[3].Low = 105
	r, err := Run(p, b)
	if err != nil {
		t.Fatal(err)
	}
	if r.Trades != 3 || r.Events[2].Reason != "trailing" || math.Abs(r.Events[2].Price-1.08) > 1e-10 {
		t.Fatal(r)
	}
	p.Handoff = "reset"
	r, err = Run(p, b)
	if err != nil || r.Trades != 2 {
		t.Fatal(r, err)
	}
}
func TestProportionalFees(t *testing.T) {
	p := splitPlan()
	p.CapitalMode = "fixed"
	p.FeeRate = .01
	p.Sleeves[0].Weight = .6
	p.Sleeves[1].Weight = .2
	p.Sleeves = append(p.Sleeves, p.Sleeves[1])
	p.Sleeves[2].Weight = .1
	b := daily(100, 110, 110)
	r, err := Run(p, b)
	if err != nil {
		t.Fatal(err)
	}
	a, y, z := r.Ledgers[3], r.Ledgers[4], r.Ledgers[5]
	if a.Fee <= 0 || y.Fee != 0 || z.Fee != 0 || math.Abs(a.Transfer+y.Transfer+z.Transfer) > 1e-10 || math.Abs(y.Transfer-2*z.Transfer) > 1e-10 {
		t.Fatal(a, y, z)
	}
	cash := p.Initial
	if cash == 0 {
		cash = 100
	}
	for i, pt := range r.Points {
		total := 0.
		for _, row := range r.Ledgers[3*i : 3*i+3] {
			cash += row.CashFlow
			total += row.Value
		}
		if math.Abs(total+cash-pt.Equity) > 1e-9 {
			t.Fatal(i, pt, total, cash)
		}
	}
}
func TestIndependentRisk(t *testing.T) {
	p := splitPlan()
	p.Sleeves[1].Engine = p.Sleeves[0].Engine
	p.Sleeves[1].Behavior = Behavior{Allocation: 1, Leverage: 1, StopLoss: .1, Cooldown: 2, Path: "conservative", Resume: "state"}
	bars := daily(100, 100, 100, 100)
	bars[1].Low = 85
	r, err := Run(p, bars)
	if err != nil || r.Ledgers[2].Units == 0 || r.Ledgers[3].Units != 0 || r.Ledgers[5].Units != 0 || r.Ledgers[7].Units == 0 {
		t.Fatal(err, r)
	}
	p.Behavior = p.Sleeves[1].Behavior
	r, err = Run(p, bars)
	if err != nil || r.Ledgers[2].Units+r.Ledgers[3].Units != 0 {
		t.Fatal(err, r)
	}
}
func TestConflictPolicies(t *testing.T) {
	p := splitPlan()
	p.Sleeves[1].Engine = p.Sleeves[0].Engine
	p.Sleeves[1].Behavior.Direction = "short"
	p.Sleeves[1].Behavior.Leverage = 2
	p.Sleeves[0].Weight = .6
	p.Sleeves[1].Weight = .4
	if Validate(p) == nil {
		t.Fatal("unspecified conflict")
	}
	for _, tc := range []struct {
		k           string
		long, short float64
	}{{"independent", 60, 40}, {"net", 20, 0}, {"flat", 0, 0}, {"hold", 0, 0}, {"priority", 60, 0}, {"long", 60, 0}, {"short", 0, 40}} {
		p.Conflict = tc.k
		r, err := Run(p, daily(100, 101))
		if err != nil || math.Abs(r.Ledgers[0].Value-tc.long) > 1e-10 || math.Abs(r.Ledgers[1].Value-tc.short) > 1e-10 {
			t.Fatal(tc, r, err)
		}
	}
}
func TestHandoffDurationAndSeparation(t *testing.T) {
	p := splitPlan()
	p.HandoffBars = 2
	p.HandoffPower = 2
	r, err := Run(p, daily(100, 110, 110, 110))
	if err != nil || math.Abs(r.Ledgers[2].Value-82.5) > 1e-9 || math.Abs(r.Ledgers[3].Value-27.5) > 1e-9 || r.Ledgers[4].Value != 0 || r.Trades != 1 {
		t.Fatal(err, r)
	}
	p.HandoffPower = 0
	p.HandoffBars = 0
	p.Sleeves[1].Behavior.Leverage = 2
	r, err = Run(p, daily(100, 110, 110))
	if err != nil || r.Trades != 3 || r.Ledgers[2].Transfer != 0 || r.Ledgers[3].Transfer != 0 {
		t.Fatal(err, r)
	}
}
func TestRejectAmbiguousAllocation(t *testing.T) {
	p := splitPlan()
	p.CapitalMode = "fixed"
	if Validate(p) == nil {
		t.Fatal("overallocated")
	}
	p.CapitalMode = "dynamic"
	p.Sleeves[0].Weight = 0
	if _, err := Run(p, daily(100, 110, 112)); err == nil {
		t.Fatal("eligible weights zero")
	}
	p.Sleeves[0].Weight = 1
	p.Inverse = &Product{Base: 100, Floor: .01}
	if Validate(p) == nil {
		t.Fatal("implicit overwrite of instrument")
	}
}
