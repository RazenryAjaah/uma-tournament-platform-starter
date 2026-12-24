package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

// MidtransConfig holds server-side Midtrans Snap & Core API settings.
// ServerKey and SignatureSecretKey are backend-only secrets and must never be logged or sent to browsers.
type MidtransConfig struct {
	Enabled                    bool
	Env                        string // "sandbox" | "production"
	ServerKey                  string
	ClientKey                  string
	SignatureSecretKey         string
	SignatureSecretKeyPrevious string
	FinishURL                  string
}

// DiscordConfig holds lightweight Discord Announcer Bot (disgoorg/disgo) & Discord OAuth2 (golang.org/x/oauth2) settings.
// BotToken and OAuthClientSecret are backend-only secrets and must never be logged or exposed to browsers.
type DiscordConfig struct {
	BotEnabled       bool
	BotToken         string
	DefaultChannelID string
	GuildID          string // Optional guild ID for instant guild-scoped slash command sync
	PublicBaseURL    string // e.g. http://localhost:3000 (links embedded in Discord announcements)
	ServerInviteURL  string // Public Discord community invite URL for Top Bar (e.g. https://discord.gg/...)
	ServerName       string // Display label for Discord community button (default: "Join Discord")

	OAuthEnabled      bool
	OAuthClientID     string
	OAuthClientSecret string
	OAuthRedirectURL  string
	OAuthFrontendURL  string
}

// Config holds validated runtime configuration for the API server.
type Config struct {
	AppEnv             string
	LogLevel           string
	HTTPAddr           string
	DatabaseURL        string
	RedisAddr          string
	RedisPassword      string
	CORSAllowedOrigins []string
	CookieSecure       bool   // defaults to true in staging/production; can be overridden via COOKIE_SECURE
	CookieSameSite     string // "lax" (default) | "none" | "strict"
	CookieDomain       string // optional, e.g. ".example.com"; empty = host-only
	TrustProxyHeaders  bool   // true behind trusted reverse proxy (Dokploy / Traefik)
	Midtrans           MidtransConfig
	Discord            DiscordConfig
	ReadHeaderTimeout  time.Duration
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	ShutdownTimeout    time.Duration
}

// LoadFromEnv loads and validates Config from process environment variables.
func LoadFromEnv() (Config, error) {
	return Load(os.Getenv)
}

