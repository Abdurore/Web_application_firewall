// Package requestid gives every request a unique ID that appears in logs,
// the 403 page and the upstream request, so one request can be traced end to end.
package requestid

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
)

type ctxKey struct{}

// Only accept caller-supplied IDs that are short and boring (stops log injection).
var safe = regexp.MustCompile(`^[a-zA-Z0-9-]{1,64}$`)

// New returns 16 random hex characters.
func New() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Middleware attaches an ID to the request context, the response and the upstream request.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !safe.MatchString(id) {
			id = New()
		}
		r.Header.Set("X-Request-ID", id) // forwarded to the upstream
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

// FromContext returns the request ID, or "" if none was set.
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}
