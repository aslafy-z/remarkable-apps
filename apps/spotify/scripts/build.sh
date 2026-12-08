#!/usr/bin/env bash
# Builds the AppLoad application directory build/$RM_APP. RM_APP is
# "spotify" (the first variant, from the top level) or "spotify-app" (the
# Spotify-style variant, from variants/app). Both share the backend.
set -euo pipefail
cd "$(dirname "$0")/.."

app="${RM_APP:-spotify}"
case "$app" in
spotify) src=. ;;
spotify-app) src=variants/app ;;
*)
    echo "unknown RM_APP $app (spotify or spotify-app)" >&2
    exit 2
    ;;
esac
out="build/$app"
rm -rf "$out"
mkdir -p "$out/backend"
cp "$src/manifest.json" "$out/"
rsvg-convert -w 256 -h 256 "$src/icon.svg" -o "$out/icon.png"
# Uncompressed, so that loading does not depend on the zstd support of the
# tablet's Qt.
"$(qmake6 -query QT_INSTALL_LIBEXECS)/rcc" --binary --no-compress \
    -o "$out/resources.rcc" "$src/application.qrc"
client_id="${SPOTIFY_CLIENT_ID:-}"
if [ -z "$client_id" ] && [ -f client-id ]; then
    client_id="$(tr -d '[:space:]' < client-id)"
fi
[ -n "$client_id" ] || echo "warning: no SPOTIFY_CLIENT_ID or client-id file, the app cannot refresh its token" >&2
cd backend
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
    go build -trimpath -ldflags="-s -w -X main.clientID=$client_id" -o "../$out/backend/entry" .
