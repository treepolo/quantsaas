package research

import (
	"context"
	core "quantsaas/internal/researchcore"
	"reflect"
	"testing"
)

func TestContinuousScore(t *testing.T) {
	q, b, db := sample(t)
	q.Plan["warmup"] = float64(9)
	q.Plan["end"] = "liquidate"
	q.Plan["feeRate"] = 0.003
	q.Plan["slippage"] = 0.001
	q.Plan["execution"] = "close"
	q.Plan["product"] = map[string]any{"base": 100., "floor": 0.0001, "dividend": 0.02, "drag": 0.05}
	q.Holdout = 11
	q.Window = 8
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	batch, e := s.Run(context.Background(), db, 1)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range batch.Points {
		d, e := s.Detail(x.Index)
		if e != nil {
			t.Fatal(e)
		}
		v := d.Results[0]
		if x.Error != "" || x.Start != b["a"][9].Time*1000 || v.Analysis.Holdout == nil || v.Analysis.Holdout.Train != x.Excess || v.Analysis.Holdout.Cut != x.End {
			t.Fatal(x.Error, x.Start, v.Analysis.Holdout)
		}
		p := d.Plan
		p.End = "mark"
		train, e := core.RunStudy(p, b["a"][:len(b["a"])-q.Holdout])
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(train.Points, v.Result.Points[:len(train.Points)]) || !reflect.DeepEqual(train.Events, v.Result.Events[:len(train.Events)]) {
			t.Fatal("training prefix differs")
		}
		if len(train.Events) == 0 {
			t.Fatal("no trades")
		}
		for _, ev := range train.Events {
			for _, pt := range train.Points {
				if pt.Time == ev.Time && ev.Benchmark != pt.Benchmark {
					t.Fatal("execution benchmark")
				}
			}
		}
	}
	// Include the first close fee even when a window spans the entire run.
	q.Window = len(b["a"]) - 9 - q.Holdout
	full, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	x := full.evaluate(0)[0]
	if len(x.Windows) != 1 || x.Windows[0].Drawdown != x.Drawdown {
		t.Fatal("first fee missing from drawdown")
	}
	q.MarketHash = batch.MarketHash
	b["a"][0].Volume++
	if _, e = NewStudy(q, b); e == nil {
		t.Fatal("accepted different warmup data")
	}
}
