---
title: "reMarkable 2: SSH over Wi-Fi on listed networks only"
category: skills
tags:
  - topic/remarkable
  - topic/linux
  - topic/tooling
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T16:51:14Z
updated: 2026-12-02T16:51:14Z
summary: >-
  rm-ssh-wifi in tools: a guard service opens port 22 on wlan0 only while the tablet is on a network of a list, instead of the stock rm-ssh-over-wlan that opens it everywhere.
provenance:
  extracted: 0.9
  inferred: 0.1
base_confidence: 0.9
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
---

# reMarkable 2: SSH over Wi-Fi on listed networks only

The tablet of [[entities/remarkable-2-tablet]] answers SSH on USB only. It
pings on its Wi-Fi address but refuses port 22 there. alex asked for SSH
without the cable, "only on your network, or on a list of networks".

## What the firmware offers

- `dropbear-usb0.socket` and `dropbear-usb1.socket`: port 22 bound to the
  USB interfaces, `Accept=yes`, one `dropbear@.service` per connection.
- `dropbear-wlan.socket`: the same bound to `wlan0`, enabled, but with
  `ConditionPathExists=/home/root/.config/remarkable/rm_enable_ssh_wifi_marker`.
- `rm-ssh-over-wlan on|off` creates or removes that marker and restarts the
  socket. It is all or nothing: SSH is then open on every Wi-Fi network,
  with the root password shown in the tablet settings as the only barrier
  besides keys.
- No `iptables`, no `nft`, no `base64` on the device.

## What was installed

`tools/rm-ssh-wifi install|uninstall|status|add|remove|list`
(see the README there). It leaves the stock switch off and adds its own
units:

| File on the tablet | Role |
|---|---|
| `/etc/systemd/system/ssh-wifi.socket` | port 22 on `wlan0`, no install section |
| `/etc/systemd/system/ssh-wifi@.service` | dropbear per connection |
| `/etc/systemd/system/ssh-wifi-guard.service` | runs the guard, stops the socket when it stops |
| `/home/root/ssh-wifi/guard.sh` | every 10 s: listed network, then socket on, else off |
| `/home/root/.config/ssh-wifi/networks` | one network name per line |

The guard reads `wpa_cli -i wlan0 status` and needs `wpa_state=COMPLETED`
and an `ssid=` line found in the list. Leaving a listed network stops the
socket and `ssh-wifi@*.service`, so open sessions end too.

## Why not the stock marker

A guard that only toggled the marker would fail open: the marker lives in
`/home`, which survives a firmware update, while the guard lives in `/etc`,
which does not. After an update the stock socket would find the marker and
open SSH everywhere. Own units in `/etc` fail closed: an update removes
them all, and a reboot leaves the socket off until the guard sees a listed
network. ^[inferred]

## Checked on the device (2026-12-02)

- On a listed network: `ssh root@192.0.2.50` works with the USB
  key.
- Network removed from the list: connection refused 13 s later.
- Wi-Fi lost, then back: the guard closed, then reopened by itself.
- Reboot with USB unplugged: the guard reopened SSH by itself, and
  `RM_HOST=root@192.0.2.50 rm-restart-ui --wait --reboot` restarted xovi
  and the 20 apps over Wi-Fi alone. Deploy, `rm-tap` and `rm-screenshot`
  were used the same way.
- Not tested: a second, unlisted network; a firmware update.

## Using it

`RM_HOST=root@<wifi address>` makes the other tools
([[skills/remarkable-screenshot-and-tap-over-ssh]], deploy scripts) work
without the cable. The address comes from DHCP, and the tablet's Wi-Fi goes
away when it sleeps, so USB stays the reliable link.

The tablet also runs `tailscaled`; SSH through the tailnet would be another
route and was not tried here.

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-appload-backend-app]]
