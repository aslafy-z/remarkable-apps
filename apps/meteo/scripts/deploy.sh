#!/usr/bin/env bash
# Installs build/meteo on the tablet, then restarts the UI so that AppLoad
# lists it (AppLoad's own Reload is unreliable with the sidebar patch).
# RM_HOST selects the SSH destination; RM_RESTART=0 skips the restart.
# The app has no backend, so nothing is killed here; rm-restart-ui --wait
# waits until every AppLoad app on the tablet is closed.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/meteo
staging=/home/root/.meteo-appload.staging

# After a reboot to the stock UI, xovi (and AppLoad) are absent until the
# user triple-presses power; installing or restarting then is pointless.
if ! ssh "$host" 'cat /proc/$(pidof xochitl)/environ | tr "\0" "\n" | grep -q "^LD_PRELOAD=.*xovi"'; then
    echo "xovi is not loaded on the tablet: triple-press power first." >&2
    exit 1
fi

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/meteo --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
# The tree is moved in place once complete, so AppLoad never scans a
# half-copied application.
ssh "$host" "rm -rf $app && mv $staging $app"
echo "Installed in $app."

if [ "${RM_RESTART:-1}" = 1 ]; then
    "${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui" --wait "$host"
fi
