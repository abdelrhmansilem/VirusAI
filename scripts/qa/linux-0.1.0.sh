#!/usr/bin/env bash
# 023 T002: reproduce five of the 0.1.0-beta.1 issues on Linux, one function each.
#
# Usage:  ./scripts/qa/linux-0.1.0.sh [--engine URL] [--proxy HOST:PORT] [--standalone PATH] [--portable-dir DIR]
#
#   --engine        the running 0.1.0-beta.1 engine, default http://127.0.0.1:8790
#   --proxy         the recording proxy, default 127.0.0.1:8791 - a DIFFERENT port
#                   from the engine: on 0.1.0-beta.1 the engine listens on 8790 and
#                   the proxy on 8791 (`--proxy` in cmd/virusai/main.go), so using
#                   the engine port as the proxy never reaches the gate at all
#   --standalone    the 0.1.0-beta.1 standalone/portable binary, for issues 4 and 10
#   --portable-dir  an EMPTY directory the portable run may use, default a temp dir
#
# This is a reproduction harness, not a fix: each function prints REPRODUCED when
# the bug is there, FIXED when it is not, and SKIP when the input it needs was not
# supplied. Nothing here is destructive - it never kills a process it did not
# start, and it never writes outside --portable-dir.
#
# Exit status: 0 when every issue that could run was reproduced (the expected
# state on 0.1.0-beta.1), 1 when an issue came back FIXED, 2 on a usage error.
set -u

ENGINE="http://127.0.0.1:8790"
PROXY="127.0.0.1:8791"
STANDALONE=""
PORTABLE_DIR=""
# http_code prints the status of one request, or 000 when the connection failed.
# The 000 case is normalised here so every caller can tell "refused" from "no
# answer" without repeating the check.
http_code() {
  local code
  code="$(curl -sS -m 10 -o /dev/null -w '%{http_code}' "$@" 2>/dev/null)" || code=000
  printf '%s' "${code:-000}"
}

while [ $# -gt 0 ]; do
  case "$1" in
    --engine) ENGINE="$2"; shift 2 ;;
    --proxy) PROXY="$2"; shift 2 ;;
    --standalone) STANDALONE="$2"; shift 2 ;;
    --portable-dir) PORTABLE_DIR="$2"; shift 2 ;;
    -h|--help) sed -n '2,18p' "$0"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

if [ -z "$PORTABLE_DIR" ]; then
  PORTABLE_DIR="$(mktemp -d)"
  CLEAN_PORTABLE=1
else
  CLEAN_PORTABLE=0
fi
# The cleanup runs on every exit path, including the non-zero one a FIXED verdict
# takes - the first version cleaned up after the exit and left the directory behind.
cleanup() { [ "${CLEAN_PORTABLE:-0}" = "1" ] && rm -rf "$PORTABLE_DIR"; }
trap cleanup EXIT

fails=0
report() { # name state detail
  printf '%-42s %-11s %s\n' "$1" "$2" "$3"
  [ "$2" = "FIXED" ] && fails=$((fails + 1))
}

# Issue 1: the proxy answered 403 to everything, including an in-scope target.
# The engine's own health endpoint is not proxied, so a 403 from a proxied
# request is the engine's gate, not the network.
issue1_proxy_403() {
  local code
  code="$(http_code -x "$PROXY" http://example.com/)"
  case "$code" in
    403) report "issue 1: proxy blocks everything" REPRODUCED "proxied request -> $code" ;;
    000) report "issue 1: proxy blocks everything" SKIP "no proxy listening on $PROXY (pass --proxy)" ;;
    *)   report "issue 1: proxy blocks everything" FIXED "proxied request -> $code" ;;
  esac
}

# Issue 2: the repeater failed on external targets (it ran in the browser, so
# CORS refused it). On 0.1.0-beta.1 the endpoint is absent, which is the same
# failure seen from the API.
issue2_repeater_external() {
  local code
  code="$(http_code -X POST -H 'Content-Type: application/json' \
    -d '{"raw":"GET / HTTP/1.1\r\nHost: example.com\r\n\r\n","target":"https://example.com"}' \
    "$ENGINE/api/proxy/repeater")"
  case "$code" in
    404|405) report "issue 2: repeater on external targets" REPRODUCED "no server-side repeater (HTTP $code)" ;;
    200)     report "issue 2: repeater on external targets" FIXED "server-side repeater answered 200" ;;
    *)       report "issue 2: repeater on external targets" SKIP "engine not reachable (HTTP $code)" ;;
  esac
}

