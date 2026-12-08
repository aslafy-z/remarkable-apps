---
title: reMarkable 2 tablet (xovi + AppLoad)
category: entities
tags:
  - topic/remarkable
  - topic/hardware
  - topic/linux
  - topic/qml
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T01:30:22Z
updated: 2026-12-02T01:30:22Z
summary: >-
  alex's reMarkable 2 on firmware 3.24.0.149: SSH access, system and storage, Qt 6.8.2 QML modules, fonts, xovi and AppLoad layout, installed apps and patches, and what cannot be done remotely.
provenance:
  extracted: 0.9
  inferred: 0.1
base_confidence: 0.9
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: related_to
  - target: "[[skills/remarkable-appload-apps-in-sidebar]]"
    type: related_to
---

# reMarkable 2 tablet (xovi + AppLoad)

alex's e-ink tablet, modded with xovi so that custom QML patches and
AppLoad applications run inside the stock UI (`xochitl`). Everything below was
read from the device on 2026-12-02 unless marked otherwise.

## System

| Item | Value |
|---|---|
| Model | `reMarkable 2.0` (device tree) |
| Firmware | `IMG_VERSION=3.24.0.149`, `/etc/version` = `20251130114409` |
| OS | Codex Linux 5.4.105 (scarthgap) |
| Kernel | `5.4.70-v1.6.2-rm11x`, `armv7l` |
| CPU / RAM | 2 cores ARMv7 rev 5, 1 GB (`MemTotal` 1027664 kB, about 820 MB available with the UI running) |
| Screen | 1404 x 1872 px, 226 dpi, grayscale e-ink |
| `/` | `/dev/mmcblk2p2`, ext4, 256 MB, **91 % used, 20 MB free** |
| `/home` | `/dev/mmcblk2p4`, ext4, 6.5 GB, 2 % used |

The root partition is nearly full. Anything custom goes under `/home/root`.

The user stays on firmware 3.24 for compatibility with community mods (their
own earlier research, not re-verified here).

## Access

- USB network: interface `usb1`, `10.11.99.1/27`. `wlan0` exists and had no
  carrier during this session.
- SSH server is dropbear. `root@10.11.99.1` accepts `~/.ssh/id_ed25519` (key
  installed 2026-12-02), so `ssh -o BatchMode=yes root@10.11.99.1` works.
  Never type the device password.
- The USB web interface (`http://10.11.99.1`) did not answer on port 80: it is
  off. File transfer goes through `scp` or `ssh`.
- The USB link drops when the tablet suspends: `ping` and `ssh` timed out
  after the tablet sat idle, and came back once it was woken.
  `xochitl.conf` has `IdleSuspendDelay=300000` (5 min) and
  `LightSleepEnabled=true`. ^[inferred]

## Tools on the device

Present: `bash`, BusyBox 1.36.1, `wget`, `rsync`, `scp`, `tar`, `nc`, `vi`,
`nano`, `journalctl`, `systemctl`.

Absent: `python3`, `lua`, `curl`, `git`, `opkg`, `zstd`, `strace`, `gdb`.

BusyBox quirks hit in practice: `head -3` fails (use `head -n 3`), and
`ip -br addr` is not supported (use `ip addr`).

No Python means a script like a stroke parser cannot run on the tablet itself.
On-device logic has to be QML/JS inside an AppLoad app, or a cross-compiled
armv7 binary.

## Qt and QML

Qt **6.8.2**, shared libraries in `/usr/lib`, QML modules in `/usr/lib/qml`.

Libraries (`libQt6*.so.6.8.2`): Concurrent, Core, DBus, Gui, LabsAnimation,
LabsFolderListModel, LabsPlatform, LabsQmlModels, LabsSettings,
LabsSharedImage, Network, Qml, QmlCompiler, QmlCore, QmlMeta, QmlModels,
QmlNetwork, QmlWorkerScript, QmlXmlListModel, Quick, QuickControls2 (Basic,
Fusion, Imagine, Material, Universal), QuickDialogs2, QuickLayouts,
QuickShapes, QuickTemplates2, QuickTest, QuickVectorImage, Svg, Test,
WebSockets, Xml.

QML import tree:

| Path | Modules |
|---|---|
| `/usr/lib/qml` | `Assets`, `QML`, `Qt`, `QtCore`, `QtNetwork`, `QtQml`, `QtQuick`, `QtTest`, `QtWebSockets` |
| `QtQuick/` | `Controls`, `Dialogs`, `Layouts`, `NativeStyle`, `Shapes`, `Templates`, `VectorImage`, `Window` |
| `Qt/labs/` | `animation`, `folderlistmodel`, `platform`, `qmlmodels`, `settings`, `sharedimage` |
| `QtQml/` | `Models`, `WorkerScript`, `XmlListModel` |

Not shipped: `QtQuick.LocalStorage` (no SQLite storage from QML),
`QtMultimedia`, `QtWebEngine`.

