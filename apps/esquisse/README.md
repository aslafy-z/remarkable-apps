# Esquisse

AppLoad app for the reMarkable 2: draw with the pen, lift it, and an AI
proposes minimalist line art that completes the drawing. The proposal
appears in grey under your strokes, element by element as it streams in.
Keep drawing and the next proposal revises it; **Accepter** turns it black
and makes it part of the drawing, **Rejeter** drops it.

Everything runs on the tablet: a QML frontend and a static armv7 Go backend
that calls the APIs directly. Interaction design: [docs/design.md](docs/design.md).

## Setup

Engine A uses the Anthropic key shared with the Croquis app,
`/home/root/.config/croquis/anthropic-key`. Engine B needs an OpenRouter
key, which only you put on the tablet:

```sh
ssh root@10.11.99.1 'umask 077; mkdir -p /home/root/.config/esquisse; cat > /home/root/.config/esquisse/openrouter-key'
```

Paste the key, press Enter, then Ctrl-D. Keys are read at each request, so a
new key needs no restart. A missing key shows `… non configuré` and the
engine is skipped by **Moteur**.

Optional `/home/root/.config/esquisse/config.json` changes the daily budgets
(US dollars): `{"budgetA": 1, "budgetB": 0.5}`.

## Using it

- Draw with the pen or a finger. **Doigt** (top of the rail) switches the
  finger between `dessine` and `gestes`. A touch while the pen is near, or
  within 0.5 s of it, is taken for the palm and ignored; a point that jumps
  more than 120 px within 60 ms inside a stroke is dropped (on the tablet a
  touch can reach the pen's own event stream).
- About 0.7 s after a pen lift the AI is asked. If the pen still hovers, it
  waits until the pen leaves, at most 1.5 s after the lift. Putting the pen
  down cancels the request in flight; what was already drawn stays as the
  proposal.
- With Doigt on `gestes`: finger swipe right on the page is **Accepter**,
  swipe left **Rejeter**. Swipe up from the very bottom edge closes the app
  (from the last 40 px when fingers draw, so a stroke near the bottom does
  not close it).
- Rail, bottom to top: Fermer, Accepter, Rejeter, Proposer/Arrêter,
  Masquer/Afficher IA, Annuler, Rétablir, Auto, Moteur, Effacer, Exporter,
  Séances. Above them, the status block: session date, engine, state (black
  while the AI works), the model's guess of the subject, latency (first line
  shown / complete), today's spending per budget, last input device and
  storage used.
- **Séances**: 4 x 5 thumbnails of saved sessions. A tap selects, a second
  tap opens. **Supprimer** asks for **Confirmer**.
- **Exporter** writes a 1204 x 1872 greyscale PNG to `/home/root/esquisse/`
  (the grey proposal included when it is shown). Fetch it with
  `scp root@10.11.99.1:/home/root/esquisse/*.png .`

## Engines

| Rail value | Engine | Model | What it returns |
|---|---|---|---|
| Sonnet (default) | A | `claude-sonnet-5-5`, adaptive thinking, effort low | SVG line art, streamed |
| Haiku | A | `claude-haiku-5-5`, thinking off, effort low | SVG line art, streamed |
| Image | B, with A | `google/gemini-3.1-flash-lite-image` via OpenRouter, 1K, 2:3, plus Sonnet lines meanwhile | Sonnet SVG lines at once, replaced by one image converted to a 16-level dithered layer |

Engine A gets the page as a 602 x 936 PNG (half resolution, the model's
coordinate space) and a text description: the last 30 strokes in drawing
order with pause, jump from the previous stroke, duration, speed class,
start and end headings, closure and up to 24 simplified points; the accepted
elements (`g*`) and the current proposal (`a*`). The answer starts with
`<desc>keep a1 a4; subject</desc>`: the pending elements not kept are
removed when the answer starts, then the new elements appear one by one.
Prompt: `backend/prompt.go`.

With **Image** selected, the image request and a Sonnet SVG request start
together on the pen lift: the Sonnet lines appear within about a second, and
the image replaces them when it arrives (the Sonnet stream is stopped then).
A pen-down cancels both. If the image fails, the lines stay and the status
line says why. Each part is charged to its own budget (Sonnet to A, the
image to B); without the Anthropic key or budget A the image runs alone.

Engine B sends the page padded to 2:3 as a reference image with a fixed
line-art prompt. The answer is scaled back onto the canvas, the area around
your own strokes is erased (the model redraws them), the paper threshold is
raised until at most 15 % of the page carries ink, and the result is dithered
to 16 levels of black with alpha. Pending, it shows at half strength.

### Latency and cost

