#!/usr/bin/env bash
# Runs the QML tests. tst_app.qml and tst_ledger.qml drive the real
# Main.qml of each application against its own companion, both relaying to
# tests/mock_server.py.
set -euo pipefail
cd "$(dirname "$0")/.."

mock_port=18380
tmp="$(mktemp -d)"
pids=()
trap 'kill "${pids[@]}" 2>/dev/null; rm -rf "$tmp"' EXIT

scripts/stage-variant.sh ledger >/dev/null
(cd backend && go build -o "$tmp/entry" .)
python3 tests/mock_server.py "$mock_port" &
pids+=($!)
for port in 18377 18378; do
    home="$tmp/home-$port"
    mkdir -p "$home"
    printf '{"server": "http://127.0.0.1:%s", "api_key": "test-key", "user": "Admin", "role": "admin"}\n' \
        "$mock_port" > "$home/credentials.json"
    STREAMLINE_RM_HOME="$home" STREAMLINE_RM_PORT="$port" "$tmp/entry" serve >"$tmp/entry-$port.log" 2>&1 &
    pids+=($!)
done
for port in 18377 18378; do
    for _ in $(seq 50); do
        curl -fs -o /dev/null -H 'X-Streamline-Rm: 1' "http://127.0.0.1:$port/local/state" && break
        sleep 0.1
    done
done

bins="$(qmake6 -query QT_INSTALL_BINS)"
QT_QPA_PLATFORM=offscreen "$bins/qmltestrunner" -input tests
