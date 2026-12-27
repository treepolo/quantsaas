package universe

import (
	"math"
	"reflect"
	"testing"
)

func TestSettlementAndCosts(t *testing.T) {
	p := fixture()
	p.TopN = 1
	p.FXCost = .01
	p.Lots = map[string]int{"TW": 3}
	var ref Report
	for pass := 0; pass < 2; pass++ {
		b, _ := NewBook(p, true)
		for i, d := range []string{"2021-01-01", "2021-02-01", "2021-03-01", "2021-04-01"} {
			x := bar("A", 10)
			x.Foreign = true
			if i == 1 {
				x.NoBuy = true
			}
			if i == 3 {
				value := 12.
				x.Settlement = &value
			}
			y := bar("B", 100)
			y.ObserveOnly = true
			bars := []Price{x, y}
			if pass == 1 {
				bars[0], bars[1] = bars[1], bars[0]
			}
			if err := b.Step(Frame{d, bars}, 1); err != nil {
				t.Fatal(err)
			}
		}
		r := b.Result()
		if r.Trades != 1 || math.Abs(r.Equity-117.1) > 1e-9 || r.Stats.FXFees != .9 || r.Ledger[1].Orders[0].Reason != "交易受限" || math.Abs(r.Stats.Winners[0].Profit-17.1) > 1e-9 {
			t.Fatal(r)
		}
		if pass == 1 && !reflect.DeepEqual(ref, r) {
			t.Fatal("order dependence")
		}
		ref = r
	}
}
func TestSetDependencies(t *testing.T) {
	nodes := []Expr{{ID: "c", Op: "close"}, {ID: "v", Op: "constant", Value: 12}, {ID: "pick", Op: "gt", Args: []string{"c", "v"}}, {ID: "pool", Op: "avg", Args: []string{"c"}, Filter: "pick"}, {ID: "other", Op: "avg", Args: []string{"c"}, ExcludeSelf: true}}
	e, err := compile(nodes)
	if err != nil {
		t.Fatal(err)
	}
	x := bar("B", 20)
	x.Last = "2020-01-02"
	v := e.next(Frame{"2020-01-02", []Price{bar("A", 10), x}})
	if v["other"]["B"] != 10 || v["pool"]["A"] != 20 {
		t.Fatal(v)
	}
	if v = e.next(Frame{"2020-01-03", []Price{bar("A", 8)}}); len(v["pool"]) != 0 {
		t.Fatal(v)
	}
	nodes[2].Filter = "pool"
	if _, err = compile(nodes); err == nil {
		t.Fatal("cycle")
	}
}
