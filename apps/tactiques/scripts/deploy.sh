#!/usr/bin/env bash
# Installs build/tactiques on the tablet, then restarts the UI so that AppLoad
# lists a new app. AppLoad reads resources.rcc at each launch, so an update
# of an app it already lists is live at the next open; RM_RESTART=0 skips
# the restart. RM_HOST selects the SSH destination. The app has no backend,
# so nothing is killed here.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/tactiques
staging=/home/root/.tactiques-appload.staging

# After a reboot to the stock UI, xovi (and AppLoad) are absent until the
# user triple-presses power; installing or restarting then is pointless.
if ! ssh "$host" 'cat /proc/$(pidof xochitl)/environ | tr "\0" "\n" | grep -q "^LD_PRELOAD=.*xovi"'; then
    echo "xovi is not loaded on the tablet: triple-press power first." >&2
    exit 1
fi

# Shared rule for the tablet's apps: never let /home drop below 1.5 GB free.
need_kb=$(du -sk build/tactiques | cut -f1)
free_kb=$(ssh "$host" "df -k /home | tail -n 1" | awk '{print $4}')
if [ $((free_kb - need_kb)) -lt $((1536 * 1024)) ]; then
    echo "Refusing: /home has ${free_kb} kB free, the app needs ${need_kb} kB, and 1.5 GB must stay free." >&2
    exit 1
fi

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/tactiques --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
# The tree is moved in place once complete, so AppLoad never scans a
# half-copied application.
ssh "$host" "rm -rf $app && mv $staging $app"
echo "Installed in $app."

export RM_LOCK_OWNER="${RM_LOCK_OWNER:-tactiques}"
if [ "${RM_RESTART:-1}" = 1 ]; then
    "${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui" --wait "$host"
fi
