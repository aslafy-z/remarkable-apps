---
title: "reMarkable 2: AppLoad apps on the home screen (strip and grid) with a QMD patch"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/reverse-engineering
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T03:53:55Z
updated: 2026-12-02T06:55:00Z
summary: >-
  QMD patch that shows AppLoad apps on the reMarkable 2 home screen through an external Home.qml, a switch script with rollback, and the UI restart limit that reboots to stock.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-apps-in-sidebar]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: AppLoad apps on the home screen

The navigator home screen of a reMarkable 2 (firmware 3.24.0.149, xovi +
AppLoad) shows the AppLoad applications in two forms that can be combined:

- **strip**: a row of icons above the documents, at the root of "My files";
- **grid**: a full-size grid in front of the documents, with a "My files" tile
  that reveals them;
- **both**: the strip is always there, a tap on the reMarkable logo opens the
  grid.

The user confirmed on the tablet that the strip displays and that the logo tap
opens the grid in `both` mode. Sizes and alignment were not reviewed in
detail.

## Use

Sources: `tools/appload-sidebar/` (`appload-home.qmd`,
`HomeStrip.qml`, `HomeGrid.qml`, `HomeBoth.qml`, `home-mode.sh`,
`tests/tst_home.qml`).

```sh
tools/appload-sidebar/home-mode.sh both   # or strip, grid, off
```

The script copies the views to `/home/root/xovi/exthome/appload-home/`, the
selected one as `Home.qml`, copies the patch to
`/home/root/xovi/exthome/qt-resource-rebuilder/`, restarts `xochitl`, reads the
journal, and removes everything again when the journal shows an error on
`Navigator.qml` or `Home.qml`. `off` restores the stock home screen.

Tests without the tablet:
`QT_QPA_PLATFORM=offscreen /usr/lib/qt6/bin/qmltestrunner -input tests/tst_home.qml`.

## Where the home screen lives

In `/qml/device/view/navigator/Navigator.qml` (root `FocusScope#navigator`):

- `ContentHeader#contentHeader` is the top bar. It emits `menuClicked`,
  `logoClicked` and `statusIndicatorClicked`. Its height is
  `Values.navigationEntriesHeaderHeight` (120).
- `Loader#explorerLoader` is the document view (`TreeExplorerView` or
  `TagExplorerView`), with `anchors.fill: parent` and
  `anchors.topMargin: actionHeader.height`.
- `CreateMenu#createMenu` floats at the bottom centre, above anything inserted
  right after `explorerLoader`. A full-size overlay keeps its content away from
  the bottom (260 px margin here).
- `ViewManager.activeView` holds the current view (`ViewManager.View.MyFiles`,
  `Favorites`, `Tags`, `Trash`, `Search`...).
- `navigator.explorer.isInRoot()` is a plain function. A binding follows
  folder changes when it also reads `navigator.explorer.currentFolderId`.
- `navigator.explorer.selection.size` and `navigator.movingEntities` tell
  whether documents are selected or being moved.

## How the patch is built

- The QMD inserts one `Loader` after `Loader#explorerLoader`, with
  `source: "file:///home/root/xovi/exthome/appload-home/Home.qml"`. The view is
  a regular QML file outside the patched tree. A broken or missing `Home.qml`
  only puts the Loader in error: the navigator still compiles and the stock
  home screen stays. An error in QML inserted directly into `Navigator.qml`
  would leave the home screen empty.
- The Loader carries the navigator state as its own properties
  (`applications`, `inMyFiles`, `inRoot`, `busy`, signal `logoClicked`,
  function `launch(application)`) and passes itself to the view
  (`onLoaded: item.host = appLoadHome`). The view needs no reMarkable import,
  so it runs unchanged under `qmltestrunner` with a stand-in host.
- The application list and the launcher come from
  [[skills/remarkable-appload-apps-in-sidebar]]:
  `navigator.appLoadView.item.appLibrary.applications` and
  `launchWindow(app)` followed by `maximize()`. The home patch depends on the
  `appLibrary` alias added by `appload-sidebar.qmd`.
- The documents are moved down with a `Binding` on `explorerLoader`, property
  `"anchors.topMargin"`, active only while the view reserves height. It adds
  to the stock file without replacing anything, and the stock binding comes
  back when it is inactive.
- The logo is observed with an extra `Connections` on `contentHeader`. The
  stock `onLogoClicked` still runs (it switches to "My files"), so the grid
  shows itself with `Qt.callLater` to end up on screen.
- A view that covers the documents needs a `MouseArea` filling it, otherwise
  taps reach the documents behind.
- `HomeBoth.qml` uses `HomeStrip` and `HomeGrid` as types from its own
  directory, so all three files are installed together.

`qmldiff apply-diffs` against the extracted `Navigator.qml` reports one diff
applied. On the tablet the known `TypeError ... 'visible' of undefined` moves
from line 1018 to 1091, which confirms the insertion.

## Tailscale badge at the end of the strip

`TailscaleBadge.qml` (installed next to `HomeStrip.qml`, used by it) shows
the Tailscale state at the right end of the strip: a filled dot when
connected, "Connecté" / "Arrêté" / "Connexion requise"..., the tailnet name,
and "Labo joignable" / "Labo injoignable". A tap launches the AppLoad app
with id `tailscale` ([[skills/remarkable-tailscale-appload-app]]).
`appload-home.qmd` is unchanged.

Where the state comes from, and why:

- QML cannot open the tailscaled Unix socket, and there is no TCP LocalAPI
  on Linux. A long-lived backend was ruled out.
- `xochitl` runs with `QML_XHR_ALLOW_FILE_READ=1` (and `..._WRITE=1`) in
  its environment, so the QML can read a local file with `XMLHttpRequest`.
