#!/usr/bin/env bash
# Copies an application directory from build/ to the tablet. It only copies
# files: a running companion is never stopped and the tablet UI is never
# restarted (killing an AppLoad backend while its window is open crashes
# xochitl).
#   RM_APP          directory under build/ and AppLoad application name,
#                   default streamline (a variant: streamline-ledger)
#   RM_HOST         SSH destination, default the tablet's USB address
#   STREAMLINE_URL  server address offered on the pairing page (optional)
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
name="${RM_APP:-streamline}"
app="/home/root/xovi/exthome/appload/$name"
staging="/home/root/.$name.staging"
home=/home/root/.config/streamline-rm

ssh "$host" "rm -rf $staging && mkdir -p $staging $home && chmod 700 $home"
tar -C "build/$name" --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"
if [ -n "${STREAMLINE_URL:-}" ]; then
    printf '{"server": "%s"}\n' "$STREAMLINE_URL" | ssh "$host" "cat > $home/config.json"
fi

# The new tree is moved in place once complete, so AppLoad never scans a
# half-copied application. A running companion keeps its old binary until
# it exits (Close, or by itself once no window is open).
ssh "$host" "
    set -e
    rm -rf $app.old
    if [ -d $app ]; then mv $app $app.old; fi
    mv $staging $app
    rm -rf $app.old
"
echo "Installed in $app."
if ssh "$host" "for p in \$(pidof entry); do readlink /proc/\$p/exe; done" | grep -q "^$app"; then
    echo "The previous companion still runs; the new one starts once it has exited."
fi
echo "The new build loads at the next UI restart (rm-restart-ui --wait); never use AppLoad's Reload button."
