# Sentinel WAF

A web application firewall that sits in front of a website, inspects every request, blocks common attacks (SQL injection, XSS, path traversal) and stores every decision in PostgreSQL, and exposes events, statistics and a live stream through an authenticated admin API. A dashboard, rate limiting and an ML anomaly scorer are planned (see the roadmap in `CLAUDE.md`).

> **WARNING: `demo-site/` is deliberately vulnerable** (SQL injection, reflected XSS, path traversal). It exists only as a protected target and practice site. Docker Compose publishes no host port for it. Never deploy or expose it publicly.

## Quick start

```bash
cp .env.example .env        # then set POSTGRES_PASSWORD and ADMIN_TOKEN (openssl rand -hex 32)
docker compose up --build
```

Only the gateway is published: the proxy on `127.0.0.1:8080` and the admin API on `127.0.0.1:9090`.

```bash
# Normal traffic passes (200)
curl -i "http://127.0.0.1:8080/search?q=hello"
curl -i "http://127.0.0.1:8080/search?q=O'Brien"

# Attacks are blocked (403 + request id)
curl -i --data-urlencode "username=admin' OR 1=1--" -d "password=x" http://127.0.0.1:8080/login
curl -i "http://127.0.0.1:8080/search?q=<script>alert(1)</script>"
curl -i "http://127.0.0.1:8080/file?name=../secret/flag.txt"
curl -i "http://127.0.0.1:8080/file?name=..%252fsecret%252fflag.txt"   # double-encoded
```

Generate a mix of clean and attack traffic (localhost targets only):
```bash
scripts/generate-traffic.sh 5
```

## Admin API (`127.0.0.1:9090`, every route needs the token)
```bash
TOKEN=...   # the ADMIN_TOKEN from .env
H="Authorization: Bearer $TOKEN"
curl -H "$H" http://127.0.0.1:9090/api/health                       # status, buffer, dropped/failed events, db reachable
curl -H "$H" "http://127.0.0.1:9090/api/events?action=blocked&limit=20"
curl -H "$H" "http://127.0.0.1:9090/api/events?category=xss&since=2026-12-01T00:00:00Z"
curl -H "$H" "http://127.0.0.1:9090/api/stats?window=1h"            # 1h | 24h | 7d
curl -H "$H" http://127.0.0.1:9090/api/rules
curl -N -H "$H" http://127.0.0.1:9090/api/events/stream             # live Server-Sent Events
```
`/api/events` filters: `action` (allowed, blocked, would_block, blocked_oversize), `category`, `ip`, `since`, `until` (RFC3339), `q` (text in path/excerpt/request id), `limit` (max 200), `cursor` (from `next_cursor`).

Privacy: request bodies, cookie values, the Authorization header and password-like parameters are never stored. See `docs/LEARNING.md`.

## How it works
1. `requestid` gives the request an ID.
2. `waf` collects path, query, body and a few headers, and rejects bodies over 1 MB (413).
3. `normalize` canonicalises each piece (decode repeatedly, lowercase, strip comments, collapse whitespace).
4. `rules` matches the text against `gateway/rules.yaml` and sums scores.
5. Score >= threshold: 403 in `block` mode; in `detect` mode the request is forwarded and logged as `would_block`.
6. Every decision becomes one event: a JSON log line, a live-stream message, and (written in batches in the background) a Postgres row. If Postgres is down the gateway keeps blocking; only history is lost, and `/api/health` reports it.

## Configuration (env vars)
| Variable | Default | Meaning |
|---|---|---|
| `WAF_MODE` | `block` | `block` or `detect` (log only) |
| `WAF_THRESHOLD` | `5` | block when total score >= this |
| `WAF_RULES_FILE` | `rules.yaml` | rules path; changes are picked up within ~2 s |
| `UPSTREAM_URL` | `http://localhost:3000` | site being protected |
| `PROXY_ADDR` | `:8080` | proxy listen address |
| `DATABASE_URL` | (required) | Postgres connection string |
| `ADMIN_ADDR` | `127.0.0.1:9090` | admin API listen address |
| `ADMIN_TOKEN` | (required, 24+ chars) | bearer token for the admin API |
| `DASHBOARD_ORIGIN` | `http://localhost:5173` | only browser origin allowed by CORS |
| `EVENT_RETENTION_DAYS` | `30` | events older than this are deleted daily |
| `EVENT_BUFFER` | `10000` | events held in memory while waiting to be written |

Edit `gateway/rules.yaml` while the stack runs to see hot reload. An invalid file is rejected and the old rules stay active.

## Tests
```bash
cd gateway && go test -race ./...
# integration tests (WARNING: drop and recreate the events tables in that database)
DATABASE_URL="postgres://user:pass@localhost:5432/sentinel_test?sslmode=disable" go test -race -tags integration ./internal/store
```
Unit tests cover normalisation, every rule (attacks plus ~60 clean look-alikes), the middleware, privacy redaction, the recorder, the live-stream hub, auth, CORS, filters and SSE. Integration tests cover migrations, every query filter, pagination, stats and retention against real Postgres. CI runs both on every push.

## Layout
`gateway/` Go WAF, `scripts/` traffic generator, `demo-site/` vulnerable target, `docs/LEARNING.md` plain-language explanations, `attack-lab/`, `scorer/`, `dashboard/` (later phases).
