# Learning notes

Plain-language explanations of each module and the Go concept behind it. Grows every session.

---

## Why normalisation comes first
A rule looking for `union select` is useless if the attacker sends `UN/**/ION%20SeLeCt`, `%2527` (double-encoded quote) or `&lt;script&gt;`. The browser or the app decodes these later, so they work against the real site while slipping past naive matching. So we first turn every input into one canonical form, then match rules against that. Rules only ever see lowercase, decoded, comment-free, single-spaced text.

Limits to be honest about: decoding is capped at 5 rounds (stops decode bombs), and a regex WAF is a speed bump, not a guarantee. That is why scoring and the later ML scorer exist.

## `internal/normalize` (normalize.go)
**What:** `Normalize(string) string` runs: repeated URL-decode + HTML-unescape, drop NUL bytes, `\` to `/`, lowercase, strip `/* */`, collapse whitespace.
**Why a custom URL-decoder:** the standard `url.QueryUnescape` returns an error on `100%`. A WAF must never give up on weird input, so ours leaves bad escapes alone.
**Go concepts:**
- *Packages and `internal/`*: a folder is a package. Anything under `internal/` can only be imported by code in the same module, which keeps the WAF's guts private.
- *`strings.Builder`*: efficient string building (strings are immutable in Go).
- *Bytes vs runes*: we walk bytes (`s[i]`) because `%XX` is byte-oriented.
- *Pure functions*: no state, easy to table-test.

## `internal/rules` (rules.go, engine.go, holder.go)
**What:** Rules are YAML (`id, name, category, pattern, score, enabled, targets`). `Parse` validates and compiles them; `Evaluate` normalises inputs and adds up scores.
**Scoring:** strong signals (a `<script` tag) are worth 5 and block alone; weak ones (a `select ... from` shape, 3 points) only block in combination. That is how "select a seat" and "O'Brien" pass while `' OR 1=1--` is blocked.
**Go concepts:**
- *Structs and struct tags*: `yaml:"id"` tells the YAML library which key fills which field.
- *Errors as values*: functions return `(result, error)`; we check `if err != nil` instead of exceptions. A bad rule returns an error at load time, so a typo cannot silently turn protection off.
- *`regexp` and RE2*: Go's regex engine runs in linear time and has no backreferences or lookahead. That removes ReDoS (regexes that hang on crafted input), a real risk for a WAF that runs regexes on attacker data. Trade-off: slightly less expressive patterns.
- *Lowercase = private*: `re` (lowercase) is invisible outside the package; `Rule` (uppercase) is exported.
- *Maps as sets*: `map[string]bool` tracks which rules already matched so a rule counts once per request.
- *Goroutines, `time.Ticker`, `context`*: `Holder.Watch` runs in its own goroutine, checks the file's modification time every 2 s, and stops when its `context` is cancelled.
- *Partial writes (a bug CI caught)*: saving a file is not instant. `os.WriteFile` and many editors first truncate the file to 0 bytes, then write. If the watcher reads in that gap it sees an empty file, and empty YAML parses as "zero rules" without error, which would silently switch the WAF off. Fix: a file with no rules is an error, so the old rules stay. Second lesson: the watcher must remember the file's state from the moment the rules were loaded, not from when the watcher goroutine starts, or a change made in between is missed. (Goroutines start "soon", not "now".)
- *`atomic.Pointer`*: the active rule set is swapped in one atomic step, so a request mid-flight never sees half-old, half-new rules and we need no locks. An invalid reload is rejected and the old set kept.

## `internal/requestid`
**What:** gives each request a 16-hex-char ID, copied to the response (`X-Request-ID`), the upstream request, the 403 body and the logs. A caller-supplied ID is accepted only if it matches `^[a-zA-Z0-9-]{1,64}$` (blocks log injection).
**Go concepts:**
- *Middleware* is a function that takes an `http.Handler` and returns a new `http.Handler` wrapping it: `func(next http.Handler) http.Handler`.
- *`http.Handler` interface*: anything with `ServeHTTP(w, r)`. `http.HandlerFunc` adapts a plain function.
- *`context.Context`* carries request-scoped values; we use a private key type so no other package can collide with it.
- *`crypto/rand`* for unpredictable IDs.

