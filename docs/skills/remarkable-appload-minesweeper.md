---
title: "reMarkable 2: Minesweeper as a frontend-only AppLoad app"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/workflow
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T03:05:00Z
updated: 2026-12-02T03:05:00Z
summary: >-
  Minesweeper ("Démineur") for the reMarkable 2 in apps/minesweeper: pure-JS rules tested with qmltestrunner, 432-cell board drawn with plain rectangles, one touch area for the whole board, tap/long-press flags, saved game and records; loads on the device without QML errors, gameplay confirmed on the tablet by the user.
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.9
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: related_to
---

# reMarkable 2: Minesweeper as a frontend-only AppLoad app

Third frontend-only AppLoad app after the session picker of
[[skills/remarkable-appload-qml-app]], on the tablet described in
[[entities/remarkable-2-tablet]]. Sources: `apps/minesweeper/`,
app id `minesweeper`, installed in
`/home/root/xovi/exthome/appload/minesweeper/`. `mise run test|shots|deploy|logs`.

**State on 2026-12-02:** 19 QML tests pass (logic and UI), screenshots
checked at 1404x1872, deployed and listed by AppLoad (`Loaded app root
.../minesweeper` after the UI restart). Opened on the tablet at 03:01: the
journal shows `Loading "qrc:/<random>/ui/Main.qml"` with no QML error, only
the labs `Settings` deprecation notice, and the app wrote its `.ini`. So
Qt 6.8.2 accepts `pragma ComponentBehavior: Bound` and the rest. The user
then confirmed on the tablet that taps, long press and flags work.

## Design

- Rules in `ui/Logic.js` (`.pragma library`), independent of the UI: a game
  is a plain object with `mine[]`, `adj[]`, `state[]` (hidden, open, flag).
  Mines are placed on the first tap, away from that cell and its
  neighbours, so the first tap always opens an area. Flood fill with an
  explicit stack, chord on numbers, win flags the remaining mines.
- Save format for a game in progress: `cols:rows:mines:placed:<one digit per
  cell>` with digit `4*mine + state`, kept in `Qt.labs.settings`
  (`/home/root/.config/minesweeper.ini`) with the level, elapsed time, tap
  mode and best time per level.
- Levels sized for a finger on a 1404 px screen minus a 200 px control
  column: 9x12, 12x16, 15x20, 18x24; expert cells are 67 px (about 7.5 mm).
- One-handed layout reused from Kube and Streamline: control column on the
  right, stacked from the bottom (`Rail.qml`, `RailButton.qml`), `Fermer`
  at the bottom, swipe up from the bottom edge closes (`EdgeClose.qml`).
  The level picker replaces the column's buttons, with `Retour` in
  `Fermer`'s place.
- Gestures: tap opens, long press (450 ms) flags, a toggle swaps them for
  people who prefer flagging by tap.

## Techniques worth reusing

- **Mutated JS object in a `var` property does not notify.** The board
  binds to two derived values replaced after each move: `cells` (one code
  per cell from `Logic.view()`) and `info` (a fresh object with counters).
  Reassigning the same object to itself is not a reliable notification.
- **Many cells, few items.** 432 `Rectangle` cells placed by index (no
  `Grid`, so no polish wait in tests), shapes in `Loader`s active only for
  flags and mines, and a single `TapArea` over the whole board that maps
  the press position to a cell.
- **Shapes without Canvas, Shapes or glyphs.** Mine: a circle plus four
  rotated bars. Flag pennant: a square rotated by 45 degrees inside a
  clipping `Item` that keeps its left half, flattened with
  `transform: Scale { yScale: 0.6 }`. Wrong flag: two rotated bars.
- **qmllint clean with nested components.** `pragma ComponentBehavior:
  Bound` plus `required property int index` / `required property var
  modelData` in delegates removes the "Unqualified access" warnings. The
  pragma exists since Qt 6.4 and loads on the device.
- **Tests share the settings file.** A UI test that toggles a persisted
  option (tap mode) changes the next test's starting state when the file is
  shared; reset and persist it at the end of the test, or use one file per
  test. The harness builds the path from `StandardPaths.TempLocation`
  (`QtCore`), used in tests only.

## Deploy side effect

`systemctl restart xochitl` (needed for AppLoad to list a new app) also
stops the backends of other AppLoad apps: the journal showed the
`hackernews` and `kube` backend processes ending during this deploy.
`scripts/deploy.sh` restarts only with `RESTART=1`.

There is no `qml` runtime on the device (`/usr/bin`, `/usr/lib/qt6/bin`),
only the offscreen platform plugin, so QML errors cannot be caught over SSH
before someone opens the app.

## Related

- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]]
- [[entities/remarkable-2-tablet]]
