package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"net/http/httptest"
	"quantsaas/internal/saas/marketdata"
	"quantsaas/internal/saas/research"
	"quantsaas/internal/saas/store"
	"testing"
	"time"
)

func TestStudioFlow(t *testing.T) {
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := db.DB()
	defer sql.Close()
	sql.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&store.ResearchBatch{}, &store.ResearchJob{}, &store.ResearchProduct{}, &store.ResearchInstrument{}, &store.KLine{}); e != nil {
		t.Fatal(e)
	}
	if e = marketdata.SeedResearchInstruments(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 180; i++ {
		x := 100 + float64(i%7)
		b := store.KLine{InstrumentID: "BTCUSDT", Source: marketdata.DataSourceBinance, Symbol: "BTCUSDT", Interval: "1d", OpenTime: 1600000000000 + int64(i)*86400000, Open: x, High: x + 1, Low: x - 1, Close: x}
		if e = db.Create(&b).Error; e != nil {
			t.Fatal(e)
		}
	}
	r := gin.New()
	var owner uint = 1
	r.Use(func(c *gin.Context) { c.Set("user_id", owner); c.Next() })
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
	var q research.Request
	if e = json.Unmarshal([]byte(`{"kind":"factor","mode":"research","instruments":["BTCUSDT"],"plan":{"behavior":{"leverage":1,"allocation":1},"models":[{"engines":[{"factors":[{"entry":{"left":{"kind":"close"},"op":">","right":{"kind":"ema","period":20}},"exit":{"left":{"kind":"close"},"op":"<","right":{"kind":"ema","period":20}}}]}]}]},"axes":[{"path":"models.0.engines.0.factors.0.entry.right.period","links":["models.0.engines.0.factors.0.exit.right.period"],"values":[]},{"path":"behavior.leverage","values":[]},{"path":"behavior.allocation","values":[]}],"budget":8}`), &q); e != nil {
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
			if jobs[0].Status != "running" {
				break
			}
			time.Sleep(time.Millisecond * 10)
		}
		if jobs[0].Status != "paused" || jobs[0].Done != 16+i*8 {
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
	if e = db.Model(&store.KLine{}).Where("open_time = ?", 1600000000000).Update("close", 100.5).Error; e != nil {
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
