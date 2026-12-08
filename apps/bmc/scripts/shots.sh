#!/usr/bin/env bash
# Renders every screen on the PC against the fake Supermicro BMC and saves
# the screenshots in the given directory (default build/shots). The actions
# the plan runs change the fake's state only.
set -euo pipefail
cd "$(dirname "$0")/.."

out="$(realpath -m "${1:-build/shots}")"
home="$(mktemp -d)"
port=18459
bmc_port=18443
mkdir -p "$out" build
rm -f "$out"/*.png

(cd backend && go build -o ../build/entry-pc .)
build/entry-pc fake "127.0.0.1:$bmc_port" &
fake=$!
backend=
cleanup() {
    [ -n "$backend" ] && kill "$backend" 2>/dev/null
    kill "$fake" 2>/dev/null
    rm -rf "$home"
    true
}
trap cleanup EXIT

QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    "$(qmake6 -query QT_INSTALL_BINS)/qml" tests/shots.qml -- "$out" "$port" &
qml=$!
# The first screenshot shows the app waiting for its companion; start it
# then. Once the second shows the pairing screen, pair like a phone would:
# through the page the QR code points to.
for _ in $(seq 100); do [ -f "$out/01-starting.png" ] && break; sleep 0.2; done
BMC_RM_HOME="$home" BMC_RM_PORT="$port" BMC_RM_TAILSCALED=/nonexistent build/entry-pc serve &
backend=$!
for _ in $(seq 100); do [ -f "$out/02-pairing.png" ] && break; sleep 0.2; done
pair_url="$(curl -fsS -H 'X-Bmc-Rm: 1' "http://127.0.0.1:$port/local/state" | python3 -c 'import json,sys; print(json.load(sys.stdin)["pair_url"])')"
nonce="${pair_url##*/}"
curl -fsS -o /dev/null "http://127.0.0.1:$port/p/$nonce"
curl -fsS -o /dev/null --data-urlencode "bmc=https://127.0.0.1:$bmc_port" --data-urlencode "user=ADMIN" --data-urlencode "password=fakepass" \
    "http://127.0.0.1:$port/p/$nonce"
# The last screen shows the overview from the tablet's cache.
last="$(grep -c '^        \["' tests/shots.qml)"
prev="$(printf '%02d' $((last - 1)))"
for _ in $(seq 600); do ls "$out/$prev-"*.png >/dev/null 2>&1 && break; sleep 0.2; done
kill "$fake" 2>/dev/null || true
wait "$qml"
ls "$out"
