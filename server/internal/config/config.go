// Package config loads the server's settings from the environment.
package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting the server reads at start-up.
type Config struct {
	// Addr is the address the HTTP server listens on.
	Addr string
	// DatabaseURL is the Postgres connection string.
	DatabaseURL string
	// BaseURL is the public address of the web app, used in emailed links
	// and to decide whether cookies are marked Secure.
	BaseURL *url.URL
	// Secret signs guest tokens. It must stay the same across restarts so
	// guests at member tables can reconnect after a deploy.
	Secret []byte
	// TrustedOrigins are extra origins allowed to call the API from a
	// browser, such as the Vite dev server.
	TrustedOrigins []string
	// TrustProxy makes the server read the client address from
	// X-Forwarded-For. Enable it only behind a reverse proxy.
	TrustProxy bool
	// TrustCloudflare makes the server read the visitor's address from
	// CF-Connecting-IP on requests that come from Cloudflare's published
	// addresses, for when the domain is proxied through Cloudflare.
	TrustCloudflare bool
	// WebDir, if set, is a built copy of the web app served at /.
	WebDir string
	// Dev relaxes checks that only matter in production.
	Dev bool
	// Stockfish is the Stockfish program that plays the chess bot's
	// moves: a path, or a name to look up on PATH.
	Stockfish string

	SessionTTL time.Duration
	Mail       Mail
}

// Mail configures outgoing email. With no Host, emails are logged instead.
type Mail struct {
	From     string
	Host     string
	Port     int
	Username string
	Password string
}

// Load reads the configuration from environment variables.
func Load() (Config, error) {
	cfg := Config{
		Addr:            env("NIGHTLIGHT_ADDR", ":8080"),
		DatabaseURL:     env("DATABASE_URL", "postgres://nightlight:nightlight@localhost:5433/nightlight?sslmode=disable"),
		WebDir:          os.Getenv("NIGHTLIGHT_WEB_DIR"),
		Stockfish:       env("NIGHTLIGHT_STOCKFISH", "stockfish"),
		Dev:             envBool("NIGHTLIGHT_DEV"),
		TrustProxy:      envBool("NIGHTLIGHT_TRUST_PROXY"),
		TrustCloudflare: envBool("NIGHTLIGHT_TRUST_CLOUDFLARE"),
		SessionTTL:      30 * 24 * time.Hour,
		Mail: Mail{
			From:     env("NIGHTLIGHT_MAIL_FROM", "Nightlight <hello@nightlight.games>"),
			Host:     os.Getenv("NIGHTLIGHT_SMTP_HOST"),
			Username: os.Getenv("NIGHTLIGHT_SMTP_USERNAME"),
			Password: os.Getenv("NIGHTLIGHT_SMTP_PASSWORD"),
		},
	}

	var err error
	if cfg.BaseURL, err = url.Parse(env("NIGHTLIGHT_BASE_URL", "http://localhost:5173")); err != nil {
		return cfg, fmt.Errorf("NIGHTLIGHT_BASE_URL: %w", err)
	}
	if cfg.Mail.Port, err = strconv.Atoi(env("NIGHTLIGHT_SMTP_PORT", "587")); err != nil {
		return cfg, fmt.Errorf("NIGHTLIGHT_SMTP_PORT: %w", err)
	}
	for o := range strings.SplitSeq(os.Getenv("NIGHTLIGHT_TRUSTED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			cfg.TrustedOrigins = append(cfg.TrustedOrigins, o)
		}
	}

	switch secret := os.Getenv("NIGHTLIGHT_SECRET"); {
	case len(secret) >= 32:
		cfg.Secret = []byte(secret)
	case secret != "":
		return cfg, errors.New("NIGHTLIGHT_SECRET must be at least 32 characters")
	case cfg.Dev:
		// A fresh secret per run is fine in development: guest tokens
		// simply stop working after a restart.
		cfg.Secret = []byte(rand.Text() + rand.Text())
	default:
		return cfg, errors.New("NIGHTLIGHT_SECRET is required outside dev mode")
	}
	return cfg, nil
}

// SecureCookies reports whether cookies should carry the Secure flag.
func (c Config) SecureCookies() bool { return c.BaseURL.Scheme == "https" }

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string) bool {
	v, _ := strconv.ParseBool(os.Getenv(key))
	return v
}
