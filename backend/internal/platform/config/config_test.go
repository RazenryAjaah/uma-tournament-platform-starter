package config

import (
	"strings"
	"testing"
)

func mapLookup(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestLoadValidDefaults(t *testing.T) {
	cfg, err := Load(mapLookup(map[string]string{
		"DATABASE_URL": "postgres://uma_app:secret@postgres:5432/uma_tournament?sslmode=disable",
		"REDIS_ADDR":   "redis:6379",
	}))
	if err != nil {
		t.Fatalf("expected valid config, got error: %v", err)
	}

	if cfg.AppEnv != "development" {
		t.Fatalf("expected AppEnv=development, got %q", cfg.AppEnv)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("expected LogLevel=info, got %q", cfg.LogLevel)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("expected HTTPAddr=:8080, got %q", cfg.HTTPAddr)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:3000" {
		t.Fatalf("unexpected default CORS origins: %#v", cfg.CORSAllowedOrigins)
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	_, err := Load(mapLookup(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL is required") {
		t.Fatalf("expected DATABASE_URL error, got %v", err)
	}
}

func TestLoadRejectsInvalidDatabaseURLWithoutLeakingSecret(t *testing.T) {
	_, err := Load(mapLookup(map[string]string{
		"DATABASE_URL": "mysql://user:super-secret-value@localhost:3306/db",
	}))
	if err == nil {
		t.Fatal("expected error for non-postgres URL")
	}
	if strings.Contains(err.Error(), "super-secret-value") {
		t.Fatalf("error leaked secret: %v", err)
	}
}

func TestLoadRejectsInvalidEnvAndLogLevel(t *testing.T) {
	_, err := Load(mapLookup(map[string]string{
		"APP_ENV":      "invalid",
		"LOG_LEVEL":    "trace",
		"DATABASE_URL": "postgres://uma_app:secret@postgres:5432/uma_tournament",
	}))
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "APP_ENV") || !strings.Contains(err.Error(), "LOG_LEVEL") {
		t.Fatalf("expected APP_ENV and LOG_LEVEL errors, got %v", err)
	}
}

func TestLoadProductionRequiresRedisPasswordWhenRedisConfigured(t *testing.T) {
	_, err := Load(mapLookup(map[string]string{
		"APP_ENV":      "production",
		"DATABASE_URL": "postgres://uma_app:secret@postgres:5432/uma_tournament",
		"REDIS_ADDR":   "redis:6379",
	}))
	if err == nil || !strings.Contains(err.Error(), "REDIS_PASSWORD") {
		t.Fatalf("expected REDIS_PASSWORD validation error, got %v", err)
	}
}

func TestLoadRejectsWildcardCORSOrigin(t *testing.T) {
	_, err := Load(mapLookup(map[string]string{
		"DATABASE_URL":         "postgres://uma_app:secret@postgres:5432/uma_tournament",
		"CORS_ALLOWED_ORIGINS": "*",
	}))
	if err == nil || !strings.Contains(err.Error(), "wildcard") {
		t.Fatalf("expected wildcard CORS rejection, got %v", err)
	}
}

func TestLoadTrimsCORSTrailingSlashAndParsesProxyAndCookieOptions(t *testing.T) {
	cfg, err := Load(mapLookup(map[string]string{
		"APP_ENV":              "production",
		"DATABASE_URL":         "postgres://uma_app:secret@postgres:5432/uma_tournament",
		"CORS_ALLOWED_ORIGINS": "https://owi.example.com/ , https://admin.owi.example.com/",
		"COOKIE_SAMESITE":      "none",
		"COOKIE_DOMAIN":        ".example.com",
		"TRUST_PROXY_HEADERS":  "true",
	}))
	if err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
	if len(cfg.CORSAllowedOrigins) != 2 || cfg.CORSAllowedOrigins[0] != "https://owi.example.com" || cfg.CORSAllowedOrigins[1] != "https://admin.owi.example.com" {
		t.Fatalf("expected trimmed origins, got %#v", cfg.CORSAllowedOrigins)
	}
	if cfg.CookieSameSite != "none" || cfg.CookieDomain != ".example.com" || !cfg.TrustProxyHeaders {
		t.Fatalf("unexpected cookie/proxy options: %+v", cfg)
	}
}

func TestLoadRejectsSameSiteNoneInDevelopment(t *testing.T) {
	_, err := Load(mapLookup(map[string]string{
		"APP_ENV":         "development",
		"DATABASE_URL":    "postgres://uma_app:secret@postgres:5432/uma_tournament",
		"COOKIE_SAMESITE": "none",
	}))
	if err == nil || !strings.Contains(err.Error(), "COOKIE_SAMESITE=none") {
		t.Fatalf("expected COOKIE_SAMESITE=none error in development, got %v", err)
	}
}

func TestLoadAllowsCookieSecureOverrideForHTTPStaging(t *testing.T) {
	cfg, err := Load(mapLookup(map[string]string{
		"APP_ENV":       "production",
		"DATABASE_URL":  "postgres://uma_app:secret@postgres:5432/uma_tournament",
		"COOKIE_SECURE": "false",
	}))
	if err != nil {
		t.Fatalf("expected valid config with COOKIE_SECURE=false, got %v", err)
	}
	if cfg.CookieSecure {
		t.Fatal("expected CookieSecure=false when overridden")
	}
}
