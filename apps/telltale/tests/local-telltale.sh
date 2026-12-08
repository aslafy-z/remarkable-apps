#!/usr/bin/env bash
# Starts a throwaway TelltaleDNS node on this PC, shaped like the lab's (one
# group per site, a few named devices), sends it traffic from several
# loopback addresses, and writes an API token with the write scope. Writes
# from the app's tests land here, never on the lab.
#
#   tests/local-telltale.sh <telltale binary> <work dir>
#
# Prints the API address. The node keeps running; its PID is in
# <work dir>/pid. Needs curl, dig and python3.
set -euo pipefail

bin="$(realpath "${1:?usage: local-telltale.sh <telltale binary> <work dir>}")"
dir="$(realpath -m "${2:?usage: local-telltale.sh <telltale binary> <work dir>}")"
api="http://127.0.0.1:26853"
dns_port=25853

if [ -f "$dir/pid" ] && kill -0 "$(cat "$dir/pid")" 2>/dev/null; then
    kill "$(cat "$dir/pid")"
    sleep 0.5
fi
rm -rf "$dir"
mkdir -p "$dir"

cat > "$dir/telltale.toml" <<EOF
[node]
data_dir = "$dir/data"
[[listen]]
proto = "udp"
addr = "127.0.0.1:$dns_port"
[api]
listen = "127.0.0.1:26853"
[telemetry.metrics]
listen = "127.0.0.1:27853"
[telemetry.qlog]
flush_interval_secs = 1

[[group]]
name = "north"
networks = ["127.0.1.0/24"]
[[group]]
name = "east"
networks = ["127.0.2.0/24"]
[[group]]
name = "south"
networks = ["127.0.3.0/24"]
[[group]]
name = "vpn"
networks = ["127.0.4.0/24"]

[[client]]
name = "Living room TV"
match = ["127.0.1.10"]
[[client]]
name = "Alex laptop"
match = ["127.0.4.20"]

[[list]]
name = "ads"
rules = ["ads.lab.test", "doubleclick.lab.test", "tracker.lab.test", "telemetry.tv.lab.test"]
[[list]]
name = "smart-tv"
rules = ["lgtvsdp.lab.test", "smartclip.lab.test"]
EOF
for n in www nas git media cloud mail photos news; do
    printf '[[record]]\nname = "%s.lab.test"\ntype = "A"\nvalue = "10.0.0.%d"\n' "$n" $((RANDOM % 200 + 2)) >> "$dir/telltale.toml"
done

"$bin" run -c "$dir/telltale.toml" > "$dir/node.log" 2>&1 &
echo $! > "$dir/pid"
for _ in $(seq 150); do curl -s -o /dev/null "$api/api/v1/auth/status" && break; sleep 0.1; done

field() { python3 -c "import sys,json; d=json.load(sys.stdin); print($1)"; }
st=$(cat "$dir/data/setup-token")
csrf=$(curl -sf -c "$dir/jar" -H 'content-type: application/json' \
    -d "{\"setupToken\":\"$st\",\"username\":\"alex\",\"password\":\"local-test-pass-1\"}" \
    "$api/api/v1/auth/setup" | field 'd["csrfToken"]')
curl -sf -b "$dir/jar" -H "x-csrf-token: $csrf" -H 'content-type: application/json' \
    -d '{"name":"reMarkable","scope":"write"}' "$api/api/v1/tokens" | field 'd["token"]' > "$dir/token"
chmod 600 "$dir/token"

# Traffic: each loopback address plays a device of a site.
names=(www nas git media cloud mail photos news ads doubleclick tracker lgtvsdp smartclip telemetry.tv)
sources=(127.0.1.10 127.0.1.11 127.0.2.5 127.0.2.6 127.0.3.7 127.0.4.20 127.0.4.21)
for round in $(seq 6); do
    for src in "${sources[@]}"; do
        for i in $(seq $((RANDOM % 6 + 3))); do
            name="${names[$((RANDOM % ${#names[@]}))]}"
            dig +tries=1 +time=1 -b "$src" -p "$dns_port" @127.0.0.1 "$name.lab.test" > /dev/null || true
        done
    done
done
sleep 2
echo "$api"
