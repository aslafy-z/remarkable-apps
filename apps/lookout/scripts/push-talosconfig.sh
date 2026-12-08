#!/usr/bin/env bash
# Signs a talosconfig for the tablet locally, with the Talos OS CA of the
# lab's secrets bundle, and copies it to the tablet. Nothing is sent to the
# cluster. Usage: push-talosconfig.sh [role]
#
# The role defaults to os:reader; os:operator is needed only for reboot and
# upgrade. os:admin is refused. TALOS_SECRETS points at the decrypted
# bundle, TALOS_ENDPOINT at the address the tablet dials.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
role="${1:-os:reader}"
secrets="${TALOS_SECRETS:?set TALOS_SECRETS to your decrypted Talos secrets.yaml}"
endpoint="${TALOS_ENDPOINT:?set TALOS_ENDPOINT to the address the tablet dials}"
dest=/home/root/.config/lookout/talosconfig

if [ ! -f "$secrets" ]; then
    echo "No secrets bundle at $secrets (decrypt your Talos secrets bundle first)." >&2
    exit 1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
umask 077
(cd backend && go run ./cmd/talosconfig -secrets "$secrets" -endpoint "$endpoint" -role "$role" -out "$tmp/talosconfig")
ssh "$host" "umask 077 && mkdir -p ${dest%/*} && cat > $dest.new && mv $dest.new $dest" < "$tmp/talosconfig"
echo "Copied a $role talosconfig to $host:$dest."
