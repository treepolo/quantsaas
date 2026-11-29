package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDriverAndOptionalRedis(t *testing.T) {
	cfg := Default()
	cfg.Database.DSN = "data/quantsaas.db"
	cfg.JWT.Secret = "test-secret"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid sqlite config without redis, got: %v", err)
	}
	if got := cfg.Database.ResolveDriver(); got != "sqlite" {
		t.Fatalf("ResolveDriver = %q, want sqlite", got)
	}
	if cfg.Redis.Enabled() {
		t.Fatalf("expected redis disabled by default")
	}

	cfg.Database.DSN = "host=localhost user=quantsaas dbname=quantsaas"
	if got := cfg.Database.ResolveDriver(); got != "postgres" {
		t.Fatalf("ResolveDriver = %q, want postgres", got)
	}

	cfg.Redis.Addr = "127.0.0.1:6379"
	if !cfg.Redis.Enabled() {
		t.Fatalf("expected redis enabled when addr is set")
	}
	cfg.Redis.Addr = "disabled"
	if cfg.Redis.Enabled() {
		t.Fatalf("expected redis disabled when addr=disabled")
	}
}

func TestLoadNativeConfigWithEnvSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "native-unit-test-secret")
	nativePath := filepath.Join("..", "..", "..", "config.native.yaml")
	if _, err := os.Stat(nativePath); err != nil {
		t.Skipf("config.native.yaml not found at %s", nativePath)
	}
	cfg, err := Load(nativePath)
	if err != nil {
		t.Fatalf("Load(config.native.yaml) failed: %v", err)
	}
	if cfg.Database.ResolveDriver() != "sqlite" {
		t.Fatalf("driver = %q, want sqlite", cfg.Database.ResolveDriver())
	}
	if cfg.Redis.Enabled() {
		t.Fatalf("expected redis disabled in native config")
	}
}
