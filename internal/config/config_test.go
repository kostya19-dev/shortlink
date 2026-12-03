package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("API_KEY", strings.Repeat("a", 32))
	t.Setenv("BASE_URL", "https://short.example/")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("MIGRATIONS_DIR", "migrations")
	cfg, err := Load()
	if err != nil || cfg.BaseURL != "https://short.example" || cfg.Address != ":9090" || cfg.DBMaxConns != 16 {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
	for _, test := range []struct{ name, value string }{
		{"DATABASE_URL", ""}, {"API_KEY", "short"}, {"API_KEY", strings.Repeat("a", 32) + " "},
		{"BASE_URL", "/relative"}, {"BASE_URL", "https://example.com/path"},
		{"BASE_URL", "https://example.com?x=1"}, {"BASE_URL", "https://example.com#fragment"},
		{"BASE_URL", "https://example.com:99999"},
		{"DB_MAX_CONNS", "0"}, {"DB_MAX_CONNS", "101"}, {"DB_MAX_CONNS", "many"},
		{"EXPIRED_RETENTION", "-1h"}, {"EXPIRED_RETENTION", "month"},
	} {
		t.Run(test.name+test.value, func(t *testing.T) {
			t.Setenv(test.name, test.value)
			if _, err := Load(); err == nil {
				t.Fatal("expected invalid configuration")
			}
		})
	}
}

func TestLoadPoolSize(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("API_KEY", strings.Repeat("a", 32))
	t.Setenv("DB_MAX_CONNS", "40")
	t.Setenv("EXPIRED_RETENTION", "720h")
	cfg, err := Load()
	if err != nil || cfg.DBMaxConns != 40 || cfg.ExpiredRetention != 720*time.Hour {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
}
