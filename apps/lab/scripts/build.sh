#!/usr/bin/env bash
# Builds the AppLoad application directory in build/lab: manifest, icon,
# QML resources and the armv7 companion.
set -euo pipefail
cd "$(dirname "$0")/.."

out=build/lab
rm -rf "$out"
mkdir -p "$out/backend"
cp manifest.json "$out/"
rsvg-convert -w 256 -h 256 icon.svg -o "$out/icon.png"
{
    echo '<RCC>'
    echo '    <qresource>'
    for file in ui/*; do
        echo "        <file>$file</file>"
    done
    echo '    </qresource>'
    echo '</RCC>'
} > application.qrc
# Uncompressed, so that loading does not depend on the zstd support of the
# tablet's Qt.
"$(qmake6 -query QT_INSTALL_LIBEXECS)/rcc" --binary --no-compress \
    -o "$out/resources.rcc" application.qrc
cd backend
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
    go build -trimpath -ldflags='-s -w' -o "../$out/backend/entry" .
