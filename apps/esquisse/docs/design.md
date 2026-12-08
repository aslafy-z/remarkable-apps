# Esquisse: interaction design

AI co-drawing for the reMarkable 2 (AppLoad QML app, Go backend). After each
pen lift the AI proposes line art that completes the drawing; the next
stroke revises the proposal. Numbers marked (tune) are starting values.

## 1. Screen layout

- Canvas: 1204 x 1872, white, no header, no overlay, no status.
- Rail: the right 200 px. Buttons 168 x 92, 12 px apart, stacked from the
  bottom. 12 buttons use 1248 px; the 600 px above hold the status block.
- Status block: seven one-line `Text` items, so a change repaints about
  180 x 40 px.

| Line | Content | Changes |
|---|---|---|
| Session | `04/12 14:32` | on session change |
| Engine | `A Haiku` or `B image` | on engine change |
| State | `prêt`, `IA réfléchit`, `IA dessine`, `annulé`, `rien à ajouter`, `erreur réseau` | per request |
| Subject | the model's guess, 2 to 4 words (`chat assis`) | per response |
| Latency | `1er trait 0,9 s / 2,4 s` (first element, total) | per response |
| Budget | `A 14/20 c  B 0/50 c` | per response |
| Input | `stylet` or `doigt`, then `12/100 Mo` | on device change, on save |

- "Thinking" is the State line inverted (white on black) from request start
  to stream end: two small repaints. No spinner, no element counter.

## 2. Layers and how to tell them apart

Paint order, bottom to top: accepted AI layer, pending suggestion, user
strokes. User strokes always stay on top.

| Layer | Engine A (vector) | Engine B (raster) |
|---|---|---|
| User strokes | black, 5 px | same |
| Pending suggestion | grey `#808080`, 3 px; hatching `#a0a0a0`, 2 px | image remapped so its darkest pixel is `#808080` |
| Accepted | black, 3 px; hatching `#606060`, 2 px | same image with its full range (black lines) |

- Accept changes one thing visually: grey turns black. Geometry and width
  stay, so each element repaints once inside its own box, and accepted lines
  remain thinner than pen strokes.
- Each engine A element is one `Canvas` item sized to its bounding box, like
  the stroke chunks of the Croquis canvas. No `Shape`, `clip`, `grabToImage`.
- Engine B is one `Image` loaded from a file the backend wrote; the message
  carries the path, so the 176 kB record cap does not apply.
- `Masquer IA` hides the pending suggestion only. At most one pending
  suggestion exists, vector or raster.

## 3. Trigger, cancel, revise

### Request life cycle

1. Pen lift starts a 700 ms timer (tune). Pen down before it fires cancels
   the timer; no request.
2. If the pen still hovers in range when the timer fires, the trigger waits
   until hover ends, capped at 1500 ms after the lift (tune): a hovering
   pen usually means another stroke is coming.
3. The request starts, only if Auto is on, the engine is configured, its
   budget is not exhausted and the page changed since the last completed
   request.
4. Pen down on the canvas cancels the request in flight at once (the backend
   closes the HTTP stream), which also guarantees one request at a time.

### What cancels a request in flight

- Cancel: pen down on the canvas; `Arrêter` (the `Proposer` button while a
  request runs).
- Cancel, then act: `Annuler`, `Rétablir`, `Effacer`, `Rejeter`, `Moteur`,
  `Auto` off, `Séances`, `Fermer`; `Accepter` accepts what is displayed.
- No effect: pen hover, a finger on the canvas, `Masquer IA`, `Exporter`.

A cancelled stream keeps the elements already drawn; they become the pending
suggestion. Erasing them would flash while the user draws, and the partial
is context for the next request. A cancelled engine B request changes
nothing.

### "The next stroke modifies it"

Every request carries three things: the given drawing (user strokes plus
accepted layer), the pending suggestion with element ids (`a1`, `a2`, ...),
and which strokes are new since that suggestion was produced. The model
returns a revision, not a fresh drawing:

- The response starts with a keep list: ids of pending elements that stay
  (`keep *` all, `keep -` none).
- When the keep list arrives (first bytes of the stream), the frontend
  removes the other pending elements in one batch; new elements then appear
  one by one.
- So an unaccepted suggestion is replaced when the next response starts,
  never at pen down and never on a failed request.
- How the model must read a new stroke relative to the suggestion: a stroke
  drawn over a grey line confirms it (keep, align to the stroke); a scribble
  or cross over grey lines rejects them (drop from the keep list); a stroke
  that leaves the suggestion's direction redirects it (redraw that part);
  a stroke elsewhere adds a subject (keep, add).
- Engine B has no ids: each response replaces the whole pending image.

### Accept, reject, undo

- `Accepter` moves the pending suggestion into the accepted layer. Later
  requests list it as given; the model may not alter it.
