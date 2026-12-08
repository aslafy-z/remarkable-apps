#!/usr/bin/env bash
# Renders every screen on the PC against the mock Immich server and saves
# the screenshots in the given directory (default build/shots).
set -euo pipefail
cd "$(dirname "$0")/.."

out="$(realpath -m "${1:-build/shots}")"
tmp="$(mktemp -d)"
mock_port=18283
port=18395
mkdir -p "$out" build
rm -f "$out"/*.png

(cd backend && go build -o ../build/entry-pc .)
python3 tests/mock_immich.py "$mock_port" &
mock=$!
PHOTOS_RM_SLEEP_TARGET="$tmp/suspended.png" PHOTOS_RM_HOME="$tmp/home" PHOTOS_RM_CACHE="$tmp/cache" PHOTOS_RM_PINS="$tmp/pins" PHOTOS_RM_PORT="$port" build/entry-pc serve &
backend=$!
trap 'kill $mock $backend 2>/dev/null; rm -rf "$tmp"' EXIT
printf original > "$tmp/suspended.png"
sleep 1

QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    "$(qmake6 -query QT_INSTALL_BINS)/qml" tests/shots.qml -- "$out" "$port" &
qml=$!
# Once the pairing screen is saved, pair like a phone would: through the
# page the QR code points to.
for _ in $(seq 100); do
    [ -f "$out/01-pairing.png" ] && break
    sleep 0.2
done
header='X-Photos-Rm: 1'
pair_url="$(curl -fsS -H "$header" "http://127.0.0.1:$port/local/state" | python3 -c 'import json,sys; print(json.load(sys.stdin)["pair_url"])')"
nonce="${pair_url##*/}"
curl -fsS -o /dev/null "http://127.0.0.1:$port/p/$nonce"
curl -fsS -o /dev/null --data-urlencode "server=http://127.0.0.1:$mock_port" --data-urlencode "key=test-key" \
    "http://127.0.0.1:$port/p/$nonce"
# Once the removal prompt is saved, Immich becomes unreachable through the
# debug flag, for the offline screens.
for _ in $(seq 600); do
    compgen -G "$out/*-unpin-confirm.png" >/dev/null && break
    kill -0 "$qml" 2>/dev/null || break
    sleep 0.2
done
touch "$tmp/home/simulate-offline"
wait "$qml"
ls "$out"
du -sh "$tmp/pins"
