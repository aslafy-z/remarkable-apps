#!/usr/bin/env bash
# Installs build/library on the tablet.
#   RM_HOST       SSH destination, default the tablet's USB address
#   RM_RESTART=1  restart the tablet UI so AppLoad rescans its applications
#                 (closes the open app; refused while AppLoad backends run)
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
name=library
app="/home/root/xovi/exthome/appload/$name"
staging="/home/root/.$name.staging"
home=/home/root/.config/library-rm

# The new tree is uploaded outside AppLoad's directory and moved in place
# once complete: AppLoad never scans a half-copied application, and the
# binary of a running backend is not written to.
ssh "$host" "rm -rf $staging && mkdir -p $staging $home && chmod 700 $home"
tar -C "build/$name" --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
# A running backend is never killed: AppLoad writes to its socket and
# xochitl crashes if it dies. The old tree is moved out of AppLoad's
# directory instead (a running binary survives that); the new version runs
# once the UI restarts.
old="/home/root/.$name.old"
ssh "$host" "
    set -e
    rm -rf $old
    [ -d $app ] && mv $app $old
    mv $staging $app
"
echo "Installed in $app."
if [ "${RM_RESTART:-}" = 1 ]; then
    # The UI is restarted only through rm-restart-ui (tools),
    # which keeps a restart from rebooting the tablet and unloading xovi.
    "${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
    echo "Tablet UI restarted."
else
    echo "On the tablet: restart the UI (RM_RESTART=1) so AppLoad lists the update."
fi
