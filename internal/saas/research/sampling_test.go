package research

import (
	"context"
	"fmt"
	"reflect"
	"testing"
)

func TestVariableWaveResume(t *testing.T) {
	q, b, db := sample(t)
	q.Axes[0].Values = nil
	q.Axes[1].Values = []any{.1, .3, .5, .8, 1.}
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	s.Budget = 512
	all, e := s.Run(context.Background(), db, 1)
	if e != nil {
		t.Fatal(e)
	}
	if all.Done != 195 {
		t.Fatal(all.Done)
	}
	for _, budget := range []int{1, 5, 10, 3, 100, 200} {
		s.Budget = budget
		part, e := s.Run(context.Background(), db, 2)
		if e != nil {
			t.Fatal(e)
		}
		for i, x := range part.Points {
			if x.Index != all.Points[i].Index || x.Excess != all.Points[i].Excess {
				t.Fatal(i, x)
			}
		}
		if part.Done == all.Done && !reflect.DeepEqual(part, all) {
			t.Fatal("full results differ")
		}
	}
}
func TestHugeGrid(t *testing.T) {
	q, b, _ := sample(t)
	model := q.Plan["models"].([]any)[0]
	q.Plan["models"] = []any{model, model, model, model, model, model, model, model, model, model, model}
	q.Axes = nil
	for i := 0; i < 11; i++ {
		q.Axes = append(q.Axes, Axis{Path: fmt.Sprintf("models.%d.engines.0.factors.0.entry.right.period", i)})
	}
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	if s.jump == nil {
		t.Fatal("grid truncated")
	}
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		_, values, e := s.Candidate(i)
		key := fmt.Sprint(values)
		if e != nil || seen[key] {
			t.Fatal(e, key)
		}
		seen[key] = true
	}
}
func TestThresholdBoundaries(t *testing.T) {
	q, b, _ := sample(t)
	f := q.Plan["models"].([]any)[0].(map[string]any)["engines"].([]any)[0].(map[string]any)["factors"].([]any)[0].(map[string]any)
	for _, mode := range []string{"entry", "exit"} {
		f[mode].(map[string]any)["right"] = map[string]any{"kind": "value", "value": 100.}
	}
	q.Axes = []Axis{{Path: "models.0.engines.0.factors.0.entry.right.value", Links: []string{"models.0.engines.0.factors.0.exit.right.value"}}}
	q.Holdout = 5
	b["a"][79].Close = 1000
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	vals := s.Axes[0].Values
	if len(vals) != 15 || vals[1] != 100. || vals[2] != 100.5 || vals[13] != 106. || vals[14].(float64) > 107 {
		t.Fatal(vals)
	}
}
