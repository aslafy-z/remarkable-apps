#!/usr/bin/env bash
# Installs build/github on the tablet by copying files only. RM_HOST selects
# the SSH destination; the default is the tablet's USB address.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/github
staging=/home/root/.github-appload.staging

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/github --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"

# The new tree is moved in place once complete, so AppLoad never scans a
# half-copied application. A running backend is never stopped: it keeps its
# old binary until the app is closed or it exits by itself.
ssh "$host" "
    set -e
    rm -rf $app.old
    if [ -d $app ]; then mv $app $app.old; fi
    mv $staging $app
    rm -rf $app.old
"
echo "Installed in $app."
if ssh "$host" "for p in \$(pidof entry); do readlink /proc/\$p/exe; done" | grep -q "^$app"; then
    echo "The previous backend still runs; the new one starts the next time the app opens after it exits."
fi
echo "The new build loads at the next UI restart (rm-restart-ui --wait); never use AppLoad's Reload button."
