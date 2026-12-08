---
title: "reMarkable 2: Monde, touch exploration of a world drawn by Claude Haiku"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/claude-api
  - topic/e-ink
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T03:00:00Z
updated: 2026-12-04T03:10:00Z
summary: >-
  AppLoad app (apps/monde, id monde) where Claude Haiku 5.5 streams each place as labelled SVG that the tablet draws progressively; tap, swipe, pinch, long press and pen act on the drawing. Streaming SVG parser, Canvas-per-batch drawing, grid world consistency, cache, budget, measured latency and cost, device test helpers for pen and long press.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-croquis-sketch-recognition]]"
    type: related_to
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
  - target: "[[skills/remarkable-esquisse-co-drawing]]"
    type: related_to
  - target: "[[synthesis/remarkable-app-storage-audit]]"
    type: related_to
---

# reMarkable 2: Monde, a world drawn by Claude Haiku

Sources: `apps/monde/` (README has the full design). AppLoad id
`monde`, Go backend plus QML, same protocol as
[[skills/remarkable-appload-backend-app]]. The API key is the one Croquis
uses ([[skills/remarkable-croquis-sketch-recognition]]).

## What it does

A world is a grid of places kept as JSON on the tablet. Each place is a
line drawing that Claude Haiku 5.5 (`claude-haiku-5-5`, no thinking,
effort low) writes as SVG; the tablet draws it while it streams. Every
element sits in a labelled group, so the drawing is the interface:

- tap an `o-` object: a close-up scene of it (one level deep);
- finger swipe on the scene: walk to the neighbour (finger up = north);
- pinch in or `Carte`: a map drawn locally from the graph; tap a visited
  cell to jump there;
- long press: the group's description, offline;
- pen strokes then `Ajouter au monde`: the model reads the strokes over the
  scene (PNG) and appends new groups (object or exit).

Every scene is cached, so revisits and map jumps take 12 to 17 ms in the
backend and work offline. Hard daily token limit (300 000, about 8 cents)
and the last scene's time are shown in the rail.

## Measured on the device (2026-12-04, Wi-Fi)

| Scene | First text | First element parsed | Complete | Tokens in / out |
|---|---|---|---|---|
| First place | 1.4 s | 3.8 s | 13.3 s | 4 851 / 2 724 |
| Close-up | 1.3 s | 2.7 s | 8.0 s | 5 012 / 1 406 |
| New place by walking | 1.2 s | 3.1 s | 12.8 s | 5 137 / 2 579 |
| Pen addition (a door) | 1.5 s | 2.4 s | 3.5 s | 6 140 / 493 |

About 0.2 US cents per place. Screenshots every 3 s show the first lines on
the e-ink screen 3 to 6 s after the tap. Effort `medium` added about 4.5 s
for no visible gain. The 3.7k-token system prompt (rules plus an example
scene) stays under Haiku's minimum cacheable prefix, so caching does not
apply.

## Techniques worth reusing

- **Streaming SVG to the screen.** `encoding/xml` (non-strict) reading an
  `io.Pipe` fed with the text deltas returns each start tag as soon as it
  is complete. Shapes (paths with C/S/Q/T/A, circles, rects, polygons,
  transforms, viewBox) are flattened to integer polylines in a 1000 x 1000
  box; the frontend receives batches every 400 ms.
- **One Canvas per batch**, sized to the batch's bounding box: each batch
  repaints only its own area of the e-ink screen. Confirmed on the device:
  the scene builds up stroke by stroke. `QtQuick.Shapes` still renders
  blank there.
- **Head first.** The model writes a one-line JSON head (title, text,
  exits with rumours, a fact of lore) before the SVG; a brace-matching
  splitter that respects strings hands it over as soon as it closes, so the
  title shows before the drawing.
- **SVG fill default.** SVG fills black when no `fill` is given; the model
  forgets `fill="none"` on stroked shapes. A stroked shape without any fill
  attribute is drawn unfilled.
- **Haiku draws sparse, diagrammatic scenes** (50 to 90 polylines, stick
  figures at first). A hand-written example answer in the system prompt
  made lines more organic but the model then copied its composition (a
  river in every place); a composition hint picked per grid cell (view from
  a height, interior, street, close foreground...) fixed the repetition.
- **World consistency on a grid.** A new cell must keep the exits its known
  neighbours imply: open when the neighbour has a way here, closed when it
  has not. Enforced after the answer too, so a model mistake cannot break
  the map.
- **Commit on completion only.** The world, the position and the cache
  change only when a scene is complete; a cancel or failure leaves them as
  they were, the spent tokens are still booked. A creation writes nothing
  until its first scene is done.
- **Hard budget.** A call starts only if the day's tokens plus its worst
  case (max_tokens plus an input allowance) fit, so the limit can never be
  passed. Haiku 5.5 prices: 0.10 / 0.50 USD per million in / out.
- One answer in the first device test had a head and no SVG at all (268
  tokens); three reruns could not reproduce it. The backend retries once
  and logs the raw start of such an answer.

