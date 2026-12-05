// Package store saves and queries events. The Store interface lets the admin API and
// tests use either the real Postgres store or the in-memory Memory store.
package store

import (
	"context"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
)

// Filter selects events for the admin API. Zero values mean "no filter".
type Filter struct {
	Action   string
	Category string
	IP       string
	Since    time.Time // inclusive
	Until    time.Time // exclusive
	Q        string    // substring of path, excerpt or request_id
	Limit    int       // already validated: 1..200
	Cursor   int64     // return events with id < Cursor (0 = start from newest)
}

// Window is a stats time range and the size of each chart bucket.
type Window struct {
	Name   string
	Span   time.Duration
	Bucket time.Duration
}

// Windows are the only ranges the API accepts.
var Windows = map[string]Window{
	"1h":  {"1h", time.Hour, 5 * time.Minute},
	"24h": {"24h", 24 * time.Hour, time.Hour},
	"7d":  {"7d", 7 * 24 * time.Hour, 6 * time.Hour},
}

// IPCount is one row of the "top IPs" table.
type IPCount struct {
	IP      string `json:"ip"`
	Total   int64  `json:"total"`
	Blocked int64  `json:"blocked"`
}

// Bucket is one point on the allowed-vs-blocked chart.
type Bucket struct {
	Start      time.Time `json:"start"`
	Allowed    int64     `json:"allowed"`
	Blocked    int64     `json:"blocked"` // includes blocked_oversize
	WouldBlock int64     `json:"would_block"`
}

// Stats is the summary the dashboard charts are drawn from.
type Stats struct {
	Window         string           `json:"window"`
	Since          time.Time        `json:"since"`
	BucketSeconds  int              `json:"bucket_seconds"`
	TotalsByAction map[string]int64 `json:"totals_by_action"`
	ByCategory     map[string]int64 `json:"by_category"`
	TopIPs         []IPCount        `json:"top_ips"`
	Series         []Bucket         `json:"series"`
}

// Store is everything the gateway needs from event storage.
type Store interface {
	Insert(ctx context.Context, evs []events.Event) error
	// Query returns matching events newest first, plus the cursor for the next page (0 = no more).
	Query(ctx context.Context, f Filter) ([]events.Event, int64, error)
	Stats(ctx context.Context, w Window, now time.Time) (Stats, error)
	DeleteOlderThan(ctx context.Context, t time.Time) (int64, error)
	Ping(ctx context.Context) error
}

// bucketOrigin is the fixed point buckets are aligned to (same as Postgres date_bin calls below).
var bucketOrigin = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// bucketStart rounds t down to the start of its bucket.
func bucketStart(t time.Time, size time.Duration) time.Time {
	n := t.Sub(bucketOrigin) / size
	return bucketOrigin.Add(n * size)
}

// emptySeries returns one zero bucket per step from since to now, so charts have no gaps.
func emptySeries(since, now time.Time, size time.Duration) []Bucket {
	var out []Bucket
	for b := bucketStart(since, size); !b.After(now); b = b.Add(size) {
		out = append(out, Bucket{Start: b})
	}
	return out
}

func isBlocked(action string) bool {
	return action == events.ActionBlocked || action == events.ActionBlockedOversize
}

// Compile-time checks that both types satisfy the interface.
var (
	_ Store = (*Postgres)(nil)
	_ Store = (*Memory)(nil)
)
