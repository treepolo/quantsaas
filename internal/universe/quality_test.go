package universe

import (
	"math"
	"testing"
	"time"
)

func TestWarm200(t *testing.T) {
	p := fixture()
	p.Nodes = append(p.Nodes, Expr{ID: "avg200", Op: "sma", Args: []string{"c"}, N: 200}, Expr{ID: "up", Op: "gt", Args: []string{"c", "avg200"}})
	p.Routes[0].Model.Engines[0].Factors[0].Entry = "up"
	b, e := NewBook(p, true)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i <= 200; i++ {
		f := Frame{time.Date(2020, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), []Price{bar("A", float64(i+1))}}
		if i < 200 {
			e = b.Warm(f)
		} else {
			e = b.Step(f, 1)
		}
		if e != nil {
			t.Fatal(e)
		}
	}
	r := b.Result()
	if r.ColdStarts != 0 || r.WarmDays != 200 || r.Days != 1 || r.Trades != 1 || r.Ledger[0].Held["A"] <= 0 {
		t.Fatal(r)
	}
}
func TestOpenedLimitCashAndTax(t *testing.T) {
	p := fixture()
	p.Rates = map[string]Rates{"TW": {Sell: .002, Tax: .003}}
	b, _ := NewBook(p, true)
	a := bar("A", 9)
	a.Lower = 9
	a.High = 10
	for _, f := range []Frame{{"2020-01-01", []Price{bar("A", 10)}}, {"2020-01-02", []Price{bar("A", 10), bar("B", 20)}}, {"2020-01-03", []Price{a, bar("B", 20)}}, {"2020-01-04", []Price{a, bar("B", 20)}}} {
		if e := b.Step(f, 1); e != nil {
			t.Fatal(e)
		}
	}
	l := b.Result().Ledger
	if !l[2].Orders[0].Intraday || l[2].Orders[0].Price != 9 || math.Abs(l[2].Cash-89.55) > 1e-8 || l[2].Held["B"] != 0 || l[3].Held["B"] == 0 {
		t.Fatal(l)
	}
}
func TestStaleAndRetry(t *testing.T) {
	p := fixture()
	p.Allocation.Schedule = "weekly"
	b, _ := NewBook(p, true)
	x := bar("A", 11)
	x.Upper = 11
	for _, f := range []Frame{{"2020-01-06", []Price{bar("A", 10)}}, {"2020-01-07", []Price{x, bar("B", 20)}}, {"2020-01-08", []Price{bar("A", 12), bar("B", 20)}}} {
		if e := b.Step(f, 1); e != nil {
			t.Fatal(e)
		}
	}
	if b.Result().Trades != 0 {
		t.Fatal("stale buy")
	}
	x.Low = 10
	if blocked(x, 1) {
		t.Fatal("reopened")
	}
	b, _ = NewBook(fixture(), true)
	for _, f := range []Frame{{"2020-01-06", []Price{bar("A", 10)}}, {"2020-01-07", []Price{bar("A", 10)}}, {"2020-01-08", []Price{bar("B", 1)}}} {
		if e := b.Step(f, 1); e != nil {
			t.Fatal(e)
		}
	}
	r := b.Result()
	if len(r.Gaps) != 1 || !r.Gaps[0].Held || r.Ledger[2].Goal["A"] != 0 || r.Equity != 100 {
		t.Fatal(r)
	}
}

func TestReopenAndNewWeight(t *testing.T) {
	p := fixture()
	p.Allocation.Schedule = "weekly"
	p.Rates = map[string]Rates{"TW": {Buy: .01}}
	p.Nodes = append(p.Nodes, Expr{ID: "baseline", Op: "constant", Value: 10}, Expr{ID: "w", Op: "div", Args: []string{"baseline", "c"}})
	p.Allocation.Exposure = "w"
	b, e := NewBook(p, true)
	if e != nil {
		t.Fatal(e)
	}
	x := bar("A", 11)
	x.Upper = 11
	y := bar("A", 12.1)
	y.Low = 12
	y.Upper = 12.1
	for _, f := range []Frame{{"2020-01-06", []Price{bar("A", 10)}}, {"2020-01-07", []Price{x}}, {"2020-01-08", []Price{y}}} {
		if e = b.Step(f, 1); e != nil {
			t.Fatal(e)
		}
	}
	l := b.Result().Ledger
	o := l[2].Orders[0]
	if !o.Intraday || l[1].Held["A"] != 0 || math.Abs(o.Change*o.Price-100*10./11) > 1e-7 || math.Abs(o.Fee-10./11) > 1e-7 {
		t.Fatal(o)
	}
}

