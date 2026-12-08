#!/usr/bin/env bash
# Renders every screen on the PC against a throwaway local TelltaleDNS node
# (tests/local-telltale.sh) and saves the screenshots in the given directory
# (default build/shots). The actions the plan runs write to that node only.
#   TELLTALE_BIN  the telltale binary to run, default build/telltaledns
set -euo pipefail
cd "$(dirname "$0")/.."

out="$(realpath -m "${1:-build/shots}")"
home="$(mktemp -d)"
port=18453
bin="${TELLTALE_BIN:-build/telltaledns}"
if [ ! -x "$bin" ]; then
    echo "no TelltaleDNS binary at $bin: build one (cargo build --release -p telltale) and set TELLTALE_BIN" >&2
    exit 1
fi
mkdir -p "$out" build
rm -f "$out"/*.png

server="$(tests/local-telltale.sh "$bin" build/local-telltale)"
(cd backend && go build -o ../build/entry-pc .)
backend=
cleanup() {
    [ -n "$backend" ] && kill "$backend" 2>/dev/null
    kill "$(cat build/local-telltale/pid)" 2>/dev/null
    rm -rf "$home"
}
trap cleanup EXIT

header='X-Telltale-Rm: 1'
QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    "$(qmake6 -query QT_INSTALL_BINS)/qml" tests/shots.qml -- "$out" "$port" &
qml=$!
# The first screenshot shows the app waiting for its companion; start it
# then. Once the second shows the pairing screen, pair like a phone would:
# through the page the QR code points to.
for _ in $(seq 100); do [ -f "$out/01-starting.png" ] && break; sleep 0.2; done
TELLTALE_RM_HOME="$home" TELLTALE_RM_PORT="$port" TELLTALE_RM_TAILSCALED=/nonexistent build/entry-pc serve &
backend=$!
for _ in $(seq 100); do [ -f "$out/02-pairing.png" ] && break; sleep 0.2; done
pair_url="$(curl -fsS -H "$header" "http://127.0.0.1:$port/local/state" | python3 -c 'import json,sys; print(json.load(sys.stdin)["pair_url"])')"
nonce="${pair_url##*/}"
curl -fsS -o /dev/null "http://127.0.0.1:$port/p/$nonce"
curl -fsS -o /dev/null --data-urlencode "server=$server" --data-urlencode "key=$(cat build/local-telltale/token)" \
    "http://127.0.0.1:$port/p/$nonce"
# The last screen shows the home screen from the tablet's cache.
for _ in $(seq 300); do [ -f "$out/27-account.png" ] && break; sleep 0.2; done
kill "$(cat build/local-telltale/pid)" 2>/dev/null || true
wait "$qml"
ls "$out"
