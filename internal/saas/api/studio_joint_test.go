package api

import (
	"context"
	"encoding/json"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"os"
	"quantsaas/internal/saas/marketdata"
	"quantsaas/internal/saas/research"
	"quantsaas/internal/saas/store"
	"testing"
)

func TestStudioJointSnapshot(t *testing.T) {
	owner := uint(1)
	db, call := studioFixture(t, &owner)
	var q research.Request
	if err := json.Unmarshal([]byte(`{"kind":"strategy","mode":"optimize","end_time_ms":1577836799999,"instruments":["BTCUSDT"],"joint":{"period":"common","cutoff":1510000000000,"markets":{"BTCUSDT":{"fee":0.0002,"leverage":2,"dividend":0.01}}},"plan":{"behavior":{"leverage":1,"allocation":1},"models":[{"engines":[{"factors":[{"entry":{"left":{"kind":"close"},"op":">","right":{"kind":"ema","period":5}},"exit":{"left":{"kind":"close"},"op":"<","right":{"kind":"ema","period":5}}}]}]}]},"axes":[{"path":"models.0.engines.0.factors.0.entry.right.period","values":[3,25]}],"budget":2}`), &q); err != nil {
		t.Fatal(err)
	}
	var preview struct {
		Total int
		Spans map[string]research.Span
	}
	call("POST", "preview", q, 200, &preview)
	var count int64
	if err := db.Model(&store.ResearchBatch{}).Count(&count).Error; err != nil || count != 0 || preview.Total != 2 || preview.Spans["BTCUSDT"].Test == 0 {
		t.Fatal(err, preview, count)
	}
	// Independent entry and exit averages can overlap. Keep these rows
	// visible as conflicts and never give them a joint rank.
	var conflicts research.Report
	call("POST", "run", q, 200, &conflicts)
	if len(conflicts.Points) != 2 {
		t.Fatal(conflicts.Points)
	}
	for _, x := range conflicts.Points {
		if x.Outcome != "invalid" || x.Joint != nil {
			t.Fatal(x)
		}
	}
	// Save the short period while retaining the warm-up of the longer one.
	q.Axes[0].Links = []string{"models.0.engines.0.factors.0.exit.right.period"}
	var a research.Report
	call("POST", "run", q, 200, &a)
	if len(a.Points) != 2 || a.Points[0].Joint == nil || a.Points[1].Joint == nil {
		t.Fatal(a.Points)
	}
	call("POST", "products", map[string]any{"name": "聯合測試", "request": q, "index": 0, "digest": a.ID}, 201, nil)
	var products []productSnapshot
	call("GET", "products", nil, 200, &products)
	if len(products) != 1 || products[0].Warm != 25 {
		t.Fatal(products)
	}
	p := products[0]
	fixed := p.Request
	fixed.Joint.Warm = p.Warm
	fixed.Mode = "backtest"
	fixed.Axes = nil
	raw, _ := json.Marshal(p.Plan)
	fixed.Plan = nil
	if err := json.Unmarshal(raw, &fixed.Plan); err != nil {
		t.Fatal(err)
	}
	var b research.Report
	call("POST", "run", fixed, 200, &b)
	if len(b.Points) != 1 || b.Points[0].Joint == nil {
		t.Fatal(b.Points)
	}
	for _, x := range a.Points {
		if x.Index != 0 {
			continue
		}
		y := b.Points[0]
		if y.Excess != x.Excess || y.Start != x.Start || y.End != x.End || y.Drawdown != x.Drawdown || *y.Joint != *x.Joint {
			t.Fatal(x, y)
		}
		return
	}
	t.Fatal("missing saved candidate")
}

// Opt-in verification of the preview path on the native database. No
// scheduler, writes, candidate simulation or credential access.
func TestStudioJointNativePreview(t *testing.T) {
	path := os.Getenv("STUDIO_JOINT_DB")
	if path == "" {
		t.Skip("local preview")
	}
	db, err := gorm.Open(sqlite.Open("file:"+path+"?mode=ro"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sql, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sql.Close()
	var j store.ResearchJob
	if err = db.First(&j, 1).Error; err != nil {
		t.Fatal(err)
	}
	var q research.Request
	if err = json.Unmarshal(j.Input, &q); err != nil {
		t.Fatal(err)
	}
	q.Instruments = []string{"NDX", "SOX", "SP500TR", "TWII"}
	q.Start = 0
	q.End = 1796169599000
	q.Holdout = 0
	q.MarketHash = ""
	q.Joint = &research.Joint{Cutoff: 1451606399999, Period: "common"}
	h := studioHandler{db, marketdata.NewService(db, nil)}
	s, err := h.open(context.Background(), j.Owner, q, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Spans) != 4 || s.Alternate == nil || s.Spans["TWII"].Test == s.Spans["NDX"].Test || s.Spans["NDX"].Train >= s.Alternate.Spans["NDX"].Train {
		t.Fatal(s.Spans)
	}
	for k, x := range s.Spans {
		if x.End > q.Joint.Cutoff || x.Test < 1 {
			t.Fatal(k, x)
		}
	}
	t.Logf("Verified four market preview, total %d, no runs", s.Total)
}
