---
title: >-
  reMarkable 2: Tactiques, offline chess puzzle trainer (QML only)
category: skills
tags: [topic/remarkable, topic/qml, topic/chess, topic/offline]
sources:
  - conversation:2026-12-04
created: 2026-12-04T01:15:00Z
updated: 2026-12-04T01:40:00Z
summary: >-
  Tactiques: 50,000 Lichess puzzles bundled in a QML-only AppLoad app, JS move generator, Canvas pieces from SVG paths, Glicko-1 rating; device timings and the gotchas met.
provenance:
  extracted: 0.85
  inferred: 0.15
  ambiguous: 0.0
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[skills/remarkable-chess-appload-app]]"
    type: related_to
  - target: "[[skills/remarkable-mots-word-game]]"
    type: related_to
---

# reMarkable 2: Tactiques, offline chess puzzle trainer (QML only)

Chess tactics trainer for [[entities/remarkable-2-tablet]], built
2026-12-04 so that the tablet stays useful offline. Sources in
`apps/tactiques`, AppLoad id `tactiques`, frontend only
(format and harness in [[skills/remarkable-appload-qml-app]]). It
complements Chessmarkable ([[skills/remarkable-chess-appload-app]]), which
plays full games.

## What it does

- Puzzles from the Lichess puzzle database (CC0). The opponent's first
  move plays after 700 ms, marked with corner brackets and named on the
  status line; the player finds the rest by tap-tap or drag. A mating move
  is accepted even when the stored line has another one (Lichess rule).
- Modes: Entraînement (Glicko-1, start 1500, unseen puzzle nearest the
  rating), Thème (27 themes, score per theme on the picker tiles, "à
  revoir" pill under 60 % over 10+), Série (5 min, 800 + 60 per solve,
  ends at the first mistake, clock runs only while the player has the
  move, no rating change).
- Only the first attempt rates; Indice or Solution counts as a failure;
  replays from the history never rate. History of 1000 entries, "Rejouer
  ratés" queue, resume of the puzzle in progress.

## Data: Lichess database to shards

- `lichess_db_puzzle.csv.zst` (Dec 2026): 311 MB compressed, 1.18 GB
  CSV, 6,217,718 puzzles. Columns `PuzzleId, FEN, Moves, Rating,
  RatingDeviation, Popularity, NbPlays, Themes, GameUrl, OpeningTags`.
  The FEN is the position **before** the opponent's move; `Moves[0]` is
  that move.
- Filter: rating 600 to 2599, deviation ≤ 90, popularity ≥ 85, plays ≥ 600
  (≥ 250 above 2000). 2,297,027 candidates passed, so every 100-point band
  filled its 2500 slots.
- Selection per band: up to 70 puzzles per pickable theme (rarest theme
  first, reservoir samples), then random fill, fixed seed. Thin spots that
  remain: mate in 1 above 2200 (13, 7, 1, 0 per band), intermezzo and
  trapped piece at 600 to 700. ^[inferred] Mate in 1 is rare at high
  ratings in the source itself.
- Line format `id|fen(4 fields)|uci moves|rating|theme letters`: 4.5 MB
  for 50,000 puzzles, 4.7 MB `resources.rcc` uncompressed. Shards are read
  with `XMLHttpRequest` on a `qrc:` URL, only when needed.
- `tools/validate.js` replays all 50,000 lines with the app's own
  `Chess.js` under Node (each move legal, mate themes end in mate after
  the right number of moves): 2 s.

## Device measurements (rM2, 2026-12-04)

| Step | Time |
|---|---|
| Load and split a 2500-line shard from `qrc:` | 194 ms first, 21 ms next |
| Prepare a puzzle line (legal moves + French SAN of every move) | 92 to 154 ms |
| Legal moves of one position | 11 to 19 ms |
| Canvas repaint of the board (`Canvas.Immediate`) | 5 to 39 ms |

So no Go backend was needed. The rule of thumb: JS on the rM2 is about
20x slower than Node on the laptop for this code. ^[inferred]

## Gotchas met

- **No chess glyphs.** The tablet's Noto fonts lack U+2654 to U+265F
  (checked with `fc-query` on the fonts copied from the device). Pieces
  are the Cburnett SVGs (Wikimedia Commons, author offers GFDL, CC BY-SA
  3.0, BSD or GPL; BSD chosen) drawn on Canvas with
  `ctx.path = "<svg path data>"`, which Qt 6.8's Context2D accepts.
- **Transforms around `ctx.path` misplace shapes.** With
  `ctx.transform(...)` set before assigning `ctx.path`, the knight's eye
  (an ellipse with its own rotation matrix) landed two squares away on the
  board Canvas, while a test canvas drew it right. Fix: bake every SVG
  transform into absolute path data at generation time
  (`tools/make_pieces.py` parses M/L/H/V/C/S/A/Z and rotates arcs).
- **Node `vm` context globals are slow.** Running the QML `.pragma
  library` file in a `vm` context made top-level names context globals:
  88 s to validate the puzzles. Wrapping the source in a function so the
  names are locals: 2 s (`tools/load-chess.js`).
