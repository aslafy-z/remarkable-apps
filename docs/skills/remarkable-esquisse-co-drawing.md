---
title: >-
  reMarkable 2: Esquisse, AI co-drawing (streamed SVG line art)
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/llm
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T02:40:00Z
updated: 2026-12-04T15:55:00Z
summary: >-
  Esquisse (apps/esquisse): after each pen lift Claude streams SVG line art shown element by element in grey; Haiku vs Sonnet latency, cost and quality measured on the tablet; pen arrives as mouse.
provenance:
  extracted: 0.85
  inferred: 0.15
  ambiguous: 0.0
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-croquis-sketch-recognition]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: related_to
---

# reMarkable 2: Esquisse, AI co-drawing

AppLoad app `esquisse` in `apps/esquisse` (QML frontend, static
armv7 Go backend, 13 MB). You draw with the pen; 0.7 s after the pen lifts,
an AI proposes minimalist line art that completes the drawing. The proposal
streams in grey under the user's strokes, element by element; the next
strokes revise it; Accepter turns it black. Interaction design in
`docs/design.md` of the repo (written by a Fable subagent), measurements and
setup in its README. Started from the Croquis input path
([[skills/remarkable-croquis-sketch-recognition]]); Atelier, the plain
drawing app with pressure and tilt, is a separate app and is not touched.

## How it works

- The backend owns the session (strokes with per-point timing, accepted
  elements, the pending proposal, undo snapshots) and tells the frontend
  what to add and remove by key. Undo, accept and a revised proposal only
  repaint the items that changed, which matters on e-ink.
- Engine A asks Claude for SVG: page PNG at 602 x 936 (the model's
  coordinate space, half resolution) plus one text line per recent stroke
  (pause, jump from the previous stroke, duration, speed class, start and
  end compass headings, closure, up to 24 Douglas-Peucker points). The
  answer opens with `<desc>keep a1 a4; sujet</desc>`: kept pending elements
  stay, the others go when the answer starts, new ones appear one by one.
  The backend parses the stream, flattens each element (path M L H V C S Q T
  A Z, line, polyline, circle, ellipse, rect) to polylines, clamps them to
  the page and sends one small message per element.
- Engine B (`google/gemini-3.1-flash-lite-image` through OpenRouter's
  `/api/v1/images`, 1K, 2:3, reference image in `input_references`) returns
  one picture. It is composited over white, the area around the user's
  strokes is erased (the model redraws them), the paper threshold is taken
  from a histogram so at most 15 % of the page carries ink, and it is
  dithered to 16 levels of black with alpha. Accepted images merge into one
  layer file, so the frontend never holds more than two page-sized images.
- Hard daily budgets in US dollars (A $1 for Sonnet and Haiku together,
  about 150 Sonnet drawings; B $0.50, about 12 images), refused before any network call when the worst case of one
  request would pass the cap. Storage: 100 MB for the app, data capped at
  85 MB, row in [[synthesis/remarkable-app-storage-audit]].

## Measured on the tablet (Wi-Fi, 2026-12-04)

| Engine | First line on screen | Complete | Elements | Cost |
|---|---|---|---|---|
| Haiku 5.5, thinking off, effort low | 0.7 to 1.8 s | 1.0 to 1.9 s | 1 to 4 | $0.0003 |
| Haiku 5.5, adaptive thinking, medium | 2.4 to 4.5 s | 2.5 to 4.6 s | 1 to 4 | $0.0005 |
| Sonnet 5.5, adaptive thinking, low | 0.9 to 2.1 s | 1.0 to 3.3 s | 1 to 8 | $0.0052 to $0.0073 |
| Image (Gemini Flash Lite Image) | 4.4 to 14.4 s, all at once | same | 1 image | $0.0339 |

Times run from the request; the user also waits the 0.7 s after the pen
lift. 5 proposals in the app plus 12 from the backend's `cli suggest` mode
on three synthetic sketches.

## Lessons learned

- **The small model was the weak link, not latency.** Haiku without thinking
  read a house as an open box, put a smile under the chin and added one to
  three lines; turning thinking on doubled its time without fixing that.
  Sonnet at low effort was as fast to the first line and drew the roof,
  door, window, ears and nose. One Sonnet proposal costs about 25 Haiku
  ones. Shown this table, the user chose Sonnet as the default (2026-12-04)
  with a $1 daily cap; Haiku stays on the Moteur button. Measure quality,
  not only cost, before picking the "cheap" model for a visual task.
- **The first prompt was too cautious**: "return nothing when unsure" made
  Haiku answer `keep *` with no element on a clear sketch. "Commit early,
  a tentative completion is better than nothing" fixed it.
