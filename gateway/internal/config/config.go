// Package config reads gateway settings from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// MinAdminTokenLength is the shortest ADMIN_TOKEN the gateway accepts.
const MinAdminTokenLength = 24

// Config holds every setting the gateway needs. Plain struct, no magic.
type Config struct {
	Mode        string // "block" or "detect"
	Threshold   int    // block when total rule score >= Threshold
	RulesFile   string
	UpstreamURL string
	ProxyAddr   string
	MaxBody     int64 // bytes; bigger bodies are rejected with 413

	DatabaseURL     string
	AdminAddr       string // separate port for the admin API
	AdminToken      string
	DashboardOrigin string // the only browser origin allowed to call the admin API
	RetentionDays   int
	EventBuffer     int
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func positiveInt(key, def string) (int, error) {
	n, err := strconv.Atoi(env(key, def))
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return n, nil
}

// Load builds a Config from the environment and validates it. Any problem stops startup,
// so the gateway never runs with a half-understood configuration.
func Load() (Config, error) {
	c := Config{
		Mode:            env("WAF_MODE", "block"),
		RulesFile:       env("WAF_RULES_FILE", "rules.yaml"),
		UpstreamURL:     env("UPSTREAM_URL", "http://localhost:3000"),
		ProxyAddr:       env("PROXY_ADDR", ":8080"),
		MaxBody:         1 << 20, // 1 MB
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		AdminAddr:       env("ADMIN_ADDR", "127.0.0.1:9090"),
		AdminToken:      os.Getenv("ADMIN_TOKEN"),
		DashboardOrigin: env("DASHBOARD_ORIGIN", "http://localhost:5173"),
	}
	var err error
	if c.Threshold, err = positiveInt("WAF_THRESHOLD", "5"); err != nil {
		return Config{}, err
	}
	if c.RetentionDays, err = positiveInt("EVENT_RETENTION_DAYS", "30"); err != nil {
		return Config{}, err
	}
	if c.EventBuffer, err = positiveInt("EVENT_BUFFER", "10000"); err != nil {
		return Config{}, err
	}
	if c.Mode != "block" && c.Mode != "detect" {
		return Config{}, fmt.Errorf("WAF_MODE must be 'block' or 'detect', got %q", c.Mode)
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if len(c.AdminToken) < MinAdminTokenLength {
		return Config{}, fmt.Errorf("ADMIN_TOKEN must be set and at least %d characters (try: openssl rand -hex 32)", MinAdminTokenLength)
	}
	return c, nil
}