- **AppLoad reads `resources.rcc` at each launch.** The journal logs
  "Resources unloaded for tactiques" on close and a new random `qrc:/XXXX/`
  root on the next open. A home-grid Refresh (another session's, at 00:33)
  listed the new app without a UI restart. ^[inferred] A files-only
  reinstall of a QML-only app is live at the next open.
- **Rail `Column` places new buttons on the next polish**: UI tests that
  click right after switching views hit stale positions; `wait(20)` before
  `mouseClick` (same trap as in [[skills/remarkable-eink-touch-app-ux-rules]]).
- **Never `pkill -f` a shared tool.** About nine sessions run
  `rm-lock take --wait` on the same PC; `pkill -f 'rm-lock take --wait'`
  meant to cancel one wait ended the waits of three other sessions. A
  `pkill -f` whose pattern appears in its own command line also kills the
  calling shell (exit 144, seen twice). Stop only processes you started,
  by PID (`$!` or the background task id).
- **Resume by shard index breaks when the data changes.** After the
  puzzles were regenerated, the saved `{band, index}` reopened another
  puzzle (a non-fork in Fourchette mode). The resume state now carries the
  puzzle id, checked against the line and searched in the shard if moved
  (`Logic.findInShard`). The seen bit set is index-based too, so a data
  change only scrambles which puzzles count as seen. ^[inferred]
- `Qt.labs.settings` writes on destruction: a test that destroys an app
  and creates another on the same file needs a `wait()` in between.

## Design choices (from a Fable design review)

- Board at the bottom (1136 px, flush against the rail), information on
  top, status line just above the board, file letters in a 120 px strip
  that keeps the close swipe off the squares.
- Marks by shape, not shade: corner brackets for the last move, a solid
  inner frame for the selection, a dot with a white ring for targets, a
  black ring for captures, a double frame for the hint, a thick frame for
  a king in check. Dark squares `#bdbdbd`, black pieces with a thin white
  halo.
- Rail bottom up: Fermer, Retour, Mode, Historique, gap, Suivant,
  Réessayer, Indice, Solution; dimmed, never hidden.
- Série clock: 10 segments, one lost every 30 s; the number is refreshed
  on moves and every 10 s in the last minute, to spare e-ink repaints.

A Fable code review then found ten state bugs, all in `Main.qml` (a swipe
loading two Série puzzles, a finished puzzle resumed, a Série puzzle
becoming rated after a restart, stale timers and shard answers firing on
a newer puzzle). Fixes: a request counter on shard loads, timers stopped
at each puzzle start, `done` saved with the resume state, no resume state
in Série.

## Checked on the device

- 2026-12-04 00:35, first build (provisional data): opened from the home
  grid, solved a puzzle (1500 → 1675), failed one (Raté, Réessayer lit),
  opened the Thème picker and a Fourchette puzzle, the history, closed.
- 01:27, final data and review fixes: solved a resumed puzzle, failed
  one, Réessayer then Solution step by step to the end of the line, Mode
  picker with per-theme scores, a Mat en 2 puzzle, the history (4 rows),
  a Série start (clock 5:00, 10 segments, Indice and Solution dimmed),
  Fermer back to the home grid. No QML error in the journal.
- 01:35, after the resume fix: fresh state (file removed), opened at 1500.
- Not verified on the device: a promotion by the picker, the Série clock
  running out, the bottom-edge close swipe, stylus input (all covered by
  PC tests or untested).

## Lessons learned

- **Surprised on the device:** nothing in the rendering. The Canvas board,
  SVG-path pieces and fonts looked the same as the PC render; JS was fast
  enough (puzzle ready in 0.15 s), so measuring first saved a Go backend.
- **What failed, and why:**
  - The knight's eye drawn two squares away: a Canvas transform set
    around a `ctx.path` assignment. Baking transforms into the path data
    fixed it. The PC render showed the bug, so it never reached the device.
  - Resume reopened the wrong puzzle after the data was regenerated,
    because the state kept a shard index without the id. Seen only on the
    device, since the PC tests used fixed fixtures.
  - Ten state bugs in `Main.qml` (timers and async shard loads outliving
    the puzzle they were started for, Série edge cases) passed the first
    tests; an independent code review found them.
  - `pkill -f` on a shared tool ended other sessions' lock waits.
- **What I would do differently:** start the large download first and
  through `aria2c -x16` (the shared link gave 40 KB/s to one connection),
  and build provisional data from the partial stream sooner; put an id in
  every persisted reference to bundled data from the start; give each
  async load a request counter from the start.
- **For the next tablet app:**
  - A QML-only update needs no UI restart: AppLoad reads `resources.rcc`
    at each launch. Only a new app needs a rescan (home grid Refresh) or a
    restart to be listed.
  - Check glyphs with `fc-query` on fonts copied from the device before
    using any symbol; draw the rest on Canvas.
  - The other sessions' apps may be left open on screen: close them with
    their own Fermer button, never with a gesture that could hit content.
  - Rail `Column` buttons move on the next polish; UI tests need a short
    `wait()` before clicking after a view change.

## Related

- [[entities/remarkable-2-tablet]] — device sheet
- [[skills/remarkable-appload-qml-app]] — app format, rcc, offscreen harness
- [[skills/remarkable-appload-backend-app]] — the backend this app did not need
- [[skills/remarkable-ui-restart-rule]] — why the deploy installs files only
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — device checks, `rm-lock`
- [[skills/remarkable-app-ux-preferences]] — rail, swipes, density
- [[skills/remarkable-eink-touch-app-ux-rules]] — rail layout, TapArea, polish trap
- [[concepts/remarkable-app-ux-guidelines]] — UX checklist
- [[synthesis/remarkable-app-storage-audit]] — 50 MB budget, 4.6 MB used
- [[skills/remarkable-mots-word-game]] — rail, TapArea and EdgeClose components and mise tasks copied from it
- [[skills/remarkable-appload-minesweeper]] — same QML-only skeleton
- [[skills/remarkable-chess-appload-app]] — Chessmarkable, full games
