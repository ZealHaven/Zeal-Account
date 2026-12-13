// Package config loads runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/issuer"
)

// Config holds all runtime settings for accountd.
type Config struct {
	// Addr is the bind address of the HTTP server, e.g. "127.0.0.1:8082".
	Addr string
	// FrontendURL is where non-API, non-OIDC routes are proxied.
	// In dev this is the Vite dev server; in prod the built SvelteKit server.
	FrontendURL string
	// DatabaseURL is a Postgres connection string (pgx).
	DatabaseURL string
	// RedisURL is a Redis connection string, e.g. "redis://localhost:6379/0".
	RedisURL string
	// Issuer is the public OIDC issuer URL, e.g. "https://account.example.com".
	Issuer string
	// IssuerHosts optionally maps additional request hosts to their
	// canonical issuer (ISSUER_HOSTS env); nil uses issuer.DefaultHosts.
	IssuerHosts issuer.Hosts
	// CookieSecure marks session cookies Secure. False for local dev.
	CookieSecure bool
	// Google sign-in as an upstream OIDC provider. Disabled when creds unset.
	Google GoogleConfig
	// SMTP settings for identity-verification codes (optional in dev:
	// when unset, codes are logged instead of emailed).
	SMTP SMTPConfig
	// KeyEncHex is the 32-byte AES key (hex) that encrypts OIDC signing
	// keys at rest.
	KeyEncHex string
	// GlobalSecret is the 32-byte HMAC secret fosite uses to sign opaque
	// tokens (authorize codes, access/refresh tokens).
	GlobalSecret string
	// RateLimitsEnabled controls whether the Redis-backed per-IP rate
	// limiters (login, register, token, ...) are enforced. Defaults to
	// true in production; disabled in local dev (COOKIE_SECURE=false) unless
	// RATE_LIMIT_ENABLED is explicitly set, to keep testing unblocked.
	RateLimitsEnabled bool
	// DeleteGrace is how long a deleted account survives before purge.
	// ACCOUNT_DELETE_GRACE; default 720h (30d).
	DeleteGrace time.Duration
	// PurgeInterval is how often the background purge worker runs.
	// ACCOUNT_PURGE_INTERVAL; default 1h, 0 disables the worker.
	PurgeInterval time.Duration
}

// GoogleConfig is the upstream OAuth client for Google sign-in.
type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// SMTPConfig carries the outbound mail settings.
type SMTPConfig struct {
	Host string
	Port string
	User string
	Pass string
	From string
}

// Insecure development defaults. Applied only when the corresponding env
// var is unset; Load refuses to run with them when COOKIE_SECURE=true
// (production), including when they are set literally.
const (
	devKeyEncHex    = "0000000000000000000000000000000000000000000000000000000000000000"
	devGlobalSecret = "dev-only-global-secret-change-me!!"
)

// Load reads configuration from the environment, applying defaults suitable
// for local development.
func Load() (Config, error) {
	deleteGrace, err := getenvDuration("ACCOUNT_DELETE_GRACE", 720*time.Hour)
	if err != nil {
		return Config{}, err
	}
	purgeInterval, err := getenvDuration("ACCOUNT_PURGE_INTERVAL", time.Hour)
	if err != nil {
		return Config{}, err
	}
	issuerHosts, err := issuer.ParseHosts(os.Getenv("ISSUER_HOSTS"))
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Addr:         getenv("ACCOUNT_ADDR", "127.0.0.1:8082"),
		FrontendURL:  os.Getenv("FRONTEND_URL"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		RedisURL:     os.Getenv("REDIS_URL"),
		Issuer:       getenv("OIDC_ISSUER", "http://localhost:8082"),
		IssuerHosts:  issuerHosts,
		CookieSecure: os.Getenv("COOKIE_SECURE") == "true",
		Google: GoogleConfig{
			ClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
			ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
			RedirectURL:  os.Getenv("GOOGLE_REDIRECT_URL"),
		},
		SMTP: SMTPConfig{
			Host: os.Getenv("SMTP_HOST"),
			Port: getenv("SMTP_PORT", "587"),
			User: os.Getenv("SMTP_USER"),
			Pass: os.Getenv("SMTP_PASS"),
			From: os.Getenv("SMTP_FROM"),
		},
		KeyEncHex:     os.Getenv("KEY_ENC_HEX"),
		GlobalSecret:  os.Getenv("GLOBAL_SECRET"),
		DeleteGrace:   deleteGrace,
		PurgeInterval: purgeInterval,
	}
	if cfg.Google.RedirectURL == "" {
		cfg.Google.RedirectURL = strings.TrimRight(cfg.Issuer, "/") + "/api/auth/google/callback"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.RedisURL == "" {
		return Config{}, fmt.Errorf("REDIS_URL is required")
	}
	if cfg.KeyEncHex == "" {
		// Dev-only fallback; production MUST set KEY_ENC_HEX (see .env.example).
		cfg.KeyEncHex = devKeyEncHex
	}
	if cfg.GlobalSecret == "" {
		// Dev-only fallback; production MUST set GLOBAL_SECRET (32+ bytes).
		cfg.GlobalSecret = devGlobalSecret
	}
	if cfg.CookieSecure && (cfg.KeyEncHex == devKeyEncHex || cfg.GlobalSecret == devGlobalSecret) {
		// COOKIE_SECURE=true marks a production deployment. Signing keys
		// encrypted with a public known key, or tokens HMACed with a public
		// known secret, would be forgeable by anyone — fail closed instead
		// of silently running on the dev defaults.
		return Config{}, fmt.Errorf("KEY_ENC_HEX and GLOBAL_SECRET must be set when COOKIE_SECURE=true (production); refusing insecure dev defaults")
	}
	// Rate limits: explicit env wins; otherwise off in local dev (no TLS)
	// so testing isn't blocked, on in production.
	if v := os.Getenv("RATE_LIMIT_ENABLED"); v != "" {
		cfg.RateLimitsEnabled = v == "true"
	} else {
		cfg.RateLimitsEnabled = cfg.CookieSecure
	}
	return cfg, nil
}

// getenvDuration reads a duration env var, returning an error on a non-empty
// invalid value so a typo can't silently change deletion behaviour.
func getenvDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration %q: %w", key, v, err)
	}
	return d, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// GetenvInt reads an integer env var, falling back on error or absence.
func GetenvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
