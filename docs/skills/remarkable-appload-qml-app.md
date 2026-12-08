---
title: "reMarkable 2: write, test and deploy a native AppLoad QML app"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/workflow
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T01:30:22Z
updated: 2026-12-02T01:30:22Z
summary: >-
  Method used for the FOST Paris session picker: AppLoad app format, QML that works on the tablet's Qt 6.8.2, offscreen test harness on the PC, rcc build, SSH deploy, and QR hand-off to a phone.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.9
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-apps-in-sidebar]]"
    type: related_to
---

# reMarkable 2: write, test and deploy a native AppLoad QML app

A frontend-only AppLoad application is a folder of QML compiled into one Qt
resource file. It runs inside the stock UI process of the tablet described in
[[entities/remarkable-2-tablet]], so it needs no cross-compiler and no
backend. The whole loop (write, render on the PC, deploy, read the log) takes
a few minutes per iteration.

Worked example: the FOST Paris session picker, sources in
`apps/fost-paris/`. It lists 521 conference sessions, lets the
user tick them with a finger, draws a tappable floor plan and shows the
selection as a QR code. Confirmed working on the device on 2026-12-02.

## AppLoad application format

Source: the AppLoad README and `src/library.cpp`
(`github.com/asivery/rm-appload`).

An application is a directory under `/home/root/xovi/exthome/appload/`. The
directory name does not matter.

| File | Role |
|---|---|
| `manifest.json` | identity and entry point |
| `icon.png` | launcher icon |
| `resources.rcc` | compiled Qt resources holding the QML |
| `backend/entry` | optional executable, only when `loadsBackend` is true |

`manifest.json` used here:

```json
{
    "id": "fost-paris",
    "name": "FOST Paris",
    "loadsBackend": false,
    "entry": "/ui/Main.qml",
    "supportsScaling": true,
    "canHaveMultipleFrontends": false
}
```

Other documented keys: `aspectRatio` (`auto`, `original`, `move` or a float)
and `width`.

The root QML item must declare:

```qml
signal close
function unloading() { /* save state */ }
```

Emit `close()` to leave the app. AppLoad calls `unloading()` when it tears the
frontend down.

**Resource root is not the manifest id.** AppLoad registers `resources.rcc`
under a random internal identifier. The device log showed
`Loading "qrc:/ILCPSKLRYV/ui/Main.qml"` for an app whose id is `fost-paris`.
Never hardcode an absolute `qrc:/...` path: use relative imports
(`import "events.js" as Data`) and sibling types (`Plan {}`, `Btn {}`).

An app with a manifest named `external.manifest.json` is a different kind: an
arbitrary executable drawing through `qtfb` (KOReader, Chessmarkable).

The AppLoad README states that agent-written pull requests are rejected and
AI-written code is not welcome upstream. Apps like this one stay local; report
upstream problems as issues, not patches.

## Project layout

```
app/
  manifest.json
  application.qrc      # lists the files that go into resources.rcc
  icon.png             # generated
  make_data.py         # events.json -> ui/events.js, icon.png
  build.sh             # rcc -> output/
  deploy.sh            # data + build + scp + restart xochitl
  test.qml             # offscreen harness, PC only, not shipped
  ui/
    Main.qml           # root item: state, list, QR view, bars
    Plan.qml           # Canvas floor plan with hit testing
    Btn.qml            # flat button
    events.js          # generated data
    qrcode.js          # vendored qrcode-generator 1.4.4 (MIT)
```

`application.qrc` has no prefix, so the paths inside the resource file are
`ui/Main.qml` and so on, matching `"entry": "/ui/Main.qml"`:

```xml
<RCC>
    <qresource>
        <file>ui/Main.qml</file>
        <file>ui/Plan.qml</file>
        <file>ui/Btn.qml</file>
        <file>ui/events.js</file>
        <file>ui/qrcode.js</file>
    </qresource>
</RCC>
```

## QML that works on the device

The tablet ships Qt 6.8.2. What was used and confirmed:

- **Imports**: `QtQuick 2.15` and `Qt.labs.settings 1.0` only. No
  `QtQuick.Controls`, to stay independent of styles. The stock AppLoad window
  itself imports `QtQuick 2.5`.
- **Root item**: `Rectangle { anchors.fill: parent; color: "white" }`.
- **Scaling**: every size is multiplied by `u = width / 1404`, so the same QML
  fills the full screen and a smaller AppLoad window.
- **Touch**: plain `MouseArea` receives finger taps. The stylus was not
  tested.
- **Lists**: `ListView` with an integer model and a JS array lookup in the
  delegate (`root.shown[index]`). Guard against `undefined` while the array is
  being replaced. Row heights may vary.
- **E-ink**: no animation, black and white with a few grays, large targets
  (64 to 84 px), and explicit "previous page" and "next page" buttons that
  move `contentY` by one viewport, in addition to dragging.
- **Drawing**: `Canvas` with a 2D context renders correctly. The floor plan is
  a list of rectangles and annular sectors painted in `onPaint`; a single
  `MouseArea` converts the tap to polar coordinates to find the room.
