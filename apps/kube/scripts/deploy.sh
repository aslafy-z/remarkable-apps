#!/usr/bin/env bash
# Installs build/kube on the tablet. RM_HOST selects the SSH destination;
# the default is the tablet's USB address.
set -euo pipefail
cd "$(dirname "$0")/.."

host="${RM_HOST:-root@10.11.99.1}"
app=/home/root/xovi/exthome/appload/kube
staging=/home/root/.kube-appload.staging

# /home must keep 1.5 GB free once the new copy is in place.
need_kb=$(( $(du -sk build/kube | cut -f1) + 1536 * 1024 ))
free_kb="$(ssh "$host" "df -k /home | tail -n 1" | awk '{print $4}')"
if [ "${free_kb:-0}" -lt "$need_kb" ]; then
    echo "Not enough room on the tablet: ${free_kb:-?} kB free on /home, ${need_kb} kB needed." >&2
    exit 1
fi

ssh "$host" "rm -rf $staging && mkdir -p $staging"
tar -C build/kube --owner=0 --group=0 -cf - . | ssh "$host" "tar -C $staging -xf -"

built="$(sha256sum build/kube/backend/entry | cut -d' ' -f1)"
installed="$(ssh "$host" "sha256sum $app/backend/entry 2>/dev/null | cut -d' ' -f1" || true)"

if [ "$built" = "$installed" ]; then
    # Same backend: only the frontend files are replaced, each by a rename,
    # so an application that is open keeps running until it is reloaded.
    ssh "$host" "
        set -e
        for f in manifest.json icon.png resources.rcc; do
            mv $staging/\$f $app/\$f
        done
        rm -rf $staging
    "
    echo "Frontend updated in $app; the backend is unchanged and was left running."
else
    # The new tree is moved in place once complete: AppLoad never scans a
    # half-copied application. A running backend is never stopped (that
    # crashes xochitl): it keeps its old binary, already unlinked, and the
    # new one starts at the next UI restart or reboot.
    ssh "$host" "
        set -e
        rm -rf $app.old
        if [ -d $app ]; then mv $app $app.old; fi
        mv $staging $app
        rm -rf $app.old
    "
    echo "Installed in $app; a running Kube backend keeps the old build until the next UI restart or reboot."
fi
echo "On the tablet: the home grid's Refresh tile (or the next UI restart) loads the new frontend."
