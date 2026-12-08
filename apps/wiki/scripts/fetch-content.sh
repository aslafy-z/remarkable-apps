#!/usr/bin/env bash
# Downloads the starter ZIM files from download.kiwix.org into
# content/zim-download and checks each one against the sha256 that Kiwix
# publishes next to it. Files already present and verified are skipped.
set -euo pipefail
cd "$(dirname "$0")/.."

dest=content/zim-download
mkdir -p "$dest"

files=(
    devdocs/devdocs_en_kubernetes_2026-10.zim
    devdocs/devdocs_en_kubectl_2026-10.zim
    devdocs/devdocs_en_go_2026-10.zim
    devdocs/devdocs_en_terraform_2026-10.zim
    wikivoyage/wikivoyage_fr_all_maxi_2026-10.zim
    wikipedia/wikipedia_fr_computer_maxi_2026-10.zim
    wikipedia/wikipedia_fr_geography_maxi_2026-10.zim
    wikipedia/wikipedia_fr_history_maxi_2026-10.zim
)

base=https://download.kiwix.org/zim
for f in "${files[@]}"; do
    name=$(basename "$f")
    # The checksum always comes from download.kiwix.org itself; the file may
    # be served by a mirror through a redirect.
    curl -fsSL "$base/$f.sha256" -o "$dest/$name.sha256"
    want=$(awk '{print $1}' "$dest/$name.sha256")
    if [[ -f "$dest/$name" ]] && [[ "$(sha256sum "$dest/$name" | awk '{print $1}')" == "$want" ]]; then
        echo "ok (cached) $name"
        continue
    fi
    echo "downloading $name"
    aria2c -q -c -x 8 -s 8 -d "$dest" -o "$name" "$base/$f"
    got=$(sha256sum "$dest/$name" | awk '{print $1}')
    if [[ "$got" != "$want" ]]; then
        echo "sha256 mismatch for $name: got $got, want $want" >&2
        exit 1
    fi
    echo "ok $name"
done
du -ch "$dest"/*.zim | tail -n 1
