# Voie

Offline train companion for the reMarkable 2 (AppLoad, QML only, id
`voie`). The SNCF timetable is on the tablet, so the app knows every stop
and scheduled time of a train; the train's position is estimated from the
tablet clock, the schedule and the track. No GPS, no network, no real-time
delays.

## What it shows

- **Trajet**: your arrival time in large type (or your departure before
  boarding), the delay, the next stop ("À l'arrêt : …" while stopped, then
  the two following stops), an inverted banner 5 minutes before your stop,
  the map, your progress, estimated speed, département, seat, tablet
  clock. Two zooms: **Trajet** (your whole segment, north up) and
  **Région** (about 20 minutes of travel around the train, direction of
  travel up, turned in 30° steps so the map is not redrawn at every bend).
- **Arrêts**: the train's stops as a line diagram, thick over your segment,
  with scheduled and expected times, the train's place between two stops,
  and stops outside your segment folded at each end. Technical stops are
  hollow.
- **Dessous**: département and région below, towns and stations within
  30 km with their side ("à gauche, devant" for the direction you face),
  the sun's side, and along your segment: département, région and country
  borders, stations passed without stopping, reversals (sides swap), each
  with its estimated time.
- **Trains**: saved journeys. Add one by **Numéro** (the number on the
  ticket, then the day's train, then your stops) or **Par gares** (a city
  such as "Paris (toutes gares)" or a station, both ways, then the day's
  trains from now on). "Arrêts, place" changes the stops and the seat note;
  "Retour" searches the way back.

Controls are in the rail on the right edge. Swipe left or right to change
between Trajet, Arrêts and Dessous; swipe up from the bottom edge, or
"Fermer", to close.

## The model

- Times are the scheduled ones. **Retard** sets a delay the train keeps;
  **Départ** (while the model has the train at a stop) says "it leaves
  now"; tapping a stop twice in Arrêts says "it arrives here now"; tapping a
  point twice in Dessous says "it is here now". A late train catches up
  only at stops: it leaves at its scheduled time or 2 minutes after it
  arrived, whichever is later.
- Between two stops the train follows the track at the speed limits of the
  line (capped by the train's top speed: 320 km/h for TGV, ICE and Lyria,
  200 for Intercités, 160 for TER), scaled to fit the scheduled time, with
  short acceleration and braking near the stops.
- Night trains: a search for a date also finds trains that left the day
  before and still run after midnight. Times follow the GTFS rule (minutes
  after noon minus 12 h), so DST days are right.
- Boarding and alighting follow the timetable's pick-up and drop-off rules.
- Pairs of stops without a matched track (abroad mostly, 593 of 9042) are
  straight lines, drawn dotted, without speed or sides.

## Data and licences

| Data | Source | Licence | Use |
|---|---|---|---|
| GTFS export (TGV INOUI, OUIGO, Intercités, TER, ICE, Lyria) | SNCF Voyageurs, [transport.data.gouv.fr](https://transport.data.gouv.fr) / `eu.ftp.opendatasoft.com/sncf/plandata` | ODbL | stations, trains, running days |
| Nominal maximum speed per line section, with geometry | SNCF Réseau, [ressources.data.sncf.com](https://ressources.data.sncf.com/explore/dataset/vitesse-maximale-nominale-sur-ligne/) | ODbL | track graph, paths, speeds |
| Towns of France (`FR.zip`) | [GeoNames](https://www.geonames.org) | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | towns of 2000 inhabitants or more |
| Land, countries, départements, populated places | [Natural Earth](https://www.naturalearthdata.com) (via `naciscdn.org`) | public domain | map, lookups, cities abroad |
| IANA time zone rules for Europe/Paris | the PC's tzdata via Python `zoneinfo` | public domain | UTC offsets 2026-2030 |

The SNCF data is used under the Open Database License: the derived files in
`ui/data` stay under ODbL. GeoNames: "Contains data from GeoNames
(www.geonames.org)". The Trains view carries the same credits.

## Data preparation

```sh
mise run fetch                         # -> data-src/<timestamp>/ (new, empty dir)
mise run data -- data-src/<timestamp>  # -> ui/data
```

`scripts/prepare.py` (standard library only, run with `python3 -I`):

- groups GTFS trips into stop patterns (stations, relative times,
  pick-up/drop-off flags) and running-day bitmaps;
- builds a graph from the speed sections, joins section ends within 60 m,
  and finds, for every pair of consecutive stops, the fastest path at the
  speed limits (distance alone sends a TGV through Lyon on the old line);
  a path more than 1.5 times the straight distance is kept but marked
  doubtful;
- splits the result so that the tablet reads a 2 MB index at start and the
  rest on demand: `patterns/` (by pattern id % 32), `calls/` (per station:
  pattern, position, times, flag; by station id % 32) and `paths/` (by
  `(a * 31 + b) % 16`, mirrored in `Timetable.pathChunk`).

| File | Content |
|---|---|
| `index.json` | 2891 stations, 60 073 trains, 11 322 running-day bitmaps |
| `patterns/`, `calls/`, `paths/` | chunks read on demand |
| `map.json` | land, countries, départements, the rail network |
| `lookup.json` | départements with their région, countries |
| `places.json` | towns |
| `tz.json` | Europe/Paris offsets |

The timetable in use is the one downloaded: the 2026-12-03 export runs to
2027-05-31. Works and changes published later are missing; refresh with
`mise run fetch` and `mise run data` before a trip.

## Develop

```sh
mise run test     # qmllint, timetable tests and UI tests (writes shots/)
mise run deploy   # build and install on the tablet (RESTART=1 to restart the UI)
mise run logs     # follow the tablet log
```

| Path | Role |
|---|---|
| `ui/Timetable.js` | loading, searches, running days, journeys, position and delay model |
| `ui/Area.js` | map layers, département lookup, nearby places, notable points |
| `ui/Info.js` | every text the views show |
| `ui/Geo.js` | great circle, projection, time zones, sun (shared with Hublot) |
| `ui/Main.qml` | root, rail, clock, settings (`/home/root/.config/voie.ini`) |
| `ui/MapCanvas.qml` | the map, two `Canvas` layers |
| `ui/*View.qml`, `JourneyPicker.qml`, `Keyboard.qml`, `Keypad.qml` | views and input |
| `tests/tst_timetable.qml` | timetable, model and lookup tests on the real data |
| `tests/tst_app.qml` | drives `Main.qml`, saves a picture per view |

## On the tablet

- Storage: about 14 MB installed in `/home/root/xovi/exthome/appload/voie`
  (all data included), plus the settings file. No cache, nothing grows.
  Budget: 50 MB.
- Measured on 2026-12-04 (the app logs `voie: … in N ms`): stations 0.5 s
  (first screen after about 1 s), map data 1.1 s in the background, map
  drawing 1.8 s behind a "Dessin de la carte…" label, train list 2.2 s, read
  only for a search.
- After an update, reopening the app once served the previous code against
  the new data files; a UI restart (`RESTART=1 mise run deploy`, which goes
  through `rm-restart-ui`) is the safe way to make an update live.
- Open it from the side menu, AppLoad: the home grid may hide it below the
  fold.