## Device test helpers

In `apps/monde/tools/` (they write to the input devices, so
they need `rm-lock` like `rm-tap`, see
[[skills/remarkable-screenshot-and-tap-over-ssh]]):

- `rm-hold X Y [s]`: finger long press. `rm-tap` writes a whole gesture at
  once, so it cannot hold.
- `rm-pen X1 Y1 X2 Y2 ...`: a pen stroke through `/dev/input/event1` with
  real timing (hover, contact with pressure, ~60 points/s, lift). Mapping
  from the Atelier session: raw X = 20966 - y * 20966 / 1872, raw Y =
  x * 15725 / 1404.
- `device-walk.sh`: a whole route in one lock (create, close-up, back,
  walk, map, revisit offline) using object and exit positions read from the
  scene files over SSH, so no screenshot needs reading inside the lock.
- `usbproxy`: CONNECT proxy on the PC's USB address limited to
  `api.anthropic.com:443`, used by the backend when
  `/home/root/.config/monde/proxy` holds its URL. Lets a tablet without
  Wi-Fi reach the API; TLS stays end to end.

## Checked on the device

Checked on 2026-12-04 with `rm-screenshot`, `rm-tap`, `rm-hold` and pen
events injected into the digitizer: listed through the home grid Refresh
tile, world list, theme picker, creation with progressive drawing, tap on
an object (close-up streamed), swipe down back to the place (cache), swipe
east to a new place, map (2 places, 4 unknown cells), map jump (cache),
cached close-up, "Hors ligne" on an unknown exit with the network cut
(proxy file pointed at a closed port) while cached places still opened,
long press caption, Indices outlines, a pen-drawn door understood ("une
porte noire dressée seule au milieu de la plaine blanche"), drawn in 3.5 s
and described by a long press, closing with Fermer.

## Not verified

- A real pen in a hand (only injected digitizer events) and palm rejection.
- Pinch (`rm-tap` is one finger), the bottom-edge close swipe, the typed
  seed, deletion, budget and storage refusals (tests only).
- The status line after a pen addition shows the place's first drawing time;
  fixed in the repo, not on the tablet.

## Lessons learned

- **Pen in an AppLoad window: `preventStealing: true`.** Pen strokes arrive
  as unsynthesized mouse events (as Esquisse found), but in Monde only the
  press got through: a handler of the AppLoad window took the grab on the
  first moves and the stroke ended as a dot. The same QML drew fine on the
  PC. Two deploys were spent before a build logging the first 40 pen events
  to the journal showed it; log input on the device first next time.
- **A `Repeater` over an int rebuilds every delegate** when the int grows.
  For progressively added Canvas items, append to a `ListModel`. The review
  caught it; on e-ink it means repainting the whole scene every batch.
- **Haiku 5.5 draws plainly.** It ignores element-count targets (asked 80 to
  140, wrote 50 to 90), copies a few-shot example's composition, and once
  answered with a head and no SVG at all. Per-cell composition hints, a
  retry when no drawing came, and a lenient parser (unclosed head ends at a
  newline, black-fill default ignored on stroked shapes, coordinates and
  widths clamped, ids sanitised to safe file names) made it dependable.
- **Commit after the scene, cancel the queue.** A new request has to skip
  the requests still queued (a backend sequence number), not only cancel
  the running one; the position moves only once the scene is shown, or an
  offline failure moves the visitor into a place it cannot show and the
  restore loops. A cut stream reports almost no output tokens; book an
  estimate from the text received.
- **The tablet's network changes under you.** It had no Wi-Fi at first,
  so tests went through a USB CONNECT proxy; later it joined a
  hotspot and the "offline" check silently went online. Simulate offline
  explicitly (a proxy file pointing at a closed port gives the real
  connection-refused path).
- **Do differently:** inject pen and long-press events on the first deploy,
  read the device's input path before writing handlers, and keep one
  deploy in reserve for a logging build.
- Shell slip: a broad `pkill -f "tail --pid"` killed its own shell and could
  have hit other sessions' waits. Kill only recorded PIDs.

## Related

- [[entities/remarkable-2-tablet]] — device sheet
- [[skills/remarkable-appload-qml-app]] — app format, Canvas, offscreen tests
- [[skills/remarkable-appload-backend-app]] — backend protocol, startup race
- [[skills/remarkable-ui-restart-rule]] — why the backend only updates at a restart
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — checking on the device
- [[skills/remarkable-app-ux-preferences]] and [[skills/remarkable-eink-touch-app-ux-rules]] — rail, gestures
- [[skills/remarkable-appload-apps-on-home-screen]] — Refresh tile to list a new app
- [[skills/remarkable-croquis-sketch-recognition]] — shared API key, Shape renders blank
- [[skills/remarkable-esquisse-co-drawing]] — the other Haiku SVG app, pen as mouse
- [[synthesis/remarkable-app-storage-audit]] — Monde budget row (100 MB)
