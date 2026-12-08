#!/usr/bin/env bash
# Prints every view as the companion on the tablet sees it. Read only: the
# cli mode never acknowledges or closes anything.
set -euo pipefail
host="${RM_HOST:-root@10.11.99.1}"
entry=/home/root/xovi/exthome/appload/lab/backend/entry
ssh "$host" "
    $entry cli home
    for v in 'alerts open' 'alerts oncall' 'ntfy all' 'status monitors' 'argocd problems' 'services all' setup; do
        echo
        echo \"### \$v\"
        $entry cli \$v | tail -n 12
    done
"
