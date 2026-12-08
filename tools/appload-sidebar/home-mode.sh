#!/usr/bin/env bash
# Selects what the reMarkable home screen shows for AppLoad applications.
#
#   ./home-mode.sh both    strip above the documents, grid on a tap on the logo
#   ./home-mode.sh strip   row of applications above the documents
#   ./home-mode.sh grid    full-size application grid, documents one tap away
#   ./home-mode.sh off     stock home screen
#
# Everything installed lives under /home/root/xovi/exthome. After a restart of
# the UI the journal is checked, and the stock home screen is restored when
# the patched navigator or Home.qml reports an error.
set -euo pipefail

HOST="${REMARKABLE_HOST:-root@10.11.99.1}"
SSH=(ssh -o BatchMode=yes -o ConnectTimeout=5 "$HOST")
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PATCH_DIR=/home/root/xovi/exthome/qt-resource-rebuilder
HOME_DIR=/home/root/xovi/exthome/appload-home
UNIT_DIR=/etc/systemd/system
# Backend binary of remarkable-tailscale; its `cli home` command writes the
# state shown by TailscaleBadge.qml. Without it the badge stays hidden.
TAILSCALE_ENTRY="${TAILSCALE_ENTRY:-$HOME/apps/tailscale/build/tailscale/backend/entry}"

# Logged by the stock UI at every start with these extensions, patch or not.
KNOWN_NOISE="Cannot read property 'visible' of undefined"

usage() {
    sed -n '2,7p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
    exit 2
}

# Restarts the UI and prints the journal lines written since then.
restart_ui() {
    local since
    since=$("${SSH[@]}" date +%s)
    "${RM_RESTART_UI:-${RM_TOOLS:-$(cd "$(dirname "$0")/../.." && pwd)/tools}/rm-restart-ui}" --wait "$HOST"
    "${SSH[@]}" "sleep 15; systemctl is-active xochitl; journalctl -u xochitl --since @$since --no-pager -o cat --full"
}

remove() {
    "${SSH[@]}" "systemctl disable --now tailscale-home-status.timer 2>/dev/null; \
        rm -f $UNIT_DIR/tailscale-home-status.service $UNIT_DIR/tailscale-home-status.timer; \
        systemctl daemon-reload; rm -rf /run/appload-home; \
        rm -f $PATCH_DIR/appload-home.qmd && rm -rf $HOME_DIR"
}

# Tailscale indicator at the end of the strip: a timer writes its state file
# once a minute, nothing stays running in between.
install_tailscale_status() {
    if [[ ! -x "$TAILSCALE_ENTRY" ]]; then
        echo "No $TAILSCALE_ENTRY (mise run build in remarkable-tailscale): Tailscale badge left hidden." >&2
        return
    fi
    scp -q -o BatchMode=yes "$TAILSCALE_ENTRY" "$HOST:$HOME_DIR/tailscale-status.new"
    scp -q -o BatchMode=yes "$HERE/tailscale-home-status.service" "$HERE/tailscale-home-status.timer" "$HOST:$UNIT_DIR/"
    "${SSH[@]}" "mv $HOME_DIR/tailscale-status.new $HOME_DIR/tailscale-status && \
        systemctl daemon-reload && systemctl enable --now tailscale-home-status.timer && \
        systemctl start tailscale-home-status.service"
}

install() {
    local view="$1"
    "${SSH[@]}" "mkdir -p $HOME_DIR"
    # HomeBoth.qml uses the two other views as types from its own directory.
    scp -q -o BatchMode=yes "$HERE/HomeStrip.qml" "$HERE/HomeGrid.qml" "$HERE/TailscaleBadge.qml" "$HOST:$HOME_DIR/"
    scp -q -o BatchMode=yes "$HERE/$view" "$HOST:$HOME_DIR/Home.qml"
    scp -q -o BatchMode=yes "$HERE/appload-home.qmd" "$HOST:$PATCH_DIR/appload-home.qmd"
    install_tailscale_status

    local log
    log="$(restart_ui)" || true

    local problems=""
    if [[ "$(head -n 1 <<<"$log")" != "active" ]]; then
        problems="xochitl is not active after the restart"
    elif ! grep -q "Processing file /qml/device/view/navigator/Navigator.qml" <<<"$log"; then
        problems="the patch was not applied to Navigator.qml"
    else
        problems="$(grep -E "Navigator\.qml:[0-9]+|appload-home/(Home[A-Za-z]*|TailscaleBadge)\.qml|\[appload-home\]" <<<"$log" \
            | grep -v -F "$KNOWN_NOISE" || true)"
    fi

    if [[ -n "$problems" ]]; then
        echo "Problem after installing $view, restoring the stock home screen:" >&2
        echo "$problems" >&2
        remove
        restart_ui >/dev/null || true
        echo "Stock home screen restored." >&2
        exit 1
    fi
    echo "Installed $view. Remove it with: $0 off"
}

case "${1:-}" in
    both) install HomeBoth.qml ;;
    strip) install HomeStrip.qml ;;
    grid) install HomeGrid.qml ;;
    off)
        remove
        restart_ui >/dev/null
        echo "Stock home screen restored."
        ;;
    *) usage ;;
esac
