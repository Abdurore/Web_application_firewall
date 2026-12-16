# Sentinel: project context for Claude Code

## What this is
A web application firewall (WAF) with a live dashboard, built as a university security project for a client and as a portfolio piece. It sits in front of a website, inspects every request, blocks attacks (SQL injection, XSS, path traversal, brute force, abusive traffic), and streams every decision to a real-time admin dashboard. An ML anomaly scorer is added in a later phase. Working title: Sentinel.

## Working agreements
- The owner is a 3rd-year engineering student: knows React, Tailwind, Node/Express, NestJS, Prisma, Postgres/Supabase, Docker. New to Go and Redis, rusty on Python.
- The client must explain and defend this project to examiners. Optimise for code that is easy to understand, not clever code.
- Every new module: keep it small, comment the non-obvious parts, and add a section to `docs/LEARNING.md` (what it does, why, and the Go concept it uses).
- Small, focused commits with plain messages. No AI attribution or Co-Authored-By trailers. Never commit secrets; use `.env.example`.
- Ask before adding any dependency not already approved. Approved so far: `gopkg.in/yaml.v3`, `github.com/jackc/pgx/v5` (gateway), `express` (demo-site), and for `dashboard/` the exact list in `dashboard/package.json` (session 4: React 19, react-router 8, Recharts 3, TanStack Query 5, IBM Plex fonts; Vite 8, TypeScript 6.0, Tailwind 4, Vitest 5, Testing Library, MSW 3, axe-core, ESLint 9 + jsx-a11y). TypeScript stays < 6.1 and ESLint on 9 until typescript-eslint and jsx-a11y support newer. Keep the gateway on Go 1.24 (Dockerfile + CI); don't let `go mod tidy` bump the `go` line.

## Stack (fixed)
- `gateway/`: Go. Standard library `net/http` + `httputil.ReverseProxy`; chi only if needed. Rule engine, rate limiting, admin API, SSE.
- `scorer/`: Python 3.12, FastAPI, scikit-learn (phase 4).
- `dashboard/`: React + Vite + Tailwind + Recharts.
- `demo-site/`: small Node/Express app, deliberately vulnerable. Protected target and practice site only.
- `attack-lab/`: payload corpus and test runner. Decision: Go.
- Data: PostgreSQL (events, rules, bans), Redis (rate-limit counters, temporary bans).
- Infra: Docker Compose, GitHub Actions CI.

## Architecture rules
1. Flow: visitor -> gateway -> (rule engine, rate limiter, later scorer) -> verdict -> allow (forward) or block (403 with request ID). Every decision is logged as an event.
2. Normalise before matching: repeated URL-decoding, HTML-entity decoding, lowercasing, whitespace and comment stripping.
3. Scoring: each rule adds points; block at or above a configurable threshold. `detect` mode logs only; `block` mode blocks.
4. Rules live in a YAML file, hot-reloadable: id, name, category, pattern, score, enabled (+ optional targets).
5. If the scorer is slow or down, the gateway fails open for that check only (short timeout) and logs it.
6. The admin API runs on a separate port from proxy traffic and requires auth.

### Decisions made in session 1
- Oversized bodies (> 1 MB) are rejected with 413 and logged as blocked, never skipped, even in detect mode (otherwise padding bypasses inspection).
- Client IP comes from `RemoteAddr` only. `X-Forwarded-For` is ignored and stripped before forwarding (spoofing would break week-5 rate limiting).
- 403 responses never name the rule that fired.
- Rule patterns use Go RE2 (linear time, no ReDoS) and are written against the normalised, lowercase text.

