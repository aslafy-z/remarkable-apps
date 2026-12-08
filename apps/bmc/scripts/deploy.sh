#!/usr/bin/env bash
# Installs build/bmc on the tablet.
#   RM_HOST     SSH destination, default the tablet's USB address
#   BMC_URL     BMC offered on the pairing page, default https://192.0.2.8
#   BMC_ROUTE   auto (default: Tailscale first, then direct), direct or tailscale
#   RM_RESTART=1  restart the tablet UI so AppLoad rescans its applications
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/bmc
staging=/home/root/.bmc.staging
home=/home/root/.config/bmc-rm

# The new tree is uploaded outside AppLoad's directory and moved in place
# once complete: AppLoad never scans a half-copied application, and the
# binary of a running backend is not written to.
ssh "$host" "rm -rf $staging && mkdir -p $staging $home && chmod 700 $home"
tar -C build/bmc --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
printf '{"bmc": "%s", "route": "%s"}\n' "${BMC_URL:-https://192.0.2.8}" "${BMC_ROUTE:-auto}" |
    ssh "$host" "cat > $home/config.json"
# A running backend is never killed: AppLoad would write to its dead socket
# and crash the UI, which reboots the tablet. The running process keeps the
# old binary; the new one starts the next time the app opens after a UI
# restart.
running="$(ssh "$host" "
    for pid in \$(pidof entry); do
        [ \"\$(readlink /proc/\$pid/exe)\" = $app/backend/entry ] && echo \$pid
    done; true
")"
ssh "$host" "set -e; rm -rf $app.old; [ -d $app ] && mv $app $app.old; mv $staging $app; rm -rf $app.old"
echo "Installed in $app."
if [ -n "$running" ]; then
    echo "The app's backend is running (pid $running): it keeps the old binary until the next UI restart." >&2
fi
if [ "${RM_RESTART:-}" = 1 ]; then
    # Only through rm-restart-ui (tools), which keeps a
    # restart from rebooting the tablet and unloading xovi.
    "${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
    echo "Tablet UI restarted."
else
    echo "AppLoad lists the application after the next UI restart (RM_RESTART=1)."
fi
