---
title: >-
  reMarkable 2: Patience, tap-driven solitaire (Klondike, FreeCell, Spider) as a QML-only AppLoad app
category: skills
tags: [topic/remarkable, topic/qml, topic/e-ink, topic/games]
sources:
  - conversation:2026-12-04
created: 2026-12-04T02:00:00Z
updated: 2026-12-04T02:00:00Z
summary: >-
  Solitaire engine and solver shared by QML and node, offline solver-checked deal lists, tap model for e-ink, card design for 16 greys, rM2 hint timings, AppLoad not calling unloading().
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
  - target: "[[skills/remarkable-appload-minesweeper]]"
    type: related_to
  - target: "[[skills/remarkable-cassetetes-logic-puzzles]]"
    type: related_to
---

# reMarkable 2: Patience, tap-driven solitaire as a QML-only AppLoad app

Sources in `apps/patience` (app id `patience`, `mise run test|shots|deals|bench|deploy`). Klondike draw 1 or 3, FreeCell with the numbered Windows deals, Spider with 1, 2 or 4 suits, for the tablet of [[entities/remarkable-2-tablet]]. Built on the Démineur template ([[skills/remarkable-appload-minesweeper]]): right rail, `TapArea`, `EdgeClose`, `Qt.labs.settings`.

## Architecture

- `ui/Engine.js` (rules), `ui/Solver.js` (search and hints) and `ui/Layout.js` (geometry and hit test) are plain JavaScript with `.pragma library` / `.import` headers. `tools/load.mjs` strips those two header lines and runs the files in a `node:vm` context, with the imported library passed in as a global, so node tools (benchmark, deal checker) use exactly the code the tablet runs. This keeps the files as classic QML JS libraries; [[skills/remarkable-cassetetes-logic-puzzles]] went the other way with ES modules.
- A game is one mutable object (piles of card ids, `up[]`, `suit[]`, `rank[]`). Atomic moves are small arrays (`[MOVE, from, to, n, flip]`, `[DRAW, k]`, `[RECYCLE, k]`), so a history is plain JSON. One user action is a group: the move plus its follow-ups (safe cards to the foundations, a completed Spider run leaving). Undo and redo work on groups.
- Saved state is deal number + history; the position is rebuilt by replay, so undo survives a restart. Replay checks every atomic move for legality and rejects a history from another build (other shuffle or rules) instead of silently building an impossible table. One settings key per variant (`Settings.setValue("game_<key>", json)`), written only for the current one, plus a format version.
- One QML item per physical card positioned from a layout array; a move changes only the moved cards' x/y/z, so only their regions repaint. The model is a count (52 or 104), so a new deal of the same size reuses the delegates.
- A property named `L` (any name starting with an upper-case letter) makes the whole component fail to load with only "Did not load any objects" from the `qml` tool; `Qt.createComponent(...).errorString()` with `QT_FORCE_STDERR_LOGGING=1` shows "Property names cannot begin with an upper case letter".

## Solver and deal lists

- Best-first search (binary heap on a position score, table of seen positions keyed with columns sorted, free cells sorted, foundations by suit rank) beat depth-first with ordered moves by a wide margin: FreeCell deals 1-12 went from up to 20 000 nodes / 12 s (DFS) to about 1 000 nodes. Score: 20 per foundation card, -3 per card above the next card a foundation needs, -6 per face-down card, -2 per break in a column, +8 per empty column, -6 per used free cell (tuned on 60 deals: the cell penalty halved the work).
- Move generation cost was dominated by `canMove` calls: for a column target only one run length can fit (ranks rise by one from the top of a run), and the foundation target is computed directly per source. That cut the per-node cost from 0.6 to 0.1 ms on the PC.
- Deal lists are computed offline (`tools/deals.mjs`, worker threads): every FreeCell deal 1..32000 is solved, failures go to `freecellSkip` (the classic unsolvable deal is 11982); Klondike seeds the solver wins (it sees face-down cards) form the "donne gagnable" lists. A depth-first fallback with 120 000 nodes on every unproven Klondike seed ran for over 14 CPU-hours; the useful setup is best-first only for Klondike (unproven seeds are simply left out) and the fallback for FreeCell only, in batches of 10 jobs so the tail does not wait on one worker.

## Device timings (rM2, 2026-12-04)

| Search | Nodes | Time |
|---|---|---|
| Klondike draw 1 hint from the deal, solver found a win | 595 | 1379 ms |
| FreeCell hint from the deal, solver found a win | 797 | 1430 ms |
| Spider heuristic hint | 0 | 8 ms |

About 2 ms per node, roughly 10 to 20 times the PC cost of this code, much less than the 300-4000x reported for the puzzle generators of [[skills/remarkable-cassetetes-logic-puzzles]]. ^[inferred] The difference is likely the workload (array cloning and string keys here). The hint runs synchronously with a node budget and a time limit; the clock must be read before every expansion (an expansion is the unit of work), not every N nodes. "Recherche…" is shown first by starting the search from a 60 ms Timer.

