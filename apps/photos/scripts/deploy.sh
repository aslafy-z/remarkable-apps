#!/usr/bin/env bash
# Installs build/photos on the tablet.
#   RM_HOST       SSH destination, default the tablet's USB address
#   IMMICH_URL    server address offered on the pairing page, default
#                 https://photos.home.example
#   RM_RESTART=1  restart the tablet UI so that AppLoad rescans its
#                 applications; this closes any open application
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/photos
staging=/home/root/.photos-appload.staging
home=/home/root/.config/photos-rm

# The new tree is uploaded outside AppLoad's directory and moved in place
# once complete: AppLoad never scans a half-copied application.
ssh "$host" "rm -rf $staging && mkdir -p $staging $home && chmod 700 $home"
tar -C build/photos --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
printf '{"server": "%s"}\n' "${IMMICH_URL:-https://photos.home.example}" | ssh "$host" "cat > $home/config.json"
# A running backend is never killed: AppLoad would write to its dead
# socket and crash the UI, which reboots the tablet. The directory is
# swapped by renames, so a running backend keeps its old binary until the
# application is closed and the UI restarted.
ssh "$host" "
    set -e
    rm -rf $app.old
    if [ -d $app ]; then mv $app $app.old; fi
    mv $staging $app
    rm -rf $app.old
"
running="$(ssh "$host" "for pid in \$(pidof entry); do case \"\$(readlink /proc/\$pid/exe)\" in $app/*|$app.old/*) echo \$pid ;; esac; done" || true)"
if [ -n "$running" ]; then
    echo "Photos is open on the tablet: close it before the UI restart."
fi
echo "Installed in $app."
if [ "${RM_RESTART:-}" = 1 ]; then
    # Only through rm-restart-ui (tools): it checks that
    # xovi is loaded and, with --wait, waits until every AppLoad
    # application is closed.
    "${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
    echo "Tablet UI restarted."
else
    echo "AppLoad lists the application after the next UI restart (RM_RESTART=1)."
fi
