package resonance

import (
	"context"
	"math"
	"testing"
	"time"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func buildServiceTestBars(n int) []resengine.Bar {
	bars := make([]resengine.Bar, n)
	px := 100.0
	t0 := time.Date(2015, 1, 2, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		cyc := math.Sin(float64(i)*0.06)*0.012 + math.Cos(float64(i)*0.17)*0.006
		open := px * (1 + cyc*0.2)
		closePx := px * (1 + 0.0004 + cyc)
		bars[i] = resengine.Bar{
			TimeMs: t0.AddDate(0, 0, i).UnixMilli(),
			Open:   open,
			High:   math.Max(open, closePx) * 1.01,
			Low:    math.Min(open, closePx) * 0.99,
			Close:  closePx,
			Volume: 50000,
		}
		px = closePx
	}
	return bars
}

func TestAblationCacheAndIncrementalResume(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := saasstore.AutoMigrate(gdb); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	svc := &Service{db: gdb}
	ctx := context.Background()
	bars := buildServiceTestBars(420)
	spec := resengine.PresetDualEngineORSpec(true, 3.0)

	// 1. Initial run -> full_compute
	id1, st1, rb1, hash1, res1, err := svc.runOrResumeMultiEngine(ctx, 1, "SPY", 0, "1d", 0, 0, "TestRun", bars[:380], spec, nil)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if st1 != "full_compute" || rb1 != 380 || id1 == 0 {
		t.Fatalf("unexpected run 1 status: id=%d st=%s rb=%d", id1, st1, rb1)
	}

	// 2. Identical run -> cache_hit (0 recompute)
	_, st2, rb2, hash2, res2, err := svc.runOrResumeMultiEngine(ctx, 1, "SPY", 0, "1d", 0, 0, "TestRun", bars[:380], spec, nil)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if st2 != "cache_hit" || rb2 != 0 || hash2 != hash1 {
		t.Fatalf("expected cache_hit, got st=%s rb=%d", st2, rb2)
	}
	if res2.Summary.TotalReturnPct != res1.Summary.TotalReturnPct {
		t.Fatalf("cache_hit mismatch: %.2f vs %.2f", res2.Summary.TotalReturnPct, res1.Summary.TotalReturnPct)
	}

	// 3. Append 40 new bars -> incremental_resume (+40 bars, 0 drift vs full)
	_, st3, rb3, _, res3, err := svc.runOrResumeMultiEngine(ctx, 1, "SPY", 0, "1d", 0, 0, "TestRun", bars, spec, nil)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	if st3 != "incremental_resume" || rb3 != 40 {
		t.Fatalf("expected incremental_resume with 40 bars, got st=%s rb=%d", st3, rb3)
	}
	full := resengine.SimulateMultiEngine(bars, spec)
	if res3.Summary.TotalReturnPct != full.Summary.TotalReturnPct || res3.Summary.TradeCount != full.Summary.TradeCount {
		t.Fatalf("incremental resume drift: got %+v want %+v", res3.Summary, full.Summary)
	}

	// 4. Modify historical bar -> data_fingerprint mismatch -> full_compute
	modBars := make([]resengine.Bar, len(bars))
	copy(modBars, bars)
	modBars[100].Close *= 0.5
	_, st4, rb4, _, _, err := svc.runOrResumeMultiEngine(ctx, 1, "SPY", 0, "1d", 0, 0, "TestRun", modBars, spec, nil)
	if err != nil {
		t.Fatalf("run 4: %v", err)
	}
	if st4 != "full_compute" || rb4 != len(modBars) {
		t.Fatalf("expected full_compute on modified history, got st=%s rb=%d", st4, rb4)
	}

	runs, err := svc.ListAblationRuns(ctx, 1, 20)
	if err != nil || len(runs) != 1 {
		t.Fatalf("expected 1 persisted run, got len=%d err=%v", len(runs), err)
	}
}