`Canvas` (2D context) renders correctly inside an AppLoad window: the user
confirmed a Canvas-drawn floor plan on the device.

## Fonts

`/usr/share/fonts/ttf/noto`: Noto Sans (Regular, Bold, Italic, BoldItalic),
Noto Sans UI (same four), Noto Serif (same four), Noto Mono Regular.
`/usr/share/fonts/ttf/ebgaramond`: EB Garamond variable, upright and italic.

There is no symbol or emoji font. Glyphs such as check marks, arrows or
crosses may be missing, so custom UIs draw those shapes or use words.
^[inferred]

## xovi layout

`/home/root/xovi/`:

| Path | Content |
|---|---|
| `xovi.so` | the loader, injected with `LD_PRELOAD` |
| `start`, `stock`, `debug`, `rebuild_hashtable` | control scripts |
| `extensions.d/` | `appload.so`, `literm.so`, `qt-resource-rebuilder.so` |
| `exthome/appload/<app>/` | AppLoad applications |
| `exthome/qt-resource-rebuilder/` | QMD patches, the `hashtab`, `qtfb-shim.so`, `qtfb-shim-32bit.so` |
| `exthome/appload-home-gesture/` | `HomeGesture.qml`, loaded by a QMD patch |
| `services/xochitl.service/` | `XOVI_ROOT` of the UI: symlinks to `extensions.d` and `exthome`, plus `qt-resource-rebuilder.conf` |
| `scripts/pre-start`, `scripts/post-start` | hooks run by `start` |

How `start` works: for each directory in `services/`, it mounts a **tmpfs** on
`/etc/systemd/system/<unit>.d`, copies the service directory into it, writes
`00-xovi.conf`, reloads systemd and restarts the unit.

`00-xovi.conf`:

```ini
[Service]
Environment="LD_PRELOAD=/home/root/xovi/xovi.so"
Environment="XOVI_ROOT=/home/root/xovi/services/xochitl.service/"
```

`qt-resource-rebuilder.conf` adds, for the whole UI process:

```ini
[Service]
Environment="QML_DISABLE_DISK_CACHE=1"
Environment="QML_XHR_ALLOW_FILE_WRITE=1"
Environment="QML_XHR_ALLOW_FILE_READ=1"
```

So QML code running in the UI can read and write local files through
`XMLHttpRequest`.

Because the drop-in lives on a tmpfs, `systemctl restart xochitl` keeps xovi
loaded, but a full reboot removes it. Whether something reruns
`/home/root/xovi/start` at boot was not checked. ^[ambiguous]

## What is installed

AppLoad applications (`exthome/appload/`):

| Directory | Kind | Notes |
|---|---|---|
| `koreader` | external, `qtfb` | `koreader.sh`, env `KO_USE_QTFB=1` |
| `chessmarkable` | external, `qtfb` | 32-bit shim through `LD_PRELOAD=/home/root/shims/qtfb-shim-32bit.so` |
| `fost-paris` | native QML | session picker, see [[skills/remarkable-appload-qml-app]] |

QMD patches (`exthome/qt-resource-rebuilder/`): `appload-sidebar.qmd` and
`appload-home-gesture.qmd`, described in
[[skills/remarkable-appload-apps-in-sidebar]].

`literm.so` provides a terminal inside the UI (the log shows
`Loaded external Terminal`).

## Files worth knowing

| Path | Content |
|---|---|
| `/home/root/.config/remarkable/xochitl.conf` | UI settings (contains the developer password, do not print it) |
| `/home/root/.local/share/remarkable/xochitl/` | documents: `<uuid>.metadata`, `<uuid>.content`, `<uuid>.pdf`, and `<uuid>/<page-id>.rm` stroke files. 6 documents on 2026-12-02 |
| `/home/root/.config/fost-paris.ini` | selection saved by the FOST Paris app |

## Operating it remotely

- Restart the UI: `ssh root@10.11.99.1 systemctl restart xochitl`. It is back
  in about 10 seconds.
- Logs: `journalctl -u xochitl --since "-2min" --no-pager -o cat`. Useful
  prefixes are `[AppLoad]:` and `[qmldiff]:`. QML errors of the stock UI and
  of AppLoad apps land there too.
- The screen cannot be seen and taps cannot be sent over SSH. Anything visual
  is checked either by the user or by rendering the same QML on the PC (a
  laptop).
- Local sources for the QMD patches are in
  `tools/appload-sidebar/`; the session picker app is in
  `apps/fost-paris/`.

## Related