## `internal/waf` (middleware.go)
**What:** the decision point. Reads the body (max 1 MB), builds a list of inputs, calls the rule engine, then blocks or forwards, and logs exactly one event per request.
**Decisions worth defending in front of examiners:**
- *Oversize bodies get 413, not a pass.* If we skipped inspection above the limit, an attacker would just pad the request.
- *Client IP only from `RemoteAddr`.* `X-Forwarded-For` is a header the client writes; trusting it lets anyone fake their IP, which would defeat rate limiting later. We also delete it before forwarding.
- *403 says nothing about which rule fired*, so attackers cannot tune a bypass from our answers. The request ID lets an admin look up the detail in the logs.
- *Fail loudly on bad config, fail safe on bad input.*
**Go concepts:**
- *Closures*: the returned handler "remembers" `st`, `holder` and `log` from the surrounding function.
- *Wrapping `http.ResponseWriter`* (`statusRecorder`) to learn the status code the upstream sent. Embedding the interface in a struct gives us all its methods for free; we override only `WriteHeader`.
- *`io.LimitReader`*: reading at most N+1 bytes tells us whether the body exceeded N without loading an unbounded amount of memory. We then put the body back with `io.NopCloser(bytes.NewReader(...))` so the proxy can still forward it.
- *Structured logging with `log/slog`*: key/value attributes, JSON output, one line per event; easy to ship to Postgres and the dashboard later.

## `cmd/gateway/main.go` and `internal/config`
**What:** `main` reads config from environment variables, builds the reverse proxy and wires the layers: `requestid -> waf -> proxy`.
**Go concepts:**
- *`httputil.ReverseProxy`*: standard-library proxy. We customise its `Director` (rewrites the outgoing request) and `ErrorHandler` (502 when the upstream is down).
- *Server timeouts* (`ReadHeaderTimeout`...) defend against slow-loris style attacks.
- *Graceful shutdown* with `signal.NotifyContext` and `srv.Shutdown`.
- *Environment-based config* (12-factor style) keeps secrets and settings out of code.

## Testing in Go
- *Table-driven tests*: a slice of `{name, input, want}` cases looped with `t.Run`. Adding a case is one line.
- *The completeness guard*: `TestEveryRuleHasAttackCases` fails if someone adds a rule to `rules.yaml` without attack test strings.
- *Clean-traffic tests* matter as much as attack tests: a WAF that blocks "O'Brien" is broken (a false positive). They are the early version of the week 9-10 false-positive measurement.
- *`httptest`*: builds fake requests and recorders so handlers are tested without opening a network port.
- *`go test -race`*: detects data races between goroutines (relevant for hot reload).

## The demo site (Node)
Deliberately vulnerable on purpose, to give the WAF something to protect:
- **SQL injection** (`POST /login`): the query is built with string concatenation, so `' OR 1=1--` logs in as admin. The fix is parameterised queries.
- **Reflected XSS** (`GET /search`): the search text is pasted into HTML unescaped. The fix is output escaping.
- **Path traversal** (`GET /file`): `path.join` with user input lets `../` leave the folder. The fix is resolving the path and checking it stays inside the base folder.

A WAF is a second line of defence; the real fixes belong in the application. Both layers together is "defence in depth".

---

# Week 3: event storage, admin API, live stream

## The big picture
```
visitor -> waf middleware -> Event{...} -> Recorder.Record()  (never waits)
                                             |-> Hub.Publish() -> each SSE viewer's queue -> browser
                                             '-> buffered channel -> writer goroutine -> Postgres (batches)
operator -> admin API :9090 (token) -> Store.Query / Stats -> Postgres
```
One rule drives the whole design: **protection must never wait for bookkeeping.** If the database is slow or down, requests are still inspected and blocked at full speed; only the history is affected.

## `internal/events`: Event, Recorder, Hub
**Event** is a single struct used for the JSON log line, the database row and the live stream, so the three can never disagree.

**Recorder** decouples requests from the database:
- `Record()` does a *non-blocking send* on a buffered channel: `select { case ch <- ev: default: dropped++ }`. If the buffer (10,000 events) is full, the event is dropped and counted instead of making a visitor wait.
- One background goroutine collects events and writes them in batches (every 500 ms or 100 events). Batching turns 100 database round trips into 1.
- If a write fails, the batch is counted in `events_failed` and dropped. No endless retry loop that could eat memory.
- `Close()` drains and writes everything left (used at shutdown), with a deadline so shutdown can't hang.

