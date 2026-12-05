package events

import (
	"errors"
	"sync"
)

// Errors returned by Subscribe.
var (
	ErrTooManySubscribers = errors.New("too many live-stream subscribers")
	ErrHubClosed          = errors.New("live stream is shutting down")
)

const subscriberBuffer = 64 // events a slow subscriber may fall behind before being dropped

// Hub fans every event out to all live-stream subscribers.
// Rule: Publish never waits. A subscriber that cannot keep up is disconnected,
// so one slow browser can never slow down the gateway or the other viewers.
type Hub struct {
	mu     sync.Mutex
	subs   map[chan Event]struct{}
	max    int
	closed bool
}

// NewHub creates a hub allowing at most max simultaneous subscribers.
func NewHub(max int) *Hub {
	return &Hub{subs: map[chan Event]struct{}{}, max: max}
}

// Subscribe returns a channel of events and an unsubscribe function (safe to call
// more than once). The channel is closed when the subscriber is dropped or the hub closes.
func (h *Hub) Subscribe() (<-chan Event, func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, nil, ErrHubClosed
	}
	if len(h.subs) >= h.max {
		return nil, nil, ErrTooManySubscribers
	}
	ch := make(chan Event, subscriberBuffer)
	h.subs[ch] = struct{}{}
	unsubscribe := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.remove(ch)
	}
	return ch, unsubscribe, nil
}

// remove deletes and closes a subscriber. Caller must hold h.mu.
func (h *Hub) remove(ch chan Event) {
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
}

// Publish sends ev to every subscriber without blocking.
func (h *Hub) Publish(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default: // its buffer is full: it is too slow, drop it
			h.remove(ch)
		}
	}
}

// Count returns the number of current subscribers.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Close disconnects everyone and refuses new subscribers (used at shutdown,
// so long-lived streams don't keep the server from stopping).
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.subs {
		h.remove(ch)
	}
}
