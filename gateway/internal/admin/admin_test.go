package admin

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
	"github.com/abdurore/web_application_firewall/gateway/internal/store"
)

const testToken = "test-token-0123456789-abcdef"
const testOrigin = "http://localhost:5173"

type fakeRecorder struct{}

func (fakeRecorder) Depth() int     { return 3 }
func (fakeRecorder) Dropped() int64 { return 1 }
func (fakeRecorder) Failed() int64  { return 2 }

func newTestAPI(t *testing.T) (http.Handler, *store.Memory, *events.Hub) {
	t.Helper()
	holder, err := rules.NewHolder("../../rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	mem := &store.Memory{}
	hub := events.NewHub(2)
	h := Handler(Deps{
		Store: mem, Rules: holder, Recorder: fakeRecorder{}, Hub: hub,
		Token: testToken, Origin: testOrigin,
		Log:       slog.New(slog.NewJSONHandler(io.Discard, nil)),
		Heartbeat: 30 * time.Millisecond,
	})
	return h, mem, hub
}

func get(h http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAuth(t *testing.T) {
	h, _, _ := newTestAPI(t)
	cases := []struct {
		name, header string
		want         int
	}{
		{"missing", "", 401},
		{"wrong", "Bearer wrong-token-xxxxxxxxxxxxxxxxxx", 401},
		{"prefix of real token", "Bearer " + testToken[:10], 401},
		{"no Bearer prefix", testToken, 401},
		{"basic auth", "Basic " + testToken, 401},
		{"correct", "Bearer " + testToken, 200},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/api/rules", nil)
		if c.header != "" {
			req.Header.Set("Authorization", c.header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
		if c.want == 401 && !strings.Contains(rec.Body.String(), `"code":"unauthorized"`) {
			t.Errorf("%s: error body %s", c.name, rec.Body.String())
		}
	}
}

func TestValidateToken(t *testing.T) {
	for _, bad := range []string{"", "short", strings.Repeat("a", 23)} {
		if ValidateToken(bad) == nil {
			t.Errorf("token %q should be rejected", bad)
		}
	}
	if ValidateToken(strings.Repeat("a", 24)) != nil {
		t.Error("24-char token should be accepted")
	}
}

func TestCORS(t *testing.T) {
	h, _, _ := newTestAPI(t)

	// Preflight from the dashboard: answered without a token.
	req := httptest.NewRequest("OPTIONS", "/api/events", nil)
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Access-Control-Request-Method", "GET")
	req.Header.Set("Access-Control-Request-Headers", "authorization")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != testOrigin ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("preflight: %d %v", rec.Code, rec.Header())
	}

	// Preflight from another site: refused.
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("foreign preflight: %d %v", rec.Code, rec.Header())
	}

	// Real request from another site: no CORS header, so the browser hides the response.
	req = httptest.NewRequest("GET", "/api/rules", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("foreign origin got CORS header")
	}
}

func TestParseFilter(t *testing.T) {
	ok := []struct {
		query string
		check func(store.Filter) bool
	}{
		{"", func(f store.Filter) bool { return f.Limit == 50 }},
		{"limit=1000", func(f store.Filter) bool { return f.Limit == 200 }},
		{"limit=7", func(f store.Filter) bool { return f.Limit == 7 }},
		{"action=would_block", func(f store.Filter) bool { return f.Action == "would_block" }},
		{"category=path-traversal", func(f store.Filter) bool { return f.Category == "path-traversal" }},
		{"ip=::ffff:10.0.0.1", func(f store.Filter) bool { return f.IP == "::ffff:10.0.0.1" }},
		{"ip=10.0.0.1", func(f store.Filter) bool { return f.IP == "10.0.0.1" }},
		{"since=2026-12-01T00:00:00Z&until=2026-12-02T00:00:00Z", func(f store.Filter) bool { return !f.Since.IsZero() && !f.Until.IsZero() }},
		{"q=%27+OR+1%3D1", func(f store.Filter) bool { return f.Q == "' OR 1=1" }},
		{"cursor=42", func(f store.Filter) bool { return f.Cursor == 42 }},
	}
	for _, c := range ok {
		v, _ := url.ParseQuery(c.query)
		f, err := parseFilter(v)
		if err != nil || !c.check(f) {
			t.Errorf("%q: err=%v filter=%+v", c.query, err, f)
		}
	}
	bad := []string{
		"action=deleted", "category=XSS", "category=a%3Bdrop", "ip=10.0.0.999", "ip=evil",
		"since=yesterday", "until=2026-12-01", "since=2026-12-02T00:00:00Z&until=2026-12-01T00:00:00Z",
		"limit=0", "limit=-5", "limit=abc", "cursor=0", "cursor=x", "q=" + strings.Repeat("a", 101),
	}
	for _, q := range bad {
		v, _ := url.ParseQuery(q)
		if _, err := parseFilter(v); err == nil {
			t.Errorf("%q should be rejected", q)
		}
	}
}

func TestEventsEndpoint(t *testing.T) {
	h, mem, _ := newTestAPI(t)
	now := time.Now().UTC()
	var evs []events.Event
	for i := 0; i < 5; i++ {
		action := events.ActionAllowed
		if i%2 == 0 {
			action = events.ActionBlocked
		}
		evs = append(evs, events.Event{Time: now, RequestID: "r" + string(rune('0'+i)), Action: action, ClientIP: "10.0.0.1"})
	}
	_ = mem.Insert(context.Background(), evs)

	rec := get(h, "/api/events?action=blocked&limit=2", testToken)
	var body struct {
		Events     []events.Event `json:"events"`
		NextCursor *string        `json:"next_cursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if len(body.Events) != 2 || body.Events[0].RequestID != "r4" || body.NextCursor == nil {
		t.Errorf("page 1: %+v cursor=%v", body.Events, body.NextCursor)
	}
	rec = get(h, "/api/events?action=blocked&limit=2&cursor="+*body.NextCursor, testToken)
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].RequestID != "r0" || body.NextCursor != nil {
		t.Errorf("page 2: %+v cursor=%v", body.Events, body.NextCursor)
	}

	if rec := get(h, "/api/events?ip=nope", testToken); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"bad_request"`) {
		t.Errorf("bad filter: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDatabaseErrorsDoNotLeak(t *testing.T) {
	h, mem, _ := newTestAPI(t)
	mem.Down = true
	for _, p := range []string{"/api/events", "/api/stats?window=1h"} {
		rec := get(h, p, testToken)
		if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"internal error"`) || strings.Contains(rec.Body.String(), "unavailable") {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Body.String())
		}
	}
	rec := get(h, "/api/health", testToken)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"db_reachable":false`) || !strings.Contains(rec.Body.String(), `"degraded"`) {
		t.Errorf("health while db down: %s", rec.Body.String())
	}
}

func TestHealthStatsRulesAndNotFound(t *testing.T) {
	h, mem, _ := newTestAPI(t)
	_ = mem.Insert(context.Background(), []events.Event{
		{Time: time.Now().UTC(), Action: events.ActionBlocked, ClientIP: "1.2.3.4", Categories: []string{"xss"}},
	})

	rec := get(h, "/api/health", testToken)
	for _, want := range []string{`"status":"ok"`, `"buffer_depth":3`, `"events_dropped":1`, `"events_failed":2`, `"rules_loaded":17`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("health missing %s: %s", want, rec.Body.String())
		}
	}

	rec = get(h, "/api/stats?window=1h", testToken)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"blocked":1`) || !strings.Contains(rec.Body.String(), `"xss":1`) {
		t.Errorf("stats: %s", rec.Body.String())
	}
	if rec := get(h, "/api/stats?window=1y", testToken); rec.Code != 400 {
		t.Errorf("bad window: %d", rec.Code)
	}

	rec = get(h, "/api/rules", testToken)
	if !strings.Contains(rec.Body.String(), `"id":"sqli-001"`) {
		t.Errorf("rules: %s", rec.Body.String())
	}
	if rec := get(h, "/api/nope", testToken); rec.Code != 404 || !strings.Contains(rec.Body.String(), "not_found") {
		t.Errorf("404: %d %s", rec.Code, rec.Body.String())
	}
	req := httptest.NewRequest("POST", "/api/rules", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 405 {
		t.Errorf("POST on read-only endpoint: %d", rec.Code)
	}
}

// --- SSE: these use a real HTTP server so streaming behaves as in production. ---

func openStream(t *testing.T, srv *httptest.Server, ctx context.Context) (*http.Response, *bufio.Reader) {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events/stream", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp, bufio.NewReader(resp.Body)
}

// readUntil returns the first line starting with prefix (or fails after a timeout).
func readUntil(t *testing.T, r *bufio.Reader, prefix string) string {
	t.Helper()
	got := make(chan string, 1)
	go func() {
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				got <- "ERR:" + err.Error()
				return
			}
			if strings.HasPrefix(line, prefix) {
				got <- line
				return
			}
		}
	}()
	select {
	case l := <-got:
		return l
	case <-time.After(2 * time.Second):
		t.Fatalf("no line starting with %q", prefix)
		return ""
	}
}

func waitSubs(t *testing.T, hub *events.Hub, n int) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if hub.Count() == n {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("subscribers = %d, want %d", hub.Count(), n)
}

func TestStreamDeliversEventsAndHeartbeats(t *testing.T) {
	h, _, hub := newTestAPI(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, r := openStream(t, srv, ctx)
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("status %d type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	waitSubs(t, hub, 1)

	hub.Publish(events.Event{RequestID: "live-1", Action: events.ActionBlocked})
	line := readUntil(t, r, "data: ")
	if !strings.Contains(line, `"request_id":"live-1"`) {
		t.Errorf("event line: %q", line)
	}
	readUntil(t, r, ": heartbeat") // heartbeat interval is 30ms in tests
}

func TestStreamCleansUpOnDisconnect(t *testing.T) {
	h, _, hub := newTestAPI(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	resp, _ := openStream(t, srv, ctx)
	waitSubs(t, hub, 1)
	cancel() // client goes away
	resp.Body.Close()
	waitSubs(t, hub, 0)
}

func TestStreamLimitsAndShutdown(t *testing.T) {
	h, _, hub := newTestAPI(t) // hub allows 2 subscribers
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	r1, b1 := openStream(t, srv, ctx)
	defer r1.Body.Close()
	r2, _ := openStream(t, srv, ctx)
	defer r2.Body.Close()
	waitSubs(t, hub, 2)
	r3, _ := openStream(t, srv, ctx)
	r3.Body.Close()
	if r3.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("third subscriber: %d, want 503", r3.StatusCode)
	}

	// Shutdown: hub.Close ends open streams so the server can stop.
	hub.Close()
	if line := readUntil(t, b1, "ERR:"); !strings.Contains(line, "EOF") {
		t.Errorf("stream should end with EOF, got %q", line)
	}
}

func TestStreamNeedsToken(t *testing.T) {
	h, _, _ := newTestAPI(t)
	if rec := get(h, "/api/events/stream", ""); rec.Code != 401 {
		t.Errorf("stream without token: %d", rec.Code)
	}
}
