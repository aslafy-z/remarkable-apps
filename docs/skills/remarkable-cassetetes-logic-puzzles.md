---
title: >-
  reMarkable 2: Casse-têtes, logic puzzles generated on the tablet (QML only)
category: skills
tags: [topic/remarkable, topic/qml, topic/games, topic/algorithms]
sources:
  - conversation:2026-12-04
created: 2026-12-04T01:40:00Z
updated: 2026-12-04T01:40:00Z
summary: >-
  Sudoku, Logimage, Ponts and Boucle in one AppLoad app: graded solvers that prove uniqueness, ES modules shared by node and a QML WorkerScript, V4 speed on the rM2, bundled sets for slow levels, scripted device check.
provenance:
  extracted: 0.8
  inferred: 0.15
  ambiguous: 0.05
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
  - target: "[[skills/remarkable-appload-minesweeper]]"
    type: related_to
---

# reMarkable 2: Casse-têtes, logic puzzles generated on the tablet

`apps/cassetetes`, AppLoad id `cassetetes`, QML only (method in
[[skills/remarkable-appload-qml-app]]). Four genres: Sudoku (4 levels), Logimage
/ nonogram (10, 15, 20), Ponts / hashi (7x7 to 13x13), Boucle / slitherlink
(6x6 to 10x10), each with a daily puzzle seeded by the date, unlimited undo,
autosave of every game in progress (one per genre and level), hints, stats.
UX follows [[skills/remarkable-app-ux-preferences]] and
[[skills/remarkable-eink-touch-app-ux-rules]]. Built 2026-12-04 for offline
play in a plane.

## Graded solvers that prove uniqueness

Each genre has a logical solver with tiers of rules; a generated puzzle is
kept only when the solver for its level finishes it. All rules are sound
deductions that never assume uniqueness, so a finished solve proves the
solution unique (brute-force counters in the tests confirm it).

| Genre | Tiers |
|---|---|
| Sudoku | 1 singles; 2 locked candidates, pairs; 3 triples, X-wing, XY-wing; 4 swordfish, XYZ-wing, quads, simple colouring. Level = hardest tier used, simplest first. |
| Logimage | Exact line solver (forward/backward DP over clue blocks); pictures must be line-solvable. Blob noise with one smoothing pass, half mirror-symmetric; a stuck solve flips an undecided cell and retries. |
| Ponts | 1 capacity and crossing (domains as bitmasks of {0,1,2}); 2 isolation via group deficits (a group whose islands would all be full and that is not everything is closed off); 3 trial (contradiction under 1-2). Expert needs three trials. |
| Boucle | 1 numbers, vertex degree 0 or 2, no early loop; 2 each numbered cell with its four corners (16 assignments); 3 trial, only on sides next to a line or a number, all deductions of a pass applied. The loop comes from growing a region with no hole and no 2x2 checkerboard. |

Performance lessons: digging clues first with the cheap tier and only then
with trials cut Boucle Expert from 8.5 s to 0.5 s in node; computing
isolation once per pass from group deficits made Ponts 3x faster.

## ES modules shared by node and QML

The logic is `.mjs`. node runs the tests and writes the bundles; QML imports
the same files (`import "logic/game.mjs" as Game`), and a `WorkerScript {
source: "logic/worker.mjs" }` imports them with ES `import` and generates off
the UI thread. Confirmed on the tablet's Qt 6.8.2.

## Speed of QML JavaScript on the rM2

Measured on 2026-12-04 (generation in the WorkerScript): the tablet's V4
runs this code about 300 to 4000 times slower than node on the laptop, and
Qt's V4 on the laptop is already 15 to 40 times slower than node. Examples:
Sudoku Moyen 6 ms in node, 1-9 s on the tablet; Ponts Difficile 6 ms in node,
7-38 s on the tablet. Estimate device cost from node timings with that range
before choosing on-device work. ^[inferred]

Resulting design: the worker keeps 2 puzzles per level and today's dailies
in the settings file; when the stock is empty a bundled set (200 per level,
`ui/bundle/*.json`, read with `XMLHttpRequest` from `qrc`) answers at once.
Levels that take a minute or more on the tablet (Ponts Expert, Boucle
Difficile and Expert) are bundle-only. A watchdog drops a request after
15 minutes; answers carry a request id so late ones are ignored.

