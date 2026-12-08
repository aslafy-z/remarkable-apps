#!/bin/sh
# Build the AppLoad app into output/ (manifest, icon, compiled QML resources).
set -eu
cd "$(dirname "$0")"
rm -rf output
mkdir output
cp icon.png manifest.json output/
/usr/lib/qt6/rcc --binary --no-compress -o output/resources.rcc application.qrc
ls -la output