Measured on the tablet over Wi-Fi on 2026-12-04. "First line" is the time
from the request to the first element on screen; add the 0.7 s wait after
the pen lift for the time the user waits.

| Engine | First line | Complete | Elements | Cost per proposal |
|---|---|---|---|---|
| Haiku | 0.7 to 1.8 s | 1.0 to 1.9 s | 1 to 4 | $0.00026 to $0.0003 (0.03 c) |
| Sonnet | 0.9 to 2.1 s | 1.0 to 3.3 s | 1 to 8 | $0.0052 to $0.0073 (0.5 to 0.7 c) |
| Image | 12.5 to 14.4 s (whole image at once) | same | 1 image | $0.0339 (reported by OpenRouter) |

Sources: 5 proposals in the app (the `esquisse latency` lines in the xochitl
log) and 12 from `mise run probe` on three synthetic sketches (house, face,
tree), 2 runs each per Claude engine.

Quality on those sketches: Sonnet drew what was missing (roof slope, door,
window, ground line; ears, nose, smile; crown joined to the trunk). Haiku
without thinking read the house as a box, put the smile under the chin and
added one to three lines. Haiku with adaptive thinking at medium effort took
2.4 to 4.6 s to its first line and read no better. Sonnet is therefore the
default, at about 25 times the cost of Haiku per proposal; Haiku stays one
tap away on **Moteur** (Sonnet, Haiku, Image).

