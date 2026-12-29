package config

import (
	"slices"
	"strings"
	"testing"
)

// setEnv sets every variable Load reads, so the tests don't depend on the
// environment they run in; vars overrides some.
func setEnv(t *testing.T, vars map[string]string) {
	for _, k := range []string{
		"NIGHTLIGHT_ADDR", "DATABASE_URL", "NIGHTLIGHT_WEB_DIR", "NIGHTLIGHT_DEV", "NIGHTLIGHT_TRUST_PROXY", "NIGHTLIGHT_TRUST_CLOUDFLARE",
		"NIGHTLIGHT_MAIL_FROM", "NIGHTLIGHT_SMTP_HOST", "NIGHTLIGHT_SMTP_PORT", "NIGHTLIGHT_SMTP_USERNAME",
		"NIGHTLIGHT_SMTP_PASSWORD", "NIGHTLIGHT_BASE_URL", "NIGHTLIGHT_TRUSTED_ORIGINS", "NIGHTLIGHT_SECRET",
		"NIGHTLIGHT_STOCKFISH",
	} {
		t.Setenv(k, vars[k])
	}
}

func TestDefaults(t *testing.T) {
	setEnv(t, map[string]string{"NIGHTLIGHT_DEV": "true"})
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8080" || cfg.Mail.Port != 587 || cfg.Mail.Host != "" || cfg.BaseURL.String() != "http://localhost:5173" ||
		!cfg.Dev || cfg.TrustProxy || cfg.TrustCloudflare || cfg.TrustedOrigins != nil || cfg.SecureCookies() || cfg.Stockfish != "stockfish" {
		t.Fatalf("defaults %+v", cfg)
	}
	if len(cfg.Secret) < 32 {
		t.Fatalf("dev mode makes up a secret, got %q", cfg.Secret)
	}
}

func TestSettings(t *testing.T) {
	secret := strings.Repeat("s", 32)
	setEnv(t, map[string]string{
		"NIGHTLIGHT_SECRET":           secret,
		"NIGHTLIGHT_BASE_URL":         "https://nightlight.games",
		"NIGHTLIGHT_SMTP_PORT":        "465",
		"NIGHTLIGHT_TRUST_PROXY":      "1",
		"NIGHTLIGHT_TRUST_CLOUDFLARE": "true",
		"NIGHTLIGHT_TRUSTED_ORIGINS":  " http://localhost:5173 , ,https://beta.nightlight.games",
	})
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if string(cfg.Secret) != secret || cfg.Mail.Port != 465 || !cfg.TrustProxy || !cfg.TrustCloudflare || !cfg.SecureCookies() || cfg.Dev {
		t.Fatalf("settings %+v", cfg)
	}
	if want := []string{"http://localhost:5173", "https://beta.nightlight.games"}; !slices.Equal(cfg.TrustedOrigins, want) {
		t.Fatalf("origins %q", cfg.TrustedOrigins)
	}
}

func TestBadSettings(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"short secret":        {"NIGHTLIGHT_SECRET": strings.Repeat("s", 31)},
		"short secret in dev": {"NIGHTLIGHT_SECRET": strings.Repeat("s", 31), "NIGHTLIGHT_DEV": "true"},
		"no secret":           {},
		"bad port":            {"NIGHTLIGHT_DEV": "true", "NIGHTLIGHT_SMTP_PORT": "smtp"},
		"bad base url":        {"NIGHTLIGHT_DEV": "true", "NIGHTLIGHT_BASE_URL": "http://[::1"},
	} {
		t.Run(name, func(t *testing.T) {
			setEnv(t, vars)
			if _, err := Load(); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}
