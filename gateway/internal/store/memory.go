package store

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
)

// Memory is an in-memory Store used by tests (and handy for local experiments).
// It mimics the Postgres store's behaviour closely enough for the API tests.
type Memory struct {
	mu     sync.Mutex
	evs    []events.Event
	nextID int64
	Down   bool // when true every call fails, like an unreachable database
}

var errDown = errors.New("store unavailable")

func (m *Memory) Insert(_ context.Context, evs []events.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return errDown
	}
	for _, e := range evs {
		m.nextID++
		e.ID = m.nextID
		m.evs = append(m.evs, e)
	}
	return nil
}

func (m *Memory) Ping(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return errDown
	}
	return nil
}

func (m *Memory) Query(_ context.Context, f Filter) ([]events.Event, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return nil, 0, errDown
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	out := []events.Event{}
	for i := len(m.evs) - 1; i >= 0; i-- { // newest first
		e := m.evs[i]
		switch {
		case f.Action != "" && e.Action != f.Action,
			f.Category != "" && !contains(e.Categories, f.Category),
			f.IP != "" && e.ClientIP != f.IP,
			!f.Since.IsZero() && e.Time.Before(f.Since),
			!f.Until.IsZero() && !e.Time.Before(f.Until),
			f.Cursor > 0 && e.ID >= f.Cursor,
			f.Q != "" && !containsFold(e.Path, f.Q) && !containsFold(e.Excerpt, f.Q) && !containsFold(e.RequestID, f.Q):
			continue
		}
		out = append(out, e)
		if len(out) > limit {
			break
		}
	}
	var next int64
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].ID
	}
	return out, next, nil
}

func (m *Memory) Stats(_ context.Context, w Window, now time.Time) (Stats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	since := now.Add(-w.Span)
	s := Stats{
		Window: w.Name, Since: since, BucketSeconds: int(w.Bucket.Seconds()),
		TotalsByAction: map[string]int64{}, ByCategory: map[string]int64{}, TopIPs: []IPCount{},
		Series: emptySeries(since, now, w.Bucket),
	}
	if m.Down {
		return s, errDown
	}
	ips := map[string]*IPCount{}
	for _, e := range m.evs {
		if e.Time.Before(since) {
			continue
		}
		s.TotalsByAction[e.Action]++
		for _, c := range e.Categories {
			s.ByCategory[c]++
		}
		if ips[e.ClientIP] == nil {
			ips[e.ClientIP] = &IPCount{IP: e.ClientIP}
		}
		ips[e.ClientIP].Total++
		if isBlocked(e.Action) {
			ips[e.ClientIP].Blocked++
		}
		start := bucketStart(e.Time, w.Bucket)
		for i := range s.Series {
			if s.Series[i].Start.Equal(start) {
				switch {
				case e.Action == events.ActionAllowed:
					s.Series[i].Allowed++
				case isBlocked(e.Action):
					s.Series[i].Blocked++
				case e.Action == events.ActionWouldBlock:
					s.Series[i].WouldBlock++
				}
			}
		}
	}
	for _, ic := range ips {
		s.TopIPs = append(s.TopIPs, *ic)
	}
	sort.Slice(s.TopIPs, func(i, j int) bool {
		if s.TopIPs[i].Total != s.TopIPs[j].Total {
			return s.TopIPs[i].Total > s.TopIPs[j].Total
		}
		return s.TopIPs[i].IP < s.TopIPs[j].IP
	})
	if len(s.TopIPs) > 10 {
		s.TopIPs = s.TopIPs[:10]
	}
	return s, nil
}

func (m *Memory) DeleteOlderThan(_ context.Context, t time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		return 0, errDown
	}
	kept := m.evs[:0]
	var n int64
	for _, e := range m.evs {
		if e.Time.Before(t) {
			n++
			continue
		}
		kept = append(kept, e)
	}
	m.evs = kept
	return n, nil
}

// Len returns how many events are stored (test helper).
func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.evs)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}
