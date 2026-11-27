// Package waf is the HTTP middleware that inspects each request, scores it,
// then blocks it (403) or lets it through, logging one JSON event either way.
package waf

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/requestid"
	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
)

// Settings are the runtime knobs for the middleware.
type Settings struct {
	Mode      string // "block" or "detect"
	Threshold int
	MaxBody   int64
}

// statusRecorder remembers the status code the upstream wrote, for the log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Middleware wraps next (the reverse proxy) with inspection.
func Middleware(next http.Handler, st Settings, holder *rules.Holder, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := requestid.FromContext(r.Context())
		// Client IP comes from the TCP connection only. X-Forwarded-For is attacker-controlled.
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}

		emit := func(action string, v rules.Verdict, upstream int) {
			level := slog.LevelInfo
			if action != "allow" {
				level = slog.LevelWarn
			}
			log.LogAttrs(r.Context(), level, "request",
				slog.String("request_id", id),
				slog.String("method", r.Method),
				slog.String("path", truncate(r.URL.Path, 256)),
				slog.String("client_ip", ip),
				slog.Int("score", v.Score),
				slog.Any("matched_rules", v.Matches),
				slog.String("action", action),
				slog.String("mode", st.Mode),
				slog.Int("upstream_status", upstream),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			)
		}

		// Oversized bodies are rejected, never skipped: otherwise padding a request
		// past the limit would bypass inspection.
		var body []byte
		if r.ContentLength > st.MaxBody {
			reject(w, id, http.StatusRequestEntityTooLarge)
			emit("block", rules.Verdict{Matches: []string{"body-too-large"}}, 0)
			return
		}
		if r.Body != nil && r.Body != http.NoBody {
			body, err = io.ReadAll(io.LimitReader(r.Body, st.MaxBody+1))
			if err != nil {
				reject(w, id, http.StatusBadRequest)
				emit("block", rules.Verdict{Matches: []string{"body-read-error"}}, 0)
				return
			}
			if int64(len(body)) > st.MaxBody {
				reject(w, id, http.StatusRequestEntityTooLarge)
				emit("block", rules.Verdict{Matches: []string{"body-too-large"}}, 0)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body)) // put it back for the proxy
		}

		v := holder.Get().Evaluate(inputs(r, body))
		over := v.Score >= st.Threshold

		if over && st.Mode == "block" {
			reject(w, id, http.StatusForbidden)
			emit("block", v, 0)
			return
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		action := "allow"
		if over { // detect mode: log what we would have done
			action = "would_block"
		}
		emit(action, v, rec.status)
	})
}

// inputs lists every attacker-controlled part of the request worth inspecting.
func inputs(r *http.Request, body []byte) []rules.Input {
	in := []rules.Input{
		{Location: "path", Value: r.URL.EscapedPath()}, // escaped form: encoded tricks stay visible
		{Location: "query", Value: r.URL.RawQuery},
	}
	if len(body) > 0 {
		in = append(in, rules.Input{Location: "body", Value: string(body)})
	}
	for _, h := range []string{"User-Agent", "Referer", "Cookie"} {
		if v := r.Header.Get(h); v != "" {
			in = append(in, rules.Input{Location: "header", Value: v})
		}
	}
	return in
}

// reject writes a generic JSON error. It never says which rule fired (that would help attackers tune bypasses).
func reject(w http.ResponseWriter, id string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"blocked":true,"request_id":%q}`+"\n", id)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "..."
}
