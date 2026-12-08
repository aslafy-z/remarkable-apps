#!/usr/bin/env bash
# Renders every screen of a UI variant on the PC against the mock server and
# saves the screenshots in the given directory (default
# build/shots-<variant>). The ports derive from the variant's own port, so
# this runs beside scripts/shots.sh.
set -euo pipefail
cd "$(dirname "$0")/.."

variant="${1:?usage: shots-variant.sh <variant> [outdir]}"
out="$(realpath -m "${2:-build/shots-$variant}")"
stage="$(scripts/stage-variant.sh "$variant")"
home="$(mktemp -d)"
port=$(( $(cat "variants/$variant/port") + 10000 ))
mock_port=$(( port + 300 ))
entry="build/entry-pc-$variant"
mkdir -p "$out"
rm -f "$out"/*.png

wait_for() {
    for _ in $(seq 150); do
        [ -f "$1" ] && return 0
        kill -0 "$qml" 2>/dev/null || break
        sleep 0.2
    done
    echo "no screenshot $1" >&2
    return 1
}

(cd backend && go build -o "../$entry" .)
python3 tests/mock_server.py "$mock_port" &
mock=$!
backend=
trap 'kill $mock $backend 2>/dev/null; rm -rf "$home"' EXIT

QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    "$(qmake6 -query QT_INSTALL_BINS)/qml" tests/shots-variant.qml -- "$stage" "$out" "$port" &
qml=$!
# The companion starts once the client has been seen waiting for it.
wait_for "$out/01-starting.png"
STREAMLINE_RM_HOME="$home" STREAMLINE_RM_PORT="$port" "$entry" serve &
backend=$!
# Once the pairing screen is saved, pair like a phone would: through the
# page the QR code points to.
wait_for "$out/02-pairing.png"
header='X-Streamline-Rm: 1'
pair_url="$(curl -fsS -H "$header" "http://127.0.0.1:$port/local/state" | python3 -c 'import json,sys; print(json.load(sys.stdin)["pair_url"])')"
nonce="${pair_url##*/}"
curl -fsS -o /dev/null "http://127.0.0.1:$port/p/$nonce"
curl -fsS -o /dev/null --data-urlencode "server=http://127.0.0.1:$mock_port" --data-urlencode "key=test-key" \
    "http://127.0.0.1:$port/p/$nonce"
wait "$qml"
ls "$out"
