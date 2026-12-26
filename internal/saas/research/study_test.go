package research

import (
	"context"
	"encoding/json"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	core "quantsaas/internal/researchcore"
	"quantsaas/internal/saas/store"
	"reflect"
	"testing"
)

func sample(t *testing.T) (Request, map[string][]core.Bar, *gorm.DB) {
	t.Helper()
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	sql.SetMaxOpenConns(1)
	t.Cleanup(func() { sql.Close() })
	if e = db.AutoMigrate(&store.ResearchBatch{}); e != nil {
		t.Fatal(e)
	}
	var q Request
	if e = json.Unmarshal([]byte(`{"kind":"factor","mode":"research","instruments":["a"],"plan":{"behavior":{"leverage":1,"allocation":1},"models":[{"engines":[{"factors":[{"entry":{"left":{"kind":"close"},"op":">","right":{"kind":"ema","period":3}},"exit":{"left":{"kind":"close"},"op":"<","right":{"kind":"ema","period":3}}}]}]}]},"axes":[{"path":"models.0.engines.0.factors.0.entry.right.period","links":["models.0.engines.0.factors.0.exit.right.period"],"values":[2,3,4,4]},{"path":"behavior.allocation","values":[0.5,1]}],"budget":2}`), &q); e != nil {
		t.Fatal(e)
	}
	b := map[string][]core.Bar{}
	for i := 0; i < 80; i++ {
		x := 100 + float64(i%7)
		b["a"] = append(b["a"], core.Bar{Time: 1600000000 + int64(i)*86400, Open: x, High: x + 1, Low: x - 1, Close: x})
	}
	return q, b, db
}
func TestResumeAndInputs(t *testing.T) {
	q, b, db := sample(t)
	ctx := context.Background()
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	one, e := s.Run(ctx, db, 1)
	if e != nil || one.Done != 2 || one.Total != 6 {
		t.Fatalf("%v %+v", e, one)
	}
	q.Budget = 99
	fresh, e := NewStudy(q, b)
	if e != nil || fresh.ID != s.ID {
		t.Fatal("budget changed input fingerprint")
	}
	resumed, e := fresh.Run(ctx, db, 1)
	if e != nil {
		t.Fatal(e)
	}
	full, e := fresh.Run(ctx, db, 2)
	if e != nil || !reflect.DeepEqual(full, resumed) {
		t.Fatal("restart differs", e)
	}
	seen := map[int]bool{}
	for _, x := range full.Points {
		if seen[x.Index] || x.Error != "" {
			t.Fatal(x)
		}
		seen[x.Index] = true
		detail, e := fresh.Detail(x.Index)
		if e != nil {
			t.Fatal(e)
		}
		f := detail.Plan.Models[0].Engines[0].Factors[0]
		if f.Entry.Right.Period != f.Exit.Right.Period || detail.Results[0].Result.Excess != x.Excess {
			t.Fatal("link or detail mismatch")
		}
	}
	if len(seen) != 6 {
		t.Fatal(seen)
	}
	b["a"][9].Close += 0.1
	changed, e := NewStudy(q, b)
	if e != nil || changed.ID == fresh.ID {
		t.Fatal("same length data change invisible")
	}
	aborted, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = changed.Run(aborted, db, 1); e == nil {
		t.Fatal("cancelled run committed")
	}
}
func TestHoldout(t *testing.T) {
	q, b, _ := sample(t)
	q.Holdout = 10
	q.Window = 20
	for _, independent := range []bool{true, false} {
		q.Independent = independent
		s, e := NewStudy(q, b)
		if e != nil {
			t.Fatal(e)
		}
		before := s.evaluate(1)
		if before[0].Error != "" || len(before[0].Windows) != 4 {
			t.Fatal(before)
		}
		b["a"][79].Close += 0.25
		if !reflect.DeepEqual(before, s.evaluate(1)) {
			t.Fatal("holdout leak")
		}
	}
}
func TestFrontier(t *testing.T) {
	p := []Point{{Excess: .1, Drawdown: .1}, {Excess: .1, Drawdown: .2}, {Excess: .2, Drawdown: .2}, {Excess: .2, Drawdown: .2}, {Excess: .5, Error: "rejected"}, {Excess: -.1, Instrument: "b"}}
	frontier(p)
	for i, b := range []bool{true, false, true, true, false, true} {
		if p[i].Pareto != b {
			t.Fatal(p)
		}
	}
}
func TestInvalidAxis(t *testing.T) {
	q, b, _ := sample(t)
	for _, path := range []string{"start", "models.2.mode", "models.0.missing", "models.0.engines.0.factors.0.exit.right.period"} {
		q.Axes[1].Path = path
		if _, e := NewStudy(q, b); e == nil {
			t.Fatal(path)
		}
	}
}

func TestAtomicBackground(t *testing.T) {
	q, b, db := sample(t)
	s, e := NewStudy(q, b)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	_, e = s.Background(ctx, db, 1, Execution{Target: 6, Progress: func(tx *gorm.DB, d, f int) error {
		if d > 2 {
			return context.Canceled
		}
		return nil
	}})
	if e == nil {
		t.Fatal("missing commit failure")
	}
	if d, e := CachedCount(db, 1, s.ID, 1); e != nil || d != 2 {
		t.Fatal(d, e)
	}
	if e := db.Model(&store.ResearchBatch{}).Where("owner=?", 1).Update("summary", nil).Error; e != nil {
		t.Fatal(e)
	}
	r, e := s.Background(ctx, db, 1, Execution{Target: 6, Progress: func(*gorm.DB, int, int) error { return nil }})
	if e != nil || r.Done != 6 || len(r.Points) != 0 {
		t.Fatal(r, e)
	}
	points, next, e := Page(db, 1, s.ID, q.Instruments, 0, 6)
	if e != nil || next != 6 || len(points) != 6 {
		t.Fatal(next, e)
	}
	s.Budget = 6
	direct, e := s.Run(ctx, db, 2)
	if e != nil {
		t.Fatal(e)
	}
	for i, p := range points {
		if p.Index != direct.Points[i].Index || p.Excess != direct.Points[i].Excess {
			t.Fatal(i)
		}
	}
	zero := Point{}
	classify(&zero)
	if zero.Outcome != "zero" || zero.Error != "" {
		t.Fatal(zero)
	}
	if p := s.safeEvaluate(-1)[0]; p.Outcome != "invalid" {
		t.Fatal(p)
	}
	broken := *s
	broken.Holdout = 999
	if p := broken.safeEvaluate(0)[0]; p.Outcome != "failed" {
		t.Fatal(p)
	}
}
