// TypeScript mirror of the JSON the gateway admin API returns.
// Source of truth: gateway/internal/events/event.go, gateway/internal/store/store.go and
// gateway/internal/admin/handlers.go. Keep these in sync when the Go structs change.

export type Action = "allowed" | "blocked" | "would_block" | "blocked_oversize";
export const ACTIONS: Action[] = ["allowed", "blocked", "would_block", "blocked_oversize"];

/** One WAF decision (events.Event in Go). Same shape in /api/events and the live stream. */
export interface WafEvent {
  id?: number; // set by the database; absent on the live stream
  time: string; // RFC3339
  request_id: string;
  method: string;
  path: string;
  client_ip: string;
  score: number;
  matched_rule_ids: string[] | null;
  categories: string[] | null;
  action: Action;
  mode: string;
  upstream_status: number;
  duration_ms: number;
  excerpt: string;
}

export interface EventsPage {
  events: WafEvent[];
  next_cursor: string | null;
}

export type Window = "1h" | "24h" | "7d";
export const WINDOWS: Window[] = ["1h", "24h", "7d"];

export interface Bucket {
  start: string;
  allowed: number;
  blocked: number; // includes blocked_oversize
  would_block: number;
}

export interface Stats {
  window: Window;
  since: string;
  bucket_seconds: number;
  totals_by_action: Partial<Record<Action, number>>;
  by_category: Record<string, number>;
  top_ips: { ip: string; total: number; blocked: number }[];
  series: Bucket[];
}

export interface Rule {
  id: string;
  name: string;
  category: string;
  pattern: string;
  score: number;
  enabled: boolean;
  targets: string[] | null;
}

export interface Health {
  status: "ok" | "degraded";
  db_reachable: boolean;
  buffer_depth: number;
  events_dropped: number;
  events_failed: number;
  rules_loaded: number;
  live_subscribers: number;
}

/** Filters accepted by GET /api/events. All optional. */
export interface EventFilter {
  action?: string;
  category?: string;
  ip?: string;
  since?: string; // RFC3339
  until?: string; // RFC3339
  q?: string;
  limit?: string;
  cursor?: string;
}
