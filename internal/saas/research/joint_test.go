package research

import (
	"context"
	"math"
	core "quantsaas/internal/researchcore"
	"reflect"
	"testing"
)

func TestJointTraining(t *testing.T) {
	q, b, db := sample(t)
	b["b"] = append([]core.Bar{}, b["a"][10:77]...)
	q.Instruments = []string{"a", "b"}
	lev, fee, div := 2., .0002, .042
	q.Joint = &Joint{Period: "common", Cutoff: b["a"][60].Time * 1000, Markets: map[string]Market{"b": {Fee: &fee, Leverage: &lev, Dividend: &div, Benchmark: "total"}}}
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	if s.Spans["a"].Start != s.Spans["b"].Start || s.hold("a") != 19 || s.hold("b") != 16 || s.Alternate.Spans["a"].Start >= s.Spans["a"].Start {
		t.Fatal(s.Spans)
	}
	x := s.evaluate(0)
	if x[0].Joint == nil || x[0].Other.Joint == nil {
		t.Fatal(x)
	}
	d, e := s.Detail(0)
	if e != nil {
		t.Fatal(e)
	}
	if d.Results[1].Effective.FeeRate != fee || d.Results[0].Effective.FeeRate != 0 || d.Results[1].Effective.Product.Dividend != div {
		t.Fatal("market override")
	}
	for i, v := range d.Results {
		if v.Score.Excess != x[i].Excess || v.Analysis.Holdout == nil {
			t.Fatal("detail mismatch")
		}
	}
	batch, e := s.Compact(context.Background(), db, 1)
	if e != nil {
		t.Fatal(e)
	}
	page, _, e := Page(db, 1, s.ID, q.Instruments, 0, batch.Done)
	if e != nil || !reflect.DeepEqual(page[0].Joint, batch.Points[0].Joint) || page[0].Other == nil {
		t.Fatal(e, page)
	}
	b["a"][75].Close = 1
	changed, e := NewStudy(q, b)
	if e != nil || !reflect.DeepEqual(x, changed.evaluate(0)) {
		t.Fatal("test leaked", e)
	}
	q.Holdout = 2
	if _, e = NewStudy(q, b); e == nil {
		t.Fatal("two boundaries")
	}
}
func TestJointWeights(t *testing.T) {
	a := []Point{{Excess: .3, Drawdown: .4}, {Excess: -.1, Drawdown: .2}}
	m := jointMetrics(a, []float64{1, 1, 1, 1, 1})
	if math.Abs(m.Score+.02) > 1e-9 || m.Wins != .5 || math.Abs(m.Deviation-.2) > 1e-9 {
		t.Fatal(m)
	}
	a[0].Error = "failed"
	if jointMetrics(a, nil) != nil {
		t.Fatal("incomplete")
	}
}
func TestJointStructure(t *testing.T) {
	q, b, _ := sample(t)
	q.Axes = append(q.Axes, Axis{Path: "models.0.engines.0.factors.0.include", Values: []any{1, 0}})
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	if s.Total != 8 {
		t.Fatal(s.Total)
	}
	valid := 0
	for i := 0; i < s.Total; i++ {
		if s.evaluate(i)[0].Error == "" {
			valid++
		}
	}
	if valid != 6 {
		t.Fatal(valid)
	}
}

func TestJointNestedChoices(t *testing.T) {
	q, b, db := sample(t)
	q.Joint = &Joint{Period: "full"}
	q.Budget = 64
	m := q.Plan["models"].([]any)[0].(map[string]any)
	eng := m["engines"].([]any)[0].(map[string]any)
	a := eng["factors"].([]any)[0]
	eng["factors"] = []any{a, a}
	eng["entryMode"] = "or"
	eng["exitMode"] = "or"
	m["engines"] = []any{eng, eng}
	m["mode"] = "or"
	q.Plan["models"] = []any{m, m}
	q.Plan["gap"] = "flat"
	q.Plan["overlap"] = "first"
	q.Axes = []Axis{}
	for _, path := range []string{"models.0", "models.0.engines.0", "models.0.engines.0.factors.0"} {
		q.Axes = append(q.Axes, Axis{Path: path + ".include", Values: []any{1., 0.}})
	}
	q.Axes = append(q.Axes, Axis{Path: "models.0.engines.0.factors.0.entry.right.kind", Values: []any{"ema", "sma"}}, Axis{Path: "behavior.allocation", Values: []any{.5, 1.}})
	s, err := NewStudy(q, b)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Compact(context.Background(), db, 1)
	if err != nil || result.Done != 10 {
		t.Fatal(err, result.Done)
	}
	seen := map[int]bool{}
	for _, p := range result.Points {
		if seen[p.Index] {
			t.Fatal(p)
		}
		seen[p.Index] = true
		if p.Values[3] == "sma" {
			// Only the entry changes. A different exit average can overlap it.
			if p.Outcome != "invalid" || p.Joint != nil {
				t.Fatal("conflict was ranked", p)
			}
			continue
		}
		if p.Error != "" || p.Joint == nil {
			t.Fatal(p)
		}
		d, err := s.Detail(p.Index)
		if err != nil || p.Excess != d.Results[0].Score.Excess {
			t.Fatal(err, p)
		}
	}
}
