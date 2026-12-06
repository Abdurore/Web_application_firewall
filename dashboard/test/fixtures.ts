// Sample API data for tests.
import type { Health, Rule, Stats, WafEvent } from "../src/api/types";

export const XSS_EXCERPT = `<img src=x onerror="window.__pwned=1"><script>window.__pwned=2</script>`;

export function makeEvent(over: Partial<WafEvent> = {}): WafEvent {
  return {
    id: 1,
    time: "2026-12-06T10:00:00Z",
    request_id: "req-0001",
    method: "GET",
    path: "/search",
    client_ip: "127.0.0.1",
    score: 0,
    matched_rule_ids: [],
    categories: [],
    action: "allowed",
    mode: "block",
    upstream_status: 200,
    duration_ms: 3,
    excerpt: "",
    ...over,
  };
}

export const blockedXss = makeEvent({
  id: 2,
  request_id: "req-xss",
  path: "/search",
  score: 10,
  matched_rule_ids: ["xss-001"],
  categories: ["xss"],
  action: "blocked",
  upstream_status: 0,
  excerpt: XSS_EXCERPT,
});

export const health: Health = {
  status: "ok",
  db_reachable: true,
  buffer_depth: 0,
  events_dropped: 2,
  events_failed: 1,
  rules_loaded: 17,
  live_subscribers: 0,
};

export const stats: Stats = {
  window: "1h",
  since: "2026-12-06T09:00:00Z",
  bucket_seconds: 300,
  totals_by_action: { allowed: 30, blocked: 9, blocked_oversize: 1, would_block: 0 },
  by_category: { sqli: 6, xss: 3, "path-traversal": 2 },
  top_ips: [
    { ip: "127.0.0.1", total: 35, blocked: 8 },
    { ip: "10.0.0.7", total: 5, blocked: 2 },
  ],
  series: [
    { start: "2026-12-06T09:55:00Z", allowed: 20, blocked: 2, would_block: 0 },
    { start: "2026-12-06T10:00:00Z", allowed: 10, blocked: 8, would_block: 0 },
  ],
};

export const rules: Rule[] = [
  { id: "sqli-001", name: "Tautology", category: "sqli", pattern: "or 1=1", score: 5, enabled: true, targets: null },
  { id: "sqli-002", name: "Union select", category: "sqli", pattern: "union\\s+select", score: 5, enabled: false, targets: null },
  { id: "xss-001", name: "Script tag", category: "xss", pattern: "<script", score: 5, enabled: true, targets: ["query", "body"] },
];
