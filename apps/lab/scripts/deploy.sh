#!/usr/bin/env bash
# Installs build/lab on the tablet.
#   RM_HOST        SSH destination, default the tablet's USB address
#   RM_RESTART=1   restart the tablet UI afterwards so AppLoad lists the app
#                  and serves the new QML (closes whatever app is open)
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/lab
staging=/home/root/.lab-appload.staging
home=/home/root/.config/lab-rm

# /home must keep 1.5 GB free once the new copy is in place.
need_kb=$(( $(du -sk build/lab | cut -f1) + 1536 * 1024 ))
free_kb="$(ssh "$host" "df -k /home | tail -n 1" | awk '{print $4}')"
if [ "${free_kb:-0}" -lt "$need_kb" ]; then
    echo "Not enough room on the tablet: ${free_kb:-?} kB free on /home, ${need_kb} kB needed." >&2
    exit 1
fi

ssh "$host" "rm -rf $staging && mkdir -p $staging $home && chmod 700 $home"
tar -C build/lab --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"

# The new tree is moved in place once complete, so AppLoad never scans a
# half-copied application. A running companion is never stopped: killing
# an AppLoad backend makes xochitl crash and the tablet reboot. It keeps
# its old binary until the UI restarts or the tablet reboots.
ssh "$host" "
    set -e
    rm -rf $app.old
    if [ -d $app ]; then mv $app $app.old; fi
    mv $staging $app
    rm -rf $app.old
"
echo "Installed in $app."
if ssh "$host" "for p in \$(pidof entry); do readlink /proc/\$p/exe; done" | grep -q "^$app"; then
    echo "The previous companion still runs; the new one starts at the next UI restart or reboot."
fi
if [ "${RM_RESTART:-}" = 1 ]; then
    # Only through rm-restart-ui (tools): it spaces
    # restarts and waits until every AppLoad app is closed, so the tablet
    # does not reboot and lose xovi.
    "${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
else
    echo "On the tablet: AppLoad lists the app after its Reload button or RM_RESTART=1."
fi
