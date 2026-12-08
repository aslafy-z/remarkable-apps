---
title: "reMarkable 2: UX rules for touch apps, from alex's feedback (Kube app)"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/ux
  - topic/kubernetes
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T03:07:00Z
updated: 2026-12-02T03:07:00Z
summary: >-
  What alex asks of a reMarkable 2 app: vertical button rail on the right edge, Close everywhere plus a closing gesture, swipes and drags, drill-down, structured detail, home summary. Built in the Kube app.
provenance:
  extracted: 0.7
  inferred: 0.3
base_confidence: 0.7
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: related
  - target: "[[entities/remarkable-2-tablet]]"
    type: related
---

# reMarkable 2: UX rules for touch apps, from alex's feedback

Rules for the next app built for [[entities/remarkable-2-tablet]]. They come
from five rounds of feedback on one app, a k9s-like Kubernetes browser
(`apps/kube/`, AppLoad id `kube`, Go backend plus QML, same
shape as [[skills/remarkable-appload-backend-app]]). Each round rejected
something that passed its tests, so the rules below are the part worth
keeping; apply them from the first version instead of waiting to be told.

## The rules, in the order they cost a round

1. **Controls go in one vertical column along the right edge.** The user
   holds the tablet with the right hand and moves the thumb up and down:
   "en haut en bas c'est plus facile que gauche droite". A row of buttons
   along the bottom, even grouped in the right corner, was rejected as
   "pas opti". Buttons spread over the top and the bottom of the screen
   were rejected before that.
