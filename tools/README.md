# reMarkable tools

## rm-restart-ui

Restarts the tablet UI (xochitl) without rebooting the tablet. Every
deploy script of the AppLoad apps in `apps/` calls it instead of
`systemctl restart xochitl`.

```sh
tools/rm-restart-ui              # give up if not allowed now
tools/rm-restart-ui --wait       # wait until allowed
tools/rm-restart-ui --wait --reboot  # reboot if backends run
tools/rm-restart-ui 192.0.2.20  # another address
```

A failed start or stop of xochitl triggers `remarkable-fail.service`,
which reboots the tablet; xovi and AppLoad are then gone until a triple
press on the power button. Three causes were seen on 2026-12-02: a fifth
start within 10 minutes (start limit), a stop that exited with status 1
while two AppLoad backends were connected, and killing the backends of open
apps (AppLoad wrote to their dead sockets and xochitl crashed). The script, run on the tablet
over SSH:

1. takes a lock (`/tmp/rm-restart-ui.lock`), so two sessions never restart
   at the same time;
2. refuses while xovi is not loaded, since a restart cannot bring it back;
3. waits (or refuses) until the UI has run for 200 s;
4. refuses (exit 7) while any AppLoad backend runs (they keep running
   after their app is closed) and never kills one; with `--reboot` the
   wrapper then reboots the tablet and runs `/home/root/xovi/start` over
   SSH; otherwise it restarts the UI;
5. checks that the UI came back with xovi and counts the apps AppLoad
   loaded.

Exit status: 0 restarted, 2 xovi not loaded, 3 another restart running,
4 too soon after the last start, 5 the UI did not come back with xovi,
6 another agent holds the screen lock (see `rm-lock`; with `--wait` it
waits up to 15 min), 7 AppLoad backends are running (pass `--reboot`). Set `RM_LOCK_OWNER` to your own lock name so your
own lock does not block your deploy.

`RM_HOST` sets the default destination (`root@10.11.99.1`); deploy scripts
may point `RM_RESTART_UI` at another copy.

## rm-screenshot

Saves what the tablet screen shows as a PNG (1404 x 1872), nothing to
install on the tablet. Use it to check a deployed app on the real device
instead of asking for a photo.

```sh
tools/rm-screenshot /tmp/screen.png
```

It reads the frame xochitl draws from `/proc/<pid>/mem`: a 1404 x 1872
ARGB32 image in an anonymous mapping whose address changes at every
xochitl start, so the script finds it each run (right size, first after
the `/dev/fb0` mapping, alpha bytes at 0xff; `RM_FB_ADDR` overrides).
AppLoad QML apps show up in it. qtfb apps draw into `/dev/shm/qtfb_<id>`
instead. Needs Python with Pillow on the computer.

## rm-tap

Sends a finger tap or swipe to the touchscreen, in the same pixel
coordinates as `rm-screenshot` (portrait, origin top left).

```sh
tools/rm-tap 1305 1136               # tap
tools/rm-tap 1000 900 200 900        # swipe left
```

It needs the screen lock (`rm-lock` below) and renews it on each tap.

It writes multitouch events to `/dev/input/event2` (`pt_mt`), whose Y
axis is mirrored relative to the screen and X is not (checked on
2026-12-02 by tapping buttons and reading the result back with
`rm-screenshot`). Other sessions may be using the tablet at the same time:
take a screenshot before tapping, a deploy can restart the UI under you.

## rm-lock

One agent drives the screen at a time. The lock lives on the tablet
(`/tmp/rm-screen.lock`, gone on reboot), so it works across sessions and
computers.

```sh
export RM_LOCK_OWNER=agenda          # name it after your app or session
tools/rm-lock take --wait   # exit 3 without --wait if held
tools/rm-tap ...            # each tap renews the lock
tools/rm-lock release
tools/rm-lock status        # "free" or "holder seconds"
```

The lock expires after `RM_LOCK_TTL` seconds (default 300) without a tap,
so a crashed agent does not block the others for long. `rm-tap` refuses
without it, and `rm-restart-ui` (so every deploy) refuses with exit 6
while someone else holds it. `rm-screenshot` needs no lock. The user can
take it too, e.g. `RM_LOCK_OWNER=me RM_LOCK_TTL=3600 rm-lock take`, to keep
agents off the tablet while using it.

Loop for checking an app: take the lock, open it with `rm-tap` on its
home icon, tap through the views, `rm-screenshot` after each step, close
it with its close button, release the lock.

## rm-keepawake

Keeps the tablet awake while agents work on it. With `LightSleepEnabled`
the tablet drops its USB network after some idle minutes (seen twice on
2026-12-02). A loop on the tablet sends a pen hover in the top left corner
(proximity in and out, no touch, nothing drawn) every 45 s until a
deadline; a reboot also ends it.

```sh
tools/rm-keepawake 120    # start or extend, minutes
tools/rm-keepawake status
tools/rm-keepawake stop
```

Whether a pen hover resets xochitl's light-sleep timer is not verified yet.

## rm-ssh-wifi

SSH to the tablet over Wi-Fi, only on listed networks. Out of the box SSH
answers on USB only, and the stock `rm-ssh-over-wlan on` opens it on every
Wi-Fi network the tablet joins.

```sh
tools/rm-ssh-wifi install          # over USB, once
tools/rm-ssh-wifi add "My network" # name as wpa_cli prints it
tools/rm-ssh-wifi remove "My network"
tools/rm-ssh-wifi list
tools/rm-ssh-wifi status           # guard, port, network, address
tools/rm-ssh-wifi uninstall
```

`install` writes three units to `/etc/systemd/system` (`ssh-wifi.socket`,
`ssh-wifi@.service`, `ssh-wifi-guard.service`) and `guard.sh` to
`/home/root/ssh-wifi`. Every 10 seconds the guard reads the network name
from `wpa_cli -i wlan0 status`: on a network of
`/home/root/.config/ssh-wifi/networks` it starts the socket (port 22 bound
to `wlan0`), anywhere else it stops the socket and the sessions that came
through it. The stock switch and its marker file are not used.

Nothing opens without the guard: the socket has no install section, so
after a reboot it stays closed until the guard sees a listed network, and
a firmware update, which replaces `/etc`, leaves SSH over Wi-Fi closed until
the next `install`. The tablet has no `base64`, so network names are sent
on standard input.

Checked on 2026-12-02: SSH over Wi-Fi answered on the listed network and
was refused within 13 seconds of removing the network from the list.
A network is trusted by its name only; a WPA network still needs its key
before the tablet associates with it.

Then reach the tablet with `RM_HOST=root@<address> ...` in the other tools.
The Wi-Fi address comes from DHCP and the tablet's Wi-Fi drops while it
sleeps.
