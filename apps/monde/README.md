# Monde

Explore a generated world by touch on a reMarkable 2. Each place is a
black line drawing that draws itself on the e-ink screen while a small
model (Claude Haiku 5.5) writes it; every object in it can be touched.
AppLoad app, id `monde`, French UI.

- Tap an object: look closer (a close-up scene of it).
- Swipe a finger across the scene: walk to the neighbouring place in that
  direction (finger up = north).
- Pinch in, or `Carte`: map of what has been discovered; tap a visited
  place to go there.
- Long press: short description of what is under the finger, offline.
- Draw with the pen on a place, then `Ajouter au monde`: the model reads
  the drawing (shape or handwriting such as "une porte ici") and adds it to
  the world as a new object or a new exit.
- Swipe up from the bottom edge, or `Fermer`: close.

Every scene is cached on the tablet, so going back to a place, a close-up
or a place picked on the map is instant and works offline. Several worlds,
each started from one of six themes or a typed seed. The rail shows the
day's tokens against a hard daily limit, the day's cost and the time the
last scene took.

The interaction design is in [docs/interaction-design.md](docs/interaction-design.md).

## Measured on the tablet

Tablet on Wi-Fi (2026-12-04), Claude Haiku 5.5, no thinking, effort low:

| Scene | First text | First lines drawn | Complete | Tokens in / out | Cost |
|---|---|---|---|---|---|
| First place of a world | 1.4 s | 3.8 s | 13.3 s | 4 851 / 2 724 | 0.18 ct |
| Close-up of an object | 1.3 s | 2.7 s | 8.0 s | 5 012 / 1 406 | 0.12 ct |
| Walk to a new place | 1.2 s | 3.1 s | 12.8 s | 5 137 / 2 579 | 0.18 ct |
| Pen addition (a door) | 1.5 s | 2.4 s | 3.5 s | 6 140 / 493 | 0.09 ct |
| Revisit (cache) | | | 12 to 17 ms in the backend, one screen refresh | 0 | 0 |

"First lines drawn" is when the backend parsed the first complete SVG
element; screenshots taken every 3 s show the first lines on the e-ink
screen between 3 and 6 s after the tap. Over the USB proxy (below) from a
slow network the same scenes took 12 to 19 s.

Cost: about 0.2 US cents per place, so the default daily limit of 300 000
tokens (about 40 places with their close-ups) costs at most about
8 cents a day. Input tokens are mostly the system prompt and its example
scene (about 3 700 tokens); it is marked for caching but stays under the
model's minimum cacheable length, so it is billed every time.

## How it works

```
ui/ (QML, inside xochitl)          backend/entry (Go, armv7)
  Main.qml   screens, rail     <->   app.go      requests, one at a time
  SceneView  Canvas per batch        engine.go   streaming call, splitting
  MapView    grid from the graph     svg.go      streaming SVG -> polylines
  scene.js   hit test, gestures      world.go    places on a grid, lore
                                     cache.go    scenes on disk, room checks
                                     budget.go   daily hard limit
```

- The model answers a one-line JSON head (title, text, exits with a
  rumour each, one fact of lore), then an SVG in a 1000 x 1000 box where
  every element sits in a labelled group: `o-...` objects with a name and a
  description, `d-...` scenery with a description, `d-sortie-X` exits.
- `svg.go` parses the SVG while it streams (`encoding/xml` on a pipe) and
  turns every shape into a polyline: paths with curves and arcs, circles,
  rects, transforms, viewBox. A group's box is the union of its shapes. The
  frontend gets a batch of polylines every 400 ms and draws each batch in
  its own `Canvas` sized to the batch, so the e-ink only refreshes that
  area. `QtQuick.Shapes` renders blank on this tablet.
- Places sit on a grid. A new place must keep the exits its known
  neighbours imply (open if they have a way here, closed if not), so
  walking around a block comes back to the same place. The prompt carries
  the world's seed, its lore (24 facts at most), the place being left, the
  rumour of the exit taken and a composition hint that varies per cell.
- A close-up has one level: its parts are described on long press and
  never open a deeper scene.
- A pen addition sends the scene in gray with the strokes in black (a
  768 px PNG) and the strokes' box; the model answers with new groups only,
  which are appended to the scene, so nothing already drawn changes.
- The world changes only when a scene is complete and saved. Cancelling
  (`Annuler`, `Retour` while drawing, closing the app) or a failure leaves
  the world as it was; the tokens already spent still count. An answer
  without any drawing is retried once.
