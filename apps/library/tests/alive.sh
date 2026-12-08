#!/usr/bin/env bash
# Runs the real companion against a fake AppLoad socket that closes at once,
# with no socket, and against a taken port; it must still be alive each time.
set -u
bin="$1"; work="$(mktemp -d)"; sock="$work/library.sock"
python3 -I - "$sock" <<'PY' &
import socket, sys
s = socket.socket(socket.AF_UNIX, socket.SOCK_SEQPACKET)
s.bind(sys.argv[1]); s.listen(1)
c, _ = s.accept(); c.close()
import time; time.sleep(15)
PY
fake=$!
sleep 0.5
LIBRARY_RM_HOME="$work/h" LIBRARY_RM_INBOX="$work/i" LIBRARY_RM_COVERS="$work/c" LIBRARY_RM_PORT=18977 "$bin" "$sock" > "$work/log1" 2>&1 &
pid=$!
sleep 5
kill -0 $pid 2>/dev/null && echo "case socket closed: alive" || { echo "case socket closed: EXITED"; cat "$work/log1"; }
kill $pid 2>/dev/null
# No AppLoad socket at all.
LIBRARY_RM_HOME="$work/h" LIBRARY_RM_INBOX="$work/i" LIBRARY_RM_COVERS="$work/c" LIBRARY_RM_PORT=18979 "$bin" "$work/missing.sock" > "$work/log3" 2>&1 &
pid=$!
sleep 8
kill -0 $pid 2>/dev/null && echo "case socket missing: alive" || { echo "case socket missing: EXITED"; cat "$work/log3"; }
kill $pid 2>/dev/null
# Port taken by something that never answers /local/quit.
python3 -I -c 'import socket,time; s=socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); s.bind(("0.0.0.0",18978)); s.listen(1); time.sleep(15)' &
holder=$!
sleep 0.5
LIBRARY_RM_HOME="$work/h" LIBRARY_RM_INBOX="$work/i" LIBRARY_RM_COVERS="$work/c" LIBRARY_RM_PORT=18978 "$bin" serve > "$work/log2" 2>&1 &
pid=$!
sleep 8
kill -0 $pid 2>/dev/null && echo "case port taken: alive" || { echo "case port taken: EXITED"; cat "$work/log2"; }

kill $pid $holder $fake 2>/dev/null
