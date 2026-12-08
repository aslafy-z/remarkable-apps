#!/usr/bin/env bash
# Downloads the source data from the official sites into a new, empty
# directory (data-src/<timestamp>) and prints its path. Nothing in it is
# executed: scripts/prepare.py only reads it.
set -euo pipefail
cd "$(dirname "$0")/.."

dir="data-src/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p data-src
mkdir "$dir"

# naturalearthdata.com download links redirect to naciscdn.org, Natural
# Earth's own CDN; the redirect endpoint answered 500 on 2026-12-04, so
# the CDN is called directly. ourairports.com/data links its CSV files on
# davidmegginson.github.io, the OurAirports maintainer's data mirror.
ne=https://naciscdn.org/naturalearth
files=(
    "$ne/110m/physical/ne_110m_land.zip"
    "$ne/50m/physical/ne_50m_land.zip"
    "$ne/110m/cultural/ne_110m_admin_0_boundary_lines_land.zip"
    "$ne/50m/cultural/ne_50m_admin_0_boundary_lines_land.zip"
    "$ne/50m/cultural/ne_50m_admin_0_countries.zip"
    "$ne/50m/physical/ne_50m_geography_marine_polys.zip"
    "$ne/10m/cultural/ne_10m_populated_places.zip"
    "https://davidmegginson.github.io/ourairports-data/airports.csv"
    "https://download.geonames.org/export/dump/cities15000.zip"
)
for url in "${files[@]}"; do
    name="${url##*/}"
    echo "fetch $url" >&2
    curl -fsSL --retry 3 -A "hublot-data-prep" -o "$dir/$name" "$url"
done
(cd "$dir" && for z in *.zip; do mkdir "${z%.zip}" && unzip -q "$z" -d "${z%.zip}"; done)
sha256sum "$dir"/*.zip "$dir"/*.csv > "$dir/SHA256SUMS"
echo "$dir"
