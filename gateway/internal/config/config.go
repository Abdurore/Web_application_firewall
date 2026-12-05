// Package config reads gateway settings from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds every setting the gateway needs. Plain struct, no magic.
type Config struct {
	Mode        string // "block" or "detect"
	Threshold   int    // block when total rule score >= Threshold
	RulesFile   string
	UpstreamURL string
	ProxyAddr   string
	MaxBody     int64 // bytes; bigger bodies are rejected with 413
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Load builds a Config from the environment and validates it.
func Load() (Config, error) {
	th, err := strconv.Atoi(env("WAF_THRESHOLD", "5"))
	if err != nil || th < 1 {
		return Config{}, fmt.Errorf("WAF_THRESHOLD must be a positive integer")
	}
	c := Config{
		Mode:        env("WAF_MODE", "block"),
		Threshold:   th,
		RulesFile:   env("WAF_RULES_FILE", "rules.yaml"),
		UpstreamURL: env("UPSTREAM_URL", "http://localhost:3000"),
		ProxyAddr:   env("PROXY_ADDR", ":8080"),
		MaxBody:     1 << 20, // 1 MB
	}
	if c.Mode != "block" && c.Mode != "detect" {
		return Config{}, fmt.Errorf("WAF_MODE must be 'block' or 'detect', got %q", c.Mode)
	}
	return c, nil
}
