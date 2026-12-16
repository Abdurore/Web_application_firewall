// Package admin is the gateway's management API. It runs on its own port (default
// 127.0.0.1:9090), separate from visitor traffic, and every /api route needs a token.
package admin

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
	"github.com/abdurore/web_application_firewall/gateway/internal/store"
)

// RecorderStats is what /api/health reports about the event pipeline.
type RecorderStats interface {
	Depth() int
	Dropped() int64
	Failed() int64
}

// Deps are everything the handlers need. Passing them in (instead of using globals)
// lets tests plug in fakes.
type Deps struct {
	Store     store.Store
	Rules     *rules.Holder
	Recorder  RecorderStats
	Hub       *events.Hub
	Token     string
	Origin    string // DASHBOARD_ORIGIN
	Log       *slog.Logger
	Heartbeat time.Duration // SSE keep-alive interval (default 15s)
	Now       func() time.Time
}

// Handler builds the admin API:  CORS -> token check -> routes.
func Handler(d Deps) http.Handler {
	if d.Heartbeat <= 0 {
		d.Heartbeat = 15 * time.Second
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	a := &api{d}
	routes := map[string]http.HandlerFunc{
		"/api/health":        a.health,
		"/api/events":        a.listEvents,
		"/api/events/stream": a.stream,
		"/api/stats":         a.stats,
		"/api/rules":         a.listRules,
	}
	mux := http.NewServeMux()
	for path, h := range routes {
		// Go 1.22+ pattern syntax: "METHOD /path". Every endpoint is read-only (GET).
		mux.HandleFunc("GET "+path, h)
	}
	// Everything else ends here, so errors keep the same JSON shape.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if _, known := routes[r.URL.Path]; known {
			w.Header().Set("Allow", "GET")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
			return
		}
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	return CORS(d.Origin, RequireToken(d.Token, mux))
}

type api struct{ Deps }

// internalError logs the real cause and sends the client a generic message.
func (a *api) internalError(w http.ResponseWriter, r *http.Request, err error) {
	a.Log.Error("admin api error", "path", r.URL.Path, "error", err.Error())
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}
