package waf

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
	"github.com/abdurore/web_application_firewall/gateway/internal/payloads"
	"github.com/abdurore/web_application_firewall/gateway/internal/requestid"
	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
)

// sliceSink collects events in memory for assertions.
type sliceSink struct {
	mu  sync.Mutex
	evs []events.Event
}

func (s *sliceSink) Record(ev events.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evs = append(s.evs, ev)
}

func (s *sliceSink) last(t *testing.T) events.Event {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.evs) == 0 {
		t.Fatal("no events recorded")
	}
	return s.evs[len(s.evs)-1]
}

// setup builds: requestid -> waf -> fake upstream. The upstream echoes the body it received.
func setup(t *testing.T, mode string, logBuf *bytes.Buffer) (http.Handler, *int) {
	h, hits, _ := setupWithSink(t, mode, logBuf)
	return h, hits
}

func setupWithSink(t *testing.T, mode string, logBuf *bytes.Buffer) (http.Handler, *int, *sliceSink) {
	t.Helper()
	holder, err := rules.NewHolder("../../rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		b, _ := io.ReadAll(r.Body)
		w.Write([]byte("upstream:" + string(b)))
	})
	log := slog.New(slog.NewJSONHandler(logBuf, nil))
	sink := &sliceSink{}
	h := requestid.Middleware(Middleware(upstream, Settings{Mode: mode, Threshold: 5, MaxBody: 1 << 20}, holder, log, sink))
	return h, &hits, sink
}

func do(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestBlocksAttacksInBlockMode(t *testing.T) {
	var logs bytes.Buffer
	h, hits := setup(t, "block", &logs)
	attacks := []struct{ name, method, target, body string }{
		{"sqli query", "GET", "/search?q=" + "%27+OR+1%3D1--", ""},
		{"sqli body", "POST", "/login", "username=admin%27+OR+%271%27%3D%271&password=x"},
		{"xss query", "GET", "/search?q=%3Cscript%3Ealert(1)%3C%2Fscript%3E", ""},
		{"traversal", "GET", "/file?name=../../secret/flag.txt", ""},
		{"double-encoded traversal", "GET", "/file?name=..%252f..%252fsecret%252fflag.txt", ""},
		{"traversal in path", "GET", "/files/%2e%2e%2f%2e%2e%2fetc/passwd", ""},
	}
	for _, a := range attacks {
		rec := do(h, a.method, a.target, a.body)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", a.name, rec.Code)
		}
		if id := rec.Header().Get("X-Request-ID"); id == "" || !strings.Contains(rec.Body.String(), id) {
			t.Errorf("%s: body should contain request id %q, got %s", a.name, id, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "sqli-") || strings.Contains(rec.Body.String(), "xss-") {
			t.Errorf("%s: response leaks rule ids", a.name)
		}
	}
	if *hits != 0 {
		t.Errorf("upstream got %d blocked requests", *hits)
	}
	if !strings.Contains(logs.String(), `"action":"blocked"`) {
		t.Error("block events not logged")
	}
}

func TestCleanRequestsPass(t *testing.T) {
	var logs bytes.Buffer
	h, hits := setup(t, "block", &logs)
	for _, target := range []string{"/", "/search?q=O%27Brien", "/search?q=select+a+seat", "/file?name=welcome.txt"} {
		if rec := do(h, "GET", target, ""); rec.Code != 200 {
			t.Errorf("%s: status %d, want 200", target, rec.Code)
		}
	}
	if *hits != 4 {
		t.Errorf("upstream hits = %d, want 4", *hits)
	}
}

func TestBodyStillReachesUpstream(t *testing.T) {
	var logs bytes.Buffer
	h, _ := setup(t, "block", &logs)
	rec := do(h, "POST", "/login", "username=alice&password=pw")
	if rec.Body.String() != "upstream:username=alice&password=pw" {
		t.Errorf("upstream saw %q", rec.Body.String())
	}
}

func TestDetectModeForwardsAndLogs(t *testing.T) {
	var logs bytes.Buffer
	h, hits := setup(t, "detect", &logs)
	if rec := do(h, "GET", "/search?q=%3Cscript%3E", ""); rec.Code != 200 {
		t.Errorf("detect mode should forward, got %d", rec.Code)
	}
	if *hits != 1 {
		t.Error("upstream not reached")
	}
	if !strings.Contains(logs.String(), `"action":"would_block"`) {
		t.Errorf("expected would_block in logs: %s", logs.String())
	}
}

func TestOversizedBodyRejectedEvenInDetectMode(t *testing.T) {
	var logs bytes.Buffer
	h, hits := setup(t, "detect", &logs)
	big := strings.Repeat("a", (1<<20)+1)
	// Known length (Content-Length set by httptest) and unknown length (chunked) both rejected.
	if rec := do(h, "POST", "/login", big); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("known-length: %d, want 413", rec.Code)
	}
	req := httptest.NewRequest("POST", "/login", io.MultiReader(strings.NewReader(big)))
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("unknown-length: %d, want 413", rec.Code)
	}
	if *hits != 0 {
		t.Error("oversized body reached upstream")
	}
	if !strings.Contains(logs.String(), `"action":"blocked_oversize"`) {
		t.Error("oversized body not logged as blocked")
	}
}

