# Casse-têtes for the reMarkable 2

Logic puzzles as an AppLoad frontend (QML only, no backend) for a reMarkable 2
running xovi and AppLoad: Sudoku, Logimage (nonogram), Ponts (hashi) and
Boucle (slitherlink). Everything works offline. Every puzzle has a unique
solution, proved by the same solver that grades it.

## Playing

The home page has one band per genre, one tile per level plus the daily
puzzle. A tap on a tile resumes the game in progress at that level, or starts
a new one. A thick border marks a game in progress; the card at the top
resumes the last game opened. Every game in progress is saved (one per genre
and level, plus the daily one), with its full undo history and its time.

Controls sit in the rail on the right edge. Shared buttons, bottom up:
`Fermer`, `Accueil`, `Vérifier` / `Indice`, `Annuler` / `Refaire` (unlimited).
`Nouvelle` (abandon, asks first) and `Recommencer` (clear the grid, can be
undone) sit at the top of the rail. A swipe up from the bottom edge (finger)
closes the app.

| Genre | Levels | Play |
|---|---|---|
| Sudoku | Facile, Moyen, Difficile, Expert | Tap a cell, then a digit key; or tap a key first, then every cell that takes it (`Effacer` works the same way). `Notes` switches the keys to pencil marks, `Notes auto` writes every candidate. The selected cell's digit (or the armed key's) is framed everywhere. |
| Logimage | 10 x 10, 15 x 15, 20 x 20 | `Remplir` / `Croix` picks the mark. Tap a cell, or drag along a row or column: an outline shows the run, which is painted when the pen lifts. A drag that starts on a mark erases that mark along the run; a mark is never painted over the other one. A clue turns grey once its line matches it. |
| Ponts | Facile 7 x 7 to Expert 13 x 13 | Tap in the gap between two islands: 0, 1, 2 bridges, then 0 again. Where two pairs cross the same cell, drag from an island towards the other one. An island with all its bridges turns black; one with too many gets a second ring. |
| Boucle | Facile 6 x 6 to Expert 10 x 10 | Tap near a side: line, cross, blank. Drag from dot to dot to draw a path, applied when the pen lifts (a path starting on a line erases). A number turns grey once met. |

- `Vérifier` marks, until the next move, sudoku cells whose digit repeats in
  a row, column or box, and logimage cells, bridges and boucle sides placed
  against the solution.
- `Indice` fixes the selected cell, else the first wrong mark, else reveals
  one missing cell, bridge or side. A game solved with hints counts in the
  stats but never sets a record.
- The daily puzzle (`Défi du jour`) is the same for everyone on a given day:
  it is generated from the date. Its level is Moyen (15 x 15 for Logimage).
- The header shows the play time in minutes (`Chrono` on the home page hides
  it; time is still counted), the clock and the battery level. Time only runs
  while a game is open and touched in the last two minutes.
- `Statistiques`: per genre and level, puzzles solved, record and average
  time; daily puzzles solved and the current streak.

## How levels are graded

| Genre | Rule of a level |
|---|---|
| Sudoku | Hardest technique needed by a solver that tries the simplest first: 1 singles; 2 locked candidates, naked and hidden pairs; 3 triples, X-wing, XY-wing; 4 swordfish, XYZ-wing, quads, simple colouring. Facile keeps at least 36 givens. |
| Logimage | Size. Every picture is solvable line by line, without guessing. |
| Ponts | Grid size and island count, plus the rules needed: 1 capacity and crossing; 2 isolation (a group closed off from the rest); 3 trial (a count that leads to a contradiction), once for Difficile and three times for Expert. |
| Boucle | Grid size, plus the rules needed: 1 numbers, corners and no early loop; 2 each number with its four corners; 3 trial, as for Ponts. |

A puzzle is kept only when its level's solver finishes it. The rules are
sound deductions that never assume uniqueness, so a finished solve proves the
solution unique; the tests also count solutions by brute force.

## Where puzzles come from