**Hub** fans each event out to live viewers. Each viewer has a small queue (64). If a viewer's queue is full, that viewer is disconnected instead of slowing everyone down. A slow browser is a client problem, never a gateway problem.

**Go concepts:**
- *Channels*: typed pipes between goroutines. A *buffered* channel holds N items before a send would wait.
- *`select` with `default`*: try a channel operation, and if it would block, do something else immediately.
- *`sync.Mutex`*: only one goroutine at a time may touch the hub's subscriber map.
- *`sync/atomic` counters*: safe to increment from many goroutines without a lock.
- *`sync.Once`*: makes `Close()` safe to call twice.
- *Small interfaces at the point of use*: the recorder only needs `Insert`, so it asks for an `Inserter`, not the whole store. That makes it trivial to fake in tests.

## Privacy: what is (and is not) stored
| Request part | Stored? |
|---|---|
| path, method, client IP, score, matched rules | yes (path max 256 chars) |
| the input that triggered the top rule | yes, as a 256-char **excerpt** |
| request body | **never**, the excerpt says `[request body]` |
| cookies | only the **name** of a cookie that matched, e.g. `cookie: sid` |
| query params named like password/token/secret | name only: `password=[redacted]` |
| Authorization header | never inspected, never stored |

To point at the exact parameter or cookie, the query string and the Cookie header are split into one input per item. We split by hand because Go's helpers (`r.URL.Query()`, `r.Cookies()`) quietly **drop malformed items**, and a malformed item is exactly where an attacker would hide a payload. A test proves a payload in an invalid cookie is still blocked.

IP addresses are personal data, so retention (below) deletes old events.

## `internal/store`: Postgres with pgx
**What:** the `Store` interface (`Insert`, `Query`, `Stats`, `DeleteOlderThan`, `Ping`) with two implementations: `Postgres` (real) and `Memory` (tests).
**Key ideas:**
- *Connection pool* (`pgxpool`): opening a connection is slow, so a pool keeps a few open and lends them out. It connects lazily, which is why the gateway can start while the database is down.
- *Parameterised queries everywhere*: the SQL text only ever contains `$1, $2...`; values travel separately, so input can never become SQL. Filters build the *shape* of the `WHERE` clause from a fixed list and put the values in `args`. A test searches for `'; DROP TABLE events--` and simply gets zero results.
- *LIKE escaping*: in `ILIKE`, `%` and `_` are wildcards, so the search text is escaped first; searching for `50%` finds the literal text.
- *Cursor pagination*: "give me 50 events with `id < cursor`". Unlike `OFFSET`, it stays fast on big tables and never skips or repeats rows when new events arrive while you page.
- *Postgres types*: `inet` for IPs (validates them, handles IPv6, enables exact matching), `text[]` arrays for rule ids and categories, and a **GIN index** so "events whose categories contain 'xss'" is fast.
- *`date_bin`* groups timestamps into buckets (5 min / 1 h / 6 h) for the charts; empty buckets are filled with zeros in Go so charts have no gaps.

### Migrations
SQL files in `internal/store/migrations/` are compiled into the binary with **`//go:embed`**, so the container needs no extra files. At startup a tiny runner:
1. takes a Postgres **advisory lock** (so two gateways never migrate at once),
2. creates `schema_migrations` if needed,
3. runs each not-yet-applied file in name order, **inside a transaction**, then records its name.

Rule: never edit a migration that has run; add `002_...sql` instead.

## `internal/admin`: the admin API
- **Separate port** (`127.0.0.1:9090`), so visitors can never reach it through the proxy.
- **Bearer token**, compared in **constant time** on SHA-256 digests. A normal `==` returns faster the earlier the first wrong character is, which leaks the token bit by bit through timing. The gateway refuses to start with a token under 24 characters.
- **CORS**: browsers block a page from reading responses from another origin unless the server allows it. We allow exactly one origin (`DASHBOARD_ORIGIN`). The browser's "preflight" `OPTIONS` request carries no token, so it is answered before the auth check.
- **Validation before the database**: every filter is checked (enum, IP parse, RFC3339 time, length limits) and anything odd gets a 400 with a clear message.
- **Errors never leak internals**: 500s always say `internal error`; the real cause goes to the log.
- *Go concepts*: Go 1.22 `ServeMux` patterns (`"GET /api/events"`), dependency injection through a `Deps` struct (tests pass fakes), handler methods on a struct.

