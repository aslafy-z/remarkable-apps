---
title: >-
  reMarkable 2: Atelier, a pressure and tilt drawing app (qtfb + evdev)
category: skills
tags:
  - topic/remarkable
  - topic/evdev
  - topic/go
  - topic/e-ink
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T02:45:00Z
updated: 2026-12-04T03:10:00Z
summary: >-
  Painting app for the rM2: only a qtfb app reading evdev gets pen pressure, tilt and the eraser end; measured input paths and ink latency, design, device checks, lessons.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-qtfb-shim-touch-debugging]]"
    type: extends
  - target: "[[skills/remarkable-croquis-sketch-recognition]]"
    type: related_to
---

# reMarkable 2: Atelier, a pressure and tilt drawing app

Atelier is a drawing and painting app for the tablet described in
[[entities/remarkable-2-tablet]]: sources in `apps/atelier/`,
AppLoad id `atelier`, French interface, one static Go binary run by AppLoad
as a qtfb external application. The README there holds the full measured
tables; this page keeps what the next tablet app needs.

## Which path delivers the pen

Measured on 2026-12-04 with pen events injected into `/dev/input/event1`
and the screen read back from xochitl's memory:

| Data | evdev direct | qtfb (AppLoad forwards) | AppLoad QML app |
|---|---|---|---|
| Pressure | 0-4095 | constant 100 | none, pen arrives as a plain mouse (`source 0`) |
| Tilt | X/Y ±9000 (centi-degrees) | none | none, and QML event points have no tilt |
| Eraser end | `BTN_TOOL_RUBBER` | none (`devId` 0) | not tested |
| Hover distance | 0-255 | none | not tested |
| Finger pressure, contact size | `ABS_MT_PRESSURE`, `TOUCH_MAJOR/MINOR` 0-255 | none | not tested |

So a drawing app with pressure has to read evdev itself. evdev also sees
input meant for other windows (AppLoad can minimise the app), hence a
**focus gate**: a pen stroke is accepted only if qtfb forwards a pen press
for it; while qtfb has forwarded anything in the last 5 s, the stroke draws
at once and is rolled back if its press does not come within 600 ms.

Wacom axes against the portrait screen: `x = rawY * 1404 / 15725`,
`y = (20966 - rawX) * 1872 / 20966` (checked: evdev-mapped and qtfb
positions agree within 1 px). Tilt signs were not checked with a real pen.

## Ink latency

Pen event written to first changed pixel in xochitl's screen image (the
panel waveform after that is not visible over SSH); medians:

| Path | Pen down to ink | Lag along a 600 px/s stroke |
|---|---|---|
| qtfb, one update per pen report | 68-88 ms | 151-165 ms |
| qtfb, updates merged every 12-25 ms | 65-82 ms | 95-101 ms |
| QML `Canvas` from mouse events | 138 ms | 292 ms |
| Atelier (Encre), two runs | 135-296 ms | 220-253 ms |

Runs vary by ±50 ms with the tablet's load (other apps and backends). The
floor through qtfb is 25-37 ms, xochitl's cost to repaint the qtfb item.
Atelier logs its own share at exit: median 24 ms but p90 200 ms, so the app
still has stalls to profile on the device.

## qtfb facts worth reusing

- Protocol (`rm-appload/src/qtfb/common.h`): 24-byte records on
  `/tmp/qtfb.sock` (`SOCK_SEQPACKET`), key from `QTFB_KEY`, shared memory
  `/dev/shm/qtfb_<key>` RGB565 1404 x 1872 for type `FBFMT_RM2FB`. A Go
  client is `internal/qtfb` (no cgo).
- Refresh modes map, through the device's hashtab, to xochitl's
  `Epaper.ScreenModeItem` modes: UFAST = `Pen`, FAST = `Mono`,
  ANIMATE = `Animation`, CONTENT = `Content`, UI = `UI` (default).
  AppLoad sleeps 1 s on the connection after each mode change, so pick one
  at start.
- AppLoad logs every partial update (`Updated region …`) to the journal.
- `rm-screenshot` sees qtfb apps: the qtfb item is composed into xochitl's
  screen image.
- An app that exits on its own (Fermer) closes its AppLoad window cleanly
  (`Process … finished with exit code 0`).

## Design that held

- Page 2408 x 3744 (twice the canvas area) shown whole at 50 %; layers of
  128 x 128 tiles (lightness + alpha, nil when empty), flat composite,
  box-filtered view dithered to the 16 panel greys (4 x 4 Bayer).
- "Over" blending with stochastic rounding, so faint airbrush paint still
  builds up in 8 bits.
- Undo as flate-compressed before/after tile copies; layer list and
  properties in the same action.
- Rail on the right (Fermer, Annuler, Rétablir, Outil, Gris, Taille,
  Doigt, Écran, Calque, Vue, Symétrie, Exporter, Dessins), pickers at one
  fixed place at the bottom against the rail ([[skills/remarkable-eink-touch-app-ux-rules]],
  [[skills/remarkable-app-ux-preferences]]). Finger paints by default (alex expected fingers to draw; the first version defaulted to `Rien`), a second
  finger rolls a finger stroke back, two fingers pan and zoom with an
  outline only, two-finger tap undoes.
