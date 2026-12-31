package api

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	feed "quantsaas/internal/saas/universefeed"
	"testing"
	"time"
)

func TestContestLock(t *testing.T) {
	for _, d := range []string{"2021-01-01", "2023-06-01", "2025-12-31", "2026-01-01", "2099-12-31"} {
		if !sealedSpec(universeSpec{Role: "train", Start: d, End: d}) || !sealedSpec(universeSpec{Start: "2012-01-01", End: "2020-12-31", Benchmark: map[string]float64{d: 1}}) || !sealedFetch(feed.Request{Date: d}) {
			t.Fatal(d)
		}
	}
	if !sealedManifest(feed.Manifest{Parts: []feed.Partition{{Year: 2021}}}) || !sealed("2020-12-31", "2026-01-01") || sealed("2012-01-01", "2020-12-31") || !sealed("2026-01-01", "2026-02-01") {
		t.Fatal("boundaries")
	}
	g := gin.New()
	g.Use(contestLab)
	if !sealedMS(1767225600000, 1767225600001) || !sealedManifest(feed.Manifest{Parts: []feed.Partition{{Year: 2026}}}) || !sealedManifest(feed.Manifest{Request: feed.Request{Date: "2026-02-01"}}) {
		t.Fatal("future data")
	}
	q := &universeQueue{}
	q.schedule(g.Group("/api/v1/lab/universe"))
	q.enqueueDaily(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) // nil DB: must never submit
	for _, path := range []string{"/lab/control-analysis/tasks/:id/cancel", "/other/cancel", "/lab/universe/other/cancel"} {
		g.POST("/api/v1"+path, func(c *gin.Context) {
			c.JSON(200, gin.H{"status": "completed", "latest_snapshot": gin.H{"performance": 123}, "id": 9})
		})
	}
	for _, url := range []string{"/lab/control-analysis/tasks/1/cancel", "/other/cancel", "/lab/universe/other/cancel", "/lab/universe/daily"} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1"+url, nil))
		if url == "/lab/control-analysis/tasks/1/cancel" {
			if w.Code != 200 || w.Body.String() != "{\"status\":\"completed\"}" {
				t.Fatal("cancel response", w.Code, w.Body.String())
			}
		} else if w.Code != 403 {
			t.Fatal(url, w.Code)
		}
	}
	for _, p := range []string{"/backtests", "/lab/event-study/analyze", "/market-data/charts/bars", "/lab/universe/capabilities"} {
		g.GET("/api/v1"+p, func(c *gin.Context) { c.Status(200) })
	}
	for url, code := range map[string]int{"/lab/universe/daily": 403, "/market-data/charts/bars?start_time_ms=1767225600000&end_time_ms=1767225600001": 403, "/backtests": 403, "/lab/event-study/analyze": 403, "/market-data/charts/bars": 403, "/market-data/charts/bars?start_time_ms=1&end_time_ms=1609459200000": 403, "/market-data/charts/bars?start_time_ms=1&end_time_ms=1609459199999": 200, "/lab/universe/capabilities": 200} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1"+url, nil))
		if w.Code != code {
			t.Fatal(url, w.Code)
		}
	}
}
