// Package config reads all settings from environment variables.
// Nothing secret is hardcoded; values come from .env (local) or the real environment.
package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL   string
	Port          string
	AdminEmail    string
	AdminPassword string
	// CookieSecure marks the session cookie HTTPS-only. Set COOKIE_SECURE=true
	// in production; it stays false for local http://localhost development.
	CookieSecure bool
	// TimeZone is the organisation's time zone (IANA name). "Today" for
	// rules like "the incident date can't be in the future" is taken here,
	// not in the server's UTC.
	TimeZone string
}

func Load() (Config, error) {
	// Load .env from the repo root (when run from backend/) or the current dir.
	// Missing files are fine: real environment variables still work.
	_ = godotenv.Load("../.env", ".env")

	cfg := Config{
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		Port:          getOr("PORT", "8080"),
		AdminEmail:    os.Getenv("ADMIN_EMAIL"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		CookieSecure:  os.Getenv("COOKIE_SECURE") == "true",
		TimeZone:      getOr("APP_TIMEZONE", "Asia/Kolkata"),
	}
	if cfg.DatabaseURL == "" {
		return cfg, fmt.Errorf("DATABASE_URL is not set (copy .env.example to .env)")
	}
	return cfg, nil
}

func getOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
