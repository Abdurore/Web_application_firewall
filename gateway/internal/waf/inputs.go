package waf

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
)

// inputs lists every attacker-controlled part of the request worth inspecting.
// The query and the Cookie header are split into one input per parameter/cookie, so
// the excerpt can point at exactly the bad one (and redact it by name if sensitive).
// Authorization is deliberately never inspected or stored.
func inputs(r *http.Request, body []byte) []rules.Input {
	in := []rules.Input{
		{Location: "path", Value: r.URL.EscapedPath()}, // escaped form: encoded tricks stay visible
	}
	// Split the raw query by hand instead of r.URL.Query(): that would decode once
	// and silently drop malformed pairs, and malformed input is exactly what we must see.
	for _, pair := range strings.Split(r.URL.RawQuery, "&") {
		if pair == "" {
			continue
		}
		key, _, _ := strings.Cut(pair, "=")
		if k, err := url.QueryUnescape(key); err == nil {
			key = k
		}
		in = append(in, rules.Input{Location: "query", Field: key, Value: pair})
	}
	if len(body) > 0 {
		in = append(in, rules.Input{Location: "body", Value: string(body)})
	}
	for _, h := range []string{"User-Agent", "Referer"} {
		if v := r.Header.Get(h); v != "" {
			in = append(in, rules.Input{Location: "header", Field: h, Value: v})
		}
	}
	// Split cookies manually too: r.Cookies() drops values with odd characters, which
	// would let an attacker hide a payload in a "malformed" cookie.
	for _, line := range r.Header.Values("Cookie") {
		for _, c := range strings.Split(line, ";") {
			name, _, _ := strings.Cut(strings.TrimSpace(c), "=")
			if strings.TrimSpace(c) == "" {
				continue
			}
			in = append(in, rules.Input{Location: "header", Field: "cookie:" + name, Value: strings.TrimSpace(c)})
		}
	}
	return in
}

const maxExcerpt = 256

// sensitiveParams are query parameter names whose values are never stored.
var sensitiveParams = []string{"password", "passwd", "pwd", "pass", "token", "secret", "api_key", "apikey", "auth", "session"}

func isSensitive(name string) bool {
	n := strings.ToLower(name)
	for _, s := range sensitiveParams {
		if n == s || strings.Contains(n, s) {
			return true
		}
	}
	return false
}

// excerpt returns a short, privacy-safe snippet of the input that triggered the top rule.
//   - body:              never stored, only a marker
//   - cookie:            only the cookie name
//   - sensitive param:   name kept, value redacted
//   - anything else:     the raw value, cut to 256 characters
func excerpt(top *rules.Input) string {
	if top == nil {
		return ""
	}
	switch {
	case top.Location == "body":
		return "[request body]"
	case strings.HasPrefix(top.Field, "cookie:"):
		return "cookie: " + truncate(strings.TrimPrefix(top.Field, "cookie:"), 64)
	case top.Location == "query" && isSensitive(top.Field):
		return truncate(top.Field, 64) + "=[redacted]"
	case top.Location == "header":
		return top.Field + ": " + truncate(top.Value, maxExcerpt)
	default:
		return truncate(top.Value, maxExcerpt)
	}
}

// truncate cuts s to at most n characters (runes, not bytes, so a multi-byte
// character is never split in half), adding "..." when it cut.
func truncate(s string, n int) string {
	s = strings.ToValidUTF8(s, "?")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "..."
}
