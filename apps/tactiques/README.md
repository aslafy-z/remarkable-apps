# Tactiques

Chess tactics trainer for the reMarkable 2, as an AppLoad application
(id `tactiques`). It works fully offline: 50,000 puzzles from the Lichess
puzzle database are bundled in the app, and the rules of chess run in the
app's own JavaScript. Frontend only, no backend.

## Use

- The opponent's first move is played after a short pause, with brackets
  on its squares and its name on the status line. You find the rest of the
  line: tap a piece (its legal targets show as dots, captures as rings),
  then tap the target, or drag the piece. A pawn reaching the last rank
  opens a picker (Dame, Tour, Fou, Cavalier).
- A wrong move shows "Raté". `Réessayer` takes it back, `Solution` plays
  the stored line one move per tap, `Indice` frames the piece to move.
  A move that mates is accepted even when the stored line has another one.
- Once the puzzle is over, its rating and themes appear, and a tap on a
  move of the line shows that position. `Suivant` (or a swipe left on the
  board) opens the next puzzle.
- Rail on the right edge, bottom up: `Fermer`, `Retour`, `Mode`,
  `Historique`, then `Suivant`, `Réessayer`, `Indice`, `Solution`. A swipe
  up from the bottom edge closes the app.

Modes (`Mode`):

- **Entraînement**: Glicko-1 rating, starting at 1500; the next puzzle is
  an unseen one close to the rating.
- **Thème**: the same, limited to one of 27 themes (mat en 1/2/3,
  fourchette, clouage, enfilade, finale, etc.). Each tile shows your score
  on that theme and "à revoir" under 60 % over 10 puzzles or more.
- **Série**: 5 minutes, puzzles from 800 upwards (+60 per puzzle solved),
  the run ends at the first mistake or when the time is up. The clock runs
  only while you have the move. Best score kept. No rating change.

Only the first attempt at a puzzle changes the rating; using `Indice` or
`Solution` counts as a failure. `Historique` lists the last 1000 puzzles,
filters the failed ones, replays one on a tap, or queues every failed
puzzle not solved since (`Rejouer ratés`). Replays are never rated.

State lives in `/home/root/.config/tactiques.ini`: rating, history, per
theme statistics, best streak, the set of seen puzzles (one bit per
puzzle) and the puzzle in progress, which reopens at the next launch.

Installed size: about 4.8 MB in `appload/tactiques` (the 50,000 puzzles
are 4.5 MB of it), plus at most about 100 kB of state (1000 history
entries and the 8 kB seen set). The deploy script refuses to install when
`/home` would drop below 1.5 GB free.

## Development

```sh
mise run test      # qmllint, QML tests (perft, rules, rating, UI), Node checks of every puzzle
mise run shots     # renders the views at 1404 x 1872 into shots/
mise run build     # build/tactiques: manifest, icon, resources.rcc
mise run deploy    # copies to the tablet, restarts the UI (RM_HOST, RM_RESTART=0)
mise run logs      # follows the tablet's AppLoad and QML log
```

- `ui/Chess.js`: 0x88 legal move generator, check and mate detection,
  FEN, UCI, algebraic notation with French piece letters (R D T F C).
- `ui/Logic.js`: shard parsing, the solving state machine, puzzle choice,
  seen bit set, history and theme statistics.
- `ui/Rating.js`: Glicko-1 of the player against fixed-rating puzzles.
- `ui/Main.qml`: state, timers, persistence, layout and rail;
  `Board.qml` (Canvas board and touch), `InfoPanel.qml`, `ModesView.qml`,
  `HistoryView.qml`, `Promotion.qml`.
- `ui/Pieces.js` (generated) and `ui/Draw.js`: pieces drawn on Canvas from
  SVG path data, since the tablet's Noto fonts lack the chess glyphs
  U+2654 to U+265F.
- `tests/`: QML tests run by `qmltestrunner`; `tests/fixtures/` holds
  three real puzzles for the UI tests.
- `tools/validate.js`: deeper perft counts and a replay of every bundled
  puzzle with the app's rules (each move legal, mate themes end in mate
  after the right number of moves), under Node.

### Puzzle data

`tools/make_puzzles.py` reads the Lichess puzzle CSV and writes
`data/r06.txt` to `data/r25.txt`, one shard per 100 rating points from 600
to 2599, 2500 puzzles at most each, and `ui/Themes.js` (theme codes,
French labels, counts per shard). Only well-rated puzzles are kept:
rating deviation 90 or less, popularity 85 or more, at least 600 plays
(250 above 2000). Each shard first reserves up to 70 puzzles for each
pickable theme, rarest theme first, then fills up at random (fixed seed).
A line is `id|fen|moves|rating|theme letters`, with the FEN without its
move counters. The app loads a shard only when it needs a puzzle from it.

```sh
mkdir -p /tmp/lichess && cd /tmp/lichess
curl -O https://database.lichess.org/lichess_db_puzzle.csv.zst
cd -
PUZZLE_DB=/tmp/lichess/lichess_db_puzzle.csv.zst mise run puzzles
```

### Pieces

`tools/make_pieces.py` turns the twelve `Chess_{k,q,r,b,n,p}{l,d}t45.svg`
files of Wikimedia Commons into `ui/Pieces.js`, with every transform baked
into absolute path data.

```sh
PIECE_SVGS=/path/to/svgs mise run pieces
```

## Credits

- Puzzles: the [Lichess puzzle database](https://database.lichess.org/#puzzles),
  released under CC0 by lichess.org. Puzzle ids are Lichess ids, so a
  puzzle can be found again at `https://lichess.org/training/<id>`.
- Pieces: the Cburnett set by Colin M.L. Burnett, from Wikimedia Commons,
  used under the BSD license (the author offers GFDL, CC BY-SA 3.0, BSD or
  GPL at the user's choice).
