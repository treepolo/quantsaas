package api

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	feed "quantsaas/internal/saas/universefeed"
	"testing"
)

func TestContestLock(t *testing.T) {
	for _, d := range []string{"2021-01-01", "2023-06-01", "2025-12-31"} {
		if !sealedSpec(universeSpec{Role: "train", Start: d, End: d}) || !sealedSpec(universeSpec{Start: "2012-01-01", End: "2020-12-31", Benchmark: map[string]float64{d: 1}}) || !sealedFetch(feed.Request{Date: d}) {
			t.Fatal(d)
		}
	}
	if !sealedManifest(feed.Manifest{Parts: []feed.Partition{{Year: 2021}}}) || !sealed("2020-12-31", "2026-01-01") || sealed("2012-01-01", "2020-12-31") || sealed("2026-01-01", "2026-02-01") {
		t.Fatal("boundaries")
	}
	g := gin.New()
	g.Use(contestLab)
	for _, p := range []string{"/backtests", "/lab/event-study/analyze", "/market-data/charts/bars", "/lab/universe/capabilities"} {
		g.GET("/api/v1"+p, func(c *gin.Context) { c.Status(200) })
	}
	for url, code := range map[string]int{"/backtests": 403, "/lab/event-study/analyze": 403, "/market-data/charts/bars": 403, "/market-data/charts/bars?start_time_ms=1&end_time_ms=1609459200000": 403, "/market-data/charts/bars?start_time_ms=1&end_time_ms=1609459199999": 200, "/lab/universe/capabilities": 200} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1"+url, nil))
		if w.Code != code {
			t.Fatal(url, w.Code)
		}
	}
}
