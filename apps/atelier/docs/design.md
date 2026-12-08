# Atelier: design

Drawing and painting app for the reMarkable 2 (1404 x 1872, 226 dpi,
16 grey levels on e-ink, 2 ARMv7 cores). AppLoad app id `atelier`, name
"Atelier". French UI, English code.

## Platform choice (from the spike, see README "Measured on the device")

- qtfb external app (`external.manifest.json`, `"qtfb": true`), one static
  Go binary. AppLoad shows our 1404 x 1872 RGB565 shared-memory framebuffer
  full screen and repaints the rectangles we send.
- Pen read from `/dev/input/event1` directly: X, Y, pressure 0-4095,
  tilt X/Y +-9000 (hundredths of a degree), distance (hover),
  `BTN_TOOL_RUBBER` for the eraser end. Qt forwards the pen to qtfb as a
  mouse with a constant pressure of 100 and no tilt, so qtfb input is only
  used as proof that our window is in front (gate, below).
- Touch: qtfb touch messages (ids, positions in framebuffer pixels) for
  gestures, plus `/dev/input/event2` for contact pressure and size of the
  matching contact.
- Waveform: qtfb refresh mode `Pen` (xochitl `Epaper.ScreenModeItem.Pen`)
  while drawing. Changing mode makes AppLoad sleep 1 s on our connection,
  so the mode is set once at start; a `Rafraîchir` button asks for a full
  refresh to clear ghosting.
- Updates coalesced: one partial update every 20 ms at most, union of the
  dirty rectangles. Measured: stroke lag median 165 ms with one update per
  pen report, 95-101 ms with 12-25 ms coalescing.

## Focus gate

The app reads evdev, which also sees input meant for other windows (the app
can be minimised with AppLoad's gestures). While qtfb has forwarded any
input in the last 5 s, a pen stroke draws at once and is rolled back if
qtfb does not forward its press within 600 ms (observed 2-150 ms after the
evdev event). Otherwise the stroke is buffered until that press arrives.
Touch uses qtfb messages, which only arrive when the window is in front.

## Screen layout

Revised after a design review (finger default, rail order, picker place).

- Rail: 200 px column on the right, separator at x = 1204, buttons
  168 x 84 px, 8 px apart, stacked from the bottom: Fermer, (24 px gap)
  Annuler, Rétablir, Outil, Gris, Taille, Doigt, Écran, Calque, Vue,
  Symétrie, Exporter, Dessins. Buttons carry their state (grey swatch, dot
  at real size, finger mode, zoom, layer, "masqué"). A button with nothing
  to do is dimmed, never hidden.
- Info block at the top of the rail: last input (`stylet 0.42 · 36°`),
  zoom, layer, symmetry, pipette, saved state, last message. Redrawn when
  the pen lifts, never on the ink path.
- Pickers: one fixed place, 430 px wide at the bottom of the canvas
  against the rail, fixed height per picker. Single-choice pickers close on
  a choice; Taille and Calques stay open until OK. A tap on the canvas
  closes a picker without painting. No press flash, no hover cursor; the
  picker area is repainted once on close.
  - Outil: 2 columns of tiles, each with a sample stroke drawn by the brush
    engine (pressure ramp) and the name.
  - Gris: 16 swatches and a Pipette tile (next pen touch picks the grey).
  - Taille: 15 sizes 1 to 160 px as dots at screen size; opacity 25 to 100 %.
  - Calques: one row per layer, top first (thumbnail, name, opacity,
    Visible/Masqué, Opacité); Ajouter, Supprimer, Monter, Descendre,
    Fusionner, Vider. Up to 6 layers, 3 at start.
  - Doigt: Peindre (default), Estomper, Mélanger, Rien.
  - Symétrie: Aucune, Miroir |, Miroir horizontal (label "Miroir —"), Quatre, Radiale 6, Radiale 8.
  - Vue: Ajuster, 50 %, 100 %, 200 %, 400 %.
  - Exporter: PNG in `/home/root`, PDF document in the notebooks.
  - Dessins: Nouveau dessin, the 9 latest drawings with thumbnails.

## Gestures

| Gesture | Effect |
|---|---|
| Pen on canvas | current brush; rubber end erases |
| Pen or finger on rail or picker | tap |
| One finger on canvas | finger tool, after 80 ms or 10 px; never within 60 px of the bottom or 40 px of the rail |
| Second finger during a finger stroke | the stroke is rolled back, pan and zoom start |
| Two fingers | pan and pinch zoom (0.25x to 4x, snaps to 0.5/1/2/4); page outline at 4 Hz, full redraw on release |
| Two fingers landing and lifting together | undo |
| Finger swipe up from the bottom 60 px, a fifth of the height | close (saves first) |
| Touch while the pen hovers or 400 ms after | ignored (palm); the rail still answers |
| Five fingers | AppLoad's own full refresh |

## Document

- Size 2408 x 3744 doc px (twice the viewport), view fits the page at
  50 %. Brush sizes are doc px.
- Layers: 128 x 128 tiles, nil when empty. Pixel = paint lightness (uint8,
  0 black) + alpha (uint8). Paint is blended "over" with stochastic
  rounding so faint airbrush layers still build up in 8 bits.
- Flat cache: doc-size 8-bit composite of the visible layers over white,
  updated in dirty rectangles. The view samples it (box filter below
  100 %), then a 4 x 4 ordered dither maps it to the 16 panel greys
  (values k x 17) in screen space.
- Undo: per action, before and after copies of the touched tiles,
  flate-compressed; entries beyond 64 MB in memory spill to files.
  Unlimited within a session.
- Autosave 2 s after the last input and on close:
  `/home/root/.local/share/atelier/<id>/` with `doc.json`, one compressed
  file per non-empty tile, and `thumb.png`.

## Brushes

Dab engine: dabs every `spacing x size` along the smoothed path; each dab
gets pressure, tilt (altitude, azimuth in screen space), speed.

| Brush | Behaviour |
|---|---|
| Crayon | small, paper grain, opacity from pressure; tilted below 55° altitude the dab becomes a wide soft ellipse along the azimuth (side shading) |
| Encre | hard, size from pressure, light smoothing |
| Feutre | chisel ellipse along the tilt azimuth, flat wash: no build-up within a stroke, overlaps between strokes darken |
| Fusain | big, coarse grain, opacity from pressure, side shading when tilted |
| Aérographe | dithered spray: random dots in a Gaussian disc, density from pressure |
| Gomme | erases alpha, size from pressure (also the rubber end) |
| Estompe | smudge: drags the paint it picked up |
| Hachures | parallel lines in doc space at the tilt angle, cross-hatch above 60 % pressure; wash mode so lines stay continuous |
| Fils | links each point to earlier nearby points of the stroke with faint lines |
| Gribouillis | looping scribble around the path, loop radius from pressure |
| Pointillé | stipple dots, dot size from pressure |

## Exports

- PNG: 8-bit grey composite at doc size, `/home/root/atelier-YYYYMMDD-HHMMSS.png`.
- Notebooks: a one-page PDF (Flate grey image) plus `.metadata` and
  `.content` in `/home/root/.local/share/remarkable/xochitl/`.