### Core app development skills
- [[skills/remarkable-appload-qml-app]] — write and deploy a frontend-only AppLoad app
- [[skills/remarkable-appload-backend-app]] — Go backend protocol (SEQPACKET, 180 kB cap)
- [[skills/remarkable-appload-apps-in-sidebar]] — add apps to the xovi sidebar
- [[skills/remarkable-appload-apps-on-home-screen]] — strip / grid / both home layouts
- [[skills/remarkable-ui-restart-rule]] — `rm-restart-ui`, start limit, backend liveness
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — `rm-screenshot` + `rm-tap`, screen lock
- [[skills/remarkable-app-ux-preferences]] — UX rules from device feedback
- [[skills/remarkable-eink-touch-app-ux-rules]] — e-ink touch interaction rules
- [[concepts/remarkable-app-ux-guidelines]] — UX checklist
- [[synthesis/remarkable-appload-pipeline-x-agent-verification]] — development pipeline synthesis
- [[synthesis/remarkable-app-storage-audit]] — app cache inventory (13 MB caches, 5.8 GB /home free)
- [[synthesis/remarkable-hardware-constraints-x-appload-ux]] — hardware physics → UX conventions synthesis

### Apps deployed
- [[skills/remarkable-kube-appload-app]] — homelab Kubernetes + Alertmanager
- [[skills/remarkable-lab-homelab-ops]] — GoAlert + Kener + ArgoCD ops panel
- [[skills/remarkable-homelab-diagnostics-and-briefing]] — Kube and Lab: per-row cause lines (rules) and a shared Haiku incident briefing
- [[skills/remarkable-spotify-appload-app]] — Spotify Connect remote + ListenBrainz
- [[skills/remarkable-streamline-admin-client]] — Streamline media server admin
- [[skills/remarkable-agenda-google-calendar]] — iCal reader (Google Calendar via secret address)
- [[skills/remarkable-library-opds-client]] — OPDS ebook library client
- [[skills/remarkable-immich-photos-client]] — Immich photo browser
- [[skills/remarkable-github-client]] — GitHub notifications, reviews, offline pack and drafts, discovery with bookmarks and history
- [[skills/remarkable-telltale-dns-client]] — TelltaleDNS local resolver client
- [[skills/remarkable-tailscale-appload-app]] — Tailscale WireGuard toggle
- [[skills/remarkable-supermicro-bmc-client]] — Supermicro BMC via Redfish
- [[skills/remarkable-croquis-sketch-recognition]] — sketch-to-description via ChatGPT
- [[skills/remarkable-esquisse-co-drawing]] — AI co-drawing: Claude streams grey SVG line art after each pen lift
- [[skills/remarkable-veille-tech-watch]] — tech-watch edition (feeds + votes, Haiku notes, offline)
- [[skills/remarkable-session-picker-app]] — FOST Paris conference schedule picker
- [[skills/remarkable-ssh-over-wifi-listed-networks]] — SSH guard service for Wi-Fi SSIDs
- [[skills/remarkable-chess-appload-app]] — Chessmarkable 0.8.1 (evdev panic fix)
- [[skills/remarkable-mots-word-game]] — Wordle-style word game FR/EN
- [[skills/remarkable-meteo-appload-app]] — Open-Meteo weather forecast
- [[skills/remarkable-appload-pinball]] — pure-QML physics pinball
- [[skills/remarkable-appload-minesweeper]] — Minesweeper game
- [[skills/remarkable-patience-solitaire]] — Patience: Klondike, FreeCell, Spider
- [[skills/remarkable-wiki-zim-reader]] — offline Kiwix ZIM reader (Wikipedia, Wikivoyage, DevDocs)
- [[skills/remarkable-cassetetes-logic-puzzles]] — Casse-têtes: Sudoku, Logimage, Ponts, Boucle generated on the tablet
- [[skills/remarkable-hublot-flight-companion]] — Hublot offline flight companion
- [[skills/remarkable-voie-train-companion]] — Voie offline train companion
- [[skills/remarkable-monde-generated-world]] — Monde: touch exploration of a Haiku-drawn world, streamed SVG, offline cache
- [[skills/remarkable-tactiques-chess-puzzles]] — Tactiques: 50,000 Lichess chess puzzles offline (QML only)
- [[skills/remarkable-lookout-k8s-talos-client]] — Lookout: K8s+Talos client on the tablet
- [[skills/remarkable-appload-backend-app]] — Hacker News reader: offline pack (Top + Best), pins, link cards, Go backend reference
- [[skills/remarkable-qtfb-shim-touch-debugging]] — QTFB shim touch debugging
- [[skills/remarkable-atelier-drawing-app]] — Atelier: qtfb painting app reading evdev for pen pressure, tilt and the eraser end

> [!warning] UI restarts
> Restart xochitl only with `tools/rm-restart-ui`; a direct
> `systemctl restart xochitl` can reboot the tablet and unload xovi. See
> [[skills/remarkable-ui-restart-rule]].

## Seeing the screen from the computer

`tools/rm-screenshot` captures the screen and `rm-tap` sends taps and swipes over SSH; every app is checked this way after a deploy. See [[skills/remarkable-screenshot-and-tap-over-ssh]].
