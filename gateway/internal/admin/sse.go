package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
)

// GET /api/events/stream: Server-Sent Events.
//
// SSE is a plain HTTP response that never ends. The server writes text blocks:
//
//	data: {"request_id":"...","action":"blocked",...}\n\n   <- one event
//	: heartbeat\n\n                                          <- comment, keeps proxies from closing it
//
// Each viewer gets its own small queue from the hub. If a viewer falls too far behind,
// the hub drops it (its channel closes) and this handler returns; the client reconnects.
func (a *api) stream(w http.ResponseWriter, r *http.Request) {
	ch, unsubscribe, err := a.Hub.Subscribe()
	if errors.Is(err, events.ErrTooManySubscribers) || errors.Is(err, events.ErrHubClosed) {
		writeError(w, http.StatusServiceUnavailable, "unavailable", err.Error())
		return
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	defer unsubscribe() // always clean up, however we leave

	rc := http.NewResponseController(w)
	// The admin server has a write timeout to protect normal endpoints; a stream must outlive it.
	_ = rc.SetWriteDeadline(time.Time{})

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no") // tell nginx-style proxies not to buffer
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": connected\n\n")
	if err := rc.Flush(); err != nil {
		return
	}

	beat := time.NewTicker(a.Heartbeat)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done(): // client disconnected
			return
		case ev, ok := <-ch:
			if !ok { // dropped as too slow, or server shutting down
				return
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "data: %s\n\n", b)
		case <-beat.C:
			fmt.Fprint(w, ": heartbeat\n\n")
		}
		if err := rc.Flush(); err != nil {
			return // connection broken
		}
	}
}
