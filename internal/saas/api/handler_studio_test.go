package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"math"
	"net/http/httptest"
	"quantsaas/internal/saas/marketdata"
	"quantsaas/internal/saas/research"
	"quantsaas/internal/saas/store"
	"reflect"
	"testing"
	"time"
)

type studioCall func(method, path string, input any, status int, out any)

func studioFixture(t *testing.T, owner *uint) (*gorm.DB, studioCall) {
	t.Helper()
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	t.Cleanup(func() { sql.Close() })
	sql.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&store.ResearchBatch{}, &store.ResearchJob{}, &store.ResearchProduct{}, &store.ResearchInstrument{}, &store.DatasetMetadata{}, &store.KLine{}); e != nil {
		t.Fatal(e)
	}
	if e = marketdata.SeedResearchInstruments(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 180; i++ {
		x := 100 + float64(i%7)
		b := store.KLine{InstrumentID: "BTCUSDT", Source: marketdata.DataSourceBinance, Symbol: "BTCUSDT", Interval: "1d", OpenTime: 1500000000000 + int64(i)*86400000, Open: x, High: x + 1, Low: x - 1, Close: x}
		if e = db.Create(&b).Error; e != nil {
			t.Fatal(e)
		}
	}
	return db, studioClient(t, db, owner)
}