- **Shape / PathLine from QtQuick.Shapes does NOT render on the device.**
  The compositor (xochitl) uses the software rasteriser, which silently drops
  `Shape` items — no error, blank output. Replace every drawing `Shape` with
  `Canvas { onPaint { ctx.beginPath(); ... } }`. Discovered in the Croquis app
  (2026-12-02).^[extracted]
- **Glyphs**: the fonts are Noto Sans, Noto Serif, Noto Mono and EB Garamond,
  with no symbol font. A ticked box is a filled inner `Rectangle`, buttons
  carry words, an arrow is a Canvas triangle. ^[inferred]
- **Ids**: avoid ids named `top` or `bottom`, which read like anchor names.
  ^[inferred]

### Persistent state

`QtQuick.LocalStorage` is not on the device. `Qt.labs.settings` is, and works:

```qml
Settings {
    id: store
    fileName: "/home/root/.config/fost-paris.ini"
    category: "fost"
    property string picks: ""
    property string seeded: ""
}
```

Set `fileName` explicitly. Without it the values would go into the settings
file of the host process, which is the stock UI. Write on every change
(`store.picks = ids.join(",")`), not only in `unloading()`.

Confirmed on the device: after the user ticked two sessions, the file held the
13 expected ids. The log prints a deprecation notice for the labs `Settings`
type, which is harmless.

Pre-ticked defaults that the user may untick use a second key: `seeded` lists
the ids already applied once, so they are not re-added at the next launch.

The UI process also runs with `QML_XHR_ALLOW_FILE_READ=1` and
`QML_XHR_ALLOW_FILE_WRITE=1`, so `XMLHttpRequest` on local files is another
option. It was not used.

### Data and libraries as JavaScript

- Data: a generated file starting with `.pragma library`, then
  `var events = [...];`, imported as `import "events.js" as Data`. 521 records
  with descriptions give a 448 kB `resources.rcc`.
- Third-party JS: a plain script that defines a top-level `var` imports as
  is. `qrcode-generator` works unchanged: `QR.qrcode(0, "M")`, `addData`,
  `make`, `getModuleCount`, `isDark(row, col)`. Its UMD footer is inert in
  QML. The log prints `qt.qml.usedbeforedeclared` warnings for it, harmless.

### QR code without Canvas

Dark modules are merged into horizontal runs and drawn with a `Repeater` of
black `Rectangle` items, each `len * cell` wide, with a 4-module quiet zone.
The cell size is `Math.floor(1040 * u / (modules + 8))`. A 207-character URL
(26 ids) gives a 61-module code at 15 px per module.

## Test on the PC before deploying

The tablet screen cannot be seen over SSH, so the app is rendered locally with
the software backend, which is also what an e-ink device uses. ^[inferred]

`test.qml` wraps the root item in a 1404 x 1872 `Window`, passes a writable
`settingsFile`, then drives the app through its states with a `Timer` and
saves one PNG per state with `grabToImage`.

```sh
cd apps/fost-paris
QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
  /usr/lib/qt6/bin/qml test.qml -- /path/to/output-dir
```

The root item exposes `settingsFile` as a property so that the harness can
point it away from `/home/root`.

The QR screenshot is decoded as a check:

```python
import cv2
value, _, _ = cv2.QRCodeDetector().detectAndDecode(cv2.imread("qr.png"))
```

Host Qt was 6.12.0 against 6.8.2 on the device, with no incompatibility for
this subset of QML.

## Build and deploy

```sh
/usr/lib/qt6/rcc --binary --no-compress -o output/resources.rcc application.qrc
```

`--no-compress` avoids depending on zstd support in the device's Qt.
^[inferred]

`deploy.sh [host]` does the rest:

1. regenerate `ui/events.js` and `icon.png`;
2. build `output/`;
3. `scp` `manifest.json`, `icon.png` and `resources.rcc` to
   `/home/root/xovi/exthome/appload/fost-paris/`;
4. `systemctl restart xochitl`.

Checks in `journalctl -u xochitl`:

- right after the restart: `[AppLoad]: Loaded app root .../appload//fost-paris`.
  This proves the manifest parsed and the resource file registered.
- when the user opens the app: `[AppLoad]: Loading "qrc:/<random>/ui/Main.qml"`.
  QML errors (`is not a type`, `ReferenceError`, `TypeError`) only appear at
  this point, because the QML is not parsed before launch.

The AppLoad launcher has a reload button that rescans applications without
restarting the UI. It was not tested here.

## Hand-off to a phone

The app cannot reach Google Calendar. The QR code carries a link to a web page
that can: `https://<page>#sel-<id>-<id>-...`.

- The fragment may only contain letters, digits and hyphens, so ids are joined
  with hyphens.
- The page reads the fragment, ticks those events and shows one
  "add to Google Calendar" link per event.
- A Google Calendar link (`calendar/render?action=TEMPLATE`) creates exactly
  one event. There is no multi-event link. For a batch, the page exports a CSV
  in Google Calendar's import layout (`Subject`, `Start Date`, `Start Time`,
  `End Date`, `End Time`, `All Day Event`, `Description`, `Location`,
  `Private`). The artifact file-save capability refuses the `.ics` extension
  and accepts `.csv`.

