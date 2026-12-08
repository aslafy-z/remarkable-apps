#!/bin/sh
# Runs the offscreen harness: physics and input checks, screenshots in $1.
set -eu
cd "$(dirname "$0")/.."
out="${1:-output/shots}"
mkdir -p "$out"
QT_FORCE_STDERR_LOGGING=1 QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    /usr/lib/qt6/bin/qml test.qml -- "$(realpath "$out")" 2>&1 | grep '^qml:'
