package resonance

import (
	"context"
	"math"
	"testing"

	resengine "quantsaas/internal/resonance"
	"quantsaas/internal/saas/config"
	"quantsaas/internal/saas/marketdata"
	saasstore "quantsaas/internal/saas/store"
)

func TestFactorCatalogAndBehaviorResearch(t *testing.T) {
	factors := resengine.FactorCatalog()
	if len(factors) < 20 {
		t.Fatalf("expected unified factor catalog to include all extended factors, got %d", len(factors))
	}
	behaviors := resengine.BehaviorCatalog()
	if len(behaviors) < 6 {
		t.Fatalf("expected behavior catalog entries, got %d", len(behaviors))
	}
	presets := resengine.PresetEngineConfigs()
	if len(presets) < 4 {
		t.Fatalf("expected preset configs, got %d", len(presets))
	}

	db, err := saasstore.NewDB(config.DatabaseConfig{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	gdb := db.DB
	if err := saasstore.AutoMigrate(gdb); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	instID := "TEST_BEH"
	_ = gdb.Create(&saasstore.ResearchInstrument{
		ID:                 instID,
		Symbol:             instID,
		DisplayName:        instID,
		DataSource:         "yahoo",
		Market:             "us",
		SupportedIntervals: saasstore.JSONB(`["1d"]`),
		Enabled:            true,
	}).Error
	svc := NewService(gdb, marketdata.NewService(gdb, nil))

	baseMs := int64(1700000000000)
	bars := make([]saasstore.KLine, 260)
	for i := 0; i < 260; i++ {
		px := 100.0 + float64(i)*0.25 + 8.0*math.Sin(float64(i)/9.0)
		bars[i] = saasstore.KLine{
			Source:       "yahoo",
			Symbol:       instID,
			InstrumentID: instID,
			Interval:     "1d",
			OpenTime:     baseMs + int64(i)*86400000,
			Open:         px - 0.5,
			High:         px + 1.5,
			Low:          px - 1.5,
			Close:        px,
			Volume:       1000,
		}
	}
	if err := gdb.Create(&bars).Error; err != nil {
		t.Fatalf("seed klines: %v", err)
	}

	ctx := context.Background()
	res, err := svc.BehaviorResearchAnalyze(ctx, 1, BehaviorAnalyzeRequest{
		InstrumentID: instID,
		Interval:     "1d",
		BehaviorKey:  "stop_loss_pct",
		SweepValues:  []float64{0, 5, 10},
		BaseLogic:    defaultBaselineLogicSpec(),
	})
	if err != nil {
		t.Fatalf("BehaviorResearchAnalyze failed: %v", err)
	}
	if len(res.Axes) != 1 || len(res.Axes[0].Points) != 3 {
		t.Fatalf("unexpected behavior analyze result: %+v", res)
	}

	// Verify extended oscillator + direction in MultiEngine
	extSpec := resengine.MultiEngineSpec{
		FusionMode:   resengine.FusionOR,
		Direction:    "both",
		LongLeverage: 1.0,
		StopLossPct:  8,
		FeeRate:      0.0002,
		SlippageRate: 0.0005,
		Engines: []resengine.EngineUnitSpec{
			{
				ID:            "rsi_eng",
				Name:          "RSI",
				Enabled:       true,
				RSIPeriod:     resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 14},
				RSIOversold:   resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 40},
				RSIOverbought: resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 60},
			},
		},
	}
	rBars := make([]resengine.Bar, len(bars))
	for i, b := range bars {
		rBars[i] = resengine.Bar{TimeMs: b.OpenTime, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume}
	}
	out := resengine.SimulateMultiEngine(rBars, extSpec)
	if len(out.EquityCurve) != len(rBars) {
		t.Fatalf("expected %d equity points, got %d", len(rBars), len(out.EquityCurve))
	}
}