## Device facts found here

- **Injected swipes arrive as one jump.** `rm-tap X1 Y1 X2 Y2` writes all
  events at once: QML sees the press and then the end point, with nothing in
  between, and a Flickable does not scroll (the home grid's Refresh tile at
  the bottom cannot be reached). Board drags must fill the cells between the
  last point and the new one, and take the release position into account.
- AppLoad's window logs `window.qml:537: TypeError: Cannot read property
  'unloading'` when apps close, for several apps, so `unloading()` is not a
  reliable save point: also save on `visible` false, on
  `Component.onDestruction`, and debounced 2 s after each move.
- Opening the app from the home grid after its Refresh showed the build
  registered at that Refresh, not the files installed since. The Tactiques
  and Hublot sessions saw AppLoad serve an updated `resources.rcc` at the
  next launch from the launcher (resources are unloaded at close). The grid
  keeps its own library, which may explain the difference. ^[ambiguous]
- QML binding pitfall that cost a test: `game !== null && game.solved &&
  app.rev >= 0` never re-evaluates once `game.solved` is false, because the
  short-circuit skips `rev`. Read the revision counter first.

## Scripted device check

`tools/device-check.py` plays each genre with `rm-tap`: after opening a game
it reads the saved puzzle from `/home/root/.config/cassetetes.ini` over SSH
and computes taps on real cells from the layout formulas, so one locked
batch covers every genre ([[skills/remarkable-screenshot-and-tap-over-ssh]]).
A pre-check compares the icon region of a fresh screenshot with the expected
one and aborts before tapping when another session changed the screen,
which happened three times in one evening (a blank GitHub window, a
launcher reload, a home screen).

## Checked on the device (2026-12-04)

Final build (third install, live after the 02:50 reboot): icon on the home
strip and in the launcher; one game of each genre played with `rm-tap`
(digits and notes, a logimage run and a cross, bridges and a hint, boucle
taps and a dot-to-dot drag), undo in each; games in progress and the resume
card survive closing the app and a reboot; no QML error in the journal.
Not verified on the device: stylus input (pen position from hover, as in
Croquis), Sudoku Expert generation time, a full puzzle solved to the win box
(covered by the PC tests only).

## Lessons learned

- **Surprise: the tablet's JavaScript is far slower than estimated.** I
  guessed 15-30x slower than Qt V4 on the laptop; it was closer to 40x and
  up to 4000x slower than node for search-heavy generators. Measure with a
  first install that logs timings from the real worker before deciding what
  runs on the device; keep a bundled fallback from day one.
- **Failed: two-dot drags in Boucle under `rm-tap`.** The injected swipe
  reaches QML as press then end point; the drag only looked at adjacent
  dots, so it became a tap. Any drag logic must interpolate between the last
  point and the new one, and use the release position.
- **Failed: a bound value never refreshed** because of `&&` short-circuit
  skipping the revision counter (see above). Put the counter first in every
  binding that reads mutated JS objects.
- **Gotcha: a new install is not live until AppLoad rescans.** With many
  backends running, a UI restart means a reboot that someone has to own; my
  second and third installs each waited for another session's reboot. Batch
  installs and say in the shared notes that you ride on the next restart.
- **Gotcha: the screen changes under you.** Three of my locked batches found
  another app, a reloaded launcher or the home page. A pixel check of the
  region you are about to tap, inside the lock, saved every one of them.
- **Would do differently:** write the device-check script before the first
  install (it needs nothing but the saved state and the layout numbers), and
  get the design review before writing any QML; the review's black-and-white
  highlight rule and digit-first entry would have cost nothing early.

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-appload-apps-on-home-screen]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[synthesis/remarkable-app-storage-audit]]
- [[skills/remarkable-appload-minesweeper]] — rail, buttons and bottom-edge close reused from it
- [[skills/remarkable-croquis-sketch-recognition]] — pen input pattern (position from hover, one owner per stroke) reused from it
- [[skills/remarkable-mots-word-game]]
- [[skills/remarkable-tactiques-chess-puzzles]]
