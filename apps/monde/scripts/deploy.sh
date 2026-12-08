#!/usr/bin/env bash
# Installs build/monde on the tablet. It only copies files: a running
# backend is never stopped and the UI is never restarted (see the README).
# RM_HOST selects the SSH destination; the default is the USB address.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/monde
staging=/home/root/.monde.staging

# Every app on the tablet keeps /home above 1.5 GB free.
free_kb=$(ssh "$host" "df -k /home | tail -n 1" | awk '{print $4}')
size_kb=$(du -sk build/monde | cut -f1)
if (( free_kb - size_kb < 1536 * 1024 )); then
    echo "Refused: /home would keep less than 1.5 GB free." >&2
    exit 1
fi

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/monde --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"

# The new tree is moved in place once complete, so AppLoad never scans a
# half-copied application. A running backend keeps its old binary until
# the next UI restart; the QML is read again at each launch.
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
