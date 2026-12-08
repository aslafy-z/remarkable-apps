#!/usr/bin/env bash
# Renders every screen at the tablet's resolution and saves PNGs in the
# given directory (default build/shots). Uses the recorded answers in
# tests/fixtures; SHOTS_LIVE=1 uses the real Open-Meteo API instead.
set -euo pipefail
cd "$(dirname "$0")/.."

out="$(realpath -m "${1:-build/shots}")"
mkdir -p "$out"
rm -f "$out"/*.png "$out"/meteo-test.ini
fontconfig="$(scripts/fonts.sh)"
FONTCONFIG_FILE="$fontconfig" QT_FORCE_STDERR_LOGGING=1 QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software QML_XHR_ALLOW_FILE_READ=1 \
    "$(qmake6 -query QT_INSTALL_BINS)/qml" tests/shots.qml -- "${SHOTS_LIVE:-0}" "$out"
ls "$out"
