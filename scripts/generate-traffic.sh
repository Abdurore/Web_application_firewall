#!/usr/bin/env bash
# Sends a mix of normal and textbook attack requests to the LOCAL gateway, so the
# event log, stats and live stream have something to show.
#
# Usage:  scripts/generate-traffic.sh [rounds]        (default 5 rounds)
#         TARGET=http://127.0.0.1:8080 scripts/generate-traffic.sh 20
#
# SAFETY: this script refuses any target that is not this machine or the Compose
# network's gateway. It only sends well-known test strings. Never point it elsewhere.
set -euo pipefail

TARGET="${TARGET:-http://127.0.0.1:8080}"
ROUNDS="${1:-5}"

# --- hardcoded target check -------------------------------------------------------
# Strip the scheme, then everything after the host (path, port). IPv6 stays in [].
hostport="${TARGET#http://}"
if [[ "$hostport" == "$TARGET" ]]; then
  echo "refusing: TARGET must start with http:// (got: $TARGET)" >&2
  exit 1
fi
hostport="${hostport%%/*}"
# The WHOLE host[:port] must match. Cutting at ':' is not enough: in
# http://localhost:8080@evil.com curl treats "localhost:8080" as a username and
# connects to evil.com. So any '@', '?', '#', '%' or other character fails here.
allowed='^(localhost|127\.0\.0\.1|\[::1\]|gateway)(:[0-9]{1,5})?$'
if ! [[ "$hostport" =~ $allowed ]]; then
  echo "refusing: target '$hostport' is not localhost or the Compose gateway" >&2
  exit 1
fi
if ! [[ "$ROUNDS" =~ ^[0-9]+$ ]] || (( ROUNDS < 1 || ROUNDS > 1000 )); then
  echo "rounds must be a number from 1 to 1000" >&2
  exit 1
fi
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }

# --- requests ---------------------------------------------------------------------
# Each entry: "LABEL|METHOD|PATH_AND_QUERY|BODY"   (BODY empty for GET)
clean=(
  "home|GET|/|"
  "search|GET|/search?q=running+shoes|"
  "search-name|GET|/search?q=O%27Brien|"
  "search-words|GET|/search?q=select+a+seat|"
  "file|GET|/file?name=welcome.txt|"
  "login|POST|/login|username=alice&password=pw123"
)
attacks=(
  "sqli-login|POST|/login|username=admin%27+OR+%271%27%3D%271&password=x"
  "sqli-union|GET|/search?q=1+UNION+SELECT+username%2Cpassword+FROM+users|"
  "sqli-comment|GET|/search?q=admin%27--+|"
  "xss-script|GET|/search?q=%3Cscript%3Ealert(1)%3C%2Fscript%3E|"
  "xss-img|GET|/search?q=%3Cimg+src%3Dx+onerror%3Dalert(1)%3E|"
  "traversal|GET|/file?name=..%2F..%2Fsecret%2Fflag.txt|"
  "traversal-double|GET|/file?name=..%252f..%252fsecret%252fflag.txt|"
  "etc-passwd|GET|/file?name=%2Fetc%2Fpasswd|"
)

# One "kind status" line per request. (No associative array: macOS ships bash 3.2.)
results=""
send() {
  local label method path body code
  IFS='|' read -r label method path body <<<"$1"
  if [[ "$method" == "POST" ]]; then
    code=$(curl -s -o /dev/null -w '%{http_code}' -X POST --data "$body" "$TARGET$path" || echo "ERR")
  else
    code=$(curl -s -o /dev/null -w '%{http_code}' "$TARGET$path" || echo "ERR")
  fi
  results+="$2 $code"$'\n'
}

echo "Sending $ROUNDS round(s) to $TARGET ..."
for ((i = 1; i <= ROUNDS; i++)); do
  for r in "${clean[@]}"; do send "$r" clean; done
  for r in "${attacks[@]}"; do send "$r" attack; done
done

echo "Results (kind status: count). Expect clean -> 200, attack -> 403 in block mode:"
printf '%s' "$results" | sort | uniq -c | awk '{ print "  " $2 " " $3 ": " $1 }'
