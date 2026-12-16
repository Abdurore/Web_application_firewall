//go:build integration

// Integration tests talk to a real PostgreSQL. They only build with:
//
//	DATABASE_URL=postgres://... go test -tags integration ./internal/store
//
// WARNING: they DROP the events and schema_migrations tables in that database.
package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
)

func setupPG(t *testing.T) *Postgres {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL must be set for integration tests")
	}
	ctx := context.Background()
	pg, err := NewPostgres(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	if _, err := pg.pool.Exec(ctx, "DROP TABLE IF EXISTS events, schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pg
}

func TestMigrateIsIdempotent(t *testing.T) {
	pg := setupPG(t)
	ctx := context.Background()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	var n int
	if err := pg.pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&n); err != nil || n != 1 {
		t.Errorf("schema_migrations rows = %d (err %v), want 1", n, err)
	}
}

// seed inserts a known set of events and returns the base time.
func seed(t *testing.T, pg *Postgres) time.Time {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	// Inserted in time order, like real traffic (ids grow with time).
	evs := []events.Event{
		{Time: now.Add(-48 * time.Hour), RequestID: "old", Method: "GET", Path: "/old", ClientIP: "10.0.0.9",
			MatchedRuleIDs: []string{}, Categories: []string{}, Action: "allowed", Mode: "block"},
		{Time: now.Add(-50 * time.Minute), RequestID: "r1", Method: "GET", Path: "/search", ClientIP: "10.0.0.1", Score: 8,
			MatchedRuleIDs: []string{"xss-001", "xss-005"}, Categories: []string{"xss"}, Action: "blocked", Mode: "block", Excerpt: "q=<script>"},
		{Time: now.Add(-40 * time.Minute), RequestID: "r2", Method: "GET", Path: "/", ClientIP: "10.0.0.2",
			MatchedRuleIDs: []string{}, Categories: []string{}, Action: "allowed", Mode: "block", UpstreamStatus: 200},
		{Time: now.Add(-30 * time.Minute), RequestID: "r3", Method: "POST", Path: "/login", ClientIP: "10.0.0.1", Score: 12,
			MatchedRuleIDs: []string{"sqli-001"}, Categories: []string{"sqli"}, Action: "blocked", Mode: "block", Excerpt: "[request body]"},
		{Time: now.Add(-20 * time.Minute), RequestID: "r4", Method: "GET", Path: "/file", ClientIP: "::1", Score: 5,
			MatchedRuleIDs: []string{"pt-001"}, Categories: []string{"path-traversal"}, Action: "would_block", Mode: "detect", UpstreamStatus: 200, Excerpt: "name=50%_off"},
		{Time: now.Add(-10 * time.Minute), RequestID: "r5", Method: "POST", Path: "/upload", ClientIP: "10.0.0.3",
			MatchedRuleIDs: []string{}, Categories: []string{}, Action: "blocked_oversize", Mode: "block"},
	}
	if err := pg.Insert(context.Background(), evs); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return now
}

func ids(evs []events.Event) []string {
	var out []string
	for _, e := range evs {
		out = append(out, e.RequestID)
	}
	return out
}

