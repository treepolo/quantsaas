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
