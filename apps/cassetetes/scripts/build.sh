#!/usr/bin/env bash
# Builds the AppLoad application directory in build/cassetetes. The
# resource list (application.qrc) is generated from ui/, so a new file
# is never left out.
set -euo pipefail
cd "$(dirname "$0")/.."

out=build/cassetetes
rm -rf "$out"
mkdir -p "$out"
cp manifest.json "$out/"
rsvg-convert -w 256 -h 256 icon.svg -o "$out/icon.png"
{
    echo "<RCC>"
    echo "    <qresource>"
    find ui -type f \( -name '*.qml' -o -name '*.mjs' -o -name '*.json' \) | sort | sed 's|.*|        <file>&</file>|'
    echo "    </qresource>"
    echo "</RCC>"
} > application.qrc
# Uncompressed, so that loading does not depend on the zstd support of the
# tablet's Qt.
"$(qmake6 -query QT_INSTALL_LIBEXECS)/rcc" --binary --no-compress \
    -o "$out/resources.rcc" application.qrc
ls -l "$out"