### Server-Sent Events (live stream)
SSE is a normal HTTP response that never ends; the server keeps writing `data: {...}\n\n` blocks and calls `Flush()` after each. A `: heartbeat` comment every 15 s stops proxies from closing an idle connection. When the client disconnects, `r.Context()` is cancelled and the handler unsubscribes (`defer`).

Why not WebSockets? We only need server-to-browser, SSE is plain HTTP (works through proxies, auto-reconnects) and needs no library.

Note for the dashboard: the browser's `EventSource` can't send an `Authorization` header, and putting the token in the URL would leak it into logs and history. Session 4 solved this differently: the browser never holds the token at all (see "Keeping the admin token out of the browser"), so plain `EventSource` works.

## Graceful shutdown (`cmd/gateway/main.go`)
On SIGTERM (`docker compose stop`) or Ctrl-C:
1. close the hub, which ends live streams (otherwise `Shutdown` would wait forever for them),
2. `Shutdown()` both servers: stop accepting, let in-flight requests finish,
3. `recorder.Close()`: write every buffered event,
4. close the database pool.
Verified natively: 40 events sent right before SIGTERM were all in the database, with a live stream open.

*Go concepts*: `signal.NotifyContext` (a context cancelled by OS signals), `context.WithTimeout` (a deadline for the whole shutdown), `defer` order.

## Startup when Postgres is down
The proxy starts immediately. Migrations retry every 10 s in the background; retention starts only after they succeed. Until then, events fail to save and are counted in `/api/health` (`status: degraded`). Verified natively by starting the gateway with Postgres stopped.

## `internal/retention`
Once at startup (after migrations) and then daily, it deletes events older than `EVENT_RETENTION_DAYS` (default 30). Keeping security logs forever costs disk and keeps personal data (IPs) longer than needed.

## Testing week 3
- **Fakes over mocks**: `store.Memory` and small fake inserters behave like the real thing, so tests read like normal code.
- **Integration tests** (`//go:build integration`) run against a real Postgres: `DATABASE_URL=... go test -tags integration ./internal/store`. CI starts a Postgres service container for them. A *build tag* means the file is only compiled when you ask for it, so `go test ./...` stays fast and needs no database.
- **Race detector** (`-race`) runs on everything, since the recorder and hub are all about goroutines.
- SSE tests use `httptest.NewServer` (a real local HTTP server) because streaming needs a real connection.

---

# Session 3: closing the login-bypass gap

## Why the bypasses slipped through
Five textbook login bypasses passed the WAF, in every encoding:
- `admin'--`, `admin' --`: rule `sqli-005` matched them but was worth only 3 points, below the threshold of 5. It was scored as a "weak signal", yet on its own it is a complete attack: the quote closes the username string and `--` comments out the password check.
- `admin' #`, `admin'/*`: `sqli-005` only knew `--`. MySQL uses `#` for comments and every SQL database accepts `/* ...` (SQLite even allows an unclosed one).
- `' or ''='`: `sqli-001` required letters or digits on both sides of `=` (`\w+`), but `''` is an empty string, so `'' = ''` (always true) didn't match.
- `') or ('1'='1`: `sqli-001` required `or` right after the quote. Apps that wrap input in brackets (`WHERE (user = '...')`) are attacked with `')` first, so the rule never saw the shape it expected.

Lesson: rules were written from examples of attacks, not from *how the attack works*. The fix describes the mechanism: "a quote, then (optional brackets), then OR/AND, then any literal = anything" and "a quote, then a comment marker".

Encoding never helped the attacker here: `%27` and `%2527` scored the same as `'`, because normalisation decodes repeatedly before any rule runs.

## Tightening vs widening: the false-positive trade-off
Raising `sqli-005` to 5 makes it decisive, so its pattern was tightened at the same time: the comment marker must come **directly** after the quote (spaces allowed). That keeps `O'Brien -- manager` at 0, because after that quote comes `B`, not `--`. It still blocks the prose `the word 'cool' -- meaning`, where a closing quote is followed by `--`. The README's "Known limitations" lists the measured cases. Always measure both sides: every rule change runs against the attack corpus *and* the clean corpus.

## Go concept: `_test.go` files are private to their package
The bypass list is used by tests in two packages (`rules` and `waf`). A variable declared in `engine_test.go` is invisible to `middleware_test.go` because test files are only compiled into their own package's test binary. So the corpus lives in a normal package, `internal/payloads`, which any package (and later the attack lab) can import.