func TestInsertAndQueryFilters(t *testing.T) {
	pg := setupPG(t)
	now := seed(t, pg)
	ctx := context.Background()

	tests := []struct {
		name string
		f    Filter
		want []string
	}{
		{"all newest first", Filter{Limit: 50}, []string{"r5", "r4", "r3", "r2", "r1", "old"}},
		{"action", Filter{Action: "blocked"}, []string{"r3", "r1"}},
		{"category", Filter{Category: "sqli"}, []string{"r3"}},
		{"ipv4", Filter{IP: "10.0.0.1"}, []string{"r3", "r1"}},
		{"ipv6", Filter{IP: "::1"}, []string{"r4"}},
		{"since/until", Filter{Since: now.Add(-45 * time.Minute), Until: now.Add(-15 * time.Minute)}, []string{"r4", "r3", "r2"}},
		{"q matches path", Filter{Q: "LOGIN"}, []string{"r3"}},
		{"q matches excerpt", Filter{Q: "script"}, []string{"r1"}},
		{"q % is literal", Filter{Q: "%_"}, []string{"r4"}},
		{"q injection attempt is just text", Filter{Q: "' OR 1=1 --"}, nil},
		{"combined", Filter{Action: "blocked", IP: "10.0.0.1", Category: "xss"}, []string{"r1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := pg.Query(ctx, tt.f)
			if err != nil {
				t.Fatal(err)
			}
			if g, w := ids(got), tt.want; len(g) != len(w) || (len(g) > 0 && !equal(g, w)) {
				t.Errorf("got %v, want %v", g, w)
			}
		})
	}

	// Round trip of every field.
	got, _, _ := pg.Query(ctx, Filter{Q: "r1"})
	e := got[0]
	if e.ClientIP != "10.0.0.1" || e.Score != 8 || len(e.MatchedRuleIDs) != 2 || e.Categories[0] != "xss" ||
		e.Excerpt != "q=<script>" || e.Method != "GET" || e.ID == 0 || !e.Time.Equal(now.Add(-50*time.Minute)) {
		t.Errorf("round trip mismatch: %+v", e)
	}
}

func equal(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCursorPagination(t *testing.T) {
	pg := setupPG(t)
	seed(t, pg)
	ctx := context.Background()
	var all []string
	cursor := int64(0)
	for page := 0; page < 10; page++ {
		evs, next, err := pg.Query(ctx, Filter{Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, ids(evs)...)
		if next == 0 {
			break
		}
		cursor = next
	}
	if want := []string{"r5", "r4", "r3", "r2", "r1", "old"}; !equal(all, want) || len(all) != len(want) {
		t.Errorf("paged = %v, want %v", all, want)
	}
}

func TestStats(t *testing.T) {
	pg := setupPG(t)
	now := seed(t, pg)
	s, err := pg.Stats(context.Background(), Windows["1h"], now)
	if err != nil {
		t.Fatal(err)
	}
	if s.TotalsByAction["blocked"] != 2 || s.TotalsByAction["allowed"] != 1 ||
		s.TotalsByAction["would_block"] != 1 || s.TotalsByAction["blocked_oversize"] != 1 {
		t.Errorf("totals = %v (the 48h-old event must be excluded)", s.TotalsByAction)
	}
	if s.ByCategory["xss"] != 1 || s.ByCategory["sqli"] != 1 || s.ByCategory["path-traversal"] != 1 {
		t.Errorf("categories = %v", s.ByCategory)
	}
	if len(s.TopIPs) == 0 || s.TopIPs[0].IP != "10.0.0.1" || s.TopIPs[0].Total != 2 || s.TopIPs[0].Blocked != 2 {
		t.Errorf("top ips = %+v", s.TopIPs)
	}
	var allowed, blocked, would int64
	for _, b := range s.Series {
		allowed += b.Allowed
		blocked += b.Blocked
		would += b.WouldBlock
	}
	if allowed != 1 || blocked != 3 || would != 1 {
		t.Errorf("series sums allowed=%d blocked=%d would=%d", allowed, blocked, would)
	}
	if len(s.Series) < 12 || len(s.Series) > 13 {
		t.Errorf("1h window with 5m buckets should have 12-13 buckets, got %d", len(s.Series))
	}
}

func TestDeleteOlderThan(t *testing.T) {
	pg := setupPG(t)
	now := seed(t, pg)
	n, err := pg.DeleteOlderThan(context.Background(), now.Add(-24*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("deleted %d (err %v), want 1", n, err)
	}
	left, _, _ := pg.Query(context.Background(), Filter{})
	if len(left) != 5 {
		t.Errorf("%d events left, want 5", len(left))
	}
}

func TestInsertRejectsUnknownAction(t *testing.T) {
	pg := setupPG(t)
	err := pg.Insert(context.Background(), []events.Event{{Time: time.Now(), RequestID: "x", Method: "GET", Path: "/",
		Action: "made_up", Mode: "block", MatchedRuleIDs: []string{}, Categories: []string{}}})
	if err == nil {
		t.Error("CHECK constraint should reject an unknown action")
	}
}
