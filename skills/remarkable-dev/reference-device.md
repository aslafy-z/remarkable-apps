# The device: reMarkable 2 with xovi + AppLoad

## Read the device first

Before writing code, read the real versions over SSH (read-only):

```sh
ssh root@10.11.99.1 'cat /etc/version; grep IMG_VERSION /usr/share/remarkable/update.conf 2>/dev/null;
  ls /usr/lib/libQt6Core.so.*; ls /home/root/xovi/extensions.d;
  ls -l /home/root/xovi/extensions.d/appload.so; ls /usr/lib/qml /usr/share/fonts/ttf;
  cat /proc/sys/net/core/wmem_default; df -h / /home'
```

Then read AppLoad's sources **at the tag you run**, not `master`:
`src/management.cpp` (socket loop), `src/library.cpp` (manifest, backend
start), `resources/qml/window.qml` (how an app is hosted), and the reference
Rust client in `backends/`. The record size cap, the startup race and the
threading behaviour are in the code, not the README.

## Hardware and system (as measured)

| Item | Value |
|---|---|
| CPU / RAM | 2 x ARMv7 (Cortex-A7), 1 GB, about 820 MB free with the UI up |
| Screen | 1404 x 1872 px, 226 dpi, grayscale e-ink, portrait |
| `/` | 256 MB, nearly full: never install there |
| `/home` | about 6.5 GB: everything custom lives under `/home/root` |
| Shell | BusyBox: `head -n 3` not `head -3`; no `ip -br`; `flock` has no `-w` |
| Present | `bash`, `wget`, `rsync`, `scp`, `tar`, `nc`, `journalctl`, `systemctl` |
| Absent | `python3`, `curl`, `git`, `strace`, `gdb`, `base64` |
| SSH | dropbear, USB only by default (`10.11.99.1`) |

No Python on the tablet: device-side logic is QML/JavaScript or a static
armv7 binary (Go cross-compiles with no toolchain).

The USB network drops when the tablet suspends (`IdleSuspendDelay`, about
5 min). Wake it before blaming SSH.

`/home/root/.config/remarkable/xochitl.conf` holds the device password:
never print it in a shared log or an agent transcript.

## Qt 6.8.2 on the device

Available: QtQuick, Controls (not needed), Layouts, Shapes (but see below),
`Qt.labs.settings`, `Qt.labs.folderlistmodel`, `QtQml.WorkerScript`,
`XmlListModel`, `QtWebSockets`, `QtNetwork`, Svg, `Canvas`.

Not shipped: `QtQuick.LocalStorage` (no SQLite from QML), `QtMultimedia`,
`QtWebEngine`.

Image plugins: gif, ico, jpeg, svg, plus built-in PNG. No WebP: convert in
a backend.

## Fonts

Noto Sans, Noto Sans UI, Noto Serif (regular, bold, italic), Noto Mono,
EB Garamond. No symbol or emoji font. Noto Sans has `‹ › « » ← → ↑ ↓ ×`
but no check mark; Noto Mono has no arrows. Draw shapes with `Canvas` or
use words.

For PC renders that measure text like the device, copy the fonts once:
`scp 'root@10.11.99.1:/usr/share/fonts/ttf/noto/NotoSans-*.ttf' build/fonts/`
and point a `FONTCONFIG_FILE` at them (the scaffold does it).

## xovi layout

```
/home/root/xovi/
  xovi.so                      loader, injected with LD_PRELOAD
  start                        (re)starts xochitl with xovi
  extensions.d/                appload.so, qt-resource-rebuilder.so, ...
  exthome/appload/<app>/       your apps
  exthome/qt-resource-rebuilder/  *.qmd patches of the stock QML
```

`start` mounts a tmpfs drop-in on `/etc/systemd/system/xochitl.service.d`
with `LD_PRELOAD=/home/root/xovi/xovi.so`, so:

- `systemctl restart xochitl` keeps xovi; a **reboot drops it** until a
  triple press on power or `ssh root@10.11.99.1 /home/root/xovi/start`.
- Check xovi is loaded: `mount | grep -q xochitl.service.d`, or
  `tr '\0' '\n' < /proc/$(pidof xochitl)/environ | grep LD_PRELOAD`.

`qt-resource-rebuilder` also sets `QML_XHR_ALLOW_FILE_READ=1` and
`QML_XHR_ALLOW_FILE_WRITE=1` for the UI, so QML can read and write local
files with `XMLHttpRequest`.

## Why the UI reboots and how to avoid it

`xochitl.service` has a start limit (4 starts per 10 minutes) and
`OnFailure=remarkable-fail.service`, which reboots. Seen causes:

1. A fifth start within 10 minutes.
2. Stopping `xochitl` while AppLoad backends were connected (exit 1).
3. Killing a backend of an open app: AppLoad writes to the dead socket and
   `xochitl` crashes.
4. A backend exiting on its own, or `terminate()` called on close.

`rm-restart-ui` takes a lock, refuses unless xovi is loaded, waits until
the UI has run 200 s, refuses while any AppLoad backend runs (exit 7; pass
`--reboot` to reboot and bring xovi back over SSH instead), refuses while
someone holds the screen lock, then checks the UI came back with xovi and
counts the apps AppLoad loaded.

When a UI patch crashes `xochitl`, it cannot loop forever: after four tries
the tablet reboots to the stock UI. A patch that only breaks QML does not
crash: remove the `.qmd` over SSH and restart.

## Two kinds of apps

- **Native QML** (`manifest.json`): runs in the UI process. Everything in
  this kit.
- **External** (`external.manifest.json`): any Linux binary drawing through
  qtfb (KOReader, libremarkable apps). Needs a qtfb shim
  (`LD_PRELOAD`), draws to `/dev/shm/qtfb_<id>` (RGB565), and gets raw
  pen data (pressure, tilt, eraser) when it reads `/dev/input/event1`
  itself. Pick this only for apps that need real pen input: an AppLoad QML
  app gets pen strokes as plain mouse events, with no pressure or tilt.

Old qtfb shims (0.4.x) had touch bugs with libremarkable apps (undeclared
`EV_KEY`, no `ABS_MT_PRESSURE`, mirrored X from model spoofing:
`"QTFB_SHIM_MODEL": "0"` in the manifest env). Use a current shim.

## SSH over Wi-Fi

Off by default. `rm-ssh-over-wlan on` opens it on **every** Wi-Fi network
the tablet joins. If you want it, prefer a guard that only opens port 22 on
networks you trust. Wi-Fi drops while the tablet sleeps.
