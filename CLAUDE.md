# Sentinel: project context for Claude Code

## What this is
A web application firewall (WAF) with a live dashboard, built as a university security project for a client and as a portfolio piece. It sits in front of a website, inspects every request, blocks attacks (SQL injection, XSS, path traversal, brute force, abusive traffic), and streams every decision to a real-time admin dashboard. An ML anomaly scorer is added in a later phase. Working title: Sentinel.

## Working agreements
- The owner is a 3rd-year engineering student: knows React, Tailwind, Node/Express, NestJS, Prisma, Postgres/Supabase, Docker. New to Go and Redis, rusty on Python.
- The client must explain and defend this project to examiners. Optimise for code that is easy to understand, not clever code.
- Every new module: keep it small, comment the non-obvious parts, and add a section to `docs/LEARNING.md` (what it does, why, and the Go concept it uses).
- Small, focused commits with plain messages. No AI attribution or Co-Authored-By trailers. Never commit secrets; use `.env.example`.
- Ask before adding any dependency not already approved. Approved so far: `gopkg.in/yaml.v3` (gateway), `express` (demo-site).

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

## Safety guardrails (non-negotiable)
- The demo site and gateway bind to localhost / the Docker network only. Never expose the vulnerable demo site publicly (no host port mapping for it in Compose).
- The attack runner must refuse any target that is not localhost or the Compose network. Hardcode that check.
- Only standard, well-known textbook test payloads. No tools for attacking real systems.

## 12-week roadmap
- Weeks 1-2: gateway, normalisation, rule engine (SQLi, XSS, path traversal), demo site, logging. **(session 1 = done)**
- Weeks 3-4: Postgres events, admin API + SSE, React dashboard (live feed, charts, event log).
- Weeks 5-6: Redis rate limiting, auto-ban, brute-force protection, rule management UI, admin login.
- Weeks 7-8: Python anomaly scorer, trained on a public HTTP attack dataset (confirm licence first).
- Weeks 9-10: attack test suite, measured detection and false-positive rates, CI, hardening.
- Week 11: DigitalOcean deploy, documentation, architecture diagrams.
- Week 12: buffer, rehearsal, final walkthrough with the client.

## Commands
- Everything: `cp .env.example .env && docker compose up --build`
- Go tests: `cd gateway && go test -race ./...` (also `gofmt -l .` and `go vet ./...`, which CI enforces)
