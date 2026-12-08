#!/usr/bin/env bash
# Renders every screen on the PC against the companion in demo mode and
# saves the screenshots in the given directory (default build/shots).
set -euo pipefail
cd "$(dirname "$0")/.."

out="$(realpath -m "${1:-build/shots}")"
port=18392
mkdir -p "$out" build
rm -f "$out"/*.png
(cd backend && go build -o ../build/entry-pc .)
LAB_RM_PORT=$port build/entry-pc demo >/dev/null 2>&1 &
pid=$!
trap 'kill $pid 2>/dev/null' EXIT
QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    "$(qmake6 -query QT_INSTALL_BINS)/qml" tests/shots.qml -- "$out" "$port"
ls "$out"
