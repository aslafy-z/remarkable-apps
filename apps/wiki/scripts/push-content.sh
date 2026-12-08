#!/usr/bin/env bash
# Builds the accent-insensitive search index of every downloaded ZIM file
# on the PC (seconds here, minutes on the tablet), then copies the files
# and their indexes to /home/root/zim on the tablet. Only files whose
# sha256 matches the one Kiwix publishes are taken, so a download in
# progress is never copied. rsync resumes an interrupted copy and skips
# files already there.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
# Storage budget of the app: every ZIM file and index in /home/root/zim
# together. /home is shared by all tablet apps.
budget=$((2000 * 1000 * 1000))
# Free space /home must keep after the copy.
min_free=$((1500 * 1000 * 1000))
src=content/zim-download
tool=build/host/entry

mkdir -p build/host
(cd backend && go build -o "../$tool" .)

# verified prints the ZIM files whose sha256 matches their .sha256 file.
# A file is hashed once; the result is remembered in <name>.verified.
verified() {
    for zim in "$src"/*.zim; do
        [[ -e "$zim.aria2" || ! -f "$zim.sha256" ]] && continue
        if [[ ! "$zim.verified" -nt "$zim" ]]; then
            want=$(awk '{print $1}' "$zim.sha256")
            [[ "$(sha256sum "$zim" | awk '{print $1}')" == "$want" ]] || continue
            touch "$zim.verified"
        fi
        echo "$zim"
    done
}

shopt -s nullglob
mapfile -t zims < <(verified)
for zim in "${zims[@]}"; do
    idx="${zim%.zim}.idx"
    if [[ ! -s "$idx" || "$idx" -ot "$zim" ]]; then
        echo "index $(basename "$zim")"
        "$tool" cli index "$zim" "$idx"
    fi
done

ssh "$host" "mkdir -p /home/root/zim"
files=()
for zim in "${zims[@]}"; do
    files+=("$zim" "${zim%.zim}.idx")
done
if [[ ${#files[@]} -eq 0 ]]; then
    echo "nothing to copy"
    exit 0
fi

# Size of every file once copied, against what is already on the tablet.
declare -A remote
while read -r name size; do
    remote[$name]=$size
done < <(ssh "$host" 'cd /home/root/zim && for f in *; do [ -f "$f" ] && echo "$f $(stat -c %s "$f")"; done')
total=0
for f in "${!remote[@]}"; do
    total=$((total + remote[$f]))
done
growth=0
for f in "${files[@]}"; do
    name=$(basename "$f")
    size=$(stat -c %s "$f")
    growth=$((growth + size - ${remote[$name]:-0}))
    total=$((total + size - ${remote[$name]:-0}))
done
free=$(( $(ssh "$host" "df -k /home | tail -n 1" | awk '{print $4}') * 1024 ))
if (( total > budget )); then
    echo "refused: /home/root/zim would hold $((total / 1000000)) MB, over the $((budget / 1000000)) MB budget" >&2
    exit 1
fi
if (( free - growth < min_free )); then
    echo "refused: /home would keep $(((free - growth) / 1000000)) MB free, under $((min_free / 1000000)) MB" >&2
    exit 1
fi
echo "after the copy: $((total / 1000000)) MB of ZIM files, $(((free - growth) / 1000000)) MB free on /home"
rsync -av --partial --progress "${files[@]}" "$host:/home/root/zim/"
ssh "$host" "df -h /home | tail -n 1; ls -la /home/root/zim"
