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
