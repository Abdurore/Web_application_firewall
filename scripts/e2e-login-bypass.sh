#!/usr/bin/env bash
# End-to-end check: textbook login-bypass payloads sent to the demo site's /login
# THROUGH THE GATEWAY must all get 403, and real names must still get through.
#
# Usage:  scripts/e2e-login-bypass.sh
#         GATEWAY=http://127.0.0.1:8080 DEMO=http://127.0.0.1:3000 scripts/e2e-login-bypass.sh
#
# If DEMO is set (the demo site reached directly, bypassing the WAF), each payload is also
# sent straight to it, to show which ones really log in without a password. That proves
# the WAF is stopping real attacks, not just strings that look scary.
#
# SAFETY: both targets must be localhost or the Compose network. Hardcoded below.
set -euo pipefail

GATEWAY="${GATEWAY:-http://127.0.0.1:8080}"
DEMO="${DEMO:-}"

check_local() {
  local url="$1" hostport
  hostport="${url#http://}"
  if [[ "$hostport" == "$url" ]]; then
    echo "refusing: $url must start with http://" >&2; exit 1
  fi
  hostport="${hostport%%/*}"
  # The whole host[:port] must match: blocks tricks like http://localhost:80@evil.com
  local allowed='^(localhost|127\.0\.0\.1|\[::1\]|gateway|demo-site)(:[0-9]{1,5})?$'
  if ! [[ "$hostport" =~ $allowed ]]; then
    echo "refusing: '$hostport' is not localhost or the Compose network" >&2; exit 1
  fi
}
check_local "$GATEWAY"
[[ -n "$DEMO" ]] && check_local "$DEMO"
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v python3 >/dev/null || { echo "python3 is required (for URL-encoding)" >&2; exit 1; }

# Same list as gateway/internal/payloads (keep them in sync).
bypasses=("admin' --" "admin'--" "admin' #" "admin'/*" "' or ''='" "' or 1=1--" "') or ('1'='1" "admin' or '1'='1")
clean_names=("alice" "O'Brien" "D'Souza" "O'Brien -- manager")

enc() { python3 -c 'import sys, urllib.parse; print(urllib.parse.quote(sys.argv[1], safe=""))' "$1"; }

# post URL USERNAME -> prints HTTP status; body saved for the "logged in?" check
post() {
  curl -s -o /tmp/e2e-login-body.$$ -w '%{http_code}' -X POST \
    --data-urlencode "username=$2" --data-urlencode "password=wrong-password" "$1/login" || echo "ERR"
}

fail=0
printf '%-48s %-8s %s\n' "username sent" "gateway" "direct to demo site (no WAF)"
for p in "${bypasses[@]}"; do
  once=$(enc "$p"); twice=$(enc "$once")
  for v in "$p" "$once" "$twice"; do
    g=$(post "$GATEWAY" "$v")
    direct="-"
    if [[ -n "$DEMO" ]]; then
      d=$(post "$DEMO" "$v")
      if grep -q "Welcome" /tmp/e2e-login-body.$$; then direct="$d LOGGED IN (real bypass)"; else direct="$d no login"; fi
    fi
    printf '%-48s %-8s %s\n' "$v" "$g" "$direct"
    [[ "$g" == "403" ]] || { echo "  ^ FAIL: expected 403 from the gateway" >&2; fail=1; }
  done
done
for n in "${clean_names[@]}"; do
  g=$(post "$GATEWAY" "$n")
  # Anything but 403 means the WAF let it through. The demo site itself may answer 500 for
  # names with an apostrophe: that is its own (deliberate) SQL bug, not the WAF.
  printf '%-48s %-8s %s\n' "$n (clean)" "$g" "must not be 403 (passed the WAF)"
  [[ "$g" != "403" ]] || { echo "  ^ FAIL: clean name was blocked" >&2; fail=1; }
done
rm -f /tmp/e2e-login-body.$$

if (( fail )); then echo "E2E FAILED" >&2; exit 1; fi
echo "E2E OK: every bypass blocked, every clean name passed"
