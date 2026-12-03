package config

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/kostya19-dev/shortlink/internal/link"
)

type Config struct {
	Address       string
	DatabaseURL   string
	APIKey        string
	BaseURL       string
	MigrationsDir string
	DBMaxConns    int32
	// ExpiredRetention enables removal of links expired longer ago; zero disables it.
	ExpiredRetention time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		Address:       value("HTTP_ADDR", ":8082"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		APIKey:        os.Getenv("API_KEY"),
		BaseURL:       strings.TrimRight(value("BASE_URL", "http://localhost:8082"), "/"),
		MigrationsDir: value("MIGRATIONS_DIR", "migrations"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.APIKey) < 32 || strings.ContainsAny(cfg.APIKey, " \t\r\n") {
		return Config{}, errors.New("API_KEY must contain at least 32 bytes without whitespace")
	}
	if err := link.ValidateURL(cfg.BaseURL); err != nil {
		return Config{}, errors.New("BASE_URL must be an absolute HTTP or HTTPS URL")
	}
	maxConns, err := strconv.ParseInt(value("DB_MAX_CONNS", "16"), 10, 32)
	if err != nil || maxConns < 1 || maxConns > 100 {
		return Config{}, errors.New("DB_MAX_CONNS must be between 1 and 100")
	}
	cfg.DBMaxConns = int32(maxConns)
	if raw := os.Getenv("EXPIRED_RETENTION"); raw != "" {
		cfg.ExpiredRetention, err = time.ParseDuration(raw)
		if err != nil || cfg.ExpiredRetention < 0 {
			return Config{}, errors.New("EXPIRED_RETENTION must be a non-negative duration, for example 720h")
		}
	}
	parsed, _ := url.Parse(cfg.BaseURL)
	if parsed.Path != "" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return Config{}, errors.New("BASE_URL must not contain a path, query or fragment")
	}
	return cfg, nil
}

func value(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
