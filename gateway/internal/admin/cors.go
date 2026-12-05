package admin

import "net/http"

// CORS allows the dashboard (and only the dashboard) to call this API from a browser.
//
// Browsers send a "preflight" OPTIONS request before a cross-origin request that carries
// an Authorization header. Preflights never include the token, so they are answered
// here, before the auth check. Any other origin gets no CORS headers, and the browser
// then refuses to hand the response to that page.
func CORS(allowedOrigin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := origin != "" && origin == allowedOrigin
		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if !allowed {
				writeError(w, http.StatusForbidden, "forbidden", "origin not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
