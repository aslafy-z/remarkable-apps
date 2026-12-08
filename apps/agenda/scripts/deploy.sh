#!/usr/bin/env bash
# Installs build/agenda on the tablet. RM_HOST selects the SSH destination;
# the default is the tablet's USB address.
#
# A running backend is never stopped: AppLoad writing to the socket of a
# killed backend has crashed the UI and rebooted the tablet. Every file is
# replaced by a rename, which a running process does not notice; the new
# backend starts the next time AppLoad launches the app.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/agenda
staging=/home/root/.agenda-appload.staging

if ! ssh "$host" 'grep -qa xovi.so /proc/$(pidof xochitl)/environ'; then
    echo "xovi is not loaded on the tablet (triple-press power first); nothing installed." >&2
    exit 2
fi

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/agenda --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
ssh "$host" "
    set -e
    mkdir -p $app/backend
    for f in manifest.json icon.png resources.rcc backend/entry; do
        mv $staging/\$f $app/\$f
    done
    rm -rf $staging
"
running="$(ssh "$host" "for pid in \$(pidof entry); do readlink /proc/\$pid/exe; done" | grep -c "^$app/backend/entry" || true)"
echo "Installed in $app."
if [ "$running" != 0 ]; then
    echo "The Agenda backend is running (app open or left idle): close Agenda on the tablet; the new backend starts at its next launch after a UI restart."
fi
if [ "${RESTART:-0}" = 1 ]; then
    # rm-restart-ui (tools) refuses, or waits with --wait,
    # while any AppLoad app is open.
    "${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
else
    echo "Run with RESTART=1 once every app is closed, for AppLoad to serve the new QML."
fi
