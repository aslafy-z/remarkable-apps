#!/usr/bin/env bash
# Installs build/lookout on the tablet. RM_HOST selects the SSH destination
# (default: the USB address).
#
# A running backend is never killed: under AppLoad 0.4.2 that crashed
# xochitl. When only the frontend changed, its files are swapped and the
# next open shows them. When the backend changed or the app is new, the
# tree is replaced by a rename and the UI restarts through rm-restart-ui,
# which reboots the tablet if backends are running (RM_RESTART=0 skips it).
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/lookout
staging=/home/root/.lookout-appload.staging

if ! ssh "$host" 'cat /proc/$(pidof xochitl)/environ | tr "\0" "\n" | grep -q "^LD_PRELOAD=.*xovi"'; then
    echo "xovi is not loaded on the tablet: triple-press power first." >&2
    exit 1
fi

# Shared rule for the tablet's apps: never let /home drop below 1.5 GB free.
need_kb=$(du -sk build/lookout | cut -f1)
free_kb=$(ssh "$host" "df -k /home | tail -n 1" | awk '{print $4}')
if [ $((free_kb - need_kb)) -lt $((1536 * 1024)) ]; then
    echo "Refusing: /home has ${free_kb} kB free, the app needs ${need_kb} kB, and 1.5 GB must stay free." >&2
    exit 1
fi

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/lookout --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"

built="$(sha256sum build/lookout/backend/entry | cut -d' ' -f1)"
installed="$(ssh "$host" "sha256sum $app/backend/entry 2>/dev/null | cut -d' ' -f1" || true)"

if [ "$built" = "$installed" ]; then
    ssh "$host" "
        set -e
        for f in manifest.json icon.png resources.rcc; do
            mv $staging/\$f $app/\$f
        done
        rm -rf $staging
    "
    echo "Frontend updated in $app; the backend is unchanged. Close and reopen Lookout."
    exit 0
fi

ssh "$host" "rm -rf $app.old && { [ ! -d $app ] || mv $app $app.old; } && mv $staging $app && rm -rf $app.old"
echo "Installed in $app."
export RM_LOCK_OWNER="${RM_LOCK_OWNER:-lookout}"
if [ "${RM_RESTART:-1}" = 1 ]; then
    "${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui" --wait --reboot "$host"
fi