## End-to-end vs unit tests
- `TestLoginBypassesAreBlocked` (rules): fast, checks the score of every variant.
- `TestLoginBypassesBlockedEndToEnd` (waf): the full middleware with a fake upstream; proves the request never reaches the site.
- `scripts/e2e-login-bypass.sh` (CI job `e2e`): the real gateway in front of the real demo site. It also sends each payload straight to the demo site to show which ones *actually* log in, proving the WAF stops real attacks, not just scary-looking strings.

# Session 4: the dashboard (`dashboard/`)

React + TypeScript, built by Vite, styled with Tailwind, charts by Recharts. It only *reads* the admin API: no settings can be changed from it yet.

## Keeping the admin token out of the browser
The rule: the token must never be in the JavaScript bundle, in `localStorage`, in a URL, or in a request visible in the browser's devtools. Anything the browser holds, any script on the page (or a curious user) can read.

So the browser never talks to the gateway. It calls **its own origin** (`/api/stats`), and a small server in front of it forwards the call to `127.0.0.1:9090`, adding `Authorization: Bearer <token>` on the way:

```
browser --GET /api/stats--> Vite dev server (dev) / nginx (Docker) --+ Authorization--> gateway :9090
```

- **Dev:** `dashboard/vite.config.ts` runs in Node, not in the browser. It reads `ADMIN_TOKEN` from the environment or `dashboard/.env`. Vite only copies variables starting with `VITE_` into browser code, so a variable named `ADMIN_TOKEN` *cannot* end up in the bundle. The proxy also deletes any `Authorization` header the browser sends and sets its own.
- **Docker:** nginx does the same. The official nginx image runs `envsubst` on `/etc/nginx/templates/*.template` at start-up, so `${ADMIN_TOKEN}` in `nginx.conf.template` becomes the real value inside the container only. `NGINX_ENVSUBST_FILTER` restricts it to our two variables so nginx's own `$host` etc. survive.
- **Proof:** CI builds the bundle with a random canary token and fails if `grep` finds it (or the word `Bearer`) anywhere in `dist/`. The real-browser check (`scripts/screenshots.cjs`) records every request and response and asserts none carries the token.

**The catch:** whoever can reach the proxy is effectively an admin, because the proxy adds the token for them. Two defences:
1. **Bind to localhost only** (`127.0.0.1:5173`), so nobody else on the network can reach it. Real login arrives in weeks 5-6.
2. **DNS rebinding guard.** A malicious website could make its own domain (say `evil.example`) resolve to `127.0.0.1`. The browser would then treat `http://evil.example:5173` as *evil.example's own origin* and let its scripts read the responses, while the request actually lands on our proxy. The giveaway is the `Host` header: it says `evil.example`. So both proxies accept only `Host: localhost` or `127.0.0.1` (Vite: `server.allowedHosts`; nginx: `server_name` plus a catch-all server returning 444). Tested: `curl -H "Host: evil.example:5173" http://127.0.0.1:5173/api/health` returns 403.

nginx also allows only `GET` on `/api/` (the API is read-only), and sends security headers: a Content-Security-Policy that only allows scripts from our own origin, `frame-ancestors 'none'` (no embedding in other sites), `nosniff` and `no-referrer`.

## Server-Sent Events in the browser
`new EventSource("/api/events/stream")` opens one long HTTP request; every `data:` line from the gateway arrives as a `message` event. Because the proxy adds the token, no auth code is needed here, which is why we no longer need the `fetch()` + stream-reader workaround planned in session 2.

Proxies must not **buffer** the stream, or events would sit in a buffer until it fills. Vite's proxy streams by default; nginx needs `proxy_buffering off` and a long `proxy_read_timeout` (the gateway's 15 s heartbeat keeps the connection alive). Verified with `curl -N` through Vite: events arrive immediately.

