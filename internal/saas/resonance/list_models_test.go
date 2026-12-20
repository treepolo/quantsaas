package resonance

import (
	"context"
	"testing"

	"quantsaas/internal/saas/config"
	"quantsaas/internal/saas/store"
)

func TestListModelsScansNullAndNumericSourceTaskID(t *testing.T) {
	db, err := store.NewDB(config.DatabaseConfig{
		Driver: "sqlite",
		DSN:    ":memory:",
	})
	if err != nil {
		t.Fatalf("NewDB failed: %v", err)
	}
	if err := store.AutoMigrate(db.DB); err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}

	// Simulate rows written both with explicit NULL and numeric source_task_id,
	// matching the SQLite column types after cleaning empty-string text values.
	if err := db.Exec(`
		INSERT INTO resonance_saved_models (
			id, created_at, updated_at, owner_user_id, name, notes, tags,
			source_task_id, instrument_id, version_id, symbol_label, interval,
			params_json, summary_json, markets_json, roles_json,
			calmar_ratio, total_return_pct, max_drawdown_pct, trade_count, asset_target
		) VALUES
		(1, '2026-11-30 11:27:39.4812128+08:00', '2026-12-02 09:59:35', 1, 'Model A', '', '', 79, 'SOX', 0, '^SOX', '1d', '{}', '{}', '', '["terminal","ingredient"]', 0.55, 100.0, -20.0, 21, 'stock'),
		(34, '2026-12-08 02:16:58.7364428+08:00', '2026-12-08 02:27:45.8119366+08:00', 1, 'R1-BullAlpha', '', '', NULL, 'TX_DAY', 0, 'TX', '1d', '{}', '{}', '', '["ingredient"]', 0.39, 3011.78, -34.51, 224, 'futures')
	`).Error; err != nil {
		t.Fatalf("seed rows failed: %v", err)
	}

	svc := NewService(db.DB, nil)
	items, err := svc.ListModels(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 models, got %d", len(items))
	}
	if items[0].AssetTarget != "futures" || items[1].SourceTaskID == nil || *items[1].SourceTaskID != 79 {
		t.Fatalf("unexpected decoded models: %+v", items)
	}
}
