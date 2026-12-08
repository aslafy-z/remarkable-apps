# Flipper for reMarkable 2

Pinball table played with the stylus, as a frontend-only AppLoad app (QML, no backend).

## Controls

* Pen pressed on the left of the table: left flipper. On the right: right flipper. In the middle band (above "les deux"): both.
* Plunger: put the pen in the right lane, drag down, lift. A tap without dragging launches at 70 % power.
* Fingers work too; two fingers can hold both flippers.
* Right rail, from the bottom: Fermer, Pause, Nouvelle partie, Vitesse. A finger swipe up from the very bottom edge also closes the app (fingers only, the pen plays there).
* "Vitesse" slows the whole simulation (35 %, 50 %, 75 %, 100 %) so the e-ink refresh can keep up. Default 50 %.

Scoring: bumpers 100, slingshots 10, top lane lights 50. Lighting the three top lanes gives 1000 and raises the multiplier (up to x5, reset when a ball drains). Three balls per game. The record and the speed are kept in `/home/root/.config/flipper.ini`.

The small "Entrée" line in the rail shows which input device Qt reported last (`stylet`, `doigt`, `souris / stylet`).

## Layout

```
manifest.json, application.qrc, icon.png
ui/Main.qml       rendering, input zones, rail, game flow
ui/Physics.js     table geometry and physics (table units 1000 x 1600)
ui/Btn.qml        button (TapHandler, any device)
test.qml          offscreen harness: physics and input checks, screenshots
scripts/          build.sh, deploy.sh, test.sh, make_icon.py
```

## Tasks

```sh
mise run test     # checks + screenshots in output/shots
mise run build    # output/resources.rcc
mise run deploy   # copies to 10.11.99.1 and restarts the tablet UI (closes any open app)
mise run logs     # follows journalctl -u xochitl
```

## Physics

Fixed substeps of about 2 ms; the ball is a disc, walls are segments, flippers are capsules whose surface speed is added on contact. The real frame time drives the simulation, so a slow refresh on the tablet does not slow the game down, it only shows fewer frames.
