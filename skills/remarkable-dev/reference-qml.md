# QML that works on the device

## Manifest and root item

```json
{
    "id": "myapp",
    "name": "My App",
    "entry": "/ui/Main.qml",
    "loadsBackend": false,
    "supportsScaling": true,
    "canHaveMultipleFrontends": false
}
```

- `supportsScaling: true`, and multiply every size by
  `s = width / 1404`. With `false`, AppLoad lays the app out at Paper Pro
  size (1620 x 2160) and scales it down, which blurs text on the rM2.
- `application.qrc` without a prefix, so `ui/Main.qml` in the resource file
  matches `"entry": "/ui/Main.qml"`.
- The root item declares `signal close` (emit it to leave) and
  `function unloading()`. Do not rely on `unloading()`: on AppLoad v0.4.2 it
  was often not called (`Cannot read property 'unloading' of null`). Save
  state on every change.

```qml
pragma ComponentBehavior: Bound
import QtQuick 2.15
import Qt.labs.settings 1.0

Rectangle {
    id: root
    signal close
    function unloading() {}
    anchors.fill: parent
    color: "white"
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1
}
```

Build: `$(qmake6 -query QT_INSTALL_LIBEXECS)/rcc --binary --no-compress -o resources.rcc application.qrc`.
`--no-compress` avoids depending on the device Qt's zstd support. On some
distros `/usr/bin/rcc` and `/usr/bin/qmllint` are Qt 5: always go through
`qmake6 -query`.

## Things that fail silently on the device

| Trap | Symptom | Do instead |
|---|---|---|
| A file missing from `application.qrc` | blank full-screen window, only a UI restart removes it | test task greps every `ui/*` in the qrc |
| `QtQuick.Shapes` (`Shape`, `PathLine`) | draws nothing (software renderer) | `Canvas` with `onPaint` |
| Absolute `qrc:/ui/...` | not found: resources mount under a random prefix | relative imports, `Qt.resolvedUrl` |
| Property named `top`, `data`, `states`, `scale`, `focus` | "Did not load any objects" | other names |
| id that matches a child member (`view`, `top`, `right`, `text`, `status`) | binds to the child's property | rename; treat `qmllint` `id-shadows-member` as an error |
| `ctx.transform()` around `ctx.path = "<svg>"` | shape drawn in the wrong place | bake transforms into the path at build time |
| Pen-drawing `MouseArea` without `preventStealing: true` | only the press arrives; works on the PC | set `preventStealing: true` |
| `console.log` / `console.info` | never reaches `journalctl` | `console.warn` |
| `Settings` without `fileName` | writes into the stock UI's own settings | explicit `fileName` under `/home/root/.config/` |

## Drawing

- `Canvas` (2D context) works, including `ctx.path = "<svg path data>"`.
- A page-size Canvas costs about 9 MB. For long drawings, split into
  Canvases of about 240 px a side.
- A `Repeater` over an int rebuilds every delegate when the int grows:
  append to a `ListModel` instead.
- QR codes: the plain `qrcode-generator` JS library imports unchanged;
  draw dark runs as `Rectangle`s in a `Repeater`, with a 4-module quiet
  zone.

## Data and libraries

- Generated data as `.pragma library` JS (`var items = [...]`), imported
  with `import "data.js" as Data`. 500 records with text is about 450 kB of
  `resources.rcc`, fine.
- Bigger JSON in the resource file: `XMLHttpRequest` on
  `Qt.resolvedUrl("data/x.json")` plus `JSON.parse`. 1.4 MB took about 3 s
  to load and paint. Tests need `QML_XHR_ALLOW_FILE_READ=1`.
- Delegates bound to a `.pragma library` do not re-evaluate when the
  library fills later: load data first, then fill models.
- Saved references to bundled data need a stable id, not an index:
  regenerated data shifts indexes.
- Network straight from QML: `XMLHttpRequest` works for simple JSON APIs
  (HTTPS included). Use a backend for parallel requests, HTML, images.

## Persistence

```qml
Settings {
    id: store
    fileName: root.settingsFile   // "/home/root/.config/myapp.ini"; tests override it
    category: "myapp"
    property string items: "[]"
}
```

Store JSON strings. Expose `settingsFile` as a root property so tests point
it at a temp file. The deprecation warning for labs `Settings` is harmless.

## Performance

QML JavaScript on the tablet ran search-heavy code 300 to 4000 times slower
than node on a laptop. Log timings (`console.warn`) from a first install
before deciding what runs on the device.

- A `WorkerScript` whose source is an ES module (`worker.mjs`) importing
  other `.mjs` files works: node tests and QML share the same logic.
- Laying out a thousand `Text` items in one handler freezes the screen.
  Queue and add 30 at a time from a 20 ms `Timer`: the first page shows at
  once.

## Updating an installed app

- A new app is listed only after a UI restart (or the launcher's refresh,
  if a home-screen patch provides one).
- An updated `resources.rcc` of a listed app may be served only after the
  library is reloaded. When in doubt, restart the UI with `rm-restart-ui`
  before testing.
