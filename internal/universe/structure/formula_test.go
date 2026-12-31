package structure

import (
	"math"
	"slices"
	"testing"
)

func TestWindowAndPrefix(t *testing.T) {
	xs := []float64{4, 6, 2, 2, 9, absent, 4, 5, 6, 3}
	d := []int{0, 1, 2, 3, 5, 6, 7, 8, 9, 10}
	fields := map[string]bool{"c": true}
	rules := []Rule{}
	for _, a := range []string{"avg", "hi", "lo", "ema", "sum", "sd", "slope", "highage", "lowage", "wma", "pos", "rsi", "roc", "lag"} {
		rules = append(rules, Rule{Enter: "(" + a + " p c)", Leave: "(and (lt c 5) (not 0))", Params: map[string]float64{"p": 3}, Horizon: 1})
	}
	p, e := Compile(rules, fields)
	if e != nil {
		t.Fatal(e)
	}
	ev := func(a []float64) [][]float64 {
		res := [][]float64{}
		e := p.Signals(PriceFrame{d[:len(a)], map[string][]float64{"c": a}}, &Workspace{}, func(j int, o Outputs) { res = append(res, slices.Clone(o.Enter)) })
		if e != nil {
			t.Fatal(e)
		}
		return res
	}
	y := ev(xs)
	for j, a := range []float64{14. / 3, 6, 3, 4, 14, math.Sqrt(14.) / 3, -1, 1, 0, 26. / 6, 1. / 3, 40, -.25, 4} {
		if v := y[j][9]; math.IsNaN(v) || math.Abs(v-a) > 1e-9 {
			t.Fatal(j, v, a)
		}
	}
	for end := 1; end < len(xs); end++ {
		z := ev(xs[:end])
		for j, v := range z {
			for k, x := range v {
				if y[j][k] != x && !(math.IsNaN(y[j][k]) && math.IsNaN(x)) {
					t.Fatal(j, k, "lookahead")
				}
			}
		}
	}
}
func TestSequence(t *testing.T) {
	f := PriceFrame{[]int{0, 1, 2, 4, 5, 6}, map[string][]float64{"x": {0, 1, 0, 1, 0, 0}}}
	checks := map[string][]float64{"(since 2 x)": {absent, absent, 1, absent, absent, 1}, "(recent 2 x)": {absent, 1, 1, absent, 1, 0}, "(age 2 x)": {absent, 0, 1, absent, 1, absent}, "(when 2 x 7)": {absent, 7, 7, absent, 7, absent}, "(cross x 0)": {absent, 1, 0, absent, 0, 0}, "(under x 0)": {absent, 0, 1, absent, 1, 0}, "(if x 2 (div x 0))": {absent, 2, absent, 2, absent, absent}}
	for expr, want := range checks {
		p, e := Compile([]Rule{{Enter: expr, Leave: "0", Horizon: 1}}, map[string]bool{"x": true})
		if e != nil {
			t.Fatal(e)
		}
		e = p.Signals(f, &Workspace{}, func(_ int, s Outputs) {
			for j, v := range s.Enter {
				if want[j] != v && !(math.IsNaN(want[j]) && math.IsNaN(v)) {
					t.Fatal(expr, j, v, want[j])
				}
			}
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	for _, expr := range []string{"(lag -1 x)", "(lag 0 x)", "(lag 241 x)", "role", "volume", "(cross x 0))", "NaN", "(add x)", "(gt x future)", "(when x 1 1)"} {
		if _, e := Compile([]Rule{{Enter: expr, Leave: "0", Horizon: 1}}, map[string]bool{"x": true}); e == nil {
			t.Fatal(expr)
		}
	}
}