- Before each call the backend checks that the day's tokens plus the worst
  case of the call (6 000 out, 6 000 in) fit under the limit, so the limit
  is never exceeded. The day follows the tablet's clock.

## Files on the tablet

| Path | Content |
|---|---|
| `/home/root/xovi/exthome/appload/monde/` | the app (12 MB, mostly the Go binary) |
| `/home/root/.local/share/monde/worlds/<id>/world.json` | a world's state |
| `/home/root/.local/share/monde/worlds/<id>/scenes/<key>.json` | cached scenes, about 20 to 40 kB each |
| `/home/root/.local/share/monde/budget.json` | the day's tokens, cost and limit (`limite`, editable) |
| `/home/root/.config/monde.ini` | last world open, hint counter |
| `/home/root/.config/croquis/anthropic-key` | the API key, shared with Croquis, never copied |

Storage budget: 100 MB for the app and its data. Data stops growing at
80 MB (generation refused with a message, nothing is ever deleted
automatically; delete a world to free room), and no scene is written when
`/home` would keep less than 1.5 GB free.

## Develop

```sh
mise run test          # Go tests, QML lint and tests
mise run shots         # every screen with a real scene, PNGs in /tmp/monde-shots
mise run deploy        # build and copy to the tablet (RM_HOST to override)
mise run probe -- creer '{"theme":"ville"}'   # one request on the tablet, timed
```

`deploy` only copies files. The QML is read again each time the app
opens; a new backend binary only runs after the next UI restart
(`tools/rm-restart-ui --wait`, never `systemctl restart
xochitl`), because AppLoad keeps the old backend process alive. A first
install appears in the home grid after its Refresh tile or a UI restart.

Test helpers in `tools/`:

- `device-walk.sh`: drives a whole walk on the tablet (create, close-up,
  back, walk, map, revisit with the network cut) and saves a screenshot
  per step. Needs `rm-lock`.
- `rm-pen X1 Y1 X2 Y2 ...`: draws a pen stroke through the digitizer
  (`/dev/input/event1`) with real timing. `rm-hold X Y [s]`: finger long
  press. Both need `rm-lock`.
- `preview.py scene.json out.png`: renders a cached scene with its object
  boxes.
- `usbproxy`: when the tablet has no Wi-Fi, a CONNECT proxy on the PC's
  USB address that only tunnels to `api.anthropic.com:443` (TLS stays end
  to end). The backend uses it when `/home/root/.config/monde/proxy` holds
  its URL (`http://10.11.99.8:8898`). Remove that file after testing.

## Engine and image quality

Haiku's drawings are sparse: 50 to 90 polylines per place, simple shapes,
recognisable but plain. A hand-written example scene in the system prompt
and the per-cell composition hints made them more varied and less
diagrammatic; effort `medium` added 4.5 s per scene for little visible
gain. A richer second engine (an image model through OpenRouter) was
considered and not built; it would need the user's own key at
`/home/root/.config/monde/openrouter-key`.

## Pen input on the tablet

On the tablet the pen reaches QML as unsynthesized mouse events (the
Esquisse app found the same). `SceneView.qml` draws with a `MouseArea`
that refuses mouse events synthesized from touch, ignores mouse moves while
the finger handler is active, and sets `preventStealing`: without it the
press arrived but every move was taken by a handler of the AppLoad window,
and the stroke ended as a dot. The first 40 pen events of each window are
logged (`[monde-pen]` in `journalctl -u xochitl`).

## Checked on the device

With `rm-screenshot`, `rm-tap`, `tools/rm-hold` and pen events injected
through the digitizer (2026-12-04): app listed in the home grid, world list,
theme picker, creation with the scene drawing itself, tap on an object
(close-up streamed), swipe down back to the place, swipe east to a new
place, map, jump on the map, cached close-up, "Hors ligne" message on an
unknown exit with the network cut (cached places still open), long press
caption, `Indices`, a pen-drawn door added to the world in 3.5 s and
described by a long press, `Fermer`.

## Not verified on the device

- A real pen held by a hand: only injected digitizer events were used.
  Palm rejection with a real hand is untested.
- Pinch: `rm-tap` sends one finger only; the map was opened with `Carte`.
- The swipe up from the bottom edge to close.
- The typed seed on the on-screen keyboard, world deletion, the budget
  refusal and the 80 MB or 1.5 GB storage refusals (covered by tests only).
- After a pen addition the status line shows the place's first drawing
  time instead of the addition's; fixed in the repository, not yet on the
  tablet (it needs another install and a UI restart).
