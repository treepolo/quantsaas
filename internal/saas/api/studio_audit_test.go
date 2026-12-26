package api

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"net/http/httptest"
	"os"
	core "quantsaas/internal/researchcore"
	"quantsaas/internal/saas/marketdata"
	"quantsaas/internal/saas/research"
	"quantsaas/internal/saas/store"
	"reflect"
	"testing"
	"time"
)

// Local, opt-in replay. No migrations, user credentials or persisted output.
func TestStudioAudit(t *testing.T) {
	path := os.Getenv("STUDIO_AUDIT_DB")
	if path == "" {
		t.Skip("local audit")
	}
	db, e := gorm.Open(sqlite.Open("file:"+path+"?mode=ro"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	defer sql.Close()
	h := studioHandler{db, marketdata.NewService(db, nil)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/", nil)
	for _, id := range []int{50, 1, 2, 9, 3, 4} {
		var j store.ResearchJob
		if e = db.First(&j, id).Error; e != nil {
			t.Fatal(e)
		}
		c.Set("user_id", j.Owner)
		var q research.Request
		if e = json.Unmarshal(j.Input, &q); e != nil {
			t.Fatal(e)
		}
		s, e := h.load(c, q, j.Digest)
		if e != nil {
			t.Fatalf("job %d %v", id, e)
		}
		s.Budget = -1
		batch, e := s.Run(c.Request.Context(), db, j.Owner)
		if e != nil {
			t.Fatal(e)
		}
		var products []store.ResearchProduct
		if e = db.Where("owner=? AND digest=?", j.Owner, j.Digest).Find(&products).Error; e != nil {
			t.Fatal(e)
		}
		targets := map[int]*core.Plan{}
		for _, p := range products {
			var snap productSnapshot
			if e = json.Unmarshal(p.Snapshot, &snap); e != nil {
				t.Fatal(e)
			}
			targets[snap.Index] = &snap.Plan
		}
		if id == 3 || id == 4 {
			targets[15] = nil
			targets[31] = nil
		}
		if len(targets) == 0 {
			t.Fatal(id)
		}
		for _, x := range batch.Points {
			plan, ok := targets[x.Index]
			if !ok {
				continue
			}
			delete(targets, x.Index)
			d, e := s.Detail(x.Index)
			if e != nil {
				t.Fatal(e)
			}
			if plan != nil && !reflect.DeepEqual(*plan, d.Plan) {
				t.Fatal("snapshot mismatch", id)
			}
			bars := s.Bars[x.Instrument]
			train, e := core.Run(d.Plan, bars[:len(bars)-q.Holdout])
			if e != nil {
				t.Fatal(e)
			}
			if x.Excess != train.Excess || x.Drawdown != train.MaxDrawdown || x.Annual != train.Annual || x.Trades != train.Trades || x.Wealth != train.Points[len(train.Points)-1].Equity {
				t.Fatal("stored score mismatch", id)
			}
			logResult := func(tag string, d research.Detail) {
				v := d.Results[0]
				r := v.Result
				dates := func(i int) string { return time.Unix(r.Points[i].Time, 0).UTC().Format("2006-01-02") }
				t.Logf("%s %d/%d %s %s %s N=%d events=%d full %.6f annual %.6f bench %.6f fold %+v", tag, id, x.Index+1, dates(0), dates(len(r.Points)-1-q.Holdout), dates(len(r.Points)-1), len(r.Points), len(r.Events), r.Excess, r.Annual, r.Benchmark, v.Analysis.Holdout)
			}
			logResult("stored", d)
			current, e := h.load(c, q, "")
			if e != nil {
				t.Fatal(e)
			}
			now, e := current.Detail(x.Index)
			if e != nil {
				t.Fatal(e)
			}
			if current.ID == s.ID {
				t.Fatal("expected historical fixture")
			}
			if id == 50 {
				t.Logf("market %s", current.MarketHash)
			}
			if !s.Historical || current.Historical {
				t.Fatal("invalid version isolation")
			}
			logResult("current", now)
			v := now.Results[0]
			if v.Score.Start != v.Result.Points[0].Time*1000 || v.Score.End != v.Result.Points[len(v.Result.Points)-1-q.Holdout].Time*1000 {
				t.Fatal("score period mismatch")
			}
			if q.Holdout > 0 && (v.Analysis.Holdout == nil || v.Analysis.Holdout.Train != v.Score.Excess) {
				t.Fatal("score mismatch")
			}
			fixed := q
			fixed.MarketHash = current.MarketHash
			fixed.Axes = nil
			fixed.MaxDrawdown = nil
			raw, _ := json.Marshal(now.Plan)
			fixed.Plan = nil
			if e = json.Unmarshal(raw, &fixed.Plan); e != nil {
				t.Fatal(e)
			}
			for _, mode := range []string{"research", "optimize", "backtest"} {
				fixed.Mode = mode
				other, e := h.load(c, fixed, "")
				if e != nil {
					t.Fatal(e)
				}
				replay, e := other.Detail(0)
				if e != nil {
					t.Fatal(e)
				}
				for i := range replay.Results {
					// A fixed request has no search coordinates.
					replay.Results[i].Score.Index = now.Results[i].Score.Index
					replay.Results[i].Score.Values = now.Results[i].Score.Values
				}
				if !reflect.DeepEqual(now.Results, replay.Results) {
					t.Fatalf("job %d mode %s mismatch", id, mode)
				}
			}
		}
		if len(targets) > 0 {
			t.Fatal("missing points", id)
		}
	}
}
