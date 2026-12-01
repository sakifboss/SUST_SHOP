package config

import (
	"strings"
	"testing"
	"time"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDevelopmentDefaults(t *testing.T) {
	cfg, err := LoadFrom(envMap(nil))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.Env != EnvDevelopment || cfg.APIPort != 8080 || cfg.DatabaseURL == "" || len(cfg.CSRFSecret) < minSecretLen {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.ExpiryJobInterval != 5*time.Minute {
		t.Fatalf("interval = %v", cfg.ExpiryJobInterval)
	}
}

func TestProductionRequiresSecrets(t *testing.T) {
	_, err := LoadFrom(envMap(map[string]string{"APP_ENV": "production", "PUBLIC_SITE_URL": "https://shop.example.com"}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"DATABASE_URL", "CSRF_SECRET"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %s", err, want)
		}
	}
}

func TestProductionRejectsHTTPAndDevSecret(t *testing.T) {
	_, err := LoadFrom(envMap(map[string]string{
		"APP_ENV": "production", "DATABASE_URL": "postgres://x", "CSRF_SECRET": devCSRFSecret,
		"PUBLIC_SITE_URL": "http://shop.example.com",
	}))
	if err == nil || !strings.Contains(err.Error(), "https") || !strings.Contains(err.Error(), "development default") {
		t.Fatalf("got %v", err)
	}
}

func TestProductionOK(t *testing.T) {
	cfg, err := LoadFrom(envMap(map[string]string{
		"APP_ENV": "production", "DATABASE_URL": "postgres://x", "CSRF_SECRET": strings.Repeat("s", 40),
		"PUBLIC_SITE_URL": "https://shop.example.com/", "TRUSTED_PROXY_CIDRS": "172.16.0.0/12, 10.0.0.1/32",
		"CORS_ALLOWED_ORIGINS": "http://localhost:3000",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.AllowedOrigins(); len(got) != 1 || got[0] != "https://shop.example.com" {
		t.Fatalf("production origins = %v (dev CORS list must be ignored)", got)
	}
	if len(cfg.TrustedProxyCIDRs) != 2 {
		t.Fatalf("cidrs = %v", cfg.TrustedProxyCIDRs)
	}
}

func TestInvalidValues(t *testing.T) {
	_, err := LoadFrom(envMap(map[string]string{
		"APP_ENV": "staging", "API_PORT": "abc", "CSRF_SECRET": "short",
		"TRUSTED_PROXY_CIDRS": "nope", "EXPIRY_JOB_INTERVAL": "soon",
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"APP_ENV", "API_PORT", "CSRF_SECRET", "TRUSTED_PROXY_CIDRS", "EXPIRY_JOB_INTERVAL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %s: %v", want, err)
		}
	}
}
