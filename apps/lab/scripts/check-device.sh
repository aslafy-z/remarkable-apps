#!/usr/bin/env bash
# Visits every view of Lab on the tablet in one batch under the screen lock
# (rm-lock), one screenshot per step, then closes the app with its own Close
# button and releases the lock. Read the images afterwards, not in between.
#   check-device.sh peek [outdir]               take the lock, save 00-start.png, keep the lock
#   check-device.sh <icon x> <icon y> [outdir]  run the route (after reading 00-start.png)
#   check-device.sh abort                       release the lock without tapping
# The start screenshot is taken inside the lock: one taken before it may be
# stale, and the route would tap into whatever another agent or the user
# left on screen.
set -euo pipefail
T="${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}"
export RM_LOCK_OWNER=lab
case "${1:?usage: check-device.sh peek|abort|<icon x> <icon y> [outdir]}" in
peek)
    d="$(realpath -m "${2:-build/device}")"
    mkdir -p "$d"; rm -f "$d"/*.png
    "$T/rm-lock" take --wait
    "$T/rm-screenshot" "$d/00-start.png" >/dev/null
    echo "Lock held (expires in 300 s). Read $d/00-start.png, then run the route or abort."
    exit 0 ;;
abort)
    "$T/rm-lock" release
    exit 0 ;;
esac
x="$1"; y="${2:?icon y}"
d="$(realpath -m "${3:-build/device}")"
[ -f "$d/00-start.png" ] || { echo "run peek first" >&2; exit 1; }
s() { sleep "${2:-2.5}"; "$T/rm-screenshot" "$d/$1.png" >/dev/null; }

# Renews the lock taken by peek; refuses if another owner holds it.
"$T/rm-lock" take
trap '"$T/rm-lock" release' EXIT
"$T/rm-tap" "$x" "$y"; s 01-home 9
"$T/rm-tap" 1290 1394; s 02-alerts
"$T/rm-tap" 1290 1464; s 03-inbox
"$T/rm-tap" 1290 1534; s 04-monitors
"$T/rm-tap" 400 179; s 05-monitor-detail
"$T/rm-tap" 1290 1481; s 06-incidents
"$T/rm-tap" 400 179; s 07-incident-detail 4
"$T/rm-tap" 1290 1604; s 08-argocd
"$T/rm-tap" 400 179; s 09-argocd-detail
"$T/rm-tap" 1045 1737; s 10-resources
"$T/rm-tap" 250 700 850 700 12; s 11-swiped-back
"$T/rm-tap" 1290 1674; s 12-services 4
"$T/rm-tap" 1290 1744; s 13-setup 4
"$T/rm-tap" 1292 145; s 14-closed 3
ssh "${RM_HOST:-root@10.11.99.1}" 'for p in $(pidof entry); do readlink /proc/$p/exe; done' > "$d/backends.txt"
ls "$d"
