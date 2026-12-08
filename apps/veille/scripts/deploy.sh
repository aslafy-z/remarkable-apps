#!/usr/bin/env bash
# Installs build/veille on the tablet. It only copies files: a running
# backend is never stopped and the UI is never restarted (see
# tools/rm-restart-ui). RM_HOST selects the SSH
# destination; the default is the tablet's USB address.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/veille
staging=/home/root/.veille.staging

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/veille --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"

# The new tree is moved in place once complete, so AppLoad never scans a
# half-copied application. A running backend keeps its old binary until
# the next UI restart.
ssh "$host" "
    set -e
    rm -rf $app.old
    if [ -d $app ]; then mv $app $app.old; fi
    mv $staging $app
    rm -rf $app.old
"
echo "Installed in $app."
if ssh "$host" "for p in \$(pidof entry); do readlink /proc/\$p/exe; done" | grep -q "^$app"; then
    echo "The previous backend still runs; the new one starts after the next UI restart."
fi
echo "A newly installed app appears in the launcher after a UI restart."