A search that skipped the reverse of the previous move must not report the position as lost when it exhausts: the skipped move may be the only way.

## Tap model for e-ink

- Tap selects the card and the cards above it; a tap on a card that cannot move snaps to the nearest one that starts a movable run. Tap the target pile anywhere (or its empty place). Tap the selection again: best destination (foundation, column continuing a run, same suit first in Spider, free cell before an empty column, never a whole column onto an empty one).
- Any table tap within 400 ms of a selection or move is ignored: e-ink shows the change late and invites a double tap, which otherwise drew twice, dealt two Spider rows, or moved a just-moved run again.
- A tap on a face-down card under the selection drops it instead of sending (snap would map it to the run base).
- When a FreeCell run fits on the target card but exceeds the free room, the refusal ("Pas plus de N cartes à la fois ici") is shown and the selection kept, instead of selecting the target.

## Cards on 16 greys

- Noto Sans on the tablet has the filled suit glyphs U+2660, 2663, 2665, 2666 and none of the outlined ones (2661, 2662, 2664, 2667), checked with `fc-query` on the device fonts.
- Black suits: white face, solid pips. Red suits: `#cccccc` face (grey level 12 of 16) and hollow pips with a thick outline, so colour has two cues. Pips are the app's own SVG paths drawn with `Image` + `sourceSize`; `libqsvg` is on the device and the SVGs rendered there. Index (rank + pip on one line) in the top band, which is what shows in a fan. Backs: plain black with a white inner frame (fine patterns turn to noise on 20 px strips). Spider marks same-suit runs with a black bar on the left edge.
- Fans in px, not in % of card height (56 to 72 px face-up, 20 to 24 face-down), compressed per column: face-down first, then face-up down to 40 px.
- A full-screen black frame for 250 ms before a new deal, `Rejouer` and a Spider deal, meant to force a full e-ink refresh. ^[inferred] Whether xochitl then uses a full waveform was not measured.

## AppLoad behaviour seen

- When an app closes, AppLoad logs `window.qml:537: TypeError: Cannot read property 'unloading' of null` (seen for patience, tactiques and wiki): `unloading()` is not called. Persist on every change and in the Close handler, never only in `unloading()`.
- A grid Refresh or any UI restart is needed before a newly installed app appears; another session's reboot listed it.

## Device check (2026-12-04)

Checked with `rm-screenshot` / `rm-tap`: Klondike new deal, solver hint with frames, draw with safe auto-moves, select (frame and side bar), second-tap send, tap-to-target move, undo, redo, the Jeu page switching to FreeCell (hint into a free cell) and Spider 2 suits (hint, deal), close, reopen resuming the Spider game. Not checked on the device: a win and its statistics, the confirm box, Klondike draw 3, the e-ink look of the grey faces (screenshots show pixel values, not the panel). The final build (generated deal lists, hint line cleared after a move) was installed at 02:39 and loaded at the 02:52 reboot (`Loaded app root .../patience`) but not opened: at 03:00 the user was reading a book on the tablet.

Deal lists of the final build: FreeCell 31 939 of 32 000 deals won by the solver (61 skipped, 11982 among them); Klondike seeds 1..1000 won: 639 (draw 1), 605 (draw 3), 500 of each kept. 70 minutes on 16 cores.

## Lessons learned

- **Surprised on the device:** the solver hints were fast enough (about 1.4 s for a full FreeCell or Klondike win from the deal, 2 ms per node), while a code review extrapolated 3-7 s freezes from PC timings and a 30-80x factor. Measure with a log line before redesigning for speed.
- **Failed, and why:** the offline deal check first ran a 120 000-node depth-first fallback on every unproven Klondike seed and burned 14 CPU-hours before being stopped; big job batches (50) also left one worker grinding at the tail. Time a small sample of the slowest job kind first, and keep batches small.
- **Failed, and why:** `pkill -f` / `kill $(pgrep -f "node tools/deals.mjs")` also matched the agent's own shell, whose command line contains the pattern, so the same command's edits never ran. Match the exact binary path or use the task's own stop.
- **Failed, and why:** the first PC render loaded nothing because of a property named `L`; the `qml` tool printed no reason. Probe with `Qt.createComponent(file).errorString()` and `QT_FORCE_STDERR_LOGGING=1`.
- **Would do differently:** write the double-tap guard (400 ms after any selection or move) and checked replay of saved histories from the first version; both came from the code review, not from tests.
- **For the next tablet app:** `unloading()` is never called on close (AppLoad `window.qml:537` TypeError), so persist on every change; a newly installed app needs a grid Refresh or a restart, and another session's reboot will usually do it; a tap within a few hundred ms of the previous one is often a double tap from e-ink lag.

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]] (solver kept in QML after measuring, no backend)
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[synthesis/remarkable-app-storage-audit]] (Patience budget: 50 MB; about 110 kB installed)
- [[skills/remarkable-appload-minesweeper]] (rail, TapArea, EdgeClose, scripts reused)
- [[skills/remarkable-cassetetes-logic-puzzles]]
