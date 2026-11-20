// Package config reads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the whole server configuration.
type Config struct {
	// Env is "dev" or "prod". Dev activates new tenants straight away and
	// sends cookies without the Secure flag.
	Env         string
	HTTPAddr    string
	DatabaseURL string
	// WebDir holds the built web UI. Empty or missing means the API serves no UI.
	WebDir string
	// PublicURL is where centers open the dashboard; alerts link to it.
	PublicURL string
	// FilesDir stores uploaded files: students' ID documents and receipts.
	FilesDir string
	// AutoMigrate applies migrations on startup.
	AutoMigrate bool
	SessionTTL  time.Duration
	// InstanceID names this process when it holds a WhatsApp lease.
	InstanceID string
	// BootstrapAdminEmail and BootstrapAdminPassword optionally create the
	// first platform admin on startup (idempotent if the email already exists).
	BootstrapAdminEmail    string
	BootstrapAdminPassword string
	WA                     WA
}

// WA holds the WhatsApp sending rules. The defaults are cautious; the real
// safe values are still to be measured on test numbers.
type WA struct {
	// PairCooldown is how long a newly linked number sends no bulk messages.
	PairCooldown time.Duration
	// OfflineWindow is how old an incoming message can be and still get an
	// answer after a reconnect.
	OfflineWindow time.Duration
	MinGap        time.Duration
	MaxGap        time.Duration
	MaxPerMinute  int
	LeaseTTL      time.Duration
}

// IsDev reports whether the server runs in development mode.
func (c Config) IsDev() bool { return c.Env == "dev" }

// Load reads the configuration through getenv (os.Getenv in production).
func Load(getenv func(string) string) (Config, error) {
	p := parser{getenv: getenv}
	host, _ := os.Hostname()
	defaultAddr := ":8080"
	if port := getenv("PORT"); port != "" {
		defaultAddr = ":" + port
	}
	defaultPublicURL := "http://localhost:8080"
	if domain := getenv("RAILWAY_PUBLIC_DOMAIN"); domain != "" {
		defaultPublicURL = "https://" + domain
	}
	cfg := Config{
		Env:                    p.str("MARKAZ_ENV", "dev"),
		HTTPAddr:               p.str("MARKAZ_HTTP_ADDR", defaultAddr),
		DatabaseURL:            p.str("DATABASE_URL", ""),
		WebDir:                 p.str("MARKAZ_WEB_DIR", "web/dist"),
		FilesDir:               p.str("MARKAZ_FILES_DIR", "data/files"),
		PublicURL:              strings.TrimRight(p.str("MARKAZ_PUBLIC_URL", defaultPublicURL), "/"),
		SessionTTL:             p.duration("MARKAZ_SESSION_TTL", 30*24*time.Hour),
		InstanceID:             p.str("MARKAZ_INSTANCE_ID", fmt.Sprintf("%s-%d", host, os.Getpid())),
		BootstrapAdminEmail:    p.str("MARKAZ_BOOTSTRAP_ADMIN_EMAIL", ""),
		BootstrapAdminPassword: p.str("MARKAZ_BOOTSTRAP_ADMIN_PASSWORD", ""),
		WA: WA{
			PairCooldown:  p.duration("MARKAZ_WA_PAIR_COOLDOWN", 24*time.Hour),
			OfflineWindow: p.duration("MARKAZ_WA_OFFLINE_WINDOW", 30*time.Minute),
			MinGap:        p.duration("MARKAZ_WA_MIN_GAP", 1500*time.Millisecond),
			MaxGap:        p.duration("MARKAZ_WA_MAX_GAP", 3*time.Second),
			MaxPerMinute:  p.int("MARKAZ_WA_MAX_PER_MINUTE", 20),
			LeaseTTL:      p.duration("MARKAZ_WA_LEASE_TTL", 30*time.Second),
		},
	}
	cfg.AutoMigrate = p.bool("MARKAZ_AUTO_MIGRATE", cfg.IsDev())

	if cfg.Env != "dev" && cfg.Env != "prod" {
		p.fail("MARKAZ_ENV must be dev or prod, got %q", cfg.Env)
	}
	if cfg.DatabaseURL == "" {
		p.fail("DATABASE_URL is required")
	}
	// Session cookies are Secure in prod, so the dashboard must be on HTTPS,
	// and alert links point there.
	if cfg.Env == "prod" && !strings.HasPrefix(cfg.PublicURL, "https://") {
		p.fail("MARKAZ_PUBLIC_URL must be an https:// address in prod, got %q", cfg.PublicURL)
	}
	if cfg.WA.MinGap > cfg.WA.MaxGap {
		p.fail("MARKAZ_WA_MIN_GAP must not exceed MARKAZ_WA_MAX_GAP")
	}
	if cfg.WA.MaxPerMinute < 1 {
		p.fail("MARKAZ_WA_MAX_PER_MINUTE must be at least 1")
	}
	if cfg.BootstrapAdminEmail != "" && cfg.BootstrapAdminPassword == "" {
		p.fail("MARKAZ_BOOTSTRAP_ADMIN_PASSWORD is required when MARKAZ_BOOTSTRAP_ADMIN_EMAIL is set")
	}
	return cfg, errors.Join(p.errs...)
}

type parser struct {
	getenv func(string) string
	errs   []error
}

func (p *parser) fail(format string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf(format, args...))
}

func (p *parser) str(key, def string) string {
	if v := p.getenv(key); v != "" {
		return v
	}
	return def
}

func (p *parser) duration(key string, def time.Duration) time.Duration {
	v := p.getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		p.fail("%s: invalid duration %q", key, v)
		return def
	}
	return d
}

func (p *parser) int(key string, def int) int {
	v := p.getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		p.fail("%s: invalid number %q", key, v)
		return def
	}
	return n
}

func (p *parser) bool(key string, def bool) bool {
	v := p.getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		p.fail("%s: invalid boolean %q", key, v)
		return def
	}
	return b
}
