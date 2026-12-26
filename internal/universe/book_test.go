package universe

import (
	"math"
	"reflect"
	"testing"
)

func fixture() Plan {
	return Plan{
		Nodes:      []Expr{{ID: "c", Op: "close"}, {ID: "one", Op: "constant", Value: 1}, {ID: "zero", Op: "constant"}},
		Routes:     []Route{{When: "one", Model: Model{Rule: "or", Missing: "skip", Engines: []Engine{{Entry: "and", Exit: "or", Factors: []Factor{{"one", "zero"}}}}}}},
		Allocation: Allocation{Score: "c", Weight: "one", Exposure: "one", Compare: "eligible", Shortage: "redistribute", Limit: 1, Schedule: "daily"},
		Capital:    100, Benchmark: "base", Gap: "reject", Overlap: "reject",
	}
}
func TestBlockedExit(t *testing.T) {
	frames := []Frame{{"2023-01-03", []Price{bar("A", 10), bar("B", 5)}}, {"2023-01-04", []Price{bar("A", 10), bar("B", 20)}}, {"2023-01-05", []Price{bar("A", 10), bar("B", 20)}}, {"2023-01-06", []Price{bar("A", 10), bar("B", 20)}}}
	frames[2].Bars[0].Tradable = false
	var got Report
	for pass := 0; pass < 2; pass++ {
		b, e := NewBook(fixture(), true)
		if e != nil {
			t.Fatal(e)
		}
		for _, f := range frames {
			if e = b.Step(f, 10); e != nil {
				t.Fatal(e)
			}
			f.Bars[0], f.Bars[1] = f.Bars[1], f.Bars[0]
		}
		r := b.Result()
		if r.Ledger[0].Held["A"] != 0 || r.Ledger[2].Held["A"] != 10 || r.Ledger[2].Held["B"] != 0 || r.Ledger[3].Held["B"] != 5 || r.Trades != 3 {
			t.Fatal(r)
		}
		if pass > 0 && !reflect.DeepEqual(got, r) {
			t.Fatal("order")
		}
		got = r
	}
}
func TestCostsAndSplit(t *testing.T) {
	p := fixture()
	p.Cost = .01
	p.Allocation.Schedule = "weekly"
	b, e := NewBook(p, true)
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range []Frame{{"2023-01-03", []Price{bar("A", 10)}}, {"2023-01-04", []Price{bar("A", 10)}}} {
		if e = b.Step(f, 1); e != nil {
			t.Fatal(e)
		}
	}
	x := bar("A", 5)
	x.Split = 2
	x.Dividend = 1
	if e = b.Step(Frame{"2023-01-05", []Price{x}}, 1); e != nil {
		t.Fatal(e)
	}
	r := b.Result()
	if math.Abs(r.Equity-120/1.01) > 1e-7 || r.Ledger[1].Cash < -1e-9 {
		t.Fatal(r)
	}
}