`src/live/useEventStream.ts` is a React hook that owns the connection:
- newest event first, capped at 200 rows (memory stays flat however long the page is open);
- **pause** keeps receiving but holds new events aside (also capped) and shows a counter;
- the `EventSource` is closed when the page is left (the hook's cleanup function).

### Reconnecting with exponential backoff
`EventSource` has a built-in retry, but it retries at a fixed pace and gives up for good on some failures (e.g. a 502 from the proxy when the gateway is stopped). So on any error the hook closes the connection itself and schedules a new one after **1 s, 2 s, 4 s, 8 s … at most 30 s**, plus up to 20% random *jitter*. Doubling the wait stops a crowd of dashboards hammering a gateway that is restarting; jitter stops them all retrying in the same instant. After a successful `open`, the delay resets to 1 s. Verified in a real browser by stopping the gateway: "reconnecting", then "Offline, still retrying", then "Live" on the first retry after it came back.

The tests inject a fake `EventSource` class (`test/fakeEventSource.ts`) and use Vitest's fake timers to check the exact delays without waiting.

## How the charts get their data
`/api/stats?window=1h` (Postgres aggregates: totals, per-category counts, top IPs, a time series in buckets) → `useStats` (React Query, refreshed every 15 s) → `lib/summaries.ts` (maths: block rate, peak bucket, sentences) → Recharts components.

**React Query** in one paragraph: you give it a *key* (`["stats", "1h"]`) and a function that fetches. It caches the result under that key, tells the component whether it is loading or failed, retries once, and refetches on an interval. Changing the key (switching to 7d) fetches the new data while `keepPreviousData` keeps the old charts on screen, so nothing flickers. Without it, every page would need hand-written `useEffect` + loading/error state.

Charts are pictures, which screen readers can't read, so each chart comes with (WCAG 1.1.1):
- a one-sentence **summary** that is always visible ("113 requests, 64 blocked (57%)…"),
- a **"View as table"** `<details>` with the exact numbers.

The chart itself is `aria-hidden` and has Recharts' keyboard layer turned off (`accessibilityLayer={false}`). Otherwise keyboard users could Tab into a chart that a screen reader announces as nothing; axe caught this in the real-browser run.

## The URL as state (Events page)
Filters and the current page live in the address bar: `/events?action=blocked&category=xss&cursor=…&prev=…`. That makes every view bookmarkable and shareable, and the Back button works. The form keeps a draft while you type and only writes to the URL on **Apply**.

Cursor pagination only goes forward (the API returns `next_cursor`), so to go *back* the page keeps a stack of the cursors it came from in repeated `prev=` parameters (`prev=` empty = page 1).

## Accessibility (WCAG 2.2 AA)
- Status is **never colour alone**: every action badge, connection state and health state has an icon and a word. Blocked rows also get a left bar.
- Colour contrast: `src/lib/theme.ts` lists every text/background pair, and `test/theme.test.ts` computes the WCAG ratio (≥ 4.5:1 for text, ≥ 3:1 for graphics). The lowest pair is 5.48:1.
- Keyboard: skip link, visible focus ring, every row opens its detail panel with Tab + Enter, and the native `<dialog>` traps focus and closes on Esc. After a page change, focus moves to the new `<h1>`.
- Live feed: a hidden `aria-live="polite"` region announces a **summary at most every 10 s** ("5 new events, 2 blocked."), never every row, which would make a screen reader unusable under load.
- `prefers-reduced-motion`: no row flash and no chart animation.
- Automated checks: axe-core in the unit tests (all pages) and in a real Chromium on the running stack. jsdom can't compute colours, which is why contrast has its own test.

## Testing with MSW
Mock Service Worker (`msw`) intercepts `fetch` at the network layer, so tests run the **real** client code (URL building, error parsing) against a fake API. Handlers live in `test/handlers.ts`; a test overrides one with `server.use(...)` to simulate a 400, an API that's down (`HttpResponse.error()`), or a 502 from the proxy.

The XSS test feeds `<img src=x onerror=…><script>…</script>` as an excerpt and checks it appears as visible text, with no `img` or `script` element created. React escapes text children; the danger is only `dangerouslySetInnerHTML`, which a lint rule bans.

## Why nginx looks the gateway up again
**What:** the dashboard's nginx config sets `resolver 127.0.0.11` (Docker's internal DNS) and passes the gateway address to `proxy_pass` through a variable.

**Why:** containers talk to each other by name, but the IP behind a name can change when a container is recreated, for example when you change `WAF_MODE` and run `docker compose up -d`. With a plain `proxy_pass http://gateway:9090;` nginx looks the name up once, at start-up, and keeps the old IP. The dashboard then shows "API down" until nginx is restarted. A variable makes nginx resolve the name while handling requests, caching the answer for 5 seconds.