// Load reads and validates Config using the provided lookup function.
func Load(lookup func(string) string) (Config, error) {
	appEnv := strings.ToLower(strings.TrimSpace(lookup("APP_ENV")))
	if appEnv == "" {
		appEnv = "development"
	}

	logLevel := strings.ToLower(strings.TrimSpace(lookup("LOG_LEVEL")))
	if logLevel == "" {
		logLevel = "info"
	}

	httpAddr := strings.TrimSpace(lookup("HTTP_ADDR"))
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	rawOrigins := strings.TrimSpace(lookup("CORS_ALLOWED_ORIGINS"))
	var origins []string
	if rawOrigins != "" {
		for _, part := range strings.Split(rawOrigins, ",") {
			origin := strings.TrimRight(strings.TrimSpace(part), "/")
			if origin != "" {
				origins = append(origins, origin)
			}
		}
	} else if appEnv == "development" || appEnv == "test" {
		origins = []string{"http://localhost:3000"}
	}

	cookieSecure := appEnv == "production" || appEnv == "staging"
	cookieSecureRaw := strings.ToLower(strings.TrimSpace(lookup("COOKIE_SECURE")))
	switch cookieSecureRaw {
	case "true", "1":
		cookieSecure = true
	case "false", "0":
		cookieSecure = false
	}

	cookieSameSite := strings.ToLower(strings.TrimSpace(lookup("COOKIE_SAMESITE")))
	if cookieSameSite == "" {
		cookieSameSite = "lax"
	}
	cookieDomain := strings.TrimSpace(lookup("COOKIE_DOMAIN"))
	trustProxyRaw := strings.ToLower(strings.TrimSpace(lookup("TRUST_PROXY_HEADERS")))
	trustProxyHeaders := trustProxyRaw == "true" || trustProxyRaw == "1"

	mtEnv := strings.ToLower(strings.TrimSpace(lookup("MIDTRANS_ENV")))
	if mtEnv == "" {
		mtEnv = "sandbox"
	}
	mtServerKey := strings.TrimSpace(lookup("MIDTRANS_SERVER_KEY"))
	mtClientKey := strings.TrimSpace(lookup("MIDTRANS_CLIENT_KEY"))
	mtSigSecret := strings.TrimSpace(lookup("MIDTRANS_SIGNATURE_SECRET_KEY"))
	mtSigPrev := strings.TrimSpace(lookup("MIDTRANS_SIGNATURE_SECRET_KEY_PREVIOUS"))
	mtEnabledRaw := strings.ToLower(strings.TrimSpace(lookup("MIDTRANS_ENABLED")))
	mtEnabled := mtEnabledRaw == "true" || mtEnabledRaw == "1" || (mtEnabledRaw == "" && mtServerKey != "" && mtClientKey != "")

	dcBotToken := strings.TrimSpace(lookup("DISCORD_BOT_TOKEN"))
	dcBotEnabledRaw := strings.ToLower(strings.TrimSpace(lookup("DISCORD_BOT_ENABLED")))
	dcBotEnabled := dcBotEnabledRaw == "true" || dcBotEnabledRaw == "1"
	dcPublicURL := strings.TrimRight(strings.TrimSpace(lookup("DISCORD_PUBLIC_BASE_URL")), "/")
	if dcPublicURL == "" {
		dcPublicURL = "http://localhost:3000"
	}

	dcOAuthID := strings.TrimSpace(lookup("DISCORD_OAUTH_CLIENT_ID"))
	dcOAuthSecret := strings.TrimSpace(lookup("DISCORD_OAUTH_CLIENT_SECRET"))
	dcOAuthEnabledRaw := strings.ToLower(strings.TrimSpace(lookup("DISCORD_OAUTH_ENABLED")))
	dcOAuthEnabled := dcOAuthEnabledRaw == "true" || dcOAuthEnabledRaw == "1" || (dcOAuthEnabledRaw == "" && dcOAuthID != "" && dcOAuthSecret != "")
	dcOAuthRedirect := strings.TrimSpace(lookup("DISCORD_OAUTH_REDIRECT_URL"))
	if dcOAuthRedirect == "" {
		dcOAuthRedirect = "http://localhost:8080/api/v1/auth/discord/callback"
	}
	dcOAuthFrontend := strings.TrimRight(strings.TrimSpace(lookup("DISCORD_OAUTH_FRONTEND_URL")), "/")
	if dcOAuthFrontend == "" {
		dcOAuthFrontend = dcPublicURL
	}

	dcServerInvite := strings.TrimSpace(lookup("DISCORD_SERVER_INVITE_URL"))
	dcServerName := strings.TrimSpace(lookup("DISCORD_SERVER_NAME"))
	if dcServerName == "" {
		dcServerName = "Discord Server"
	}

	cfg := Config{
		AppEnv:             appEnv,
		LogLevel:           logLevel,
		HTTPAddr:           httpAddr,
		DatabaseURL:        strings.TrimSpace(lookup("DATABASE_URL")),
		RedisAddr:          strings.TrimSpace(lookup("REDIS_ADDR")),
		RedisPassword:      lookup("REDIS_PASSWORD"),
		CORSAllowedOrigins: origins,
		CookieSecure:       cookieSecure,
		CookieSameSite:     cookieSameSite,
		CookieDomain:       cookieDomain,
		TrustProxyHeaders:  trustProxyHeaders,
		Midtrans: MidtransConfig{
			Enabled:                    mtEnabled,
			Env:                        mtEnv,
			ServerKey:                  mtServerKey,
			ClientKey:                  mtClientKey,
			SignatureSecretKey:         mtSigSecret,
			SignatureSecretKeyPrevious: mtSigPrev,
			FinishURL:                  strings.TrimSpace(lookup("MIDTRANS_FINISH_URL")),
		},
		Discord: DiscordConfig{
			BotEnabled:        dcBotEnabled,
			BotToken:          dcBotToken,
			DefaultChannelID:  strings.TrimSpace(lookup("DISCORD_DEFAULT_CHANNEL_ID")),
			GuildID:           strings.TrimSpace(lookup("DISCORD_GUILD_ID")),
			PublicBaseURL:     dcPublicURL,
			ServerInviteURL:   dcServerInvite,
			ServerName:        dcServerName,
			OAuthEnabled:      dcOAuthEnabled,
			OAuthClientID:     dcOAuthID,
			OAuthClientSecret: dcOAuthSecret,
			OAuthRedirectURL:  dcOAuthRedirect,
			OAuthFrontendURL:  dcOAuthFrontend,
		},
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ShutdownTimeout:   10 * time.Second,
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Validate checks configuration invariants without exposing secret values in errors.
func (c Config) Validate() error {
	var errs []error

	switch c.AppEnv {
	case "development", "test", "staging", "production":
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be one of development, test, staging, production (got %q)", c.AppEnv))
	}

	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error (got %q)", c.LogLevel))
	}

	if c.HTTPAddr == "" {
		errs = append(errs, errors.New("HTTP_ADDR must not be empty"))
	}

	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	} else {
		parsed, err := url.Parse(c.DatabaseURL)
		if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Host == "" {
			errs = append(errs, errors.New("DATABASE_URL must be a valid postgres:// or postgresql:// URL"))
		}
	}

	if c.RedisAddr != "" && (c.AppEnv == "staging" || c.AppEnv == "production") && strings.TrimSpace(c.RedisPassword) == "" {
		errs = append(errs, errors.New("REDIS_PASSWORD is required when REDIS_ADDR is configured in staging/production"))
	}

	for _, origin := range c.CORSAllowedOrigins {
		if origin == "*" {
			errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS must not contain wildcard '*'"))
			continue
		}
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			errs = append(errs, fmt.Errorf("CORS_ALLOWED_ORIGINS contains invalid origin %q", origin))
		}
	}

	switch c.CookieSameSite {
	case "", "lax", "strict":
	case "none":
		if !c.CookieSecure {
			errs = append(errs, errors.New("COOKIE_SAMESITE=none requires COOKIE_SECURE=true (HTTPS)"))
		}
	default:
		errs = append(errs, fmt.Errorf("COOKIE_SAMESITE must be one of lax, none, strict (got %q)", c.CookieSameSite))
	}

	if c.Midtrans.Env != "" && c.Midtrans.Env != "sandbox" && c.Midtrans.Env != "production" {
		errs = append(errs, fmt.Errorf("MIDTRANS_ENV must be sandbox or production (got %q)", c.Midtrans.Env))
	}
	if c.Midtrans.Enabled {
		if c.Midtrans.ServerKey == "" {
			errs = append(errs, errors.New("MIDTRANS_SERVER_KEY is required when MIDTRANS_ENABLED=true"))
		}
		if c.Midtrans.ClientKey == "" {
			errs = append(errs, errors.New("MIDTRANS_CLIENT_KEY is required when MIDTRANS_ENABLED=true"))
		}
		if c.Midtrans.SignatureSecretKey == "" {
			errs = append(errs, errors.New("MIDTRANS_SIGNATURE_SECRET_KEY is required when MIDTRANS_ENABLED=true (do not reuse server key)"))
		}
	}

	if c.Discord.BotEnabled && c.Discord.BotToken == "" {
		errs = append(errs, errors.New("DISCORD_BOT_TOKEN is required when DISCORD_BOT_ENABLED=true"))
	}
	if c.Discord.OAuthEnabled && (c.Discord.OAuthClientID == "" || c.Discord.OAuthClientSecret == "") {
		errs = append(errs, errors.New("DISCORD_OAUTH_CLIENT_ID and DISCORD_OAUTH_CLIENT_SECRET are required when DISCORD_OAUTH_ENABLED=true"))
	}

	return errors.Join(errs...)
}
