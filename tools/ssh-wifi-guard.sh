#!/bin/bash
# Runs on the tablet as ssh-wifi-guard.service. Opens SSH on the Wi-Fi
# interface while the tablet is associated with a network of the list, and
# closes it, with the sessions that came through it, everywhere else.
#
# The list holds one network name (SSID) per line, exactly as
# `wpa_cli -i wlan0 status` prints it.

list=/home/root/.config/ssh-wifi/networks
socket=ssh-wifi.socket

allowed() {
    local state ssid
    state="$(wpa_cli -i wlan0 status 2>/dev/null)" || return 1
    printf '%s\n' "$state" | grep -qx 'wpa_state=COMPLETED' || return 1
    ssid="$(printf '%s\n' "$state" | sed -n 's/^ssid=//p')"
    [ -n "$ssid" ] && [ -f "$list" ] && grep -Fxq -- "$ssid" "$list"
}

while true; do
    if allowed; then
        if ! systemctl is-active -q "$socket"; then
            systemctl start "$socket" && echo "SSH over Wi-Fi opened"
        fi
    elif systemctl is-active -q "$socket"; then
        systemctl stop "$socket"
        systemctl stop 'ssh-wifi@*.service'
        echo "SSH over Wi-Fi closed"
    fi
    sleep 10
done
