package admin

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
	"github.com/abdurore/web_application_firewall/gateway/internal/store"
)

// GET /api/health
func (a *api) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	dbOK := a.Store.Ping(ctx) == nil
	status := "ok"
	if !dbOK {
		status = "degraded" // still protecting traffic, just not storing events
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":           status,
		"db_reachable":     dbOK,
		"buffer_depth":     a.Recorder.Depth(),
		"events_dropped":   a.Recorder.Dropped(),
		"events_failed":    a.Recorder.Failed(),
		"rules_loaded":     len(a.Rules.Get().Rules),
		"live_subscribers": a.Hub.Count(),
	})
}

const (
	defaultLimit = 50
	maxLimit     = 200
	maxQ         = 100
)

var (
	validActions  = map[string]bool{events.ActionAllowed: true, events.ActionBlocked: true, events.ActionWouldBlock: true, events.ActionBlockedOversize: true}
	categoryShape = regexp.MustCompile(`^[a-z-]{1,32}$`)
)

// parseFilter turns query parameters into a store.Filter, rejecting anything unexpected.
// Validation here is the first line of defence; the store's parameterised SQL is the second.
func parseFilter(q url.Values) (store.Filter, error) {
	f := store.Filter{Limit: defaultLimit}
	if v := q.Get("action"); v != "" {
		if !validActions[v] {
			return f, fmt.Errorf("invalid 'action': use allowed, blocked, would_block or blocked_oversize")
		}
		f.Action = v
	}
	if v := q.Get("category"); v != "" {
		if !categoryShape.MatchString(v) {
			return f, fmt.Errorf("invalid 'category'")
		}
		f.Category = v
	}
	if v := q.Get("ip"); v != "" {
		addr, err := netip.ParseAddr(v)
		if err != nil {
			return f, fmt.Errorf("invalid 'ip'")
		}
		f.IP = addr.String()
	}
	for _, p := range []struct {
		name string
		dst  *time.Time
	}{{"since", &f.Since}, {"until", &f.Until}} {
		if v := q.Get(p.name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return f, fmt.Errorf("invalid '%s': use RFC3339, e.g. 2026-12-05T10:00:00Z", p.name)
			}
			*p.dst = t
		}
	}
	if !f.Since.IsZero() && !f.Until.IsZero() && !f.Until.After(f.Since) {
		return f, fmt.Errorf("'until' must be after 'since'")
	}
	if v := q.Get("q"); v != "" {
		if len(v) > maxQ {
			return f, fmt.Errorf("'q' is longer than %d characters", maxQ)
		}
		f.Q = v
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, fmt.Errorf("invalid 'limit': use 1-%d", maxLimit)
		}
		f.Limit = min(n, maxLimit)
	}
	if v := q.Get("cursor"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			return f, fmt.Errorf("invalid 'cursor'")
		}
		f.Cursor = n
	}
	return f, nil
}

// GET /api/events
func (a *api) listEvents(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	evs, next, err := a.Store.Query(r.Context(), f)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	resp := map[string]any{"events": evs, "next_cursor": nil}
	if next > 0 {
		resp["next_cursor"] = strconv.FormatInt(next, 10)
	}
	writeJSON(w, http.StatusOK, resp)
}

// GET /api/stats?window=1h|24h|7d
func (a *api) stats(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("window")
	if name == "" {
		name = "24h"
	}
	win, ok := store.Windows[name]
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid 'window': use 1h, 24h or 7d")
		return
	}
	s, err := a.Store.Stats(r.Context(), win, a.Now().UTC())
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

type ruleView struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Pattern  string   `json:"pattern"`
	Score    int      `json:"score"`
	Enabled  bool     `json:"enabled"`
	Targets  []string `json:"targets"`
}

// GET /api/rules (read-only for now; editing comes with the rule UI in weeks 5-6)
func (a *api) listRules(w http.ResponseWriter, r *http.Request) {
	out := []ruleView{}
	for _, rl := range a.Rules.Get().Rules {
		targets := rl.Targets
		if targets == nil {
			targets = []string{}
		}
		out = append(out, ruleView{rl.ID, rl.Name, rl.Category, rl.Pattern, rl.Score, rl.Enabled, targets})
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": out})
}
