# Atelier

Drawing and painting app for the reMarkable 2 (firmware 3.24, xovi +
AppLoad). AppLoad app id `atelier`, name "Atelier", French interface.

It reads the pen straight from the digitizer, so brushes get the full
pressure range (4096 levels), the tilt and the eraser end, which an AppLoad
QML app does not receive. It draws its own interface into AppLoad's qtfb
framebuffer.

## What it does

- Brushes: Crayon (paper grain, side shading when the pen is tilted),
  Encre (size from pressure), Feutre (chisel along the tilt, no build-up
  inside one stroke), Fusain (coarse grain), Aérographe (spray of single
  dots, a dither that suits 16 greys), Gomme, Estompe (smudge), Mélanger
  (soften), and three procedural sketch brushes: Hachures (hatching fixed
  to the page, cross-hatch above 60 % pressure), Fils (construction threads
  between nearby points of the stroke), Gribouillis (looping scribble),
  Pointillé (stipple).
- The eraser end of the Marker erases whatever brush is selected.
- 16 greys plus a pipette, sizes 1 to 160 px, opacity 25 to 100 %.
- Layers: 3 at start, up to 6; add, delete, move, merge down, clear,
  hide, opacity.
- Symmetry: mirror vertical, mirror horizontal, four-way, radial 6 and 8,
  around the page centre (ticks on the page edges mark it).
- Page of 2408 x 3744 px (twice the canvas area), shown whole at 50 %,
  zoom 25 % to 400 % (snaps to 50/100/200/400 %).
- Display dithered to the panel's 16 greys (4 x 4 ordered dither).
- Unlimited undo and redo (compressed tile snapshots; past 64 MB they go to
  a file).
- Autosave 2 s after the last input and on close; several drawings, each
  with a thumbnail, under `Dessins`.
- Export to PNG in `/home/root`, or to the notebooks as a one-page PDF
  document. xochitl reads its library at start only, so the document shows
  in "My files" after the next UI restart (checked on the device: listed
  after a restart, not before).
- Every stroke is also logged as input (points with position, pressure,
  tilt and time) next to the pixels, so other tools can read or replay it.

## Storage budget

Atelier may use 200 MB of the tablet in all: drawings, the undo spill file,
PNG exports and the notebook PDFs it created (`Exporter` shows the current
use). It also never writes when `/home` would drop below 1.5 GB free. Past
either limit it refuses the save or export and says why in the rail; it
never deletes a drawing by itself. Space is freed from the app with
`Dessins` → `Supprimer un dessin…` (two taps on the drawing) and
`Exporter` → `Supprimer les PNG` (two taps). Notebook exports are deleted
from "My files" like any document.

## Controls

One column on the right edge, from the bottom: Fermer, Annuler, Rétablir,
Outil, Gris, Taille, Doigt, Écran, Calque, Vue, Symétrie, Exporter,
Dessins. Buttons show their current value. Pickers open at the bottom of
the canvas against the rail; single-choice pickers close on a choice,
`Taille` and `Calques` stay open until `OK`, the button again, or a tap on
the canvas.

| Gesture | Effect |
|---|---|
| Pen on the canvas | current brush; the eraser end erases |
| Pen or finger on the rail or a picker | tap |
| One finger on the canvas | `Doigt` setting: Peindre (default, current brush), Estomper, Mélanger or Rien; starts after 80 ms or 10 px |
| Two fingers | pan and pinch zoom; the page outline follows the fingers, the drawing is redrawn on release |
| Two fingers tapped together | undo |
| Finger swipe up from the bottom 60 px | close (saves first) |
| Touch while the pen hovers | ignored (palm) |
| `Écran` | full flashing refresh, against ghosting |

The finger paints with the current brush by default; `Doigt` → `Rien`
keeps fingers for gestures only. Touches are ignored while the pen hovers
(palm). A second finger landing during a finger stroke rolls that stroke
back and starts pan and zoom. The rail shows the last input (`stylet 0.42
· 36°` is pressure and altitude, `gomme` the eraser end).

## Measured on the device

Spike run on 2026-12-04 on the tablet, before the design, with the tools
in `spike/`. Pen strokes were injected into `/dev/input/event1` by
`spike/probe`; latency is the time from writing the event to the first
changed pixel in xochitl's screen image (`/proc/<pid>/mem`, as
`rm-screenshot` reads it). The e-ink waveform that follows is not included
and cannot be seen over SSH.