# Issue 4: portable mode wrote the raw desktop token to engine.log, so the log
# itself is the auto-login.
issue4_token_in_log() {
  if [ -z "$STANDALONE" ]; then
    report "issue 4: raw token in engine.log" SKIP "no --standalone given"
    return
  fi
  local log="$PORTABLE_DIR/data/engine.log"
  "$STANDALONE" --data "$PORTABLE_DIR" >/dev/null 2>&1 &
  local pid=$!
  local waited=0
  while [ "$waited" -lt 20 ] && [ ! -f "$log" ]; do sleep 1; waited=$((waited + 1)); done
  kill "$pid" 2>/dev/null
  wait "$pid" 2>/dev/null
  if [ ! -f "$log" ]; then
    report "issue 4: raw token in engine.log" SKIP "the portable run wrote no $log"
    return
  fi
  if grep -qiE '(token|jwt|bearer)[^a-z0-9]{0,4}[A-Za-z0-9._-]{16,}' "$log"; then
    report "issue 4: raw token in engine.log" REPRODUCED "a token-shaped string is in the log"
  else
    report "issue 4: raw token in engine.log" FIXED "no token-shaped string in the log"
  fi
}

# Issue 5: on Linux the first terminal tab ran PowerShell. The engine is not the
# culprit - /api/pty/profiles answers "shell" on linux - the client was: the
# project-session store hardcoded the default tab's profile to "powershell"
# (on tag v0.1.0-beta.1 that is lines 32 and 96; on this head the same hardcode is
# web/src/stores/project-session-store.ts:47). So this reads the
# web assets the engine serves and looks for that hardcode, and records what the
# engine itself answers next to it.
issue5_terminal_profile() {
  local code body assets asset hits=0 checked=0
  code="$(http_code "$ENGINE/api/pty/profiles")"
  if [ "$code" = "000" ]; then
    report "issue 5: PowerShell default on Linux" SKIP "engine not reachable"
    return
  fi
  body="$(curl -sS -m 10 "$ENGINE/api/pty/profiles" 2>/dev/null || true)"
  assets="$(curl -sS -m 10 "$ENGINE/" 2>/dev/null | grep -oE 'src="[^"]+\.js"' | sed 's/src="//;s/"$//' || true)"
  for asset in $assets; do
    case "$asset" in http*) url="$asset" ;; /*) url="$ENGINE$asset" ;; *) url="$ENGINE/$asset" ;; esac
    checked=$((checked + 1))
    if curl -sS -m 15 "$url" 2>/dev/null | grep -qE '"powershell"' ; then hits=$((hits + 1)); fi
  done
  if [ "$checked" -eq 0 ]; then
    report "issue 5: PowerShell default on Linux" SKIP "no web assets served by $ENGINE (engine profiles: ${body:-none})"
    return
  fi
  if [ "$hits" -gt 0 ]; then
    report "issue 5: PowerShell default on Linux" REPRODUCED "a served bundle hardcodes a powershell default ($hits/$checked assets)"
  else
    report "issue 5: PowerShell default on Linux" FIXED "no served bundle hardcodes powershell"
  fi
}

# Issue 10: a second instance exited with no window and no message. That needs a
# FIRST instance running: the earlier version started one process, so there was no
# conflict to find and it read FIXED on a build that has the bug.
issue10_silent_second_instance() {
  if [ -z "$STANDALONE" ]; then
    report "issue 10: silent second instance" SKIP "no --standalone given"
    return
  fi
  local first="$PORTABLE_DIR/first" second="$PORTABLE_DIR/second"
  mkdir -p "$first" "$second"
  "$STANDALONE" --data "$first" >"$PORTABLE_DIR/first.out" 2>&1 &
  local first_pid=$!
  # The first instance has to be up before the second one means anything.
  local waited=0
  while [ "$waited" -lt 20 ] && ! curl -sS -m 2 -o /dev/null "$ENGINE/api/health" 2>/dev/null; do
    sleep 1; waited=$((waited + 1))
  done
  if ! kill -0 "$first_pid" 2>/dev/null; then
    report "issue 10: silent second instance" SKIP "the first instance did not stay up (see $PORTABLE_DIR/first.out)"
    return
  fi
  "$STANDALONE" --data "$second" >"$PORTABLE_DIR/second.out" 2>&1 &
  local second_pid=$!
  sleep 5
  local state
  if kill -0 "$second_pid" 2>/dev/null; then
    state=FIXED
    kill "$second_pid" 2>/dev/null; wait "$second_pid" 2>/dev/null
    report "issue 10: silent second instance" "$state" "the second instance stayed up while the first was running"
  else
    wait "$second_pid" 2>/dev/null
    local code=$?
    if [ -s "$PORTABLE_DIR/second.out" ]; then
      report "issue 10: silent second instance" FIXED "exited $code and said why"
    else
      report "issue 10: silent second instance" REPRODUCED "exited $code with nothing on screen while the first was running"
    fi
  fi
  # Only the process this script started.
  kill "$first_pid" 2>/dev/null; wait "$first_pid" 2>/dev/null
}

echo "0.1.0-beta.1 reproduction, linux - engine $ENGINE"
echo
issue1_proxy_403
issue2_repeater_external
issue4_token_in_log
issue5_terminal_profile
issue10_silent_second_instance
echo
if [ "$fails" -gt 0 ]; then
  echo "$fails issue(s) came back FIXED: this build is not the 0.1.0-beta.1 these fixtures describe." >&2
  exit 1
fi
echo "every issue that could run was reproduced. The ones marked SKIP need their input to run."
exit 0
