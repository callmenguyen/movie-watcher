package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME", "REDIS_HOST", "APP_PORT"} {
		t.Setenv(k, "")
	}
	cfg := Load()
	if cfg.DBPort != "5432" || cfg.AppPort != "8080" || cfg.RedisAddr != "localhost:6379" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadFromEnvAndDSN(t *testing.T) {
	t.Setenv("DB_HOST", "postgres")
	t.Setenv("DB_PORT", "6543")
	t.Setenv("DB_USER", "u")
	t.Setenv("DB_PASSWORD", "p")
	t.Setenv("DB_NAME", "d")
	t.Setenv("REDIS_HOST", "redis:6379")
	t.Setenv("APP_PORT", "9000")

	cfg := Load()
	want := "host=postgres port=6543 user=u password=p dbname=d sslmode=disable"
	if got := cfg.PostgresDSN(); got != want {
		t.Fatalf("DSN = %q, want %q", got, want)
	}
	if cfg.RedisAddr != "redis:6379" || cfg.AppPort != "9000" {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
}