### Input reaching each path

| Data | evdev (`event1`, `event2`) | qtfb external app (what AppLoad forwards) | AppLoad QML app |
|---|---|---|---|
| Pen position | yes | yes, ±1 px of evdev | as a plain mouse event (`source 0`) |
| Pen pressure | 0-4095 | constant 100 (Qt's 1.0) for an injected pressure of 2500 | no (mouse) |
| Pen tilt | X and Y, ±9000 (hundredths of a degree) | no | no, and QML's event point has no tilt property |
| Hover distance | 0-255 | no | not tested |
| Eraser end | `BTN_TOOL_RUBBER` declared | no (`devId` 0 for both ends) | not tested |
| Finger pressure | `ABS_MT_PRESSURE` 0-255 | no (`d` = 0) | not tested |
| Finger contact size | `TOUCH_MAJOR`/`MINOR` 0-255, orientation ±127 | no | not tested |

The injected pen reached QML only as mouse events, never through the
stylus `PointHandler`. A real pen may behave differently (Croquis saw
stylus handler events with a 0,0 press position); this was not measured.

Values the hardware actually produces (real pressure curve, real tilt
range, report rate, finger pressure and contact size) need a person
drawing and touching: `spike/probe penstats|touchstats SECONDS` logs them,
and no real strokes or touches were recorded during this session.

### Latency, pen event to ink in xochitl's screen image

Medians of 10 to 12 pen-downs and of 600 columns along a 600 px/s stroke.
Each row is one run; runs vary by ±50 ms with what else the tablet is
doing (other AppLoad apps and backends were running).

| Path | Pen down to ink | Lag along a stroke |
|---|---|---|
| qtfb, one update per pen report | 68-88 ms | 151-165 ms |
| qtfb, updates merged every 12-25 ms | 65-82 ms | 95-101 ms |
| qtfb, merged every 50 ms | 81 ms | 141 ms |
| qtfb, every update full screen (20 ms) | 75 ms | 90 ms |
| qtfb, `UI` waveform instead of `Pen` (20 ms) | 73 ms | 198 ms |
| QML `Canvas` drawn from mouse events | 138 ms | 292 ms |
| Atelier (Encre, no symmetry), two runs | 135-296 ms | 220-253 ms |

Atelier is slower than the bare qtfb spike. It logs its own share at exit
(`pen report to update sent`): median 24 ms, p90 200 ms, max 333 ms in
the last run, so occasional stalls in the app add to xochitl's time.
Finding them needs profiling on the device; not done.

The fastest pen-down seen through qtfb was 25-37 ms: that is xochitl's own
cost to repaint the qtfb item. One update per pen report made xochitl's UI
thread fall behind (qtfb pen events then arrived in bursts 145 ms late), so
Atelier merges updates every 20 ms. Full-screen versus partial updates and
`Pen` versus `UI` waveforms gave no difference larger than the run-to-run
spread in xochitl's image; the cost of the partial e-ink refresh itself
(waveform time on the panel) was not measurable from software.

### Choice

qtfb with direct evdev reading: it is the only path with real pressure,
tilt and the eraser end, and it was also faster than a QML `Canvas`.

## How it works

- `cmd/atelier`: connects to qtfb (`QTFB_KEY` from AppLoad) twice, reads
  `/dev/input/event1` and `event2`, and runs one loop that applies input,
  renders, and sends dirty rectangles at most every 20 ms.
- Waveform: the window uses xochitl's `UI` mode (clean greys and text) and
  switches to the fast `Pen` mode while the pen is near the screen or a
  finger draws; after a second of calm it goes back to `UI` and re-sends
  what was drawn meanwhile. `Pen` binarises greys, which made the whole
  interface look rough when it was used all the time. Mode changes go
  through the second connection, because AppLoad sleeps 1 s on a
  connection after each change.
- Focus gate: evdev also sees input meant for other windows. A pen stroke
  draws at once and is rolled back if qtfb does not forward its press
  within 2 s (qtfb lags by hundreds of milliseconds while xochitl is
  busy); after a rollback, strokes wait for their press until qtfb input
  comes again.
- Finger strokes take their points from `event2`: qtfb drops intermediate
  finger moves while xochitl is busy (gaps of 140 to 450 px were traced),
  which drew straight segments. qtfb touches still decide taps, gestures
  and which finger draws. AppLoad also re-sends a release and a press for
  every finger when another lands; a press within 80 ms of the same
  finger's release continues it.
- `internal/paint`: layers of 128 x 128 tiles (lightness + alpha, nil
  when empty), "over" blending with stochastic rounding so faint paint
  still builds up in 8 bits, a flat composite of the page, the view
  (box-filtered below 100 %, then dithered), undo.
- `internal/brush`: dab engine (spacing, pressure, tilt altitude and
  azimuth), wash mode (coverage is the maximum within a stroke), smudge,
  procedural brushes, symmetry as independent copies of a stroke.
- `internal/app`: rail, pickers, input logic, persistence, exports.
- `internal/ui`: text (Noto Sans from the tablet, Go fonts elsewhere) and
  drawing helpers.
- Raw tilt X runs along the screen's vertical axis and tilt Y along the
  horizontal; the app maps them to page directions. The sign of each axis
  was not checked with a real pen: if shading leans the wrong way, swap a
  sign in `docSample` (`internal/app/input.go`).

## Files on the tablet

| Path | Content |
|---|---|
| `/home/root/xovi/exthome/appload/atelier/` | `atelier` binary, `external.manifest.json`, `icon.png` |
| `/home/root/.local/share/atelier/settings.json` | brush, sizes, grey, finger mode, symmetry, current drawing |
| `/home/root/.local/share/atelier/drawings/<id>/` | `doc.json`, `L<layer>/<tile>.t` (flate), `thumb.png`, `strokes.jsonl` |
| `/home/root/.local/share/atelier/notebooks.txt` | ids of the notebook documents Atelier created (counted in the budget) |
| `/home/root/.local/share/atelier/undo.bin` | undo history past 64 MB, rewritten each session |
| `/home/root/atelier-YYYYMMDD-HHMMSS.png` | PNG exports |
| `/home/root/.local/share/remarkable/xochitl/<uuid>.{pdf,content,metadata}` | notebook exports |

## Stroke log

`strokes.jsonl` holds one JSON object per line, in order:
`{"op":"stroke","stroke":{...}}`, `{"op":"undo"}` or `{"op":"redo"}`. A
stroke (`brush.Record`) carries `brush` (name as shown), `size` and
`opacity` (document pixels, 0..1), `value` (lightness 0 black..255),
`layer` (layer id), `symmetry` (name), `finger` (true for a finger
stroke) and `points`: `x`, `y` (document pixels, before symmetry), `p`
(pressure 0..1), `tx`, `ty` (tilt in degrees along the page axes) and `t`
(milliseconds since the stroke started). Replaying the points through
`brush.NewGroup` with the same settings paints the stroke again (pixels
may differ by a grey level: rounding is randomised). Layer operations are
not logged.

## Develop

```sh
mise run test     # go vet + go test
mise run shots    # same, plus screenshots of every view in build/shots
mise run build    # build/atelier for armv7
mise run deploy   # copy to the tablet; never restarts the UI
mise run probe    # spike/probe for the tablet
mise run logs     # follow Atelier's log lines on the tablet
```

The tests drive the app the way the tablet does (pen reports, qtfb pen and
touch messages) and check the rail layout rule, the focus gate, undo, the
pickers, finger and two-finger gestures, the close swipe, save and reload,
and the exports.

A first install needs AppLoad to rescan: the home grid's Refresh tile
lists it in the grid, the home strip only after a UI restart through
`tools/rm-restart-ui --wait`. Later deploys replace the
binary and take effect at the next launch.

`spike/` holds the measurement tools: `probe` (input capabilities, passive
pen and touch statistics, pen injection, latency against xochitl's screen
image), `qtfbspike` and `qml` (the two minimal apps compared above).

## Not verified

- Real pen: pressure curve feel, tilt directions, eraser end, report rate;
  only injected events were used.
- Finger strength from touch pressure: real fingers reported pressure 37
  to 93 and contact size 0 to 17 (logged on 2026-12-04); full strength at
  120 is a guess.
- Big brushes are slow on the tablet: a 160 px Crayon costs 60 to 400 ms
  per pen report, so the ink lags behind fast strokes
  (`go test ./internal/brush -bench .` measures it on the PC).
- Two-finger pan and zoom on the device (`rm-tap` drives one finger); it
  is covered by tests on the PC.
- How greys look in the `Pen` waveform on the panel during a stroke.
