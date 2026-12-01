// Package config loads and validates the API configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environments.
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// Development-only fallbacks. Production refuses to start without real values.
const (
	devDatabaseURL = "postgres://bdshop:bdshop@localhost:5433/bdshop?sslmode=disable"
	devCSRFSecret  = "dev-only-csrf-secret-change-me-0123456789abcdef"
	minSecretLen   = 32
)

// Config is the validated runtime configuration.
type Config struct {
	Env                string
	APIPort            int
	DatabaseURL        string
	CSRFSecret         []byte
	CORSAllowedOrigins []string
	PublicSiteURL      string
	StorageDir         string
	TrustedProxyCIDRs  []netip.Prefix
	ExpiryJobInterval  time.Duration
}

// IsProduction reports whether the app runs with production settings
// (Secure cookies, no CORS, required secrets).
func (c *Config) IsProduction() bool { return c.Env == EnvProduction }

// AllowedOrigins returns the origins accepted for state-changing admin requests:
// the public site origin plus (outside production) the dev CORS allowlist.
func (c *Config) AllowedOrigins() []string {
	seen := map[string]bool{}
	var out []string
	add := func(o string) {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" && !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	if u, err := url.Parse(c.PublicSiteURL); err == nil && u.Scheme != "" && u.Host != "" {
		add(u.Scheme + "://" + u.Host)
	}
	if !c.IsProduction() {
		for _, o := range c.CORSAllowedOrigins {
			add(o)
		}
	}
	return out
}

// Load reads the configuration from the process environment.
func Load() (*Config, error) { return LoadFrom(os.Getenv) }

// LoadFrom reads the configuration using getenv (injectable for tests).
func LoadFrom(getenv func(string) string) (*Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}

	var errs []error
	cfg := &Config{Env: get("APP_ENV", EnvDevelopment)}
	switch cfg.Env {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be development, test or production, got %q", cfg.Env))
	}
	prod := cfg.Env == EnvProduction

	port, err := strconv.Atoi(get("API_PORT", "8080"))
	if err != nil || port < 1 || port > 65535 {
		errs = append(errs, errors.New("API_PORT must be a port number (1-65535)"))
	}
	cfg.APIPort = port

	cfg.DatabaseURL = get("DATABASE_URL", "")
	if cfg.DatabaseURL == "" {
		if prod {
			errs = append(errs, errors.New("DATABASE_URL is required in production"))
		} else {
			cfg.DatabaseURL = devDatabaseURL
		}
	}

	secret := get("CSRF_SECRET", "")
	switch {
	case secret == "" && prod:
		errs = append(errs, errors.New("CSRF_SECRET is required in production"))
	case secret == "":
		secret = devCSRFSecret
	case len(secret) < minSecretLen:
		errs = append(errs, fmt.Errorf("CSRF_SECRET must be at least %d characters", minSecretLen))
	case prod && secret == devCSRFSecret:
		errs = append(errs, errors.New("CSRF_SECRET must not use the development default in production"))
	}
	cfg.CSRFSecret = []byte(secret)

	for _, o := range strings.Split(get("CORS_ALLOWED_ORIGINS", "http://localhost:3000"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			cfg.CORSAllowedOrigins = append(cfg.CORSAllowedOrigins, o)
		}
	}

	cfg.PublicSiteURL = strings.TrimRight(get("PUBLIC_SITE_URL", "http://localhost:3000"), "/")
	if u, err := url.Parse(cfg.PublicSiteURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		errs = append(errs, errors.New("PUBLIC_SITE_URL must be an absolute http(s) URL"))
	} else if prod && u.Scheme != "https" {
		errs = append(errs, errors.New("PUBLIC_SITE_URL must use https in production"))
	}

	cfg.StorageDir = get("STORAGE_DIR", "./storage")

	for _, c := range strings.Split(get("TRUSTED_PROXY_CIDRS", ""), ",") {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		p, err := netip.ParsePrefix(c)
		if err != nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXY_CIDRS: invalid CIDR %q", c))
			continue
		}
		cfg.TrustedProxyCIDRs = append(cfg.TrustedProxyCIDRs, p.Masked())
	}

	interval, err := time.ParseDuration(get("EXPIRY_JOB_INTERVAL", "5m"))
	if err != nil || interval < time.Second {
		errs = append(errs, errors.New("EXPIRY_JOB_INTERVAL must be a duration of at least 1s (e.g. 5m)"))
	}
	cfg.ExpiryJobInterval = interval

	if len(errs) > 0 {
		return nil, fmt.Errorf("invalid configuration: %w", errors.Join(errs...))
	}
	return cfg, nil
}
