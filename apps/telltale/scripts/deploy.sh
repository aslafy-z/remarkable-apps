#!/usr/bin/env bash
# Installs build/telltale on the tablet.
#   RM_HOST       SSH destination, default the tablet's USB address
#   TELLTALE_URL  server address offered on the pairing page, default the lab's
#   TELLTALE_ROUTE auto (default), direct or tailscale
#   TELLTALE_DNS  DNS servers that know the lab names, reached through Tailscale, tried in order
#   RM_RESTART=1  restart the tablet UI so AppLoad rescans its applications
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/telltale
staging=/home/root/.telltale.staging
home=/home/root/.config/telltale-rm

# The new tree is uploaded outside AppLoad's directory and moved in place
# once complete: AppLoad never scans a half-copied application, and the
# binary of a running backend is not written to.
ssh "$host" "rm -rf $staging && mkdir -p $staging $home && chmod 700 $home"
tar -C build/telltale --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
printf '{"server": "%s", "route": "%s", "dns": "%s"}\n' \
    "${TELLTALE_URL:-https://telltale.home.example}" "${TELLTALE_ROUTE:-auto}" "${TELLTALE_DNS:-192.0.2.202:53,100.64.1.53:53}" |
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
    echo "The app's backend is running (pid $running): close TelltaleDNS on the tablet before any UI restart." >&2
fi
if [ "${RM_RESTART:-}" = 1 ]; then
    # The UI is restarted only through rm-restart-ui (tools),
    # which keeps a restart from rebooting the tablet and unloading xovi.
    "${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
    echo "Tablet UI restarted."
else
    echo "AppLoad lists the application after the next UI restart (RM_RESTART=1)."
fi
