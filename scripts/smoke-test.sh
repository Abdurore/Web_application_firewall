#!/usr/bin/env bash
# Quick "is everything up?" check for a running stack (Docker or native). Prints PASS or
# FAIL per check and exits 1 if anything failed. Needs only bash and curl.
#
# Usage:  scripts/smoke-test.sh
#         GATEWAY=http://127.0.0.1:8080 DASHBOARD=http://127.0.0.1:5173 scripts/smoke-test.sh
#
# It sends one textbook XSS string, so expect one blocked event on the dashboard.
#
# SAFETY: both targets must be localhost or the Compose network. Hardcoded below.
set -euo pipefail

GATEWAY="${GATEWAY:-http://127.0.0.1:8080}"
DASHBOARD="${DASHBOARD:-http://127.0.0.1:5173}"
# How long to wait for a stack that was only just started.
WAIT="${WAIT:-30}"

check_local() {
  local url="$1" hostport
  hostport="${url#http://}"
  if [[ "$hostport" == "$url" ]]; then
    echo "refusing: $url must start with http://" >&2; exit 1
  fi
  hostport="${hostport%%/*}"
  # The whole host[:port] must match: blocks tricks like http://localhost:80@evil.com
  local allowed='^(localhost|127\.0\.0\.1|\[::1\]|gateway|dashboard)(:[0-9]{1,5})?$'
  if ! [[ "$hostport" =~ $allowed ]]; then
    echo "refusing: '$hostport' is not localhost or the Compose network" >&2; exit 1
  fi
}
check_local "$GATEWAY"
check_local "$DASHBOARD"
if ! [[ "$WAIT" =~ ^[0-9]+$ ]]; then echo "WAIT must be a number of seconds" >&2; exit 1; fi
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }

# fetch URL -> sets $code and $body. --noproxy: never send localhost through a proxy.
fetch() {
  local out
  out=$(curl -s --noproxy '*' --max-time 5 -w '\n%{http_code}' "$1") || true
  code="${out##*$'\n'}"
  body="${out%$'\n'*}"
}

fail=0
# check NAME URL WANTED_STATUS TEXT_THE_BODY_MUST_CONTAIN HINT
check() {
  fetch "$2"
  if [[ "$code" == "$3" && "$body" == *"$4"* ]]; then
    echo "PASS  $1"
  else
    echo "FAIL  $1: wanted $3, got $code ($2)"
    echo "      hint: $5"
    fail=1
  fi
}

# Give a freshly started stack time to come up. Any HTTP answer counts as "up".
for ((i = 0; i < WAIT; i++)); do
  fetch "$GATEWAY/"; g="$code"
  fetch "$DASHBOARD/api/health"; d="$code"
  [[ "$g" == "200" && "$d" == "200" && "$body" == *'"status":"ok"'* ]] && break
  sleep 1
done

check "gateway forwards to the demo site" "$GATEWAY/" 200 "Corner Supply Co." \
  "are the gateway and demo site running?"
check "admin API healthy, through the dashboard proxy" "$DASHBOARD/api/health" 200 '"status":"ok"' \
  "401 = ADMIN_TOKEN mismatch; 502/504 = gateway down; status degraded = database down"
check "dashboard page is served" "$DASHBOARD/" 200 'id="root"' \
  "is the dashboard running on this port?"
check "clean request passes (200)" "$GATEWAY/search?q=hello" 200 "You searched for: hello" \
  "see the gateway logs"
check "attack is blocked (403)" "$GATEWAY/search?q=%3Cscript%3Ealert(1)%3C%2Fscript%3E" 403 '"blocked":true' \
  "got 200? WAF_MODE is probably 'detect'"

if (( fail )); then echo "SMOKE TEST FAILED"; exit 1; fi
echo "SMOKE TEST OK"
