#!/bin/sh
# Build the app, copy it to the tablet's AppLoad folder and restart the tablet UI so AppLoad lists it.
# Usage: ./deploy.sh [host]   (default host: 10.11.99.1, the USB address)
set -eu
host="${1:-10.11.99.1}"
dest=/home/root/xovi/exthome/appload/fost-paris
cd "$(dirname "$0")"
./build.sh
ssh "root@$host" "mkdir -p $dest"
scp -q output/manifest.json output/icon.png output/resources.rcc "root@$host:$dest/"
# The UI is restarted only through rm-restart-ui (tools),
# which keeps a restart from rebooting the tablet and unloading xovi.
"${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
echo "Deployed to $host:$dest"
