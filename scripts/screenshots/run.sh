#!/usr/bin/env bash
# Regenerate the README screenshots in docs/assets/.
#
# Fully offline: route-switch runs against its built-in `mock` provider (see demo.yaml),
# so no API keys or network access are needed. Requires go, curl, jq, python3 and a
# headless Chromium (see termshot.py). The gateway listens on 127.0.0.1:${PORT:-29080}.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SHOTS="$ROOT/scripts/screenshots"
ASSETS="$ROOT/docs/assets"
PORT=${PORT:-29080}
WORK=$(mktemp -d)
GW_PID=""
cleanup() { [ -n "$GW_PID" ] && kill "$GW_PID" 2>/dev/null || true; rm -rf "$WORK"; }
trap cleanup EXIT

mkdir -p "$ASSETS"
(cd "$ROOT" && go build -o "$WORK/route-switch" .)
cp "$SHOTS/demo.yaml" "$WORK/"
cd "$WORK"
export PATH="$WORK:$PATH"
shot() { python3 "$SHOTS/termshot.py" --cwd "$WORK" "$@"; }

# Print a prompt line the way termshot does, then run the command and keep its colours.
show() {
  printf '\033[1;92m$ \033[0;1m%s\033[0m\n' "$1"
  script -qefc "$1" /dev/null
}

# 1. Hero: start the gateway, then send two routed requests (round-robin across two combinations).
GW_CMD="route-switch --config demo.yaml --provider mock --gateway --addr 127.0.0.1:$PORT"
route-switch --config demo.yaml --provider mock --gateway --addr "127.0.0.1:$PORT" > gateway.log 2>&1 &
GW_PID=$!
for _ in $(seq 1 120); do curl -sf -m1 "http://127.0.0.1:$PORT/health" >/dev/null && break; sleep 0.5; done

REQ="curl -s localhost:$PORT/v1/chat/completions -d '{\"messages\":[{\"role\":\"user\",\"content\":\"Where is my order?\"}]}' | jq -c '{model, reply: .choices[0].message.content, tokens: .usage.total_tokens}'"
{
  printf '\033[1;92m$ \033[0;1m%s\033[0m\n' "$GW_CMD"
  cat gateway.log
  echo
  show "$REQ"
  show "$REQ"
} > hero.ansi
shot -o "$ASSETS/gateway.png" -t "route-switch gateway" --cols 120 --ansi hero.ansi

# 2. Prompt optimisation: register a template, then run MIPROv2 on it.
shot -o "$ASSETS/optimize.png" -t "route-switch --optimize-prompt" --cols 120 --script "$SHOTS/optimize.sh"

# 3. Analytics: send some traffic, then read the DuckDB-backed analytics endpoints.
for _ in $(seq 1 18); do
  curl -s "localhost:$PORT/v1/chat/completions" \
    -d '{"messages":[{"role":"user","content":"Can I change my delivery address?"}]}' >/dev/null
done
sed "s/29080/$PORT/g" "$SHOTS/analytics.sh" > analytics.sh
shot -o "$ASSETS/analytics.png" -t "route-switch analytics" --cols 120 --script analytics.sh
