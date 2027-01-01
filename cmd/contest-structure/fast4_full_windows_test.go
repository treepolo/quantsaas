//go:build stage4capacity

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	f "quantsaas/internal/universe/twbatch"
)

// A completion receipt contains only work counters, never account values.
type receipt4 struct {
	Source                      string
	Lanes, Days, Stocks, Quotes int
	Visits                      []uint8
}

func receiptPath4(id string) string {
	assert(s.Code.MatchString(id), "missing run id")
	return filepath.Join(".cache", "fast4", id, "coverage.json")
}

func verifyCoverage4(meta input4, path string) {
	data, err := os.ReadFile(path)
	must(err)
	var result receipt4
	must(json.Unmarshal(data, &result))
	assert(result.Source == os.Getenv("QS_TIMING_HASH") && result.Lanes == f.Lanes && result.Days == dates4 &&
		result.Stocks == r.Stocks && result.Quotes == r.Quoted, "unexpected workload")
	assert(len(result.Visits) == baseIn4*baseOut4, "wrong number of entry-exit cells")
	uses := make([]int, len(result.Visits))
	originals := 0
	for _, entry := range meta.EnterMap {
		for _, exit := range meta.LeaveMap {
			assert(entry >= 0 && entry < baseIn4 && exit >= 0 && exit < baseOut4, "invalid mapping")
			uses[entry*baseOut4+exit]++
			originals++
		}
	}
	for i, n := range uses {
		assert(n > 0 && result.Visits[i] == 1, "unmapped, unvisited or duplicate cell")
	}
	accounts := len(uses) * result.Lanes
	fmt.Printf("source_pairs=%d unique_pairs=%d lanes=%d accounts=%d account_days=%d coverage_sha256=%s\n",
		originals, len(uses), result.Lanes, accounts, accounts*result.Days, r.Hash(data))
}

func TestSpeed4Full(t *testing.T) {
	defer protect()()
	start := time.Now()
	p := openFast4()
	workers := workersFast4()
	out := p.masks(interval4(allIn4, 2*baseOut4))
	result := receipt4{Source: os.Getenv("QS_TIMING_HASH"), Lanes: f.Lanes, Days: dates4, Stocks: r.Stocks, Quotes: p.meta.Quoted,
		Visits: make([]uint8, baseIn4*baseOut4)}
	var compute time.Duration
	const chunk = 64
	for lo := 0; lo < baseIn4; lo += chunk {
		hi := min(baseIn4, lo+chunk)
		entry := p.masks(interval4(lo, hi-lo))
		t0 := time.Now()
		p.dispatch(workers, entry, out, 0, false, result.Visits[lo*baseOut4:hi*baseOut4])
		compute += time.Since(t0)
	}
	t0 := time.Now()
	path := receiptPath4(os.Getenv("QS_TIMING_RUN"))
	writeNew(path, jsonBytes(result))
	verifyCoverage4(p.meta, path)
	fmt.Printf("compute_s=%.3f verify_s=%.4f total_full_s=%.3f\n", compute.Seconds(), time.Since(t0).Seconds(), time.Since(start).Seconds())
}

// Recheck an existing run without a new simulation. Reconstruct the source
// role map from #3 instead of trusting the preparation step's counts.
func TestSpeed4Verify(t *testing.T) {
	defer protect()()
	o, l, a := timedInput()
	meta := loadMeta4(o, l)
	var original input4
	rolePlan4(l, a, &original)
	assert(meta.EnterMap == original.EnterMap && meta.LeaveMap == original.LeaveMap &&
		[baseOut4]int(meta.Age[:baseOut4]) == [baseOut4]int(original.Age[:baseOut4]) && meta.Probes == original.Probes, "role lineage changed")
	for w := 0; w < words4; w++ {
		tile4("tape", w, tileCells4*wordsPerSlot4, meta.Prices[w])
		tile4("input", w, (allIn4+2*allOut4)*dates4, meta.Signals[w])
	}
	verifyCoverage4(meta, receiptPath4(os.Getenv("QS_TIMING_PROOF")))
}
