package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	AppRoleSaaS = "saas"
	AppRoleLab  = "lab"
	AppRoleDev  = "dev"
)

type Config struct {
	AppRole  string         `yaml:"app_role"`
	Database DatabaseConfig `yaml:"database"`
	Redis    RedisConfig    `yaml:"redis"`
	Compute  ComputeConfig  `yaml:"compute"`
	JWT      JWTConfig      `yaml:"jwt"`
	Server   ServerConfig   `yaml:"server"`
}

type DatabaseConfig struct {
	Driver       string `yaml:"driver"`
	DSN          string `yaml:"dsn"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
	MaxOpenConns int    `yaml:"max_open_conns"`
}

func (c DatabaseConfig) ResolveDriver() string {
	driver := strings.ToLower(strings.TrimSpace(c.Driver))
	if driver == "sqlite" || driver == "sqlite3" {
		return "sqlite"
	}
	if driver == "postgres" || driver == "postgresql" {
		return "postgres"
	}
	dsn := strings.ToLower(strings.TrimSpace(c.DSN))
	if dsn == ":memory:" ||
		strings.HasPrefix(dsn, "sqlite://") ||
		strings.HasPrefix(dsn, "file:") ||
		strings.HasSuffix(dsn, ".db") ||
		strings.HasSuffix(dsn, ".sqlite") ||
		strings.HasSuffix(dsn, ".sqlite3") {
		return "sqlite"
	}
	return "postgres"
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

func (c RedisConfig) Enabled() bool {
	addr := strings.ToLower(strings.TrimSpace(c.Addr))
	return addr != "" && addr != "none" && addr != "disabled" && addr != "off"
}

type ComputeConfig struct {
	Workers          int `yaml:"workers"`
	SoftItemLimit    int `yaml:"soft_item_limit"`
	HardItemLimit    int `yaml:"hard_item_limit"`
	LeaseSeconds     int `yaml:"lease_seconds"`
	PollMilliseconds int `yaml:"poll_milliseconds"`
}

type JWTConfig struct {
	Secret     string `yaml:"secret"`
	Issuer     string `yaml:"issuer"`
	TTLMinutes int    `yaml:"ttl_minutes"`
}

type ServerConfig struct {
	Addr                string `yaml:"addr"`
	ReadTimeoutSeconds  int    `yaml:"read_timeout_seconds"`
	WriteTimeoutSeconds int    `yaml:"write_timeout_seconds"`
}

func Default() Config {
	return Config{
		AppRole: AppRoleDev,
		Database: DatabaseConfig{
			Driver:       "auto",
			MaxIdleConns: 5,
			MaxOpenConns: 25,
		},
		Redis: RedisConfig{
			Addr: "",
			DB:   0,
		},
		Compute: ComputeConfig{
			Workers:          4,
			SoftItemLimit:    1000,
			HardItemLimit:    300000,
			LeaseSeconds:     60,
			PollMilliseconds: 250,
		},
		JWT: JWTConfig{
			Issuer:     "quantsaas",
			TTLMinutes: 1440,
		},
		Server: ServerConfig{
			Addr:                ":8080",
			ReadTimeoutSeconds:  15,
			WriteTimeoutSeconds: 600,
		},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()

	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("read config file: %w", err)
		}
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return Config{}, fmt.Errorf("parse config file: %w", err)
		}
	}

	applyEnv(&cfg)
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	switch c.AppRole {
	case AppRoleSaaS, AppRoleLab, AppRoleDev:
	default:
		return fmt.Errorf("invalid app_role %q", c.AppRole)
	}

	switch strings.ToLower(strings.TrimSpace(c.Database.Driver)) {
	case "", "auto", "postgres", "postgresql", "sqlite", "sqlite3":
	default:
		return fmt.Errorf("invalid database.driver %q", c.Database.Driver)
	}

	if strings.TrimSpace(c.Database.DSN) == "" {
		return errors.New("database.dsn is required; set DATABASE_DSN")
	}
	if strings.TrimSpace(c.JWT.Secret) == "" {
		return errors.New("jwt.secret is required; set JWT_SECRET")
	}
	if c.JWT.TTLMinutes <= 0 {
		return errors.New("jwt.ttl_minutes must be positive")
	}
	if c.Compute.Workers < 1 || c.Compute.Workers > 64 {
		return errors.New("compute.workers must be between 1 and 64")
	}
	if c.Compute.SoftItemLimit < 1 || c.Compute.HardItemLimit < c.Compute.SoftItemLimit {
		return errors.New("compute item limits must be positive and hard_item_limit must not be smaller than soft_item_limit")
	}
	if c.Compute.LeaseSeconds < 5 || c.Compute.PollMilliseconds < 10 {
		return errors.New("compute lease_seconds and poll_milliseconds are too small")
	}
	if strings.TrimSpace(c.Server.Addr) == "" {
		return errors.New("server.addr is required")
	}
	if c.Server.ReadTimeoutSeconds <= 0 || c.Server.WriteTimeoutSeconds <= 0 {
		return errors.New("server read/write timeouts must be positive")
	}
	return nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("APP_ROLE"); v != "" {
		cfg.AppRole = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("DATABASE_DRIVER"); v != "" {
		cfg.Database.Driver = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("DATABASE_DSN"); v != "" {
		cfg.Database.DSN = v
	}
	if v, ok := os.LookupEnv("REDIS_ADDR"); ok {
		cfg.Redis.Addr = strings.TrimSpace(v)
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("REDIS_DISABLED")), "true") {
		cfg.Redis.Addr = ""
	}
	if v := os.Getenv("REDIS_PASSWORD"); v != "" {
		cfg.Redis.Password = v
	}
	if v := os.Getenv("REDIS_DB"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			cfg.Redis.DB = parsed
		}
	}
	if v := os.Getenv("COMPUTE_WORKERS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			cfg.Compute.Workers = parsed
		}
	}
	if v := os.Getenv("COMPUTE_SOFT_ITEM_LIMIT"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			cfg.Compute.SoftItemLimit = parsed
		}
	}
	if v := os.Getenv("COMPUTE_HARD_ITEM_LIMIT"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			cfg.Compute.HardItemLimit = parsed
		}
	}
	if v := os.Getenv("COMPUTE_LEASE_SECONDS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			cfg.Compute.LeaseSeconds = parsed
		}
	}
	if v := os.Getenv("COMPUTE_POLL_MILLISECONDS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			cfg.Compute.PollMilliseconds = parsed
		}
	}
	if v := os.Getenv("JWT_SECRET"); v != "" {
		cfg.JWT.Secret = v
	}
	if v := os.Getenv("SERVER_ADDR"); v != "" {
		cfg.Server.Addr = v
	}
	if v := os.Getenv("SERVER_READ_TIMEOUT_SECONDS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			cfg.Server.ReadTimeoutSeconds = parsed
		}
	}
	if v := os.Getenv("SERVER_WRITE_TIMEOUT_SECONDS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			cfg.Server.WriteTimeoutSeconds = parsed
		}
	}
}
