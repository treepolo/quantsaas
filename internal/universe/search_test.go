package universe

import (
	"encoding/json"
	"testing"
)

func TestSearchSpace(t *testing.T) {
	for _, method := range []string{"full", "random", "uniform", "adaptive", "region", "custom"} {
		s := Search{Method: method, Axes: []Axis{{"Plan.Allocation.Limit", []json.RawMessage{[]byte("1"), []byte("2"), []byte("3")}}, {"Plan.Cost", []json.RawMessage{[]byte("0"), []byte("0.01")}}}, Budget: 6, Custom: []int{3, 5, 1, 0, 2, 4}}
		ex, e := NewExplorer(Trial{Plan: fixture()}, s)
		if e != nil {
			t.Fatal(e)
		}
		seen := map[int]bool{}
		for i := 0; i < ex.Count; i++ {
			n := ex.Next(i)
			var trial Trial
			_, e = ex.Resolve(n, &trial)
			if e != nil || seen[n] || trial.Plan.Allocation.Limit != n%3+1 {
				t.Fatal(method, n, e)
			}
			seen[n] = true
			ex.Observe(n, float64(n))
		}
		if len(seen) != 6 {
			t.Fatal(method)
		}
	}
}