The page follows a simple report layout: one dataset, a filterable list, a
map.

## Alternative that was set aside

A PDF with printed tick boxes, annotated with the pen, then read back over SSH
by parsing the `.rm` stroke files with the Python `rmscene` library. It was
dropped for three reasons: a PDF cannot compute a QR code from pen strokes,
the tablet has no Python so the read-back needs the PC, and the stroke to box
mapping was only validated on synthetic data. The scripts remain in
`apps/fost-paris/` (`make_pdf.py`, `rm_push.sh`, `rm_read.py`).

## Check on the device

After deploying, open the app on the tablet and read it back with
`tools/rm-screenshot` and `rm-tap`, view by view, before
calling it done. Procedure: [[skills/remarkable-screenshot-and-tap-over-ssh]].

## Limits

- Launching the app and tapping need a person at the tablet.
- Stylus input is untested.
- AppLoad itself only exists while xovi is loaded, see the reboot note in
  [[entities/remarkable-2-tablet]].
- 2026-12-04: AppLoad does not call `unloading()` when an app closes: the log shows `window.qml:537: TypeError: Cannot read property 'unloading' of null` (seen for patience, tactiques, wiki). Persist on every change and in the Close handler. See [[skills/remarkable-patience-solitaire]].

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-apps-in-sidebar]]
- [[synthesis/remarkable-hardware-constraints-x-appload-ux]] — hardware physics → UX conventions synthesis
- [[skills/remarkable-immich-photos-client]] — rail with view-dependent slots, removal prompt answered in the rail, offline views

## Addendum 2026-12-04 (Hublot session)

- Bundled JSON (1.4 MB) loads from the resource file with `XMLHttpRequest` on `Qt.resolvedUrl("data/")` plus `JSON.parse`; about 3 s for load and first paint on the tablet. Tests need `QML_XHR_ALLOW_FILE_READ=1`.
- Delegates that call a `.pragma library` do not re-evaluate when the library fills later: read saved settings into list models only after the data has loaded, or the list keeps placeholder text.
- An id that matches a member of a child item (`view`, `top`, `right`) silently binds to the child's property; `qmllint` reports `id-shadows-member`, treat it as an error.
- An updated `resources.rcc` of an app already listed is served the next time the app opens (AppLoad unloads resources at close); only a new app needs a restart or reboot to be listed.
- 2026-12-04 (Casse-têtes session): a `WorkerScript` whose source is an ES module (`logic/worker.mjs`) importing other `.mjs` files works on the tablet, which lets node tests and QML share the same logic. QML JavaScript on the tablet ran search-heavy code 300 to 4000 times slower than node on the laptop: log timings from a first install before choosing what runs on the device. A home-grid launch after its Refresh served the build registered at that Refresh, not newer files. ^[ambiguous]
- 2026-12-04 (Tactiques): Canvas `ctx.path = "<svg path data>"` works on the tablet, but a `ctx.transform()` set around the assignment misplaced a shape (a knight's eye drawn two squares away). Bake SVG transforms into absolute path data at build time. Persisted references to bundled data need an id, not only an index: regenerated data moved a saved puzzle. See [[skills/remarkable-tactiques-chess-puzzles]].

- 2026-12-04 (GitHub app): every `.qml`/`.js` file must be listed in `application.qrc`. PC tests load `ui/` from disk and pass without it; on the tablet the parent fails with "X is not a type" and AppLoad leaves a blank full-screen window that only a UI restart removes. Check it in the test task (loop over `ui/*` and grep the qrc). See [[skills/remarkable-github-client]].
- 2026-12-04 (Wiki): `console.info` and `console.log` from an AppLoad app never reach `journalctl -u xochitl`; `console.warn` does. Log on-device timings as warnings. See [[skills/remarkable-wiki-zim-reader]].

- 2026-12-04 (Esquisse): injected pen strokes reach QML as unsynthesized mouse events (MouseArea), not a Stylus handler, and pen hover shows as button-less mouse moves; an overlay with its own rail over the main rail must disable the main one (TapHandler taps pass through); cut long lines into Canvases of at most ~240 px a side (a page-sized Canvas is ~9 MB). [[skills/remarkable-esquisse-co-drawing]]

- 2026-12-04 (Atelier): an AppLoad QML app gets no pen pressure and no tilt. Injected pen events reached QML only as plain mouse events, QML event points have no tilt property, and qtfb forwards the pen with a constant pressure of 100. An app that needs pressure, tilt or the eraser end runs as a qtfb external app and reads `/dev/input/event1` itself, see [[skills/remarkable-atelier-drawing-app]].

- 2026-12-04 (Monde): a pen-drawing `MouseArea` inside an AppLoad window needs `preventStealing: true`; without it only the press arrived and the AppLoad window's handlers took every move (the same QML drew fine on the PC). A `Repeater` over an int rebuilds all delegates when the int grows: append to a `ListModel` for progressively added Canvas items. [[skills/remarkable-monde-generated-world]]