2. **Every view has a Close button, and the app has a closing gesture.**
   A view with only Back was reported in capitals as missing a way out.
   The gesture is a swipe from the very bottom edge upwards ("tout en bas
   en haut").
3. **Gestures are expected, not optional.** Horizontal swipe turns a page,
   vertical drag scrolls a detail page, long press opens the actions of a
   row. A first version with buttons only was called out at once.
4. **A list of objects with a text dump behind each row is "pas assez
   avancé".** The user wanted, all together: drill-down between related
   objects, a detail page laid out in parts, a home page that summarises
   the whole, shortcuts (row menu, recents, filter) and live updates.
5. **"Un peu plus sympa" means visual hierarchy**, not decoration: a title
   bar with the kind in large type, status as a badge, counts with a filled
   pill when something is wrong, rounded buttons.
6. **Little keyboard.** The request said so from the start. Choices are
   made in full-screen pickers; text entry is a last resort (one name
   filter, typed on large on-screen keys).

## Layout that implements them

- `Rail.qml`: a 200 px column on the right, buttons stacked from the bottom
  (168 x 92 px, 12 px apart). The last buttons keep the same place in
  every view: page up, page down, Back, Close. View-specific buttons stack
  above them. Up to 14 buttons fit on the 1872 px height.
- The content takes the remaining 1204 px. Fifteen two-line rows of 112 px
  fit under a 120 px title bar.
- Pickers, the confirmation dialog and the on-screen keyboard are
  full-screen overlays that reuse the rail for their own buttons (Cancel,
  Done, plus and minus of a replica count), so the thumb never leaves the
  edge. The confirmation box sits at the bottom, next to the rail.
- A selector button in the rail shows a small caption and the current
  value, elided in the middle (`adm…lab`); the title bar carries the full
  value.
- The same rule was reached independently in the Hacker News reader, see
  "One-handed use" in [[skills/remarkable-appload-backend-app]], where the
  answer to "which hand" was "do what other apps do" and Back was asked on
  the right.

## Gestures

One detector for the whole app, above every view (`SwipeArea.qml`): an
`Item` with a single `PointHandler { target: null }`. It holds a passive
grab, so buttons underneath still get their taps and the gestures of the
patched AppLoad window ([[skills/remarkable-appload-apps-in-sidebar]])
keep working. It decides when the finger lifts:

| Gesture | Condition | Effect |
|---|---|---|
| Swipe left / right | 150 px, twice as horizontal as vertical | next / previous page |
| Drag up / down | 40 px, twice as vertical as horizontal | a detail page moves by that distance; a list or picker turns one page past 150 px |
| Swipe up from the bottom | starts in the bottom 120 px, travels a fifth of the height | close the app |
| Starts in the top 120 px, vertical | ignored | left to AppLoad's top swipe |
| Long press on a row | `MouseArea.pressAndHold`, finger not moved | row menu |

- The main file dispatches by what is in front (confirmation, keyboard,
  picker, detail, list), so views hold no gesture code.
- `TapArea.qml` is a `MouseArea` that emits `tapped` only when the finger
  lifts within 40 px of where it landed and `mouse.wasHeld` is false. Its
  `armed` property replaces `pressed` for the inverted look, so a swipe
  across rows does not flash them black.
- Scrolling is applied once, on release, by the distance dragged: text
  moves by whole lines, the laid-out page by pixels. No content follows
  the finger while it moves; on e-ink that leaves trails. ^[inferred]
- The closing threshold started at a quarter of the height and was lowered
  to a fifth. Whether it feels right on the device is not confirmed.

## What "advanced" meant for a browser of objects

- **Home page first.** Counts per kind with the number needing attention,
  a breakdown by status as bars, the latest warnings. Every element opens
  the list it summarises. A kind that cannot be read costs its tile, not
  the page.
- **Drill-down with the way back.** The backend names what can be opened
  from an object (`related`: the pods a workload or service selects, the
  pods on a node, the pods of a namespace) as a kind plus selectors; the
  frontend pushes the current list and object on a stack. Back pops to the
  object the list was opened from. Picking another namespace or kind
  leaves the drill-down.
- **Structured detail.** Containers as cards with a state badge (thick
  border when unhealthy) that open their logs, conditions as badges with
  the message only when bad, events with a type badge and a count. YAML
  and logs stay as fixed-pitch text.
- **Health at a glance.** A row guessed as unhealthy from its printed
  columns gets a bar on the left and a filled badge; a `Problems` toggle
  keeps only those. The guess reads the server-side Table (the columns
  `kubectl get` prints), which works for any kind including CRDs.
- **Shortcuts.** Long press for the row menu, recently used kinds first in
  the picker, a name filter, a letter bar to jump in a 371-entry picker.
- **Live.** `Auto` reloads the list and `Follow` reloads the end of a log
  without clearing the screen first; e-ink then only repaints what
  changed. ^[inferred]

## Process lessons

- Show the layout before polishing it. Three rewrites of the control
  placement (top and bottom, bottom rows, right rail) each took a full
  build-test-deploy cycle. A single early question, "where does your thumb
  rest", would have saved two. ^[inferred]
- The user's feedback is terse and arrives while the build runs. Treat each
  message as a requirement of every later app, not of the current screen.
- Tests passing says nothing about reach. Assert the layout rule itself:
  the QML tests check that the named buttons share one x, sit past 85 % of
  the width and follow each other within 150 px.
- A deploy that replaces the backend closes the app under the user's
  hands. The deploy script compares the backend's hash and only swaps the
  frontend files when it is unchanged.
- This page's on-device status: the rail, home page, overview and
  drill-down were checked on screenshots and with synthetic touch events
  only. The user had used the two earlier layouts on the tablet.

## QML traps met on the way

- A property named `top`, `data`, `states`, `scale` or `focus` shadows an `Item`
  member; an id named `text` or `status` clashes inside a delegate. The
  app then fails to load with only "Did not load any objects".
- `Row`, `Column` and `Grid` place children on the next polish. A test that
  taps right after a state change hits an overlapping sibling; wait with
  `isPolishScheduled` / `waitForPolish` on the window, and look the item up
  after waiting, since a layout change can recreate repeated items.
- Noto Sans on the tablet has `‹ › « » ← → ↑ ↓ ×` but no check mark; Noto
  Mono has none of the arrows.

## Related

- [[skills/remarkable-homelab-diagnostics-and-briefing]] — the answer already on screen: cause lines per row and a briefing on the home page
- [[skills/remarkable-appload-backend-app]] — protocol, Go backend, the
  earlier one-handed notes, and why AppLoad's Reload is unsafe with the
  sidebar patch.
- [[skills/remarkable-appload-qml-app]] — app format, offscreen harness.
- [[skills/remarkable-appload-apps-in-sidebar]] — the gesture overlay this
  app coexists with.
- [[entities/remarkable-2-tablet]] — device sheet.
- [[synthesis/remarkable-hardware-constraints-x-appload-ux]] — hardware physics → UX conventions synthesis
