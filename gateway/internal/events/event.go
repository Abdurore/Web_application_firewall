// Package events defines the security event the gateway produces for every request,
// the non-blocking recorder that saves events in batches, and the hub that fans them
// out to live (SSE) subscribers.
package events

import "time"

// Actions a request can end with.
const (
	ActionAllowed         = "allowed"
	ActionBlocked         = "blocked"
	ActionWouldBlock      = "would_block"      // detect mode: we would have blocked
	ActionBlockedOversize = "blocked_oversize" // body over the size limit
)

// Event is one gateway decision. The same struct is written to the JSON log, stored in
// Postgres and sent over the live stream, so all three always agree.
//
// Privacy: no cookie values, Authorization header, request bodies or passwords ever
// land here. Excerpt is built by waf.excerpt, which redacts those.
type Event struct {
	ID             int64     `json:"id,omitempty"` // set by the database; 0 on the live stream
	Time           time.Time `json:"time"`
	RequestID      string    `json:"request_id"`
	Method         string    `json:"method"`
	Path           string    `json:"path"`
	ClientIP       string    `json:"client_ip"`
	Score          int       `json:"score"`
	MatchedRuleIDs []string  `json:"matched_rule_ids"`
	Categories     []string  `json:"categories"`
	Action         string    `json:"action"`
	Mode           string    `json:"mode"`
	UpstreamStatus int       `json:"upstream_status"`
	DurationMS     int64     `json:"duration_ms"`
	Excerpt        string    `json:"excerpt"`
}
