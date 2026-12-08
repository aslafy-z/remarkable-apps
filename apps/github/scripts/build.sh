#!/usr/bin/env bash
# Builds the AppLoad application directory in build/github. GITHUB_CLIENT_ID,
# or the file client-id, sets the OAuth App used to sign in.
set -euo pipefail
cd "$(dirname "$0")/.."

out=build/github
rm -rf "$out"
mkdir -p "$out/backend"
cp manifest.json "$out/"
rsvg-convert -w 256 -h 256 icon.svg -o "$out/icon.png"
# Uncompressed, so that loading does not depend on the zstd support of the
# tablet's Qt.
"$(qmake6 -query QT_INSTALL_LIBEXECS)/rcc" --binary --no-compress \
    -o "$out/resources.rcc" application.qrc
client_id="${GITHUB_CLIENT_ID:-}"
if [ -z "$client_id" ] && [ -f client-id ]; then
    client_id="$(tr -d '[:space:]' < client-id)"
fi
cd backend
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
    go build -trimpath -ldflags="-s -w -X main.builtinClientID=$client_id" -o "../$out/backend/entry" .
