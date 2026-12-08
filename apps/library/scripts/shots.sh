#!/usr/bin/env bash
# Renders every screen on the PC against the mock catalog and saves the
# screenshots in the given directory (default build/shots).
set -euo pipefail
cd "$(dirname "$0")/.."

out="$(realpath -m "${1:-build/shots}")"
work="$(mktemp -d)"
mock_port=18491
port=18397
mkdir -p "$out" build "$work/home" "$work/docs" "$work/inbox"
rm -f "$out"/*.png

(cd backend && go build -o ../build/entry-pc .)
python3 tests/mock_opds.py "$mock_port" &
mock=$!
printf '{"presets":[{"id":"streamline","name":"Streamline","url":"http://127.0.0.1:%s/api/v1/opds","help":"Create an OPDS token.","help_url":"","user_label":"Email address","pass_label":"OPDS token"}]}\n' "$mock_port" > "$work/home/config.json"
LIBRARY_RM_HOME="$work/home" LIBRARY_RM_COVERS="$work/covers" LIBRARY_RM_PORT="$port" LIBRARY_RM_INBOX="$work/inbox" \
    LIBRARY_RM_XOCHITL="$work/docs" LIBRARY_RM_WEB="http://127.0.0.1:1" build/entry-pc serve &
backend=$!
trap 'kill $mock $backend 2>/dev/null; rm -rf "$work"' EXIT
sleep 1

header='X-Library-Rm: 1'
QT_FORCE_STDERR_LOGGING=1 QML_XHR_ALLOW_FILE_WRITE=1 QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    "$(qmake6 -query QT_INSTALL_BINS)/qml" tests/shots.qml -- "$out" "$port" "$work/docs" &
qml=$!
# Once the pairing screen is saved, pair like a phone would: through the
# page the QR code points to.
for _ in $(seq 100); do
    [ -f "$out/01-pairing.png" ] && break
    sleep 0.2
done
pair_url="$(curl -fsS -H "$header" "http://127.0.0.1:$port/local/state" | python3 -c 'import json,sys; print(json.load(sys.stdin)["pair_url"])')"
nonce="${pair_url##*/}"
curl -fsS -o /dev/null "http://127.0.0.1:$port/p/$nonce"
curl -fsS -o /dev/null --data-urlencode "preset=streamline" --data-urlencode "user=tablet" \
    --data-urlencode "password=secret-pass" "http://127.0.0.1:$port/p/$nonce"
wait "$qml"
ls "$out"
