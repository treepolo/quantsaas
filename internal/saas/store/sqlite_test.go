package store

import (
	"context"
	"path/filepath"
	"testing"

	"quantsaas/internal/saas/config"
)

func TestNewDBSQLiteAutoMigrateAndOptionalRedis(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "quantsaas.db")
	db, err := NewDB(config.DatabaseConfig{
		Driver: "auto",
		DSN:    dbPath,
	})
	if err != nil {
		t.Fatalf("NewDB sqlite failed: %v", err)
	}
	sqlDB, err := db.DB.DB()
	if err != nil {
		t.Fatalf("unwrap sql db: %v", err)
	}
	defer sqlDB.Close()

	// Verify idempotent second AutoMigrate on SQLite
	if err := AutoMigrate(db.DB); err != nil {
		t.Fatalf("second AutoMigrate failed: %v", err)
	}

	user := User{Email: "native@example.com", PasswordHash: "hash"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user failed: %v", err)
	}

	redisClient, err := NewRedis(context.Background(), config.RedisConfig{Addr: ""})
	if err != nil {
		t.Fatalf("optional redis failed: %v", err)
	}
	if redisClient != nil {
		t.Fatalf("expected nil redis client when disabled")
	}
	if err := redisClient.Set(context.Background(), "k", "v", 0); err != nil {
		t.Fatalf("nil redis Set should be no-op, got: %v", err)
	}
	if err := redisClient.Close(); err != nil {
		t.Fatalf("nil redis Close should be no-op, got: %v", err)
	}
}
