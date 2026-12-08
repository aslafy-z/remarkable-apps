#!/bin/sh
# Restarts the reMarkable UI (xochitl) without making the tablet reboot.
# Runs on the tablet; rm-restart-ui streams it there over SSH.
#
# Two ways a UI restart reboots the tablet, and xovi with AppLoad is then
# gone until a triple press on the power button:
#   - xochitl.service allows 4 starts per 10 minutes; the next start fails
#     and OnFailure=remarkable-fail.service reboots;
#   - on 2026-12-02 xochitl exited with status 1 while stopping with two
#     AppLoad backends connected, and at 05:41 it crashed when backends of
#     open apps were killed (AppLoad wrote to their dead sockets); both took
#     the same OnFailure path.
# So: one restart at a time (lock), none within MIN_AGE seconds of the last
# start, none while an AppLoad backend runs (they outlive their app), and nothing
# while xovi is not loaded (a restart would not bring it back).
#
# Usage: restart-ui.sh [--wait]
#   --wait  wait for the lock and the minimum age instead of giving up
# Exit status: 0 restarted, 2 xovi not loaded, 3 another restart running,
# 4 last start too recent, 5 the UI did not come back with xovi,
# 6 another agent holds the screen lock (see screen-lock.sh); the caller's
# own lock, named by RM_LOCK_OWNER, does not count.
# 7 AppLoad backends are running (rm-restart-ui --reboot handles it).
set -u

MIN_AGE=200
LOCK=/tmp/rm-restart-ui.lock
wait=0
[ "${1:-}" = --wait ] && wait=1

exec 9>"$LOCK"
if [ "$wait" = 1 ]; then
    # BusyBox flock has no -w: poll -n for up to 15 min.
    tries=0
    until flock -n 9; do
        tries=$((tries + 1))
        [ "$tries" -ge 180 ] && { echo "Another UI restart held the lock for 15 min." >&2; exit 3; }
        sleep 5
    done
else
    flock -n 9 || { echo "Another UI restart is running." >&2; exit 3; }
fi

# Someone driving the screen (rm-lock) must not see the UI restart under
# them; an expired lock does not count.
screen_holder() {
    [ -f /tmp/rm-screen.lock ] || return 0
    read -r holder exp < /tmp/rm-screen.lock
    [ "$exp" -gt "$(date +%s)" ] && [ "$holder" != "${RM_LOCK_OWNER:-}" ] && echo "$holder"
    return 0
}
tries=0
while h=$(screen_holder) && [ -n "$h" ]; do
    if [ "$wait" = 0 ]; then
        echo "$h holds the screen lock; retry later or pass --wait." >&2
        exit 6
    fi
    tries=$((tries + 1))
    [ "$tries" -ge 180 ] && { echo "$h held the screen lock for 15 min." >&2; exit 6; }
    sleep 5
done

xovi_loaded() {
    mount | grep -q xochitl.service.d
}

if ! xovi_loaded; then
    echo "xovi is not loaded (stock UI). Triple-press the power button first." >&2
    exit 2
fi

ui_age() {
    set -- $(systemctl show xochitl -p ActiveEnterTimestampMonotonic)
    started=${1#*=}
    awk -v t="$started" '{ print int($1 - t / 1000000) }' /proc/uptime
}

age=$(ui_age)
while [ "$age" -lt "$MIN_AGE" ]; do
    if [ "$wait" = 0 ]; then
        echo "The UI started ${age}s ago; retry in $((MIN_AGE - age))s or pass --wait." >&2
        exit 4
    fi
    echo "The UI started ${age}s ago; waiting $((MIN_AGE - age))s."
    sleep $((MIN_AGE - age))
    age=$(ui_age)
done

# AppLoad backends are all called "entry"; their binary path tells them
# apart from other programs.
backends() {
    for pid in $(pidof entry); do
        case "$(readlink /proc/$pid/exe)" in
        /home/root/xovi/*appload/*) echo "$pid" ;;
        esac
    done
}

backend_apps() {
    for pid in $(backends); do
        readlink /proc/$pid/exe | sed 's#.*/appload/\([^/]*\)/.*#\1#'
    done | sort -u | tr '\n' ' '
}

# AppLoad backends keep running after their app is closed, and killing one
# makes AppLoad write to a dead socket and xochitl crash ("We crashed", exit
# 1, then remarkable-fail reboots and drops xovi); stopping xochitl with
# backends connected did the same. With any backend alive, give up: the
# caller can pass --reboot to rm-restart-ui, which reboots the tablet and
# starts xovi again.
if [ -n "$(backends)" ]; then
    echo "AppLoad backends running: $(backend_apps); a UI restart could crash xochitl. Use rm-restart-ui --reboot." >&2
    exit 7
fi

since=$(date +%s)
systemctl restart xochitl

for _ in $(seq 1 30); do
    systemctl is-active -q xochitl && break
    sleep 1
done
if ! systemctl is-active -q xochitl || ! xovi_loaded; then
    echo "The UI did not come back with xovi; check journalctl -u xochitl." >&2
    exit 5
fi
# AppLoad scans its applications a few seconds after the UI is up.
apps=0
for _ in $(seq 1 20); do
    apps=$(journalctl -u xochitl --since "@$since" --no-pager -o cat 2>/dev/null | grep -c "Loaded app root")
    [ "$apps" -gt 0 ] && break
    sleep 1
done
echo "UI restarted; AppLoad loaded $apps apps."
