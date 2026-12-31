package api

import (
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	feed "quantsaas/internal/saas/universefeed"
	"strconv"
	"strings"
	"time"
)

const lockFirst = "2021-01-01"
const lockLast = "2025-12-31"

var errSealed = errors.New("驗收二已上鎖：禁止讀取 2021–2025 行情或無法確認期間的研究")

func sealed(first, last string) bool { return first <= lockLast && last >= lockFirst }
func sealedMS(a, b int64) bool       { return a <= 0 || b < a || a < 1767225600000 && b >= 1609459200000 }
func refuse(c *gin.Context)          { c.AbortWithStatusJSON(403, gin.H{"error": errSealed.Error()}) }

// Legacy handlers with no enforceable bound can load arbitrary histories
// or previously computed results. Only expose verified paths while sealed.
func contestLab(c *gin.Context) {
	p := strings.TrimPrefix(c.FullPath(), "/api/v1")
	if strings.HasPrefix(p, "/lab/universe/") && !strings.Contains(p, "/legacy/") {
		return
	}
	switch p {
	case "/lab/research/preview", "/lab/research/run", "/lab/research/point", "/lab/research/contributions", "/lab/research/jobs", "/lab/research/jobs/:id", "/lab/research/jobs/:id/results", "/lab/research/jobs/:id/resume", "/lab/research/jobs/:id/pause",
		"/market-data/instruments", "/market-data/charts/sources", "/market-data/recomposition/sources", "/lab/resonance/default-params", "/lab/resonance/default-search-config", "/lab/resonance/factors/catalog":
		return
	case "/market-data/charts/bars", "/market-data/recomposition/source-bars":
		a, _ := strconv.ParseInt(c.Query("start_time_ms"), 10, 64)
		b, _ := strconv.ParseInt(c.Query("end_time_ms"), 10, 64)
		if !sealedMS(a, b) {
			return
		}
	}
	if strings.HasSuffix(p, "/cancel") {
		return
	}
	refuse(c)
}
func sealedJob(raw []byte) bool {
	var j struct {
		End int64 `json:"end_time_ms"`
	}
	return json.Unmarshal(raw, &j) != nil || j.End <= 0 || j.End >= 1609459200000
}
func sealedManifest(m feed.Manifest) bool {
	for _, p := range m.Parts {
		if p.Year >= 2021 && p.Year <= 2025 {
			return true
		}
	}
	return m.Corporate != nil && sealedCorporate(*m.Corporate)
}
func sealedCorporate(a feed.Corporate) bool {
	if sealed(a.First, a.Last) {
		return true
	}
	for _, v := range a.Events {
		if sealed(v.Day, v.Day) || sealed(v.OfficialDay, v.OfficialDay) {
			return true
		}
	}
	return false
}
func sealedSpec(s universeSpec) bool {
	if sealed(s.Start, s.End) {
		return true
	}
	for d := range s.Benchmark {
		if sealed(d, d) {
			return true
		}
	}
	for d := range s.Actions {
		if sealed(d, d) {
			return true
		}
	}
	for k, m := range s.References {
		if sealed(k, k) {
			return true
		}
		for d := range m {
			if sealed(d, d) {
				return true
			}
		}
	}
	for _, a := range s.Corporate {
		if sealedCorporate(a) {
			return true
		}
	}
	return false
}
func sealedFetch(r feed.Request) bool { return sealed(r.Date, max(r.Date, r.End)) }
func actionTime(last string) time.Time {
	now := time.Now()
	if last < lockFirst {
		return time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return now
}
