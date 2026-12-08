#!/usr/bin/env bash
# Runs the QML tests. tst_app.qml drives the real Main.qml against the
# companion in demo mode, which plays every lab service locally.
set -euo pipefail
cd "$(dirname "$0")/.."

port=18391
entry="$(mktemp -d)/entry"
(cd backend && go build -o "$entry" .)
LAB_RM_PORT=$port "$entry" demo >/dev/null 2>&1 &
pid=$!
trap 'kill $pid 2>/dev/null; rm -rf "$(dirname "$entry")"' EXIT
for _ in $(seq 50); do
    curl -fs -o /dev/null -H 'X-Lab-Rm: 1' "http://127.0.0.1:$port/local/state" && break
    sleep 0.1
done
bins="$(qmake6 -query QT_INSTALL_BINS)"
QT_QPA_PLATFORM=offscreen "$bins/qmltestrunner" -input tests