func TestClientIPIgnoresXForwardedFor(t *testing.T) {
	var logs bytes.Buffer
	h, _ := setup(t, "block", &logs)
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "203.0.113.9:5555"
	req.Header.Set("X-Forwarded-For", "6.6.6.6")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if !strings.Contains(logs.String(), `"client_ip":"203.0.113.9"`) || strings.Contains(logs.String(), "6.6.6.6") {
		t.Errorf("client_ip must come from RemoteAddr: %s", logs.String())
	}
}

func TestRequestIDHandling(t *testing.T) {
	var logs bytes.Buffer
	h, _ := setup(t, "block", &logs)
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Request-ID") != "abc-123" {
		t.Error("safe id should be kept")
	}
	req = httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Request-ID", "bad id\"}{injected")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-ID"); got == "" || strings.ContainsAny(got, " \"{}") {
		t.Errorf("unsafe id not replaced: %q", got)
	}
}

func TestHotReloadChangesBehaviour(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.yaml")
	v1 := "rules:\n  - {id: t1, name: t, category: x, pattern: 'forbidden', score: 5, enabled: true}\n"
	v2 := "rules:\n  - {id: t1, name: t, category: x, pattern: 'banana', score: 5, enabled: true}\n"
	os.WriteFile(path, []byte(v1), 0o600)
	holder, err := rules.NewHolder(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go holder.Watch(ctx, path, 10*time.Millisecond, slog.New(slog.NewJSONHandler(io.Discard, nil)))

	blocked := func(q string) bool {
		return holder.Get().Evaluate([]rules.Input{{Location: "query", Value: q}}).Score >= 5
	}
	if !blocked("forbidden") || blocked("banana") {
		t.Fatal("initial rules wrong")
	}
	os.WriteFile(path, []byte(v2+"# changed\n"), 0o600)
	waitFor(t, func() bool { return blocked("banana") && !blocked("forbidden") })

	// Invalid and empty files (e.g. caught mid-write) must be rejected and the old rules kept.
	for _, bad := range []string{"rules: [", "", "rules: []"} {
		os.WriteFile(path, []byte(bad), 0o600)
		time.Sleep(100 * time.Millisecond)
		if !blocked("banana") {
			t.Errorf("reload of %q replaced good rules", bad)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

func TestEventFieldsAndExcerpt(t *testing.T) {
	var logs bytes.Buffer
	h, _, sink := setupWithSink(t, "block", &logs)

	do(h, "GET", "/search?page=2&q=%3Cscript%3Ealert(1)%3C%2Fscript%3E", "")
	ev := sink.last(t)
	if ev.Action != events.ActionBlocked || ev.Score < 5 || ev.Path != "/search" || ev.Method != "GET" {
		t.Errorf("unexpected event: %+v", ev)
	}
	if ev.Excerpt != "q=%3Cscript%3Ealert(1)%3C%2Fscript%3E" {
		t.Errorf("excerpt should be just the bad parameter, got %q", ev.Excerpt)
	}
	if len(ev.Categories) != 1 || ev.Categories[0] != "xss" {
		t.Errorf("categories = %v", ev.Categories)
	}

	do(h, "GET", "/search?q=hello", "")
	if ev := sink.last(t); ev.Action != events.ActionAllowed || ev.UpstreamStatus != 200 || ev.MatchedRuleIDs == nil {
		t.Errorf("clean event wrong: %+v", ev)
	}
}

func TestExcerptNeverStoresSecrets(t *testing.T) {
	var logs bytes.Buffer
	h, _, sink := setupWithSink(t, "detect", &logs)

	// Attack in the body: excerpt must not contain the body.
	do(h, "POST", "/login", "username=admin&password=hunter2%27+OR+1%3D1--")
	if ev := sink.last(t); ev.Excerpt != "[request body]" {
		t.Errorf("body leaked into excerpt: %q", ev.Excerpt)
	}

	// Attack in a cookie: only the cookie name.
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Cookie", "theme=dark; sid=abc<script>alert(1)</script>")
	req.Header.Set("Authorization", "Bearer supersecret")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if ev := sink.last(t); ev.Excerpt != "cookie: sid" {
		t.Errorf("cookie excerpt = %q, want %q", ev.Excerpt, "cookie: sid")
	}

	// Attack in a password query parameter: name kept, value redacted.
	do(h, "GET", "/login?user=bob&password=x%27+OR+1%3D1--", "")
	if ev := sink.last(t); ev.Excerpt != "password=[redacted]" {
		t.Errorf("password excerpt = %q", ev.Excerpt)
	}

	for _, secret := range []string{"hunter2", "supersecret", "abc<script>"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("logs contain secret %q", secret)
		}
	}
}

func TestTruncateIsRuneSafe(t *testing.T) {
	s := strings.Repeat("é", 300) // 2 bytes per character
	got := truncate(s, 256)
	if !strings.HasSuffix(got, "...") || len([]rune(strings.TrimSuffix(got, "..."))) != 256 {
		t.Errorf("bad truncation, %d runes", len([]rune(got)))
	}
	if truncate("short", 256) != "short" {
		t.Error("short string changed")
	}
	if got := truncate("ok\xff\xfe", 10); !strings.Contains(got, "ok") {
		t.Errorf("invalid utf-8 not handled: %q", got)
	}
}

func TestCookieWithOddCharactersIsStillInspected(t *testing.T) {
	var logs bytes.Buffer
	h, hits := setup(t, "block", &logs)
	req := httptest.NewRequest("GET", "/", nil)
	// Quotes and spaces make this an invalid cookie for r.Cookies(), which would drop it.
	req.Header.Set("Cookie", `x="' OR '1'='1"`)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || *hits != 0 {
		t.Errorf("malformed-cookie attack passed: %d", rec.Code)
	}
}

// End to end through the middleware, exactly as a browser posts the demo site's login form.
func TestLoginBypassesBlockedEndToEnd(t *testing.T) {
	var logs bytes.Buffer
	h, hits := setup(t, "block", &logs)
	for _, p := range payloads.LoginBypasses {
		for _, v := range payloads.Variants(p) {
			body := "username=" + url.QueryEscape(v) + "&password=anything"
			if rec := do(h, "POST", "/login", body); rec.Code != http.StatusForbidden {
				t.Errorf("POST /login username=%q: status %d, want 403", v, rec.Code)
			}
		}
	}
	if *hits != 0 {
		t.Errorf("%d bypass attempts reached the site", *hits)
	}
	// Real names with apostrophes must still be able to log in.
	for _, name := range []string{"O'Brien", "D'Souza", "O'Brien -- manager"} {
		if rec := do(h, "POST", "/login", "username="+url.QueryEscape(name)+"&password=pw"); rec.Code != 200 {
			t.Errorf("clean login %q: status %d", name, rec.Code)
		}
	}
}
