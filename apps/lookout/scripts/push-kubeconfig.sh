#!/usr/bin/env bash
# Copies a kubeconfig to the tablet, where the app reads it on its next
# request. Usage: push-kubeconfig.sh [file]
#
# The file defaults to $KUBECONFIG, then ~/.kube/config. Certificates and
# keys it references by path are embedded, so the copy stands alone.
# RM_HOST selects the SSH destination; the default is the tablet's USB
# address.
set -euo pipefail

host="${RM_HOST:-root@10.11.99.1}"
source="${1:-${KUBECONFIG:-$HOME/.kube/config}}"
dest=/home/root/.kube/config

if [ ! -f "$source" ]; then
    echo "No kubeconfig at $source." >&2
    exit 1
fi

flat="$(mktemp)"
trap 'rm -f "$flat"' EXIT
kubectl --kubeconfig "$source" config view --flatten > "$flat"

# The tablet has no cloud CLI: a user that authenticates through an exec
# plugin or an auth provider cannot log in from there.
if grep -qE '^\s+(exec|auth-provider):' "$flat"; then
    echo "Warning: $source has users that authenticate through an external" >&2
    echo "command. Their contexts will not work on the tablet." >&2
fi

ssh "$host" "umask 077 && mkdir -p ${dest%/*} && cat > $dest.new && mv $dest.new $dest" < "$flat"
echo "Copied $source to $host:$dest, with the contexts:"
kubectl --kubeconfig "$flat" config get-contexts -o name | sed 's/^/  /'