- Strokes are also logged as input records (`strokes.jsonl`: points with
  x, y, pressure, tilt, time) so another app can replay them.
- Storage: 200 MB budget and a 1.5 GB free floor, refusals shown in the
  rail, deletion only on the user's two taps
  ([[synthesis/remarkable-app-storage-audit]]).

## Checked on the device (2026-12-04)

With injected pen strokes (`spike/probe wave`, pressure ramps, tilt, the
eraser end) and `rm-screenshot`: pressure widens the ink, eraser end
erases, Fusain/Aérographe/Hachures with radial symmetry, finger taps in
every picker, Calques panel, PNG export, notebook PDF export (appears in My
files with its thumbnail after the next UI restart, never before: xochitl
reads its library at start), autosave and reopen with settings, swipe-up
close, Fermer, the entry in the home strip after a restart.

Not verified: a real pen (feel, tilt directions, report rate), real finger
pressure and contact size, two-finger pan and zoom on the device, how
greys look in the `Pen` waveform.

## Lessons learned

- **Measure the input path before designing.** Croquis and Flipper had
  assumed the pen reaches QML usefully; the spike showed the injected pen
  arrives as a mouse with no pressure, and qtfb forwards a constant 100.
  ^[inferred] Esquisse saw the same in QML.
- **One update message per pen report overloads xochitl.** Its UI thread
  fell behind and qtfb input then came in bursts 145 ms late. Merge dirty
  rectangles for about 20 ms.
- **Never merge dirty rectangles into one box.** A stroke plus the rail,
  or the eight copies of a radial symmetry, became a full-page
  recomposite per pen report: about a minute of backlog on the device. Keep
  a list, merge only overlapping rectangles, and render once per batch of
  input rather than per report.
- **Keep text rendering off the ink path.** Redrawing the status block
  (font rasterisation) at pen-down delayed the first ink; draw it when the
  pen lifts and cache rendered strings.
- **Per-pixel map lookups dominate brush cost** (undo bookkeeping per
  written pixel); cache the last tile. `math.Max`/`math.Min` in per-pixel
  code are several times slower than plain comparisons.
- **Settings persist into measurements.** A latency run after a test route
  measured Hachures with 8-way symmetry because the app reopened with the
  last settings. Reset the tool and symmetry before measuring.
- **A panel over the canvas must take its touches.** Finger taps inside a
  picker were classed as canvas touches and ignored; pen taps worked, so PC
  tests that only tapped with the pen missed it.
- **The tablet is shared and busy.** It rebooted twice during the session
  (other sessions' restarts), the launcher changed between screenshots,
  and another app was left open once. Take one screenshot inside the lock
  and stop if the screen is not the expected one
  ([[skills/remarkable-screenshot-and-tap-over-ssh]]).
- **The home grid's Refresh tile is enough to try a new app**; the strip
  only updates after a UI restart ([[skills/remarkable-ui-restart-rule]]).
- **Passive input loggers lose their summary on reboot**; print each
  contact as it ends.
- **A batched device route must stop when the app is not on screen.** The
  app crashed 0.5 s after launch, the batch went on tapping the home
  screen, opened a book and injected pen strokes into it as annotations.
  They were removed with the reader's undo (its history held exactly those
  13 strokes). Guard every batch: the process runs and its own UI is in the
  screenshot, else release the lock and stop.
- **64-bit atomics on a plain `int64` struct field panic on armv7** (not on
  amd64, so PC tests pass). Use `atomic.Int64` and run the tests with
  `GOARCH=386` too.
- **Notebook documents written into xochitl's folder appear after a UI
  restart only.**

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[synthesis/remarkable-app-storage-audit]]
- [[skills/remarkable-croquis-sketch-recognition]]
- [[skills/remarkable-chess-appload-app]]
- [[skills/remarkable-qtfb-shim-touch-debugging]]
- [[skills/remarkable-esquisse-co-drawing]]
- [[concepts/remarkable-app-ux-guidelines]]

## Second round of device feedback (2026-12-04 afternoon)

- alex found the interface "brouillon": the `Pen` waveform binarises greys, so antialiased text and grey UI looked rough. The window now stays in `UI` and switches to `Pen` only while the pen is near or a finger draws, through a second qtfb connection (AppLoad accepts several per framebuffer and sends each a copy of the input).
- Fingers drew only straight lines: qtfb drops finger moves while xochitl is busy (traced gaps of 140-450 px), so finger strokes now read `/dev/input/event2`, bound to the only finger down. Real fingers reported pressure 37-93, contact size 0-17.
- The first stroke after a pause took up to 1.6 s: the focus gate waited for qtfb's press, which lags under load. The gate now trusts by default and rolls back within 2 s.
- A CPU profile on the device (pprof behind a flag file) showed the app at 12 % CPU during a 1.6 s lag: the loop was waiting, not computing. Profile before optimising.
- Big brushes are the remaining cost: about 250 ns per painted pixel on the Cortex-A7.
