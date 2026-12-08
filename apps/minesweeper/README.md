# Démineur for the reMarkable 2

Minesweeper as an AppLoad frontend (QML only, no backend) for a reMarkable 2
running xovi and AppLoad.

## Playing

- Tap a grey cell: open it. The first tap never hits a mine and always opens
  an area.
- Long press (about half a second): plant or remove a flag.
- Tap an open number with as many flags around it: open its other
  neighbours.
- `Appui` button: swaps tap and long press (`Creuser` opens, `Drapeau` flags).
- `Niveau`: Facile 9x12 (15 mines), Moyen 12x16 (32), Difficile 15x20 (60),
  Expert 18x24 (99). Picking one starts a new game.
- `Nouvelle` starts over; it is drawn inverted when a game has ended.
- `Fermer`, or a swipe up from the bottom edge, closes the app.

The level, the game in progress, the elapsed time, the tap mode and the best
time per level are kept in `/home/root/.config/minesweeper.ini`, so a game
resumes where it was left.

## Layout

| Path | Content |
|---|---|
| `ui/Logic.js` | rules: mine placement, flood fill, flags, chord, win, save/load |
| `ui/Main.qml` | root item: status line, board, control column |
| `ui/Cell.qml` | one square; flag and mines drawn with rectangles |
| `ui/Rail.qml`, `ui/RailButton.qml` | right-hand control column |
| `ui/TapArea.qml` | tells a tap from a long press and from a swipe |
| `ui/EdgeClose.qml` | swipe up from the bottom edge |
| `tests/` | logic and UI tests (`qmltestrunner`) |
| `tools/shots.qml` | renders the views at 1404x1872 |

## Tasks

```sh
mise run test     # qmllint + qmltestrunner, offscreen
mise run shots    # PNGs of each view in shots/
mise run deploy   # build and copy to the tablet
RESTART=1 mise run deploy   # same, then restart the tablet UI
mise run logs     # follow AppLoad and QML messages on the tablet
```

`RM_HOST` overrides the SSH destination (default `root@10.11.99.1`).

AppLoad lists a new app, and loads new QML, only after the tablet UI restarts.
`RESTART=1` does that and closes whatever is open on the tablet, including
the backends of other AppLoad apps.
