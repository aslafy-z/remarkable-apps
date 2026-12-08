#!/usr/bin/env bash
# Builds the AppLoad application directory in build/voie.
set -euo pipefail
cd "$(dirname "$0")/.."

out=build/voie
rm -rf "$out"
mkdir -p "$out"
cp manifest.json "$out/"
rsvg-convert -w 256 -h 256 icon.svg -o "$out/icon.png"
# Generated: every QML, JS and data file of ui/.
{
    echo '<RCC>'
    echo '    <qresource>'
    for f in ui/*.qml ui/*.js ui/data/*.json ui/data/*/*.json; do
        echo "        <file>$f</file>"
    done
    echo '    </qresource>'
    echo '</RCC>'
} > application.qrc
# Uncompressed, so that loading does not depend on the zstd support of the
# tablet's Qt.
"$(qmake6 -query QT_INSTALL_LIBEXECS)/rcc" --binary --no-compress \
    -o "$out/resources.rcc" application.qrc
ls -l "$out"
