#!/usr/bin/env bash
# Renders every screen on the PC against the mock server and saves the
# screenshots in the given directory (default build/shots).
set -euo pipefail
cd "$(dirname "$0")/.."

out="$(realpath -m "${1:-build/shots}")"
home="$(mktemp -d)"
mock_port=18080
port=18377
mkdir -p "$out" build
rm -f "$out"/*.png

(cd backend && go build -o ../build/entry-pc .)
# SHOTS_SERVER and SHOTS_KEY_FILE point the run at a real server.
server="${SHOTS_SERVER:-http://127.0.0.1:$mock_port}"
key="test-key"
if [ -n "${SHOTS_KEY_FILE:-}" ]; then
    key="$(cat "$SHOTS_KEY_FILE")"
fi
python3 tests/mock_server.py "$mock_port" &
mock=$!
STREAMLINE_RM_HOME="$home" STREAMLINE_RM_PORT="$port" build/entry-pc serve &
backend=$!
trap 'kill $mock $backend 2>/dev/null; rm -rf "$home"' EXIT
sleep 1

header='X-Streamline-Rm: 1'
QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    "$(qmake6 -query QT_INSTALL_BINS)/qml" tests/shots.qml -- "$out" "$port" &
qml=$!
# Once the first screenshot shows the pairing screen, pair like a phone
# would: through the page the QR code points to.
for _ in $(seq 100); do
    [ -f "$out/01-pairing.png" ] && break
    sleep 0.2
done
pair_url="$(curl -fsS -H "$header" "http://127.0.0.1:$port/local/state" | python3 -c 'import json,sys; print(json.load(sys.stdin)["pair_url"])')"
nonce="${pair_url##*/}"
curl -fsS -o /dev/null "http://127.0.0.1:$port/p/$nonce"
curl -fsS -o /dev/null --data-urlencode "server=$server" --data-urlencode "key=$key" \
    "http://127.0.0.1:$port/p/$nonce"
wait "$qml"
ls "$out"