- **A wrong test sketch looks like a model failure.** The synthetic tree's
  crown was drawn downwards (y grows down), and "verre à pied" was a fair
  reading. Render test inputs and answers to an image before judging.
- **The pen reaches QML as a plain mouse.** Injected pen strokes were drawn
  by the page's `MouseArea` with unsynthesized mouse events; the status line
  said "souris". Atelier's spike saw the same for qtfb apps. So the mouse
  path is the pen on the device, pen hover shows as mouse moves with no
  button, and a stylus-only handler cannot be relied on. ^[inferred] for a
  real pen; only injected events were seen.
- **Finger moves can arrive as unflagged mouse moves** in `qmltestrunner`
  while a touch `PointHandler` is active, and Qt sends hover events at a
  still cursor when items change under it. Guard the mouse path with the
  touch handler's `active` and count hover only when the position moves.
- **Long AI lines need small Canvases.** A line across the page as one
  bounding-box `Canvas` is about 9 MB of image; chunks are cut at 240 px a
  side.
- **An overlay with its own rail at the same place lets taps through** to
  the main rail underneath (TapHandler grabs passively): the session
  picker's Retour also accepted the proposal. Disable the covered rail.
- **A cut stream's usage is wrong**: after a cancel, the output count is
  only the `message_start` value. Estimate from the text received plus a
  thinking allowance, or the "hard" budget under-counts the requests that a
  pen-down cancels all the time.
- **Request ownership needs a backend counter**: frontend request ids
  restart at 1 with each new frontend while the backend lives on.
- **Image models are slow and noisy, not small-output bound.** Seven
  OpenRouter image models measured from the tablet: none reliably under
  4 s; the model in use ranged from 4.4 to 14.4 s the same day; 512 px
  output or a shorter prompt did not help. Hiding the wait works better:
  Sonnet lines in about 1 s, replaced by the image when it lands.
- **Image models misread unfinished sketches** (a house without its second
  roof slope became a box in most runs). Passing the SVG model's subject
  guess ("The sketch shows: maison simple.") gave a proper house. Use the
  fast text model to read, the image model to render.
- **Benchmark where the key lives**: the image benchmark ran as a CLI mode
  of the backend on the tablet, so the OpenRouter key never left it.
- **The screen lock does not stop the user.** During the 15:44 check the
  user was drawing in the same app; the route's taps landed on their
  drawing (an Annuler, a dot). Undo restored it. Before a route, read the
  app's log for recent strokes, and after any UI change that moves the rail
  (a new button), take a screenshot inside the app before tapping. Rule
  since then: a screenshot before every tap batch, and stop (release the
  lock, tap nothing) if it shows the user's own activity.
- **On the tablet, a finger touching during a pen stroke arrives in the
  pen's mouse stream**: the stroke jumped to the finger and back. A palm
  check at touch start is not enough; drop points that jump far within a
  few milliseconds.
- **Process**: one review by a Fable subagent before the second deploy found
  twelve real problems, two reproduced (picker taps, a lost "ready" leaving
  the app at "démarrage" forever). Worth doing before the first deploy.
- **Do not restart the UI on your own when sessions coordinate reboots**:
  the first deploy's `rm-restart-ui --wait --reboot` ran a few minutes
  before a shared 02:15 reboot was announced. Copy files and wait.

## Checked on the device

02:15 on 2026-12-04, first build, pen strokes injected with the test tool
`tools/rmpen` (writes pen events to `/dev/input/event1`; `rm-tap` is finger
only): app opened from the home strip, strokes drawn, Haiku proposal in
grey, Accepter to black, revision after a new stroke, Moteur to Sonnet and
Proposer, Séances with a thumbnail, Fermer with the backend kept alive.

02:53, build with the review fixes (after the 02:50 shared reboot): new
session from Séances, a face (Sonnet added ears, nose, smile), finger swipe
left rejected it without drawing, Annuler brought it back, swipe right
accepted it, Exporter wrote a PNG, the bottom-edge swipe closed the app;
input line "stylet" then "doigt". Annuler restoring a proposal still
triggered a paid re-ask; fixed in a later build that waits for the next
reboot.

Not checked on the device: engine B with the real API (no OpenRouter key on
the tablet yet), drawing with the real pen and its hover (only injected pen
events), delete, Effacer, the budget and storage refusals.

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-croquis-sketch-recognition]]: input path and the
  shared Anthropic key
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[skills/remarkable-appload-apps-on-home-screen]]
- [[synthesis/remarkable-app-storage-audit]]
- [[skills/remarkable-monde-generated-world]] — Monde, a Haiku-drawn world explored by touch (same SVG streaming idea)
- [[skills/remarkable-atelier-drawing-app]] — the plain drawing app (qtfb+evdev, pen pressure)
- [[concepts/remarkable-app-ux-guidelines]]
