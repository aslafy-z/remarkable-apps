---
title: "reMarkable 2: list AppLoad apps in the stock sidebar with a QMD patch"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/reverse-engineering
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T00:29:16Z
updated: 2026-12-02T01:30:22Z
summary: >-
  QMD patches for a reMarkable 2 (3.24): one stock-sidebar entry per AppLoad app, and a four-finger tap to close a fullscreen app. Includes the method to extract and validate QML.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.9
lifecycle: draft
lifecycle_changed: 2026-12-02
---

# reMarkable 2: list AppLoad apps in the stock sidebar

> [!warning] Removed on 2026-12-02
> With about ten apps the entries push Trash, Guides and Settings off the
> screen (the stock column never scrolls), and a `Flickable` around them did
> not scroll by finger on the tablet (cause not found). The user chose to drop
> the entries: `appload-sidebar.qmd` now only adds the `appLibrary` alias,
> which `appload-home.qmd` needs. Apps are launched from the home screen. The
> sections below describe the removed version.


Each AppLoad application (KOReader, TilEm, Chessmarkable, ...) gets its own
entry in the stock navigator sidebar, next to "AppLoad" and "Terminal". A tap
launches the app full screen, without opening the AppLoad launcher first.

Confirmed working on a reMarkable 2, firmware 3.24.0.149 (armv7l), with the
xovi extensions `appload.so`, `literm.so` and `qt-resource-rebuilder.so`.

## Layout on the tablet

| Path | Content |
|---|---|
| `/home/root/xovi/extensions.d/` | xovi extensions (`*.so`) |
| `/home/root/xovi/exthome/appload/<app>/` | AppLoad apps (`external.manifest.json`, `icon.png`) |
| `/home/root/xovi/exthome/qt-resource-rebuilder/` | QMD patches (`*.qmd`) and the `hashtab` |
| `/home/root/xovi/services/xochitl.service/` | `XOVI_ROOT` of the running UI, symlinks to the two folders above |

The tablet is `root@10.11.99.1` over USB. Install an SSH key once with
`ssh-copy-id -i ~/.ssh/id_ed25519.pub root@10.11.99.1`.

## Procedure

1. Copy the patch (source: `tools/appload-sidebar/appload-sidebar.qmd`):

   ```sh
   scp tools/appload-sidebar/appload-sidebar.qmd \
     root@10.11.99.1:/home/root/xovi/exthome/qt-resource-rebuilder/
   ```

2. Restart the UI. xovi stays loaded because its systemd drop-in is already
   mounted on `/etc/systemd/system/xochitl.service.d`:

   ```sh
   ssh root@10.11.99.1 systemctl restart xochitl
   ```

3. Check the log. Expected lines: `Loading file appload-sidebar.qmd`, then
   `Processing file /appload/qml/appload.qml` and
   `Processing file /qml/device/view/navigator/Sidebar.qml`, with no QML error
   pointing at `Sidebar.qml` or `appload.qml`:

   ```sh
   ssh root@10.11.99.1 'journalctl -u xochitl --since "-2min" --no-pager -o cat --full' \
     | grep -E "qmldiff|Sidebar\.qml:|appload\.qml:"
   ```

Uninstall: delete the `.qmd` file and restart `xochitl`.

## How the patch works

- AppLoad already patches `Navigator.qml` to add a hidden `Loader` exposed as
  `navigator.appLoadView`, whose item is `qrc:/appload/qml/appload.qml`. That
  file owns the app list (`AppLoadLibrary { id: library }`) and the
  `launchWindow(modelData)` function used by the launcher grid.
- The patch adds `property alias appLibrary: library` to `appload.qml`, so the
  sidebar reuses the same list as the launcher. A "Reload" in AppLoad updates
  the sidebar too.
- In `Sidebar.qml`, a `Repeater` over
  `navigator.appLoadView.item.appLibrary.applications` is inserted after
  `integrationsHandler` inside `ColumnLayout#filterColumn`. Each delegate is a
  `SidebarFilterItem` that calls `launchWindow(modelData)` then `maximize()`.
- `launchWindow` returns nothing when a single-instance app is already
  running, so the result is checked before calling `maximize()`.
- The stock icon slot (`ArkControls.Icon`) goes through an image provider that
  recolors qrc assets. App icons are regular PNG files, so the delegate draws
  its own `Image` and shifts the title with
  `leftPadding: padding + size + spacing` to stay aligned with stock entries.
  ^[inferred]
- Keyboard navigation (`navigationModel`) does not include the new entries.

The AppLoad singleton also exposes `AppLoadLauncher.launchApplication(id, args,
env, windowed)`, which emits `requestLaunch` and is handled in `appload.qml`.
It was not needed here.

## Method for writing a QMD patch against the stock UI

QMD files shipped by extensions use hashed identifiers (`[[123]]`, `~&123&~`).
A patch written by hand can use plain names, which requires reading the real
QML first.