- `tailscale-home-status.timer` (in `/etc/systemd/system`, once a minute,
  `OnCalendar` so it fires again after a wake-up) starts a oneshot service
  that runs `appload-home/tailscale-status cli home
  /run/appload-home/tailscale.json` and exits. That binary is the
  remarkable-tailscale backend (`entry`) with a `cli home` command. It is a
  separate copy, so a redeploy of the Tailscale app never kills it. One run
  takes about 0.25 s. The file lives in `/run` (RAM, no flash writes);
  `RuntimeDirectoryPreserve=yes` keeps the directory between runs.
- The badge reads the file every 30 s, and only while the strip is shown.
  It stays hidden (zero width) while the file is missing or unreadable, and
  shows "État non mis à jour" when the file is older than 180 s.
- Lab check: resolve `status.home.example` with `local.Client.QueryDNS`
  (tailscaled applies the tailnet's split DNS: `home.example -> 192.0.2.202`
  on the personal tailnet), then `UserDial` to port 443 and close. The
  tablet is on the personal tailnet, where
  the lab tailnet DNS `100.64.1.53` times out. The answer `192.0.2.201` is
  reached through the gateway subnet route (`RouteAll: true`).

With 15 apps the row is longer than the screen, and swipes do not reach the
strip on the tablet. A 300 px badge hid the last app (Bibliothèque), which
was then reachable only from the side menu. `HomeStrip.qml` now pages the
row: when the apps do not fit, it shows a whole number of tiles (6 next to
the 216 px badge) between ‹ › arrows that move it by one page. The arrows
grey out at either end. `tests/tst_tailscalebadge.qml` taps all 15 apps
through the pages. Checked on the device at 07:19 with 17 apps. Two taps on ›
reach the last page (Streamline … KOReader), where › greys out. Tailscale
opened from there, and after Close the strip was still on that page, with no
xochitl restart.

`home-mode.sh` installs the badge, the binary
(`TAILSCALE_ENTRY`, default the remarkable-tailscale build) and the timer;
`off` disables the timer and removes the units.
Tests: `tests/tst_tailscalebadge.qml` (fixtures in `tests/fixtures/`, needs
`QML_XHR_ALLOW_FILE_READ=1`), Go tests in remarkable-tailscale
`backend/homestatus_test.go`.

State on 2026-12-02: checked on the device after the 06:47 shared reboot.
The strip shows "Tailscale / Connecté / <tailnet, elided> / Labo joignable"
at its right end, and a tap on the badge opens the Tailscale app. The first
check route went off course (a tap right after the reboot landed in
Settings); the second one, run one step at a time, passed. The `cli home` lab
probe takes about 0.25 s per run.

Gotcha seen during that check: the Tailscale app's Close button
(`terminate()` then `close()`) crashed xochitl. AppLoad wrote to the dead
backend socket (`Failed to send message header`, `double free or
corruption`, `We crashed`), and remarkable-fail rebooted the tablet to the
stock UI. The badge files and the timer survive a reboot; xovi needs its
usual restart. After the coordinator turned Close back into a plain
`close()` (07:05 UI restart), the full route passed with no crash: badge
"Connecté / Labo joignable", tap, Tailscale app, Close, back on the strip,
xochitl still on the same start (`NRestarts=0`).

## Gotcha: four UI starts in ten minutes reboot the tablet

`xochitl.service` has `Restart=on-failure`, `StartLimitBurst=4`,
`StartLimitIntervalSec=600` and `OnFailure=remarkable-fail.service`. A manual
`systemctl restart` counts as a start. Observed on 2026-12-02: five restarts in
eight minutes, coming from several deploy scripts run in parallel, ended in
`start-limit-hit`, then `remarkable-fail.sh` rebooted the tablet. With
`bootcount=0` and `upgrade_available=0` that script only reboots, it does not
switch the boot partition.

After any reboot the UI is stock: the xovi drop-in is a tmpfs and nothing
reloads it at boot. The applications look gone, but every file is still in
`/home/root/xovi`. They come back with a triple press on the power button
(`xovi-tripletap.service`, `TRIGGER_ACTION="start"`) or
`/home/root/xovi/start` over SSH.

Consequences:

- A patch that crashes the UI cannot loop: at most four attempts, then a
  reboot to the stock UI.
- A patch that only breaks QML does not crash, so nothing reverts by itself.
  Remove the `.qmd` over SSH, or reboot.
- A deploy script waits until `xochitl` has been active for 200 s before
  restarting it (`ActiveEnterTimestampMonotonic` against `/proc/uptime`).
  Several agents deploying to the same tablet share that budget.
- Before a restart, check that no application is in use: a restart closes
  every AppLoad application. `ps` shows `backend/entry` and qtfb binaries, and
  recent `FB Repaint` lines in the journal mean someone is using one.

## Not verified

- Behaviour of the grid when documents are being moved, and with more
  applications than fit on one screen (the views scroll in that case, tested
  only by reading the code). ^[inferred]
- Local tests run on Qt 6.12, the tablet has Qt 6.8.2.
- Keyboard navigation does not reach the new entries.

## Related

- [[skills/remarkable-appload-apps-in-sidebar]]: the sidebar patch, the
  four-finger gesture, and the method to extract and validate stock QML.
- [[entities/remarkable-2-tablet]]: device sheet and xovi layout.
- [[concepts/remarkable-app-ux-guidelines]]: UX rules for anything shown on
  this tablet.

- 2026-12-04 (Veille): a newly installed app showed in the home grid (logo tap) right after the copy, with no UI restart and no Refresh tap, and opened from there; the AppLoad launcher still had its old list. See [[skills/remarkable-veille-tech-watch]].
