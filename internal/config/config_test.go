package config

import (
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://localhost/markaz"}))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsDev() || !cfg.AutoMigrate {
		t.Errorf("dev defaults not applied: env=%q autoMigrate=%v", cfg.Env, cfg.AutoMigrate)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.WA.MaxPerMinute != 20 || cfg.WA.MinGap != 1500*time.Millisecond {
		t.Errorf("WA defaults = %+v", cfg.WA)
	}
}

func TestLoadProdDisablesAutoMigrate(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL":      "postgres://localhost/markaz",
		"MARKAZ_ENV":        "prod",
		"MARKAZ_PUBLIC_URL": "https://app.example.com/",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AutoMigrate {
		t.Error("prod should not auto-migrate unless asked")
	}
	if cfg.PublicURL != "https://app.example.com" {
		t.Errorf("PublicURL = %q", cfg.PublicURL)
	}
}

func TestLoadProdNeedsHTTPS(t *testing.T) {
	_, err := Load(env(map[string]string{
		"DATABASE_URL": "postgres://localhost/markaz",
		"MARKAZ_ENV":   "prod",
	}))
	if err == nil || !strings.Contains(err.Error(), "MARKAZ_PUBLIC_URL") {
		t.Fatalf("prod without an https public URL: %v", err)
	}
}

func TestLoadReportsEveryError(t *testing.T) {
	_, err := Load(env(map[string]string{
		"MARKAZ_ENV":               "staging",
		"MARKAZ_WA_MIN_GAP":        "5s",
		"MARKAZ_WA_MAX_GAP":        "1s",
		"MARKAZ_WA_MAX_PER_MINUTE": "many",
	}))
	if err == nil {
		t.Fatal("want error")
	}
	for _, want := range []string{"MARKAZ_ENV", "DATABASE_URL", "MIN_GAP", "MAX_PER_MINUTE"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}
