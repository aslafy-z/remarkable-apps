#!/bin/sh
# Builds, copies the app to the tablet's AppLoad folder and restarts the
# tablet UI so AppLoad lists it. Restarting closes any app open on the tablet.
# Usage: scripts/deploy.sh [host]   (default: 10.11.99.1, the USB address)
set -eu
host="${1:-10.11.99.1}"
dest=/home/root/xovi/exthome/appload/flipper
cd "$(dirname "$0")/.."
scripts/build.sh
ssh "root@$host" "mkdir -p $dest"
scp -q output/manifest.json output/icon.png output/resources.rcc "root@$host:$dest/"
# The UI is restarted only through rm-restart-ui (tools),
# which keeps a restart from rebooting the tablet and unloading xovi.
"${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}/rm-restart-ui}" --wait "$host"
echo "Deployed to $host:$dest"
