package main

import (
	"bytes"
	"math"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
	"slices"
	"testing"
)

func exampleMatrix() sequenceStudy {
	p := matrixPlan{Key: "example", Title: "example", Idea: "check order", Scope: "prices", Prediction: "later", Falsifier: "early", Horizon: 10, Width: 2, Delays: []int{1, 2}, Leave: "0", IDs: []string{"a", "b"}}
	return sequenceStudy{p, []u.Rule{
		{ID: "a", Name: "A", Enter: "(gt c n)", Params: map[string]float64{"n": 10}},
		{ID: "b", Name: "B", Enter: "(lt c n)", Params: map[string]float64{"n": 10}},
	}}
}
func TestOrderUsesSourceValuesAndNoFuture(t *testing.T) {
	m := exampleMatrix()
	all := 0
	for j := range m.terms {
		_, rules, _, e := m.batch(j, 0).Prepare()
		if e != nil {
			t.Fatal(e)
		}
		all += len(rules)
		prog, e := u.Compile(rules, s.Fields())
		if e != nil {
			t.Fatal(e)
		}
		if j == 0 {
			continue
		}
		var w u.Workspace
		f := u.PriceFrame{Calendar: []int{0, 1, 2, 3, 4, 6, 7}, Price: map[string][]float64{"c": {10, 11, 9, 8, 10, 12, 8}}}
		e = prog.Signals(f, &w, func(k int, o u.Outputs) {
			switch k {
			case 0:
				if slices.Contains(o.Enter, 1) {
					t.Fatal("impossible same day")
				}
			case 1:
				if !slices.Equal(o.Enter, []float64{0, 0, 1, 0, 0, 0, 1}) {
					t.Fatal(o.Enter)
				}
			case 2:
				if !slices.Equal(o.Enter[:6], []float64{0, 0, 1, 1, 0, 0}) || !math.IsNaN(o.Enter[6]) {
					t.Fatal(o.Enter)
				}
			}
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	if all != 2*2*2+3 || all != m.settings() || bytes.Contains(jsonBytes(m.matrixPlan), []byte(`"Target"`)) {
		t.Fatal(all)
	}
}

func TestOrderSpecificExitIncludesBothSides(t *testing.T) {
	m := exampleMatrix()
	m.Target = "unknown"
	if m.valid() {
		t.Fatal("unlisted target")
	}
	m.Target = "a"
	m.Leave = "(lt c 8)"
	if !m.valid() || !m.enabled(0) || m.enabled(1) || m.settings() != 6 {
		t.Fatal("one complete target row required")
	}
	_, rules, _, err := m.batch(0, 0).Prepare()
	if err != nil || len(rules) != m.settings() {
		t.Fatal(len(rules), err)
	}
	for i, z := range rules {
		if z.Leave != m.Leave || (z.Params["same"] == 1) != (i%3 == 0) {
			t.Fatal(i, z)
		}
	}
}
func TestSequenceParameterGuard(t *testing.T) {
	p := exampleMatrix().matrixPlan
	if !p.valid() {
		t.Fatal("ordinary plan")
	}
	for _, ds := range [][]int{nil, {0}, {1, 1}, {5, 2}, {241}} {
		p.Delays = ds
		if p.valid() {
			t.Fatal(ds)
		}
	}
	if literal(u.Rule{Enter: "(gt mean1 n)", Params: map[string]float64{"n": .5}}) != "(gt mean1 0.5)" {
		t.Fatal("token boundary")
	}
}
