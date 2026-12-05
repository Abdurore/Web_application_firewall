// Package waf is the HTTP middleware that inspects each request, scores it,
// then blocks it (403) or lets it through, producing one event either way.
package waf

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
	"github.com/abdurore/web_application_firewall/gateway/internal/requestid"
	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
)

// Settings are the runtime knobs for the middleware.
type Settings struct {
	Mode      string // "block" or "detect"
	Threshold int
	MaxBody   int64
}

// Sink receives every finished event (the Recorder in production, a slice in tests).
// Record must not block.
type Sink interface {
	Record(ev events.Event)
}

// statusRecorder remembers the status code the upstream wrote, for the event.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Middleware wraps next (the reverse proxy) with inspection.
func Middleware(next http.Handler, st Settings, holder *rules.Holder, log *slog.Logger, sink Sink) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// Client IP comes from the TCP connection only. X-Forwarded-For is attacker-controlled.
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		ev := events.Event{
			Time:      start.UTC(),
			RequestID: requestid.FromContext(r.Context()),
			Method:    r.Method,
			Path:      truncate(r.URL.Path, maxExcerpt),
			ClientIP:  ip,
			Mode:      st.Mode,
		}
		// finish fills in the outcome, logs it and hands it to the sink. Called exactly once.
		finish := func(action string, v rules.Verdict, upstream int, exc string) {
			ev.Action = action
			ev.Score = v.Score
			ev.MatchedRuleIDs = nonNil(v.Matches)
			ev.Categories = nonNil(v.Categories)
			ev.UpstreamStatus = upstream
			ev.Excerpt = exc
			ev.DurationMS = time.Since(start).Milliseconds()
			logEvent(log, r, ev)
			sink.Record(ev)
		}

		// Oversized bodies are rejected, never skipped: otherwise padding a request
		// past the limit would bypass inspection. This applies in detect mode too.
		if r.ContentLength > st.MaxBody {
			reject(w, ev.RequestID, http.StatusRequestEntityTooLarge)
			finish(events.ActionBlockedOversize, rules.Verdict{}, 0, "[request body over size limit]")
			return
		}
		var body []byte
		if r.Body != nil && r.Body != http.NoBody {
			body, err = io.ReadAll(io.LimitReader(r.Body, st.MaxBody+1))
			if err != nil {
				reject(w, ev.RequestID, http.StatusBadRequest)
				finish(events.ActionBlocked, rules.Verdict{}, 0, "[request body could not be read]")
				return
			}
			if int64(len(body)) > st.MaxBody {
				reject(w, ev.RequestID, http.StatusRequestEntityTooLarge)
				finish(events.ActionBlockedOversize, rules.Verdict{}, 0, "[request body over size limit]")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body)) // put it back for the proxy
		}

		v := holder.Get().Evaluate(inputs(r, body))
		over := v.Score >= st.Threshold

		if over && st.Mode == "block" {
			reject(w, ev.RequestID, http.StatusForbidden)
			finish(events.ActionBlocked, v, 0, excerpt(v.Top))
			return
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		action := events.ActionAllowed
		if over { // detect mode: log what we would have done
			action = events.ActionWouldBlock
		}
		finish(action, v, rec.status, excerpt(v.Top))
	})
}

// logEvent writes the event as one JSON log line (stdout), at WARN for anything not allowed.
func logEvent(log *slog.Logger, r *http.Request, ev events.Event) {
	level := slog.LevelInfo
	if ev.Action != events.ActionAllowed {
		level = slog.LevelWarn
	}
	log.LogAttrs(r.Context(), level, "request",
		slog.String("request_id", ev.RequestID),
		slog.String("method", ev.Method),
		slog.String("path", ev.Path),
		slog.String("client_ip", ev.ClientIP),
		slog.Int("score", ev.Score),
		slog.Any("matched_rules", ev.MatchedRuleIDs),
		slog.Any("categories", ev.Categories),
		slog.String("action", ev.Action),
		slog.String("mode", ev.Mode),
		slog.Int("upstream_status", ev.UpstreamStatus),
		slog.Int64("duration_ms", ev.DurationMS),
		slog.String("excerpt", ev.Excerpt),
	)
}

// nonNil turns a nil slice into an empty one, so JSON shows [] instead of null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// reject writes a generic JSON error. It never says which rule fired (that would help attackers tune bypasses).
func reject(w http.ResponseWriter, id string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"blocked":true,"request_id":%q}`+"\n", id)
}
