#!/usr/bin/env bash
# Builds the AppLoad application directory of a UI variant in
# build/streamline-<variant>. The variant brings its QML, its manifest and
# its companion port; the shared JavaScript and the companion come from the
# main tree.
set -euo pipefail
cd "$(dirname "$0")/.."

variant="${1:?usage: build-variant.sh <variant>}"
stage="$(scripts/stage-variant.sh "$variant")"
out="build/streamline-$variant"
rm -rf "$out"
mkdir -p "$out/backend"
cp "variants/$variant/manifest.json" "$out/"
cp "variants/$variant/port" "$out/port"
rsvg-convert -w 256 -h 256 icon.svg -o "$out/icon.png"
# Uncompressed, so that loading does not depend on the zstd support of the
# tablet's Qt.
"$(qmake6 -query QT_INSTALL_LIBEXECS)/rcc" --binary --no-compress \
    -o "$out/resources.rcc" "$stage/application.qrc"
cd backend
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
    go build -trimpath -ldflags='-s -w' -o "../$out/backend/entry" .
