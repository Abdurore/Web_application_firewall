package rules

import (
	"context"
	"log/slog"
	"os"
	"sync/atomic"
	"time"
)

// Holder keeps the current RuleSet and swaps it atomically on reload, so a request
// always sees either the complete old rules or the complete new rules, never a mix.
type Holder struct {
	current atomic.Pointer[RuleSet]

	// File state when the active rules were loaded. Recorded at load time (not when
	// Watch starts) so a change made in between is never missed.
	lastMod  time.Time
	lastSize int64
}

// NewHolder loads the file once; it fails if the initial rules are invalid.
func NewHolder(path string) (*Holder, error) {
	h := &Holder{lastSize: -1}
	if st, err := os.Stat(path); err == nil {
		h.lastMod, h.lastSize = st.ModTime(), st.Size()
	}
	rs, err := LoadFile(path)
	if err != nil {
		return nil, err
	}
	h.current.Store(rs)
	return h, nil
}

// Get returns the active rules.
func (h *Holder) Get() *RuleSet { return h.current.Load() }

// Set replaces the active rules (used by tests and the watcher).
func (h *Holder) Set(rs *RuleSet) { h.current.Store(rs) }

// Watch polls the file and reloads when it changes. It runs until ctx is cancelled.
// Invalid new rules are rejected and the old rules stay active.
func (h *Holder) Watch(ctx context.Context, path string, every time.Duration, log *slog.Logger) {
	lastMod, lastSize := h.lastMod, h.lastSize // only this goroutine touches them from here on
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			st, err := os.Stat(path)
			if err != nil || (st.ModTime().Equal(lastMod) && st.Size() == lastSize) {
				continue
			}
			lastMod, lastSize = st.ModTime(), st.Size()
			rs, err := LoadFile(path)
			if err != nil {
				log.Error("rules reload rejected, keeping old rules", "error", err.Error())
				continue
			}
			h.Set(rs)
			log.Info("rules reloaded", "count", len(rs.Rules))
		}
	}
}
