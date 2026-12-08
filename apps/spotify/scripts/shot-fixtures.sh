#!/usr/bin/env bash
# Renders made-up covers (ImageMagick plasma, no real artwork) through the
# backend's image pipeline into build/fixtures, for the screenshot tests.
set -euo pipefail
cd "$(dirname "$0")/.."

out=build/fixtures
mkdir -p "$out"
bin=build/host-entry
(cd backend && go build -o "../$bin" .)
for i in 1 2 3 4 5 6; do
    src="$out/src$i.jpg"
    [ -s "$src" ] || magick -seed "$i" -size 640x640 plasma:fractal -blur 0x2 \
        -fill none -stroke white -strokewidth 18 -draw "circle 320,320 320,$((120 + i * 25))" "$src"
    for z in 96 112 180 320 560 1000; do
        [ -s "$out/cover$i-${z}x$z.png" ] || "$bin" dither "$src" "$out/cover$i-${z}x$z.png" "$z"
        [ -s "$out/cover$i-${z}x${z}r.png" ] || "$bin" dither "$src" "$out/cover$i-${z}x${z}r.png" "$z" "$z" round
    done
    [ -s "$out/cover$i-1404x480.png" ] || "$bin" dither "$src" "$out/cover$i-1404x480.png" 1404 480
done
echo "$out"
