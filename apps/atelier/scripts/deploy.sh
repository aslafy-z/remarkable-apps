#!/usr/bin/env bash
# Installs build/atelier on the tablet. It only copies files and never
# restarts the UI. A running Atelier keeps its old binary until it is
# closed; AppLoad lists a newly installed app after its library is
# reloaded (home grid Refresh tile, or a UI restart through
# tools/rm-restart-ui). RM_HOST selects the SSH
# destination; the default is the tablet's USB address.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/atelier
staging=/home/root/.atelier.staging

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/atelier --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
# Moved in place once complete, so AppLoad never sees a half-copied app.
ssh "$host" "
    set -e
    rm -rf $app.old
    if [ -d $app ]; then mv $app $app.old; fi
    mv $staging $app
    rm -rf $app.old
"
echo "Installed in $app."
