package admin

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

// The token itself is validated at startup by config.Load (min 24 characters).

// RequireToken lets a request through only with "Authorization: Bearer <ADMIN_TOKEN>".
//
// Why hash then compare in constant time? A normal == stops at the first different
// byte, so response timing leaks how much of a guess was right. subtle.ConstantTimeCompare
// always takes the same time, and comparing fixed-size SHA-256 digests also hides the
// token's length. This is the only file to replace when real logins arrive (weeks 5-6).
func RequireToken(token string, next http.Handler) http.Handler {
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(got))
		if !ok || subtle.ConstantTimeCompare(sum[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="sentinel-admin"`)
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
			return
		}
		next.ServeHTTP(w, r)
	})
}