func studioClient(t *testing.T, db *gorm.DB, owner *uint) studioCall {
	r := gin.New()

	r.Use(func(c *gin.Context) { c.Set("user_id", *owner); c.Next() })
	registerResearch(r.Group("/lab/research"), db, marketdata.NewService(db, nil))
	call := func(method, path string, input any, status int, out any) {
		t.Helper()
		b, e := json.Marshal(input)
		if e != nil {
			t.Fatal(e)
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/lab/research/"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s expected %d got %d: %.200s", path, status, w.Code, w.Body.String())
		}
		if out != nil {
			if e = json.Unmarshal(w.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
	}
	return call
}

func TestStudioFlow(t *testing.T) {
	var owner uint = 1
	db, call := studioFixture(t, &owner)
	var e error
	var q research.Request
	if e = json.Unmarshal([]byte(`{"kind":"factor","mode":"research","end_time_ms":1577836799999,"instruments":["BTCUSDT"],"plan":{"behavior":{"leverage":1,"allocation":1},"models":[{"engines":[{"factors":[{"entry":{"left":{"kind":"close"},"op":">","right":{"kind":"ema","period":20}},"exit":{"left":{"kind":"close"},"op":"<","right":{"kind":"ema","period":20}}}]}]}]},"axes":[{"path":"models.0.engines.0.factors.0.entry.right.period","links":["models.0.engines.0.factors.0.exit.right.period"],"values":[]},{"path":"behavior.leverage","values":[]},{"path":"behavior.allocation","values":[]}],"budget":8}`), &q); e != nil {
		t.Fatal(e)
	}
	var run research.Report
	call("POST", "run", q, 200, &run)
	if run.Done != 8 || run.ID == "" || run.Points[0].Error != "" {
		t.Fatalf("run %+v", run.Points)
	}
	var job struct {
		ID     uint
		Status string
		Done   int
	}
	call("POST", "jobs", q, 200, &job)
	for i := 0; i < 2; i++ {
		if i == 1 {
			call("POST", fmt.Sprintf("jobs/%d/resume", job.ID), nil, 200, &job)
		}
		var jobs []struct {
			ID     uint
			Status string
			Done   int
		}
		for n := 0; n < 200; n++ {
			call("GET", "jobs", nil, 200, &jobs)
			if len(jobs) != 1 {
				t.Fatal(jobs)
			}
			if jobs[0].Status != "running" && jobs[0].Status != "queued" {
				break
			}
			time.Sleep(time.Millisecond * 10)
		}
		if jobs[0].Status != "batch_done" || jobs[0].Done != 16+i*8 {
			t.Fatal(jobs)
		}
		var result research.Report
		call("POST", "run", studioInput{Request: q, ReadOnly: true}, 200, &result)
		if result.Done != jobs[0].Done {
			t.Fatal("read unexpectedly advanced job")
		}
	}
	v := studioInput{Request: q, Index: run.Points[0].Index, Digest: run.ID}
	var point research.Detail
	call("POST", "point", v, 200, &point)
	if point.Results[0].Result.Excess != run.Points[0].Excess {
		t.Fatal("execution mismatch")
	}
	var saved store.ResearchProduct
	input := gin.H{"name": "研究成品", "request": q, "index": v.Index, "digest": run.ID}
	call("POST", "products", input, 201, &saved)
	path := fmt.Sprintf("products/%d", saved.ID)
	var list []productSnapshot
	owner = 2
	call("GET", "products", nil, 200, &list)
	if len(list) != 0 {
		t.Fatal("owner leak")
	}
	call("DELETE", path, nil, 404, nil)
	owner = 1
	call("GET", "products", nil, 200, &list)
	if len(list) != 1 || list[0].Plan.Start != point.Plan.Start {
		t.Fatal("lost snapshot")
	}
	if e = db.Model(&store.KLine{}).Where("open_time = ?", 1500000000000).Update("close", 100.5).Error; e != nil {
		t.Fatal(e)
	}
	call("POST", "point", v, 400, nil)
	call("POST", "products", input, 400, nil)
	call("DELETE", path, nil, 204, nil)
	call("GET", "products", nil, 200, &list)
	if len(list) != 0 {
		t.Fatal("still visible")
	}
	var hidden store.ResearchProduct
	if e = db.First(&hidden, saved.ID).Error; e != nil || !hidden.Hidden || len(hidden.Snapshot) == 0 {
		t.Fatal("removed snapshot", e)
	}
}

func TestStudioLedgerRoundTrip(t *testing.T) {
	owner := uint(1)
	_, call := studioFixture(t, &owner)
	var q research.Request
	err := json.Unmarshal([]byte(`{
 "kind":"model","mode":"research","end_time_ms":1577836799999,"instruments":["BTCUSDT"],
 "plan":{"capitalMode":"dynamic","handoff":"reset","conflict":"net",
 "behavior":{"leverage":1,"allocation":1},"feeRate":0.01,"slippage":0.002,
 "models":[{"mode":"or","engines":[
 {"factors":[{"entry":{"left":{"kind":"close"},"op":"<","right":{"kind":"value","value":105}},"exit":{"left":{"kind":"close"},"op":">=","right":{"kind":"value","value":105}}}]},
 {"factors":[{"entry":{"left":{"kind":"close"},"op":">=","right":{"kind":"value","value":105}},"exit":{"left":{"kind":"close"},"op":"<","right":{"kind":"value","value":105}}}]}]}],
 "sleeves":[
 {"model":0,"engine":0,"weight":1,"behavior":{"allocation":1,"leverage":1}},
 {"model":0,"engine":1,"weight":1,"behavior":{"allocation":1,"leverage":1}}]},
 "axes":[{"path":"sleeves.1.weight","values":[0.5,1]}],"budget":2
 }`), &q)
	if err != nil {
		t.Fatal(err)
	}
	var run research.Report
	call("POST", "run", q, 200, &run)
	if len(run.Points) != 2 || run.Points[1].Error != "" {
		t.Fatalf("ledger run %+v", run.Points)
	}
	chosen := run.Points[1]
	v := studioInput{Request: q, Index: chosen.Index, Digest: run.ID}
	var detail research.Detail
	call("POST", "point", v, 200, &detail)
	if len(detail.Results) != 1 || detail.ID != run.ID || detail.Results[0].Result.Excess != chosen.Excess || detail.Results[0].Result.MaxDrawdown != chosen.Drawdown {
		t.Fatal("selected point differs from run")
	}
	plan := detail.Plan
	if plan.CapitalMode != "dynamic" || plan.Handoff != "reset" || plan.Conflict != "net" || len(plan.Sleeves) != 2 || plan.Sleeves[1].Weight != chosen.Values[0] {
		t.Fatal("lost selected sleeve configuration")
	}
	for i, s := range plan.Sleeves {
		if s.Engine == nil || *s.Engine != i {
			t.Fatalf("engine binding %d %+v", i, s)
		}
	}
	r := detail.Results[0].Result
	if len(r.Ledgers) != 360 || len(r.Points) != 180 || r.Trades != 1 {
		t.Fatal("incomplete ledger", len(r.Ledgers), len(r.Points), r.Trades)
	}
	transferred := false
	cash := 100.
	for i, pt := range r.Points {
		a, b := r.Ledgers[2*i], r.Ledgers[2*i+1]
		cash += a.CashFlow + b.CashFlow
		if a.Time != pt.Time || b.Time != pt.Time || a.Sleeve != 0 || b.Sleeve != 1 || math.Abs(a.Transfer+b.Transfer) > 1e-10 || math.Abs(cash+a.Value+b.Value-pt.Equity) > 1e-9 {
			t.Fatalf("ledger mismatch at %d %+v %+v", i, a, b)
		}
		if a.Transfer < 0 {
			if a.Fee+b.Fee != 0 || b.Cost <= 0 || b.Reference <= 0 || b.Since != r.Points[0].Time {
				t.Fatalf("handoff lost at %d %+v", i, b)
			}
			transferred = true
		}
	}
	if !transferred {
		t.Fatal("no handoff")
	}
	var saved store.ResearchProduct
	call("POST", "products", gin.H{"name": "雙引擎分帳", "request": q, "index": v.Index, "digest": v.Digest}, 201, &saved)
	var list []productSnapshot
	call("GET", "products", nil, 200, &list)
	if saved.ID == 0 || len(list) != 1 || list[0].Index != chosen.Index || !reflect.DeepEqual(list[0].Plan, plan) || !reflect.DeepEqual(list[0].Request, q) {
		t.Fatal("saved ledger configuration differs")
	}
	var replay research.Detail
	call("POST", "point", studioInput{Request: list[0].Request, Index: list[0].Index, Digest: run.ID}, 200, &replay)
	if !reflect.DeepEqual(detail, replay) {
		t.Fatal("reloaded ledger, orders, analysis or account path differs")
	}
}

func TestStudioLifecycle(t *testing.T) {
	owner := uint(1)
	db, call := studioFixture(t, &owner)
	var e error
	var q research.Request
	if e = json.Unmarshal([]byte(`{"kind":"factor","mode":"research","end_time_ms":1577836799999,"instruments":["BTCUSDT"],"plan":{"behavior":{"leverage":1,"allocation":1},"models":[{"engines":[{"factors":[{"entry":{"left":{"kind":"close"},"op":">","right":{"kind":"ema","period":20}},"exit":{"left":{"kind":"close"},"op":"<","right":{"kind":"ema","period":20}}}]}]}]},"axes":[{"path":"models.0.engines.0.factors.0.entry.right.period","links":["models.0.engines.0.factors.0.exit.right.period"],"values":[]},{"path":"behavior.leverage","values":[]},{"path":"behavior.allocation","values":[]}],"budget":8}`), &q); e != nil {
		t.Fatal(e)
	}

	q.Budget = 3
	var job struct {
		ID                     uint
		Status                 string
		Done, Target, Restarts int
		Digest                 string
	}
	call("POST", "jobs?policy=continuous&target=23", q, 200, &job)
	id := job.ID
	path := fmt.Sprintf("jobs/%d", id)
	call("POST", "jobs?policy=continuous&target=23", q, 200, &job)
	if job.ID != id {
		t.Fatal("duplicate")
	}
	wait := func(status string, done int) {
		t.Helper()
		for n := 0; n < 500; n++ {
			call("GET", path, nil, 200, &job)
			if job.Status != "queued" && job.Status != "running" {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if job.Status != status || job.Done != done {
			t.Fatalf("job %+v", job)
		}
	}
	wait("budget", 23)
	var page struct {
		Next   int
		Points []research.Point
	}
	call("GET", path+"/results?until=23", nil, 200, &page)
	if page.Next != 23 || len(page.Points) != 23 || page.Points[0].Analysis != nil {
		t.Fatal("page", page.Next)
	}
	call("GET", path+"/results?cursor=1", nil, 400, nil)
	owner = 2
	call("GET", path+"/results", nil, 404, nil)
	owner = 1
	// Recreate the durable state left after losing a server between commits.
	if err := db.Model(&store.ResearchJob{}).Where("id=?", id).Updates(map[string]any{"status": "running", "target": 29}).Error; err != nil {
		t.Fatal(err)
	}
	bad := store.ResearchJob{Owner: owner, Digest: "invalid", Input: []byte("{}"), Status: "queued", Policy: "continuous", Total: 1, Target: 1}
	if e = db.Create(&bad).Error; e != nil {
		t.Fatal(e)
	}
	// Read status through the restarted service and its new queue.
	call = studioClient(t, db, &owner)
	wait("budget", 29)
	if e = db.First(&bad, bad.ID).Error; e != nil || bad.Status != "failed" {
		t.Fatal("queue failed to isolate job", e, bad.Status)
	}
	if job.Restarts != 1 {
		t.Fatal("restart")
	}
	call("POST", path+"/resume?policy=continuous", nil, 200, &job)
	call("POST", path+"/pause", nil, 200, &job)
	if job.Status != "paused" {
		t.Fatal(job)
	}
	stopped := job.Done
	call("POST", path+"/resume?policy=continuous&target="+fmt.Sprint(stopped+3), nil, 200, &job)
	wait("budget", stopped+3)
}
