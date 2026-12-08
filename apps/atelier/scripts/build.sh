#!/usr/bin/env bash
# Builds the AppLoad application directory in build/atelier: the static
# armv7 binary, the external manifest and the icon.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build/atelier
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
    go build -trimpath -ldflags='-s -w' -o build/atelier/atelier ./cmd/atelier
cp assets/external.manifest.json assets/icon.png build/atelier/
echo "Built build/atelier"
