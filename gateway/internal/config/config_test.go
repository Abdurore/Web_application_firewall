package config

import (
	"strings"
	"testing"
)

// t.Setenv sets a variable for this test only and restores it afterwards.
func validEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost/db")
	t.Setenv("ADMIN_TOKEN", strings.Repeat("x", 32))
	t.Setenv("WAF_MODE", "")
	t.Setenv("WAF_THRESHOLD", "")
	t.Setenv("EVENT_RETENTION_DAYS", "")
	t.Setenv("EVENT_BUFFER", "")
	t.Setenv("ADMIN_ADDR", "")
}

func TestDefaults(t *testing.T) {
	validEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != "block" || c.Threshold != 5 || c.RetentionDays != 30 || c.EventBuffer != 10000 || c.AdminAddr != "127.0.0.1:9090" {
		t.Errorf("unexpected defaults: %+v", c)
	}
}

func TestRefusesToStart(t *testing.T) {
	cases := map[string][2]string{
		"no admin token":     {"ADMIN_TOKEN", ""},
		"short admin token":  {"ADMIN_TOKEN", strings.Repeat("x", 23)},
		"no database url":    {"DATABASE_URL", ""},
		"bad mode":           {"WAF_MODE", "panic"},
		"bad threshold":      {"WAF_THRESHOLD", "0"},
		"bad retention":      {"EVENT_RETENTION_DAYS", "-1"},
		"non-numeric buffer": {"EVENT_BUFFER", "lots"},
	}
	for name, kv := range cases {
		t.Run(name, func(t *testing.T) {
			validEnv(t)
			t.Setenv(kv[0], kv[1])
			if _, err := Load(); err == nil {
				t.Errorf("expected an error for %s=%q", kv[0], kv[1])
			}
		})
	}
}