Generators run on the tablet in a `WorkerScript`, off the UI thread, while
the app is open. They keep two puzzles ready per genre and level, plus
today's daily puzzles, in the settings file. When that stock is empty (first
launch, or two games in quick succession), the next puzzle comes from a
bundled set of 200 per level (`ui/bundle/`, made by the same generators on the
PC).

Generation times measured on the tablet (2026-12-04): Sudoku Facile 0.14 s,
Moyen 1 to 9 s, Difficile 3 to 13 s; Logimage under 0.4 s; Ponts Facile and
Moyen under 1 s, Difficile 7 to 38 s; Boucle Facile 2 s. The tablet runs this JavaScript about
300 to 4000 times slower than node on a laptop, so the levels that would take
a minute or more there (Ponts Expert, Boucle Difficile and Expert: 44, 220
and 520 ms in node) come from the bundled sets only (`BUNDLE_ONLY` in
`ui/logic/game.mjs`). Sudoku Expert was not timed on the tablet.

## State

`/home/root/.config/cassetetes.ini` (Qt.labs.settings) holds the games in
progress, the stats, the stock and the position in each bundled set, as JSON.
It is written two seconds after the last move, and when the app is hidden or
closed.

Storage: the app takes 0.9 MB in `appload/cassetetes` (code plus the bundled
sets) and the settings file about 10 KB (games keep their full undo history;
a solved game drops it), far under the 50 MB budget set for this app. It
writes nothing else, so it needs no free-space check.

## Layout

| Path | Content |
|---|---|
| `ui/logic/rng.mjs` | seeded random numbers |
| `ui/logic/sudoku.mjs`, `nonogram.mjs`, `hashi.mjs`, `loop.mjs` | generators, solvers, graders |
| `ui/logic/game.mjs` | game state: moves, undo/redo, win, Vérifier, hints, stats |
| `ui/logic/worker.mjs` | generation off the UI thread |
| `ui/bundle/` | bundled puzzle sets (`mise run bundle`) |
| `ui/Main.qml` | root: state, persistence, puzzle supply, views |
| `ui/Home.qml`, `Tile.qml`, `StatsView.qml` | home page and stats |
| `ui/GameView.qml`, `Header.qml`, `Box.qml`, `Key.qml` | game shell |
| `ui/SudokuBoard.qml`, `NonogramBoard.qml`, `HashiBoard.qml`, `LoopBoard.qml` | boards, one item per cell, bridge or side, so a move redraws only what it changed |
| `ui/BoardInput.qml` | pen, finger and mouse reduced to one stream, pen position from hover, palm rejection |
| `ui/Rail.qml`, `RailButton.qml`, `RailPair.qml`, `EdgeClose.qml` | right-hand rail, bottom-edge close |
| `tests/logic.test.mjs` | node tests: uniqueness, grading, solvers, rules, bundles |
| `tests/tst_app.qml` | QML tests: every view and interaction, resume after closing, worker |
| `tools/bench.mjs`, `tools/bundle.mjs`, `tools/shots.qml` | timings, bundles, PC renders |
| `tools/device-check.py` | plays each genre on the tablet with `rm-tap` (taps computed from the saved puzzle) and saves screenshots |

The logic is written as ES modules so the same files run under node (tests,
bundles) and in QML (`import "logic/game.mjs" as Game`, and as the
`WorkerScript` source).

## Tasks

```sh
mise run test     # node tests, qmllint, qmltestrunner (offscreen)
mise run bench    # generator timings under node
mise run bundle   # regenerate ui/bundle (200 per level, a few minutes)
mise run shots    # PNGs of the views at 1404 x 1872 in shots/
mise run deploy   # build and copy to the tablet
RESTART=1 mise run deploy   # same, then restart the tablet UI
mise run logs     # follow AppLoad and QML messages on the tablet
```

`RM_HOST` overrides the SSH destination (default `root@10.11.99.1`). AppLoad
lists a new app, and loads new QML, only after a UI restart (or a Refresh from
the home grid while no app is open). `RESTART=1` goes through
`tools/rm-restart-ui` and closes whatever is open.
