#!/bin/sh
# Screen lock for agents driving the reMarkable: one holder at a time.
# Runs on the tablet; rm-lock and rm-tap stream it there over SSH.
#
# Usage: screen-lock.sh take|renew|release|status OWNER [TTL]
#   take     take the lock if free, expired or already ours (exit 3 if held)
#   renew    extend our lock (exit 3 if we do not hold it)
#   release  drop our lock (no-op if we do not hold it)
#   status   print "free" or "HOLDER SECONDS_LEFT"
# The lock is /tmp/rm-screen.lock ("owner expiry_epoch"), so a reboot
# frees it. A lock left by a crashed agent expires after TTL seconds.
set -u

LOCK=/tmp/rm-screen.lock
cmd="$1"
me="${2:-}"
ttl="${3:-300}"

exec 8>/tmp/rm-screen.mutex
flock 8

now=$(date +%s)
holder=""
exp=0
[ -f "$LOCK" ] && read -r holder exp < "$LOCK"
if [ -n "$holder" ] && [ "$exp" -le "$now" ]; then
    holder=""
fi

case "$cmd" in
take)
    if [ -n "$holder" ] && [ "$holder" != "$me" ]; then
        echo "Screen held by $holder for $((exp - now))s more." >&2
        exit 3
    fi
    echo "$me $((now + ttl))" > "$LOCK"
    ;;
renew)
    if [ "$holder" != "$me" ]; then
        echo "Screen not held by $me (holder: ${holder:-nobody}); run rm-lock take." >&2
        exit 3
    fi
    echo "$me $((now + ttl))" > "$LOCK"
    ;;
release)
    [ "$holder" = "$me" ] && rm -f "$LOCK"
    ;;
status)
    if [ -n "$holder" ]; then echo "$holder $((exp - now))"; else echo free; fi
    ;;
*)
    echo "usage: screen-lock.sh take|renew|release|status OWNER [TTL]" >&2
    exit 2
    ;;
esac
