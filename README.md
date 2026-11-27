# Sentinel WAF

A web application firewall that sits in front of a website, inspects every request, blocks common attacks (SQL injection, XSS, path traversal) and logs every decision as structured JSON. A live dashboard, rate limiting and an ML anomaly scorer are planned (see the roadmap in `CLAUDE.md`).

> **WARNING: `demo-site/` is deliberately vulnerable** (SQL injection, reflected XSS, path traversal). It exists only as a protected target and practice site. Docker Compose publishes no host port for it. Never deploy or expose it publicly.

## Quick start

```bash
cp .env.example .env        # then set POSTGRES_PASSWORD
docker compose up --build
```

Only the gateway is published, on `127.0.0.1:8080`.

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

## How it works
1. `requestid` gives the request an ID.
2. `waf` collects path, query, body and a few headers, and rejects bodies over 1 MB (413).
3. `normalize` canonicalises each piece (decode repeatedly, lowercase, strip comments, collapse whitespace).
4. `rules` matches the text against `gateway/rules.yaml` and sums scores.
5. Score >= threshold: 403 in `block` mode; in `detect` mode the request is forwarded and logged as `would_block`.
6. Everything is logged as one JSON line per request.

## Configuration (env vars)
| Variable | Default | Meaning |
|---|---|---|
| `WAF_MODE` | `block` | `block` or `detect` (log only) |
| `WAF_THRESHOLD` | `5` | block when total score >= this |
| `WAF_RULES_FILE` | `rules.yaml` | rules path; changes are picked up within ~2 s |
| `UPSTREAM_URL` | `http://localhost:3000` | site being protected |
| `PROXY_ADDR` | `:8080` | listen address |

Edit `gateway/rules.yaml` while the stack runs to see hot reload. An invalid file is rejected and the old rules stay active.

## Tests
```bash
cd gateway && go test -race ./...
```
Covers normalisation, every rule (attack strings and clean look-alikes such as "O'Brien" and "select a seat"), and the full middleware (block, detect, 413, request IDs, hot reload). CI runs the same on every push.

## Layout
`gateway/` Go WAF, `demo-site/` vulnerable target, `docs/LEARNING.md` plain-language explanations, `attack-lab/`, `scorer/`, `dashboard/` (later phases).
