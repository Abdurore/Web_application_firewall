package waf

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/requestid"
	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
)

// setup builds: requestid -> waf -> fake upstream. The upstream echoes the body it received.
func setup(t *testing.T, mode string, logBuf *bytes.Buffer) (http.Handler, *int) {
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
	h := requestid.Middleware(Middleware(upstream, Settings{Mode: mode, Threshold: 5, MaxBody: 1 << 20}, holder, log))
	return h, &hits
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
	if !strings.Contains(logs.String(), `"action":"block"`) {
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
	if !strings.Contains(logs.String(), "body-too-large") || !strings.Contains(logs.String(), `"action":"block"`) {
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