- `Rejeter` removes it and sends no request. The next request says the last
  suggestion (and its subject guess) was rejected.
- `Annuler` and `Rétablir` walk one history: stroke, accept, reject, clear.
  With Auto on they re-arm the trigger with a 1500 ms delay.
- `Proposer` sends a request now (Auto off, or to ask again after a reject).

## 4. Fingers do not draw

Pen only on the canvas. The palm rests on the screen while drawing, and a
contact that draws would restart the trigger and corrupt the timing the
model reads. Fingers already tap the rail next to the canvas.

Finger gestures on the canvas (single contact, at least 300 px, twice as
horizontal as vertical, under 600 ms, ignored while the pen is in range and
for 500 ms after):

- Swipe right: `Accepter`. Swipe left: `Rejeter`. Both undoable.
- Swipe up starting in the bottom 120 px, travelling a fifth of the height:
  close the app. Fingers only.

A swipe that starts on a rail button never triggers that button. The Input
line shows the last device seen, including a finger on the canvas.

## 5. Rail

Bottom to top. Positions never move; a button with nothing to do is dimmed.

| # | Label | Disabled when |
|---|---|---|
| 1 | `Fermer` | never |
| 2 | `Accepter` | no pending suggestion |
| 3 | `Rejeter` | no pending suggestion |
| 4 | `Proposer` / `Arrêter` | engine not configured, budget exhausted, or empty page |
| 5 | `Masquer IA` / `Afficher IA` | no pending suggestion |
| 6 | `Annuler` | history empty |
| 7 | `Rétablir` | nothing undone |
| 8 | `Auto` (value `oui` / `non`) | engine not configured or budget exhausted (shows `non`) |
| 9 | `Moteur` (value `A` / `B`) | fewer than two engines configured |
| 10 | `Effacer` | empty page |
| 11 | `Exporter` | empty page |
| 12 | `Séances` | never |

- Accept and reject sit lowest, next to the thumb; `Effacer` sits far from
  them and has no confirmation, since `Annuler` restores the page.
- `Fermer` saves, then calls a plain `close()`. Buttons accept every pointer
  device, pen included.

## 6. Sessions

- A session is one page: strokes (points and timestamps), accepted layer,
  pending suggestion, engine, date. Undo history is not saved.
- The app opens on the last session. `Séances` opens a full-screen picker:
  a 4 x 5 grid of backend-rendered thumbnails with dates, newest first.
  Horizontal finger swipes turn pages.
- Picker rail, bottom to top: `Fermer`, `Retour`, `Page ›`, `‹ Page`,
  `Ouvrir`, `Nouvelle`, `Exporter`, `Supprimer`. A tap selects a thumbnail
  (thick frame); a second tap on it, or `Ouvrir`, opens it. `Supprimer` asks
  for confirmation in a box at the bottom next to the rail (`Supprimer`,
  `Annuler` in the rail).
- Autosave: each finished stroke and each accept, reject or completed
  response is sent to the backend as a small delta (one stroke per record,
  split above 4000 points). The backend writes the session file 2 s after
  the last delta, and at once on `Fermer`, `Séances` and the close swipe,
  through a temporary file and a rename. An empty session is never written.
- Storage: `/home/root/.local/share/esquisse/sessions/<id>/` (`session.json`,
  `thumb.png`, engine B images). Hard limits: 100 MB in total, 5 MB per
  session. Above 95 MB `Nouvelle` is dimmed and the picker says `Stockage
  plein: supprimer des séances`. Nothing is deleted automatically.
- Export: the backend rasterizes the page (the frontend cannot grab it) to a
  1204 x 1872 greyscale PNG in `/home/root/esquisse/<date>-<time>.png`. The
  pending suggestion is included, in grey, only if displayed. The State line
  shows the file name.

## 7. Budgets and missing keys

- Each engine has a daily cap in US cents (defaults (tune): A 20 c, B 50 c),
  reset at local midnight, kept by the backend from the usage figures of
  each response, cancelled requests included.
- The backend refuses a request before any network call when its estimated
  cost exceeds what is left.
- Below 20 % left: the Budget line is inverted.
- Exhausted: `Auto` shows `non` and is dimmed, `Proposer` is dimmed, the
  State line says `budget A épuisé, retour à 0 h`. Drawing still works.
  No automatic switch to the other engine; `Moteur` still works.
- Engine without a key: the Engine line says `A non configuré`, `Moteur`
  skips it, and with no engine at all the State line says `clé absente` and
  the AI buttons are dimmed. Keys are files pushed over SSH
  (`/home/root/.config/esquisse/anthropic-key`, `openrouter-key`); nothing
  is typed on the tablet.

## 8. Engine A prompt contract

### Input

Coordinates use a half-resolution integer space, `602 x 936` (device pixels
divided by 2), which shortens what the model reads and writes.

