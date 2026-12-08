#!/usr/bin/env bash
# Builds the AppLoad application directory in build/minesweeper.
set -euo pipefail
cd "$(dirname "$0")/.."

out=build/minesweeper
rm -rf "$out"
mkdir -p "$out"
cp manifest.json "$out/"
rsvg-convert -w 256 -h 256 icon.svg -o "$out/icon.png"
# Uncompressed, so that loading does not depend on the zstd support of the
# tablet's Qt.
"$(qmake6 -query QT_INSTALL_LIBEXECS)/rcc" --binary --no-compress \
    -o "$out/resources.rcc" application.qrc
