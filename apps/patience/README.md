# Patience for the reMarkable 2

Klondike, FreeCell and Spider as an AppLoad frontend (QML only, no backend)
for a reMarkable 2 running xovi and AppLoad. Made for e-ink: no animation,
no drag, every move is two taps.

## Playing

- Tap a face-up card: it is selected with the cards above it (a heavy frame
  and a bar beside the run). A tap that lands on a card that cannot move
  selects the nearest one that can.
- Tap where it goes: any card of the target pile, or its empty place.
- Tap the selected card again (after 0.4 s, so an e-ink double tap does not
  count): it goes to the best place, foundation first, then a column that
  continues a run (same suit first in Spider), then a free cell, then an
  empty column.
- Tap elsewhere, or another movable card, to drop or change the selection.
- Tap the stock (top right) or `Piocher` to draw; when the Klondike stock is
  empty the same tap turns the waste over (`Retourner`). In Spider the button
  reads `Distribuer` with the deals left; a deal needs every column filled.

Rail, bottom to top: `Fermer`, `Annuler`, `Piocher`, `Rétablir`, `Indice`,
`Ranger` (send every card that fits to the foundations), then `Rejouer`
(back to the start of the deal, every move kept for `Rétablir`), `Nouvelle`
(asks before dropping a game in progress, which counts as lost) and `Jeu`.
A swipe up from the bottom edge also closes the app.

`Jeu` lists the six variants (Klondike draw 1 and 3, FreeCell, Spider 1, 2
and 4 suits) with their statistics: games played and won, best time,
current and best streak. Tapping one resumes its own game. Its rail holds
two options: `Donne Klondike` (`gagnable` deals only proven winnable seeds,
`au hasard` any seed) and `Aux fondations` (`auto` sends safe cards up after
each move: a card goes up when both foundations of the other colour hold at
least its rank minus one; draw 3 never takes cards off the waste on its own).

`Indice` shows the next move with grey frames and a line in the header. For
FreeCell and Klondike it comes from a solver run from the current position
(Klondike: the solver sees the face-down cards), limited to 4000 positions
and 1.5 s; "Plus de victoire possible : annulez" means the search proved the
position lost. Otherwise, and in Spider, a heuristic picks the move (a card
to a foundation, a face-down card to uncover, a same-suit join) and never
the reverse of the previous move.

## Rules

- Klondike: build down in alternating colours, a king on an empty column,
  unlimited passes through the stock, cards may come back from a foundation.
- FreeCell: the numbered deals of the classic Windows game (deal 1 starts
  V♦ 2♦ 9♥ V♣). A run moves if (free cells + 1) x 2^(empty columns) allows
  it, empty destination excluded. Deals are picked at random among 1..32000
  minus the 61 listed in `freecellSkip` (see below), so every one of the
  31939 deals dealt has been won by the solver. Deal 11982, known to have no
  solution, is among the skipped ones; the other 60 are deals the solver
  did not win within its budget.
- Spider: build down regardless of suit, move only same-suit runs, a deal
  puts one card on each column, a full king-to-ace run of one suit leaves by
  itself.

A deal counts as played at its first move. A win adds to the streak and may
set the best time; `Nouvelle` on a game in progress resets the streak.
`Rejouer` keeps the same game and clock. The clock runs only while the table
is shown and shows minutes, so the screen is not repainted every second.

## Cards on e-ink

Cards are drawn by the app. Spades and clubs have a white face and solid
pips; hearts and diamonds a grey face (`#cccccc`) and hollow pips, so colour
reads from two cues and not from grey alone. The pips are the app's own
shapes (`ui/suits/*.svg`); Noto Sans on the tablet has the four filled suit
glyphs (U+2660, 2663, 2665, 2666) but none of the outlined ones, and the
glyphs are only a fallback if an image fails to load. The rank and pip sit
on one line in the top band, which is what shows in a fanned column. Backs
are black with a white frame. In Spider a black bar on the left edge marks
cards that belong to a same-suit run.

Fans start at 72 (Klondike), 66 (FreeCell) and 56 px (Spider) per face-up
card; a column that would leave the screen squeezes its face-down cards
first (down to 8 px), then its face-up ones (down to 40 px).

Each card is one item placed by `ui/Layout.js`; a move changes the position
of the moved cards only, so only their regions are repainted. A new deal,
`Rejouer` and a Spider deal show black for 250 ms first, which makes the
e-ink do a full refresh.

## Saved state

`/home/root/.config/patience.ini`: current variant, options, statistics
and, per variant, the deal number, the moves played, the undone moves
(`Rétablir`) and the clock. The position is rebuilt by replaying the moves,
so undo works across restarts.

## Size on the tablet

The installed app (`/home/root/xovi/exthome/appload/patience`) takes about
110 kB, deal lists included; the settings file holds the move lists of at
most six games plus statistics, a few tens of kB at most. Budget for the
app: 50 MB.

## Deal lists

`ui/Deals.js` is generated by `mise run deals` (`tools/deals.mjs`, node,
about 70 minutes on 16 cores). It runs the app's own solver on every
FreeCell deal 1..32000 (best-first, then depth-first before giving up) and
on Klondike seeds 1..1000 per draw mode (best-first only), keeping the first
500 won. Last run: draw 1 won 639 of 1000 seeds, draw 3 won 605. The
header of the file records the counts.

## Layout

| Path | Content |
|---|---|
| `ui/Engine.js` | rules, deals, moves, undo, auto-moves, legal move list |
| `ui/Solver.js` | best-first and depth-first solvers, hints |
| `ui/Layout.js` | pile and card positions, fan compression, tap hit test |
| `ui/Deals.js` | generated deal lists |
| `ui/Main.qml` | root item: state, header, table, variants page, rail |
| `ui/Card.qml`, `ui/Pip.qml`, `ui/suits/` | card drawing |
| `ui/Rail.qml`, `ui/RailButton.qml`, `ui/TapArea.qml`, `ui/EdgeClose.qml` | controls and gestures |
| `tests/` | rules, solver, undo and UI tests (`qmltestrunner`) |
| `tools/` | node loader, solver benchmark, deal checker, PC renderer |

The engine and solver are plain JavaScript; `tools/load.mjs` loads them in
node for the offline tools.

## Tasks

```sh
mise run test     # qmllint + qmltestrunner, offscreen
mise run shots    # PNGs of each view in shots/
mise run deals    # regenerate ui/Deals.js
mise run bench -- freecell 60 30000   # solver benchmark
mise run deploy   # build and copy to the tablet
RESTART=1 mise run deploy   # same, then restart the tablet UI
mise run logs     # follow AppLoad and QML messages on the tablet
```

`RM_HOST` overrides the SSH destination (default `root@10.11.99.1`).
AppLoad lists a new app, and loads new QML, only after the tablet UI
restarts; `RESTART=1` goes through `tools/rm-restart-ui`.