- A 301 x 468 PNG rendered by the backend from the session data: given
  drawing in black, pending suggestion in grey.
- One text line per user stroke, last 30 strokes in drawing order (older
  strokes exist only in the PNG and in a one-line bounding box summary):

```
s12 new pause=2.4s jump=+180,-40 dur=0.6s speed=fast dir=E>SE closed=no pts=120,300 141,310 180,335 230,338
```

| Field | Meaning |
|---|---|
| `new` | drawn since the pending suggestion was produced |
| `pause`, `jump` | time since the previous pen lift; vector from the previous stroke's end to this start |
| `dur`, `speed` | duration; `slow`, `normal` or `fast` from mean px/s |
| `dir`, `closed` | compass heading at start and at end (8 directions); end within 12 units of start |
| `pts` | Douglas-Peucker simplification, epsilon 3 units, at most 24 points, drawing order |

- Accepted elements and pending elements as compact SVG with ids (`g*`
  given, `a*` pending), and a flag when the last suggestion was rejected.
- Reading rules in the system prompt: a long pause opens a new part, quick
  successive strokes belong to one part; a slow stroke is a contour to
  respect exactly, a fast one a gesture that may be regularized; a stroke
  ending toward empty space asks for a continuation; a far jump introduces a
  new element or a relation (second eye, ground line, symmetry); a zigzag
  asks for light hatching, or rejects the grey lines it covers.

Estimated size: about 2.5 k input tokens and at most 1.5 k output tokens,
near 0.1 cent per completed request at the stated prices.

### Output

```
<svg viewBox="0 0 602 936"><desc>keep a1 a4; chat assis</desc>
<path id="a7" class="l" d="M120 300 Q150 280 180 300"/>
...</svg>
```

- Nothing outside the `<svg>` element. `<desc>` first: keep list, then the
  subject guess in French.
- Allowed elements: `path` (absolute `M L Q C Z` only, at most 12 segments),
  `line`, `polyline`, `circle`, `ellipse`. One element per line.
- Allowed attributes: `id`, geometry, `class` (`l` line, `h` hatching). No
  `style`, `fill`, `stroke`, `transform`, `text`, groups or definitions.
  The client decides widths and greys. The backend drops anything else.
- At most 40 elements per response, at most 60 pending in total.
- Order: overall silhouette and main structure first, then secondary parts,
  then details, hatching last. Every element must make sense alone, so a
  stream cut after any element still reads as a rough of the whole.
- Relation to the user's strokes: same coordinate space; never trace or
  duplicate a stroke; a continuation starts exactly on the stroke's
  endpoint; mirror or close what the user started; never cross a slow
  stroke. Given elements (`g*`) are never changed.
- Sparseness: no fills, hatching only where a zigzag asked for it or to
  ground the subject, at most 6 hatch lines per area. With fewer than five
  user strokes, suggested ink length stays under three times the user's.
- Return little or nothing (`keep *` and no element) when the subject is not
  recognizable yet, when the new stroke only confirms the suggestion, or
  when the drawing looks finished. A correction changes only what the new
  stroke touches.

The backend parses the stream, validates each completed element and sends it
as one small message; the QML side never parses SVG. Engine B receives the
same PNG and a fixed prompt (black line art on white, no fill, light
shading, complete the drawing without altering it).

## 9. Risks and what to measure on the device

| Risk | Measure | Fallback |
|---|---|---|
| Latency breaks the loop | time to first element and total, over Wi-Fi, 20 requests | shorter output cap, fewer elements |
| Small model places lines badly | share of responses whose continuations land within 6 units of stroke endpoints | snap endpoints in the backend; larger PNG |
| Grey 3 px lines look broken or too faint on e-ink | photo of `#808080` and `#a0a0a0` at 2, 3, 4 px | black dashed lines for pending |
| Removing elements leaves ghosts | screenshots after a replaced suggestion and after `Rejeter` | repaint the union box white then redraw |
| Many `Canvas` items slow the scene | pen lag with 300 stroke chunks plus 60 elements | flatten accepted and old strokes into tiles |
| Each element's repaint flashes | visible flashing during a 40 element stream | batch elements, 4 per paint |
| Hover rule misfires | how often hover is still reported 700 ms after a real lift | drop the hover wait |
| Requests cancelled before the first element cost input tokens | cancelled share and daily cost over a real session | longer delay after two cancels in a row |
| Palm or finger triggers accept or reject | false swipes during 10 minutes of drawing | require two fingers |
| Timing fields add nothing | same drawing with and without them, 10 cases | drop the fields |

## Open questions

- Exports under `/home/root/esquisse/` need SSH or USB to fetch. Importing
  into the tablet's library or a phone download page is not designed here.
- Engine B model and cost per image are not chosen; 50 c is a placeholder.
- An accepted engine B image reaches engine A only through the PNG.
