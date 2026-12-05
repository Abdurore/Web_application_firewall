package admin

import (
	"encoding/json"
	"net/http"
)

// writeJSON sends v as JSON with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeError sends every error in the same shape:
//
//	{"error": {"code": "bad_request", "message": "invalid 'since': use RFC3339"}}
//
// Messages are for the API user. Internal details (SQL errors, stack traces) are
// logged, never sent: they would help an attacker map the system.
func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg}})
}
