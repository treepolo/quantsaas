package researchcore

import (
	"math"
	"slices"
	"testing"
)

func TestOrderedEntryExitTruthTable(t *testing.T) {
	for mask := 0; mask < 8; mask++ {
		was, leave, enter := mask&1 != 0, mask&2 != 0, mask&4 != 0
		p := trial()
		p.Trace = true
		p.Models[0].Engines[0] = Engine{Transitions: []Transition{
			{From: 1, To: 0, When: price(">", 105), Continue: true},
			{From: 0, To: 1, When: Cond{Left: Input{Kind: "volume"}, Op: ">", Right: Input{Kind: "value", Value: 1}}}}}
		b := daily(100, 100)
		if was {
			b[0].Volume = 2
		}
		if leave {
			b[1].High = 110
			b[1].Close = 110
		}
		if enter {
			b[1].Volume = 2
		}
		got, err := Run(p, b)
		if err != nil {
			t.Fatal(err)
		}
		if (got.Points[1].NextTarget > 0) != (was && !leave || enter) {
			t.Fatal(mask, got)
		}
		expected := 0
		if was {
			expected++
		}
		if was && leave {
			expected++
		}
		if (!was || leave) && enter {
			expected++
		}
		if len(got.Changes) != expected {
			t.Fatal(mask, got.Changes)
		}
	}
}
func TestWeightedUnknownAndConsumption(t *testing.T) {
	b := daily(100, 100, 80, 100, 100)
	q := Cond{Any: []Cond{price(">", 90), {Left: Input{Kind: "sma", Period: 4}, Op: ">", Right: Input{Kind: "value", Value: 110}}}, Weights: []float64{1, 1}, Threshold: 1}
	values, err := Observe(b, q)
	if err != nil || !slices.Equal(values, []int8{1, 1, -1, 1, 1}) {
		t.Fatal(values, err)
	}
	q.Weights[1] = 0
	values, err = Observe(b, q)
	if err != nil || values[2] != 0 {
		t.Fatal(values, err)
	}
	p := trial()
	p.Trace = true
	reset := price("<", 85)
	p.Models[0].Engines[0] = Engine{Transitions: []Transition{{From: 0, To: 0, When: q, Reset: &reset}}}
	r, err := Run(p, b)
	if err != nil || len(r.Changes) != 2 || r.Changes[1].Time != b[3].Time {
		t.Fatal(r, err)
	}
}
func TestAllocationOrderAndLimits(t *testing.T) {
	p := trial()
	m := &p.Models[0]
	m.Mode = "fixed"
	m.Engines[0].Weight = .55
	e := m.Engines[0]
	e.Weight = .45
	m.Engines = append(m.Engines, e)
	p.Sizing = [][]Sizing{{{Allocation: .6}, {Allocation: 1}}}
	check := func(want float64) {
		r, err := Run(p, daily(100, 101))
		if err != nil || math.Abs(r.Points[0].Exposure-want) > 1e-12 {
			t.Fatal(r, err, want)
		}
	}
	check(.78)
	cap := .5
	p.Sizing[0][1].Cap = &cap
	check(.55*.6 + .45*.5)
	p.CommonCap = &cap
	check(.5)
	p.Sizing = nil
	p.CommonCap = nil
	p.Behavior.Allocation = .6
	check(.6)
}
func TestEndModes(t *testing.T) {
	p := trial()
	p.FeeRate = .01
	for _, mode := range []string{"mark", "settle", "liquidate"} {
		p.End = mode
		r, err := Run(p, daily(100, 100))
		if err != nil {
			t.Fatal(err)
		}
		switch mode {
		case "mark":
			if len(r.Events) != 1 || r.Points[1].Exposure != 1 {
				t.Fatal(r)
			}
		case "settle":
			if len(r.Events) != 2 || r.Trades != 1 || r.Events[1].Fee != 0 || r.Points[1].Exposure != 1 {
				t.Fatal(r)
			}
		case "liquidate":
			if len(r.Events) != 2 || r.Trades != 2 || r.Events[1].Fee <= 0 || r.Points[1].Exposure != 0 {
				t.Fatal(r)
			}
		}
	}
}