### Decisions made in session 2 (week 3)
- Every decision is an `events.Event` (one struct for log, DB row and SSE). Actions: `allowed`, `blocked`, `would_block`, `blocked_oversize`.
- Event writes never block requests: buffered channel + background batch writer; drop-and-count when full or when the DB write fails. Postgres down = gateway keeps protecting, `/api/health` says `degraded`.
- Privacy: never store bodies, cookie values, Authorization or password-like params. Excerpt = the input behind the top-scoring rule, 256 chars max, redacted per `waf/inputs.go`.
- Query string and cookies are split by hand (Go's helpers drop malformed items, which would hide payloads).
- Admin API: `127.0.0.1:9090`, bearer token (24+ chars, constant-time compare), CORS for `DASHBOARD_ORIGIN` only, JSON errors that never leak internals.
- Live stream is SSE. (Superseded in session 4: the dashboard uses plain `EventSource` because a server-side proxy adds the token.)
- Migrations: plain SQL embedded with `go:embed`, advisory lock, one transaction per file. Never edit an applied migration; add a new numbered file.
- Login bypass fix (session 3): `sqli-005` = quote immediately followed by `--`, `#` or `/*`, score 5; `sqli-001` also matches empty-string literals and parentheses (`' or ''='`, `') or ('1'='1`). Accepted cost: prose with a closing quote then `--`/`#` is blocked (see README "Known limitations"). Shared test corpus lives in `internal/payloads`; `scripts/e2e-login-bypass.sh` runs it against the real demo site in CI.

### Decisions made in session 4 (week 4, dashboard)
- The admin token never reaches the browser. The browser calls its own origin; Vite's dev proxy (dev) or nginx (Docker) adds `Authorization` server-side. No `VITE_` variable may ever hold a secret. CI greps the built bundle for a canary token.
- Consequence: whoever reaches the dashboard port is admin, so it binds to `127.0.0.1:5173` only, and both proxies reject any `Host` other than localhost/127.0.0.1 (DNS-rebinding guard).
- nginx allows only GET on `/api/`. Weeks 5-6 write endpoints (rule toggling, login) need POST: add it only on those locations, together with real login and CSRF protection.
- Never render API text as HTML (`dangerouslySetInnerHTML` is banned by lint); excerpts are attacker-controlled.
- Accessibility target is WCAG 2.2 AA: status never by colour alone, charts have text + table alternatives, live feed announces a throttled summary, contrast pairs are unit-tested in `src/lib/theme.ts`.
- Filters and pagination for Events live in the URL.

## Safety guardrails (non-negotiable)
- The demo site and gateway bind to localhost / the Docker network only. Never expose the vulnerable demo site publicly (no host port mapping for it in Compose).
- The attack runner must refuse any target that is not localhost or the Compose network. Hardcode that check.
- Only standard, well-known textbook test payloads. No tools for attacking real systems.

## 12-week roadmap
- Weeks 1-2: gateway, normalisation, rule engine (SQLi, XSS, path traversal), demo site, logging. **(session 1 = done)**
- Weeks 3-4: Postgres events, admin API + SSE **(session 2 = backend done)**, React dashboard (live feed, charts, event log) **(session 4 = done; Docker stack verified on Windows Docker Desktop)**.
- Weeks 5-6: Redis rate limiting, auto-ban, brute-force protection, rule management UI, admin login.
- Weeks 7-8: Python anomaly scorer, trained on a public HTTP attack dataset (confirm licence first).
- Weeks 9-10: attack test suite, measured detection and false-positive rates, CI, hardening.
- Week 11: DigitalOcean deploy, documentation, architecture diagrams.
- Week 12: buffer, rehearsal, final walkthrough with the client.

## Commands
- Everything: `cp .env.example .env && docker compose up --build` (set POSTGRES_PASSWORD and ADMIN_TOKEN first)
- Traffic: `scripts/generate-traffic.sh 5` (localhost only)
- Smoke test (stack must be running): `scripts/smoke-test.sh`
- Newcomer run guide: `docs/GUIDE.md`. Scripts must run on bash 3.2 (macOS).
- Integration tests: `DATABASE_URL=... go test -race -tags integration ./internal/store`
- Go tests: `cd gateway && go test -race ./...` (also `gofmt -l .` and `go vet ./...`, which CI enforces)
- Dashboard: `cd dashboard && npm ci && npm run typecheck && npm run lint && npm test && npm run build`; dev server `npm run dev` (needs `ADMIN_TOKEN` in `dashboard/.env`)
