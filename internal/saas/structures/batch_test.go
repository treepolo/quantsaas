package structures

import (
	u "quantsaas/internal/universe/structure"
	"testing"
)

func TestBatch(t *testing.T) {
	a := u.Rule{ID: "a", Name: "a", Family: "test", Idea: "example", Prediction: "example", Falsifier: "none", Parent: "example", Scope: "training", Enter: "(gt c v)", Leave: "(lt c 8)", Params: map[string]float64{"v": 5}, Horizon: 5, Variants: []u.Change{{Name: "new", Set: map[string]float64{"v": 4}}}}
	b := Batch{Round: "test", Label: "b", Parent: "1", Notes: "n", Rules: []u.Rule{a}}
	v, x, p, e := b.Prepare()
	if e != nil || len(x) != 2 || v.Metadata.Coverage.Tests != 2 || x[1].Params["v"] != 4 || x[0].Params["v"] != 5 {
		t.Fatal("batch settings", e)
	}
	p[1].Stocks = 11
	if v.Items[0].Nearby[0].Stocks != 11 || v.Items[0].Result.Stocks != 0 {
		t.Fatal("scatter")
	}
	b.Rules = append(b.Rules, a)
	if _, _, _, e := b.Prepare(); e == nil {
		t.Fatal("duplicate")
	}
	for _, key := range []string{"..", "x/../y", "d:", "CON.", "a.b", "a#", "/", "/source"} {
		if Code.MatchString(key) {
			t.Fatal("path")
		}
	}
	for _, forbidden := range []string{"volume", "swing", "future", "pause", "next", "order", "shares", "signal", "peak", "year", "industry", "inventory", "risk2021"} {
		a.Enter = forbidden
		a.Params = nil
		if _, err := u.Compile([]u.Rule{a}, Fields()); err == nil {
			t.Fatal("label leakage", forbidden)
		}
	}
}