1. **Read existing patches.** Extensions embed their QMD as plain text in the
   `.so`. Extract the printable region containing `AFFECT`, then dehash it
   with the device `hashtab`. Its format is a list of records: `u64` hash
   (big endian), `u32` length (big endian), UTF-8 string. `qmldiff
   dump-hashtab` and `qmldiff hash-diffs -r` do the same.
2. **Extract the stock QML.** `/usr/bin/xochitl` stores its QML sources as
   zstd frames in its Qt resources. Scan the binary for the magic
   `28 b5 2f fd`, decompress each frame, keep the ones starting with QML
   imports. Small files are stored uncompressed and show up as plain text.
   The output has no file names; find a file by grepping for a known `id:`.
3. **Validate locally.** Rebuild the expected tree (for example
   `root/qml/device/view/navigator/Sidebar.qml`) and run:

   ```sh
   qmldiff apply-diffs --hashtab hashtab root out patch.qmd
   ```

   A patch that does not match reports zero diffs applied.
4. **Deploy and read the journal**, as in the procedure above.

Recovery is safe: SSH over USB does not depend on `xochitl`, so a patch that
breaks the UI can always be removed remotely.

## Leaving a fullscreen app: four-finger tap

A second patch adds two gestures to fullscreen AppLoad applications. Both were
confirmed on the tablet (log lines `[appload-home-gesture] ...` in the
`xochitl` journal).

- **Four-finger tap**: closes the application and returns to the navigator.
  It fires when every finger is lifted and exactly four were down, so the
  five-finger screen refresh of AppLoad still works.
- **One-finger swipe down from the top edge, any length**: shows the window
  bar with the close button for 3 seconds.

Why the built-in swipe fails: in the AppLoad build of March 2026,
`FBController::touchEvent` only emits `dragDown` when the finger is pressed
above y=100 and released between y=100 and y=400, in framebuffer pixels
(roughly 1 cm to 4 cm from the top edge). The README says to drag "to the
center", which leaves that zone. ^[inferred]

Install (sources in `tools/appload-sidebar/`):

```sh
ssh root@10.11.99.1 mkdir -p /home/root/xovi/exthome/appload-home-gesture
scp HomeGesture.qml root@10.11.99.1:/home/root/xovi/exthome/appload-home-gesture/
scp appload-home-gesture.qmd root@10.11.99.1:/home/root/xovi/exthome/qt-resource-rebuilder/
ssh root@10.11.99.1 systemctl restart xochitl
```

How it works:

- `HomeGesture.qml` is an `Item` with five sibling `PointHandler`s. Each one
  tracks a distinct touch point with a passive grab, so the application
  underneath (`FBController`) still receives every touch.
- The QMD inserts a `Loader` for that file on top of `mainWindowView` in
  `/appload/qml/window.qml`, active only when the window is fullscreen, and a
  `Connections` block that calls `coord.close()`, `root.closed()` and
  `root.stopUnderlying()` (same as the window close button).
- The detector is a separate file because `window.qml` imports `QtQuick 2.5`.
  Qt 6 honors that version, so `PointHandler` (added in 2.12) "is not a type"
  there, and qmldiff refuses a second `IMPORT QtQuick` with another version
  or alias. A missing detector file only disables the gestures.
- Test without the tablet: `tests/tst_homegesture.qml` simulates touch
  sequences over a `MultiPointTouchArea`. Run it with
  `QT_QPA_PLATFORM=offscreen /usr/lib/qt6/bin/qmltestrunner -input tests/tst_homegesture.qml`.

## Gotchas

- A `TypeError` at `Navigator.qml:1018` (`Cannot read property 'visible' of
  undefined`) is logged at every start with these extensions. It predates the
  patch and is harmless.
- An extension dropped into `extensions.d` is only loaded at the next
  `xochitl` start. Check what is loaded with
  `grep xovi /proc/$(pidof xochitl)/maps`.
- A type error inside `window.qml` does not show at startup: the file is
  compiled through `Qt.createComponent`, and the failure only appears as apps
  silently refusing to launch. Load-test new QML types against the file's
  import versions first.
- qmldiff's QML parser rejects one-line handlers with an assignment
  (`onFoo: if (x) a = b`). Use a block body.
- `/usr/bin/qmltestrunner` is the Qt 5 runner on this machine; use
  `/usr/lib/qt6/bin/qmltestrunner`.
- BusyBox on the tablet lacks `fold` and `head -N`; pipe to the host for text
  processing.
- The tablet stays on 3.24 on purpose: community extensions are less reliable
  on 3.28 and later. ^[ambiguous]

## Related

- [[entities/remarkable-2-tablet]]: device sheet (access, storage, Qt modules,
  fonts, xovi layout).
- [[skills/remarkable-appload-qml-app]]: writing a native AppLoad QML app
  instead of patching the stock UI.
- [[skills/remarkable-library-opds-client]]: the tablet was set up with
  KOReader to read a Streamline library over OPDS.
