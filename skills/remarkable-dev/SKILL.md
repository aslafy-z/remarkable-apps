---
name: remarkable-appload-apps
description: Build, test and deploy custom apps for a reMarkable 2 tablet running xovi + AppLoad (QML frontend, optional Go backend). Use when the user wants to write a reMarkable app, deploy to the tablet over SSH, take a screenshot of or tap the tablet, restart its UI, or debug an AppLoad app.
---

# reMarkable 2 apps with xovi + AppLoad

Field notes from building about thirty AppLoad apps (readers, games, API
clients, dashboards) on a reMarkable 2. Everything here was hit on a real
device. Versions it was learned on: firmware 3.24, Qt 6.8.2, AppLoad v0.4.2.
Check yours before trusting a detail (`reference-device.md`, "Read the
device first").

Human-facing introduction and setup: `README.md`.

## How an app works

An AppLoad app is a directory in `/home/root/xovi/exthome/appload/<dir>/`:

| File | Role |
|---|---|
| `manifest.json` | id, name, entry QML, `loadsBackend` |
| `icon.png` | launcher icon (256 px is fine) |
| `resources.rcc` | the QML, compiled with Qt's `rcc` |
| `backend/entry` | optional static armv7 executable |

The QML runs **inside the stock UI process (`xochitl`)**. A QML mistake can
leave junk on the stock screen; a backend mistake can crash the whole UI and
reboot the tablet. Hence the rules below.

## Start a new app

`new-app.sh` is not in this revision yet; until it lands, lay out the project by hand from `reference-qml.md`.

```sh
<skill-dir>/new-app.sh ~/src/rm-myapp myapp "My App"            # QML only
<skill-dir>/new-app.sh ~/src/rm-myapp myapp "My App" --backend  # + Go backend
cd ~/src/rm-myapp && mise run test && mise run shots && mise run deploy
```

The scaffold has the right-edge control rail, tap/swipe detection, close
gesture, settings persistence, PC tests, offscreen screenshots and a safe
deploy. Read the generated `README.md`.

## The loop

1. Write QML (and Go). Rules: `reference-qml.md`, `reference-backend.md`.
2. `mise run test`: `qmllint`, `qmltestrunner` offscreen, `go test`.
3. `mise run shots`: render every view at 1404 x 1872 to PNG and **look at
   them** before deploying.
4. `mise run deploy`: tar over SSH into a staging dir, `mv` into place,
   then `rm-restart-ui` (never `systemctl restart xochitl`).
5. Check on the device: `rm-lock take`, `rm-tap` the icon, `rm-screenshot`
   each view, `rm-lock release`. "Deployed" means seen on the device, not
   copied. Details: `reference-testing.md`.
6. `mise run logs`: `journalctl -u xochitl -f`. Use `console.warn`, since
   `console.log` and `console.info` from an AppLoad app do not reach the
   journal.

## Hard rules (each one cost a reboot or a broken build)

- **Never `systemctl restart xochitl` directly.** 4 starts in 10 minutes
  reboot the tablet, and a restart while AppLoad backends run can crash
  `xochitl`, which also reboots. After a reboot xovi is gone until a triple
  press on the power button (or `/home/root/xovi/start` over SSH). Use
  `rm-restart-ui`.
- **A backend never exits.** Not on error, not on socket close, not on
  `-1`. If it exits while AppLoad holds its socket, `xochitl` crashes.
  Log, tell the frontend, then park: `for { time.Sleep(time.Hour) }`.
- **The frontend never calls `terminate()`** on close. Just emit `close()`.
- **Never kill a running backend** in a deploy script. Install next to it;
  the new binary starts after the next UI restart.
- **Never use AppLoad's Reload button** when a launcher patch also lists
  apps (sidebar, home grid): it leaves an undeletable empty window.
- **List every `.qml` and `.js` in `application.qrc`.** PC tests read from
  disk and pass; on the tablet the app opens as a blank full-screen window.
  The scaffold's test task checks this.
- **No `QtQuick.Shapes`** (silently blank on the device). Use `Canvas`.
- **No absolute `qrc:/` paths.** AppLoad mounts resources under a random
  prefix; use relative imports.
- **`Qt.labs.settings` with an explicit `fileName`** under `/home/root/.config/`,
  written on every change. `unloading()` is not reliably called.
- **One agent drives the screen at a time**: `rm-lock take` before
  `rm-tap`, and screenshot before tapping (someone may be using it).

## Tools in this skill

| Script | Does |
|---|---|
| `new-app.sh` | scaffold a QML (+ Go) app with tests and deploy |
| `rm-restart-ui` (+ `restart-ui.sh`) | restart the UI with every guard; exit codes in the header |
| `rm-screenshot` | PNG of the screen, read from `xochitl` memory (needs python3, numpy, Pillow on the PC) |
| `rm-tap` | finger tap or swipe in screen pixels (needs the lock) |
| `rm-lock` (+ `screen-lock.sh`) | screen lock shared by agents and the user |

All take `RM_HOST` (default `root@10.11.99.1`, the USB address).

## References

- `reference-device.md`: hardware, xovi/AppLoad layout, what Qt ships, setup
- `reference-qml.md`: QML that works on the device, traps, persistence, data
- `reference-backend.md`: AppLoad socket protocol, Go backend, images, deploy
- `reference-ux.md`: e-ink and one-hand UX rules that users actually asked for
- `reference-testing.md`: offscreen tests, screenshots, on-device checks