func edgePlan() Plan {
	p := fixture()
	p.Nodes = append(p.Nodes, Expr{ID: "threshold", Op: "constant", Value: 10}, Expr{ID: "enter", Op: "gt", Args: []string{"c", "threshold"}}, Expr{ID: "leave", Op: "lt", Args: []string{"c", "threshold"}})
	p.Routes[0].Model.Engines[0].Factors[0] = Factor{"enter", "leave"}
	return p
}
func TestGapResumeNoSell(t *testing.T) {
	for _, n := range []int{1, 26} {
		b, err := NewBook(edgePlan(), true)
		if err != nil {
			t.Fatal(err)
		}
		day := func(i int) string { return time.Date(2024, 1, i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly) }
		for i := 1; i <= n+4; i++ {
			rows := []Price{bar("B", 8)}
			if i <= 2 || i > n+2 {
				price := 10.
				if i == 1 {
					price = 11
				}
				rows = append(rows, bar("A", price))
			}
			if e := b.Step(Frame{day(i), rows}, 1); e != nil {
				t.Fatal(e)
			}
			if i >= 3 && i <= n+2 {
				if _, exists := b.d.ev.quotes["A"]; exists {
					t.Fatal("ranked while missing")
				}
				for _, o := range b.deferred {
					if _, ok := o.weights["A"]; ok {
						t.Fatal("order on missing day")
					}
				}
			}
		}
		r := b.Result()
		if len(r.Gaps) != 1 || r.Gaps[0].First != day(3) || r.Gaps[0].Last != day(n+2) || r.Trades != 1 || r.Ledger[n+2].Goal["A"] != 1 || r.Ledger[n+3].Held["A"] != 10 {
			t.Fatal(n, r.Gaps, r.Trades)
		}
	}
}
func TestCloseRelock(t *testing.T) {
	for _, side := range []float64{1, -1} {
		x := bar("A", 10)
		x.Low = 9
		x.High = 11
		x.Upper = 11
		x.Lower = 9
		x.Close = 10 + side
		if (Plan{Execution: "open"}).blocked(x, side) || !(Plan{Execution: "close"}).blocked(x, side) || (Plan{Execution: "close"}).blocked(x, -side) {
			t.Fatal(side)
		}
	}
	p := fixture()
	p.Execution = "close"
	b, _ := NewBook(p, true)
	for i, x := range []Price{bar("A", 10), bar("A", 11), bar("A", 10), bar("A", 9)} {
		if i == 1 {
			x.Upper = 11
			x.Open = 10
			x.Low = 10
		}
		if i == 3 {
			x.Lower = 9
			x.Open = 10
			x.High = 10
		}
		rows := []Price{x}
		if i >= 2 {
			rows = append(rows, bar("B", 20))
		}
		if e := b.Step(Frame{time.Date(2024, 1, i+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), rows}, 1); e != nil {
			t.Fatal(e)
		}
	}
	l := b.Result().Ledger
	if l[1].Held["A"] != 0 || l[2].Held["A"] != 10 || l[3].Held["A"] != 10 {
		t.Fatal(l)
	}
}
func TestWarmupCannotTruncateState(t *testing.T) {
	for _, start := range []int{0, 1} {
		b, _ := NewBook(edgePlan(), true)
		for i := start; i <= 201; i++ {
			x := bar("A", 10)
			if i == 0 {
				x = bar("A", 11)
			}
			f := Frame{time.Date(2023, 1, i+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), []Price{x}}
			var e error
			if i == 201 {
				e = b.Step(f, 1)
			} else {
				e = b.Warm(f)
			}
			if e != nil {
				t.Fatal(e)
			}
		}
		if b.Result().Trades != 1-start {
			t.Fatal("lost early entry", start)
		}
	}
}
