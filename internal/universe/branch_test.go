package universe

import (
	"encoding/json"
	"math"
	"testing"
)

func TestConditionalBranches(t *testing.T) {
	s := Search{Method: "full", Branches: [][]Axis{{{Path: "Plan.Allocation.Schedule", Values: []json.RawMessage{[]byte(`"weekly"`)}}}, {{Path: "Plan.Allocation.Schedule", Values: []json.RawMessage{[]byte(`"event"`)}}, {Path: "Plan.Allocation.Event", Values: []json.RawMessage{[]byte(`"one"`), []byte(`"zero"`)}}}}}
	for _, method := range []string{"full", "adaptive", "random", "uniform", "region", "custom"} {
		s.Method = method
		s.Budget = 3
		s.Custom = []int{2, 1, 0}
		x, e := NewExplorer(Trial{Plan: fixture()}, s)
		if e != nil || x.Count != 3 {
			t.Fatal(method, e)
		}
		seen := map[int]bool{}
		for i := 0; i < x.Count; i++ {
			id := x.Next(i)
			var got Trial
			params, e := x.Resolve(id, &got)
			if e != nil || seen[id] || id == 0 && len(params) != 1 || id == 2 && got.Plan.Allocation.Event != "zero" {
				t.Fatal(method, id, e, params)
			}
			seen[id] = true
			x.Observe(id, float64(i))
		}
	}
}
func TestReverseEvidence(t *testing.T) {
	nodes := []Expr{{ID: "c", Op: "close"}, {ID: "k", Op: "constant", Value: 6}, {ID: "in", Op: "lt", Args: []string{"c", "k"}}, {ID: "out", Op: "gt", Args: []string{"c", "k"}}}
	f := []Frame{{"2020-12-30", []Price{bar("X", 10)}}, {"2020-12-31", []Price{bar("X", 5)}}, {"2021-01-04", []Price{bar("X", 7)}}, {"2021-01-05", []Price{bar("X", 10)}}}
	s := EventSpec{Trigger: "in", Exit: "out", Kind: "reversal", Direction: "up", Horizon: 2, Lookback: 1, Inspect: []string{"c"}}
	scan, e := NewEventScan(nodes, s)
	if e != nil {
		t.Fatal(e)
	}
	scan.Detail = true
	if scan.Add(f[:2]) != nil || scan.Add(f[2:]) != nil {
		t.Fatal("stream")
	}
	r, _ := scan.Result()
	if r.Hits != 1 || r.Cases[0].Capture == nil || math.Abs(*r.Cases[0].Capture-.6) > 1e-10 || r.Cases[0].Path[0].Indicators["c"] != 5 || r.Cases[0].ExecutionDay != "2021-01-04" {
		t.Fatal(r)
	}
}
