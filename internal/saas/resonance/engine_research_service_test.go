package resonance

import (
	"context"
	"testing"
	"time"

	"quantsaas/internal/saas/config"
	"quantsaas/internal/saas/marketdata"
	saasstore "quantsaas/internal/saas/store"
)

func TestEngineResearchAnalyzeAndCoverage(t *testing.T) {
	db, err := saasstore.NewDB(config.DatabaseConfig{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	gdb := db.DB
	if err := saasstore.AutoMigrate(gdb); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	if err := gdb.Create(&saasstore.ResearchInstrument{
		ID:                 "QQQ",
		Symbol:             "QQQ",
		DisplayName:        "QQQ",
		DataSource:         "yahoo",
		Market:             "us",
		SupportedIntervals: saasstore.JSONB(`["1d"]`),
		Enabled:            true,
	}).Error; err != nil {
		t.Fatalf("seed QQQ: %v", err)
	}
	mdSvc := marketdata.NewService(gdb, nil)
	svc := NewService(gdb, mdSvc)
	ctx := context.Background()
	const uid uint = 1

	// Seed 400 synthetic daily bars for QQQ
	start := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	klines := make([]saasstore.KLine, 0, 400)
	price := 100.0
	for i := 0; i < 400; i++ {
		if i%15 < 10 {
			price *= 1.003
		} else {
			price *= 0.996
		}
		ot := start.AddDate(0, 0, i).UnixMilli()
		klines = append(klines, saasstore.KLine{
			InstrumentID: "QQQ",
			Source:       "yahoo",
			Symbol:       "QQQ",
			Interval:     "1d",
			OpenTime:     ot,
			Open:         price,
			High:         price * 1.01,
			Low:          price * 0.99,
			Close:        price,
			Volume:       1000,
		})
	}
	if err := gdb.CreateInBatches(klines, 100).Error; err != nil {
		t.Fatalf("seed klines: %v", err)
	}

	presets := defaultCoreMultiEnginePresets()
	req := EngineResearchAnalyzeRequest{
		InstrumentID: "QQQ",
		Interval:     "1d",
		Spec:         presets[0].Spec,
		Axis1: &EngineResearchAxis{
			EngineIndex: 0,
			Field:       "slow_ma_period",
			Label:       "E1 慢線",
			Values:      []float64{60, 80, 100},
		},
		Axis2: &EngineResearchAxis{
			EngineIndex: 1,
			Field:       "slow_ma_period",
			Label:       "E2 慢線",
			Values:      []float64{150, 200},
		},
	}

	res1, err := svc.EngineResearchAnalyze(ctx, uid, req)
	if err != nil {
		t.Fatalf("EngineResearchAnalyze #1: %v", err)
	}
	if len(res1.Comparisons) != 7 {
		t.Fatalf("expected 7 comparisons (2 solo + 4 fusion + 1 buy_hold), got %d", len(res1.Comparisons))
	}
	if len(res1.HeatmapCells) != 6 {
		t.Fatalf("expected 6 heatmap cells (3x2), got %d", len(res1.HeatmapCells))
	}
	if len(res1.RelayTimeline) == 0 {
		t.Fatalf("expected non-empty relay timeline")
	}

	// Second call must hit cache for all runs
	res2, err := svc.EngineResearchAnalyze(ctx, uid, req)
	if err != nil {
		t.Fatalf("EngineResearchAnalyze #2: %v", err)
	}
	if res2.CacheHits == 0 || res2.FullComputes != 0 {
		t.Fatalf("expected 100%% cache hits on second run, got hits=%d full=%d", res2.CacheHits, res2.FullComputes)
	}

	cov, err := svc.EngineResearchCoverage(ctx, uid, 0)
	if err != nil {
		t.Fatalf("EngineResearchCoverage: %v", err)
	}
	if cov.TotalCells == 0 || cov.CompletedCells == 0 {
		t.Fatalf("expected non-zero completed coverage for QQQ, got %+v", cov)
	}
}
