package config

import (
	"errors"
	"net/url"
	"os"
	"strings"

	"github.com/kostya19-dev/shortlink/internal/link"
)

type Config struct {
	Address       string
	DatabaseURL   string
	APIKey        string
	BaseURL       string
	MigrationsDir string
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
