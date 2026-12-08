#!/usr/bin/env bash
# Downloads the source data from the official sites into a new, empty
# directory (data-src/<timestamp>) and prints its path. Nothing in it is
# executed: scripts/prepare.py only reads it.
set -euo pipefail
cd "$(dirname "$0")/.."

dir="data-src/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p data-src
mkdir "$dir"

# SNCF open data, hosted by its Opendatasoft portal (ressources.data.sncf.com).
# The GTFS export covers TGV INOUI, OUIGO, Intercités and TER; the line
# sections with their nominal maximum speed are those of the national rail
# network (RFN).
ne=https://naciscdn.org/naturalearth
files=(
    "https://eu.ftp.opendatasoft.com/sncf/plandata/Export_OpenData_SNCF_GTFS_NewTripId.zip"
    "https://ressources.data.sncf.com/api/explore/v2.1/catalog/datasets/vitesse-maximale-nominale-sur-ligne/exports/geojson"
    "$ne/10m/physical/ne_10m_land.zip"
    "$ne/10m/cultural/ne_10m_admin_0_countries.zip"
    "$ne/10m/cultural/ne_10m_admin_1_states_provinces.zip"
    "$ne/10m/cultural/ne_10m_populated_places.zip"
    "https://download.geonames.org/export/dump/FR.zip"
)
names=(sncf-gtfs.zip rfn-vitesses.geojson ne_10m_land.zip ne_10m_admin_0_countries.zip
       ne_10m_admin_1_states_provinces.zip ne_10m_populated_places.zip geonames-FR.zip)
for i in "${!files[@]}"; do
    echo "fetch ${files[$i]}" >&2
    curl -fsSL --retry 3 -A "voie-data-prep" -o "$dir/${names[$i]}" "${files[$i]}"
done
(cd "$dir" && for z in *.zip; do mkdir "${z%.zip}" && unzip -q "$z" -d "${z%.zip}"; done)
sha256sum "$dir"/*.zip "$dir"/*.geojson > "$dir/SHA256SUMS"
echo "$dir"
