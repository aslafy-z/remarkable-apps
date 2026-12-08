#!/usr/bin/env bash
# Installs build/cassetetes on the tablet. RM_HOST selects the SSH
# destination (default: the tablet's USB address). RESTART=1 restarts the
# tablet UI afterwards, which AppLoad needs to list a new app or to load
# new QML unless the home grid's Refresh tile is used; a restart closes
# whatever is open on the tablet.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/cassetetes
staging=/home/root/.cassetetes-appload.staging

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/cassetetes --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
# The complete tree is moved in place so AppLoad never scans a half copy.
ssh "$host" "set -e; rm -rf $app; mv $staging $app"
echo "Installed in $app."

if [ "${RESTART:-0}" = 1 ]; then
    # Only through rm-restart-ui (tools), which keeps a
    # restart from rebooting the tablet and unloading xovi.
    RM_LOCK_OWNER="${RM_LOCK_OWNER:-cassetetes}" \
        "${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
    echo "Tablet UI restarted."
fi