The image engine (2 runs from the tablet's command line) returned clean
line art that lined up with the sketch: for the house, the other roof slope,
a side wall in perspective, a four-pane window and a plank door, in grey on
a page that stayed white. It shows nothing until the whole image is ready,
which is why the Sonnet lines run beside it.

### Image models compared (2026-12-04)

Measured from the tablet over Wi-Fi with `entry cli image-bench`, same house
sketch (walls, top line, one roof slope) and prompt, each model at the
smallest output it accepts; one run each, three for the first three rows.
Run from the tablet rather than the PC so that the key never leaves it.

| Model (OpenRouter) | Output | Time | Cost | Drawing |
|---|---|---|---|---|
| google/gemini-3.1-flash-lite-image (in use) | 1K | 4.4, 5.0, 5.6 s (12.5 to 14.4 s at 15:13, 13.2 s in the app at 15:28) | $0.034 | box or house, varies per run |
| black-forest-labs/flux.2-klein-4b | default (1024 x 1536) | 4.4, 4.9, 6.2 s | $0.016 | barely changed the sketch |
| black-forest-labs/flux-3-image-klein | 768 | 6.8, 7.4, 7.4 s | $0.008 | roof, messy fill |
| google/gemini-3.1-flash-image | 512 | 6.2 s | $0.045 | best house (roof, door, window) |
| bytedance-seed/seedream-5-0-flash | 1K | 9.2 s | $0.018 | cube |
| qwen/qwen-image-2.1-turbo | 1K | 12.8 s | $0.018 | house, redrawn elsewhere |
| minimax/minimax-h3-image-highspeed | 1K | 13.2 s | $0.047 | box |

- No model was reliably under 4 s; the same model varied from 4.4 to 14.4 s
  over the day, so provider load matters as much as the model.
- Smaller output did not help: Gemini 3.1 Flash Image at 512 px took 6.2 s.
  A shorter prompt did not either: 6.6 s against 5.6 s for the full one on
  the model in use.
- What helped was naming the subject: with "The sketch shows: maison
  simple." added, the model in use drew a house (door, window, roof) in
  7.1 s instead of a box. The app therefore waits for Sonnet's reading of
  the subject (about 1 s, at most 2.5 s) before it starts the image.
- Outside OpenRouter, the fastest documented option is FLUX.2 [klein] on
  its own providers: Black Forest Labs and Vercel list sub-second inference
  (a target, not a measured end-to-end time), about $0.014 per megapixel;
  Cloudflare Workers AI hosts klein 4B and 9B with reference images ($0.015
  per first megapixel for 9B). Each needs its own account and key; none
  was tried. Through OpenRouter the same klein 4B took 4.4 to 6.2 s end to
  end, so queueing and transfer, not the model, set the floor.

Budgets are hard: a request is refused before any network call when the
day's spending plus the worst case of one request would pass the cap
(budget A covers Sonnet and Haiku, budget B the image engine). Spending is
counted from the usage each answer reports, cancelled requests included.
Defaults: A $1 per day (about 150 Sonnet proposals, or several thousand
Haiku ones), B $0.50 per day (about 12 images), reset at local midnight. The
status block shows both as cents spent / cap. `mise run budget`
prints today's figures.

## Storage

Budget 100 MB: the app itself is about 13 MB, data is capped at 85 MB
(sessions, engine B layers, exports together). Above that, saves and exports
are refused with a message; nothing is ever deleted automatically. Every
write is also refused when `/home` would keep less than 1.5 GB free. Engine B
images that neither the session nor its undo history refer to are removed at
each save.

| Path | Content |
|---|---|
| `/home/root/.local/share/esquisse/sessions/<id>/` | `session.json`, `thumb.png`, engine B layers `b-*.png` |
| `/home/root/esquisse/` | exported PNGs |
| `/home/root/.config/esquisse/` | `budget.json`, `ui.ini` (engine, Auto), optional `config.json`, `openrouter-key` |

## Tasks

| Task | What it does |
|---|---|
| `mise run test` | Go tests, qmllint, QML tests against the AppLoad mock |
| `mise run build` | Builds `build/esquisse` (rcc resources + armv7 backend) |
| `mise run deploy` | Copies the app to the tablet; never restarts the UI |
| `mise run probe -- a /path/session.json` | One proposal from a saved session, run on the tablet, with timings |
| `mise run budget` | Today's spending on the tablet |
| `entry cli image-bench <model> <res\|-> <full\|short\|subject=…> <session.json> <out.png>` | Times one image request on the tablet, charged to budget B |
| `mise run logs` | Follows the tablet's xochitl log for this app |

A newly installed app shows in the launcher only after a UI restart: use
`tools/rm-restart-ui --wait --reboot`, never
`systemctl restart xochitl`. The backend never exits on its own (AppLoad
would crash the UI), so a new backend build also loads only after a restart.

`tools/rmpen` is a test-only pen injector used for on-device checks: it
writes pen events to `/dev/input/event1` (`rmpen x,y x,y / x,y ...`). It is
not part of the app.

## How it works

- `ui/Page.qml`: layers (accepted images, accepted lines, pending image,
  pending lines, user strokes) of small bounding-box `Canvas` chunks (no
  `Shape`, no `clip`: neither shows on the device). Every item is keyed; the
  backend adds and removes by key, so undo or a revised proposal repaints
  only what changed.
- `ui/main.qml`: rail, status block, trigger timer, protocol.
- `backend/app.go`: the session, undo history (snapshots), sync of the
  frontend's items, requests (one at a time, cancellable), autosave 2 s after
  the last change.
- `backend/svg.go`: pulls the `<desc>` and complete elements out of the
  stream and flattens paths (M L H V C S Q T A Z), lines, polylines,
  circles, ellipses and rects to polylines.
- `backend/claude.go`, `backend/imagegen.go`: the engines. The HTTP clients
  are kept between requests, and a pen-down warms the API connection when it
  has been idle for a minute.

## Not verified

Checked on the tablet on 2026-12-04 (02:15, first build, pen strokes
injected with `tools/rmpen`, screens read with `rm-screenshot`): the app
opens from the home strip, pen strokes draw, a Haiku proposal streams in
grey, Accepter turns it black, a new stroke gets a revised proposal, Moteur
switches to Sonnet and Proposer draws with it, Séances lists the session
with its thumbnail, Fermer closes the app and the backend stays alive.

Checked again at 02:53 with the build carrying the code review fixes:
Séances then Nouvelle, a face drawn with the pen (Sonnet added ears, nose
and smile), finger swipe left rejected it without drawing, Annuler brought
it back, finger swipe right accepted it, Exporter wrote
`/home/root/esquisse/2026-12-04-025353.png`, the swipe up from the bottom
edge closed the app. The input line read "stylet" for the pen and "doigt"
after the swipes.

Checked at 15:28 with the Sonnet-default build: the app opens on Sonnet
with the $1 cap in the status block; a house drew a roof slope and a door
in 1.3 s; Moteur to Image then Proposer showed the image layer after 13.2 s
(it read the house as an open box), Accepter turned it black.

Checked at 15:44 after the 15:42 reboot: finger strokes draw (input line
"doigt") and Sonnet completed them in 0.9 s; with Image selected the Sonnet
lines came at 1.3 s and the image replaced them at 12.2 s, drawn from
Sonnet's subject ("maison avec sol"); once budget B was spent, Auto showed
`non` on Image. Found: a finger touching during a pen stroke was folded
into the pen stroke (fixed by the jump filter above, copied, loads at the
next restart).

Not verified on the tablet:

- The jump filter for touches inside a pen stroke, and the budget file
  re-read (copied, load at the next restart).


- After Annuler or Rétablir, asking again only when no proposal came back
  (in the same pending build).
- The hover wait with a real pen (injected strokes leave range at once), and
  drawing with the real pen at all: only injected pen events were used.
- Supprimer, Effacer and Rétablir on the device (covered by Go and QML
  tests).
- The budget and storage refusals on the device, and a full day of use.
