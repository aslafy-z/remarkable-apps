# Hublot

Offline flight companion for the reMarkable 2 (AppLoad, QML only, id
`hublot`). The tablet has no GPS: everything is estimated from the tablet
clock and the flight typed in. No network is used.

## What it shows

- **Carte**: time remaining and arrival in destination local time in large
  type, the country or sea below, the next crossing, then a map with the
  route, the estimated position, its uncertainty, the day/night line, and
  figures (elapsed and total time, true course, ground speed, phase, top of
  descent, calibration). Two zooms: **Route** (whole route, north up) and
  **Région** (about 1300 km around the aircraft, track up, so left and right
  on the map are left and right in the cabin).
- **Dessous**: country or sea below, position, nearest airport, sun side and
  next sunrise or sunset along the route, cities within 300 km with the side
  of the aircraft they are on, and the coastlines, borders, equator, polar
  circle and antimeridian along the route with their estimated time.
- **Heures**: local time at departure, at destination and under the aircraft,
  UTC (the tablet clock every estimate depends on), sunrise and sunset at
  destination on the arrival day, and the modelled schedule.
- **Vols**: saved flights (outbound, return), each with a departure and
  arrival airport, optional via points, departure date and local time, and
  either the block time or the local arrival time. "Vol retour" makes the
  reverse flight.

Controls are in the rail on the right edge. Swipe left or right to change
between Carte, Dessous and Heures; swipe up from the bottom edge, or
"Fermer", to close.

## The model

- Off-block at the typed time, 15 min taxi-out, 5 min taxi-in (scaled down
  for flights under 80 min).
- Climb 20 min with the ground speed ramping from 20 % to 100 % of cruise,
  descent 25 min ramping from 100 % to 30 %; both shrink to fit short
  flights. Cruise speed is what covers the route in the remaining time.
- The route is the great circle, or great-circle legs through the via
  points. Airlines often fly elsewhere (airspace closures, winds), so add a
  via point when the real route is known.
- **Recalibration** shifts the whole airborne profile in time:
  - "Décollé" takes the real takeoff time (local time at departure,
    "Maintenant" then "− 5 min" if needed); "Sans calage" undoes it.
  - In "Dessous", tapping a crossing twice says "the aircraft is here now".
- Uncertainty shown on the map: ±5 % of the distance flown (at least 50 km),
  or ±4 % of the distance since the last recalibration (at least 30 km).
- Window side of a city: shown only in cruise, more than 150 km from both
  airports, and more than 80 km from the route; otherwise the route error
  could flip it.
- Local time under the aircraft: the country's time zone when it has one,
  the time zone of the nearest city of that country otherwise, nautical time
  (longitude ÷ 15) over the sea. The method is printed under the clock.

## Data and licences

| Data | Source | Licence | Use |
|---|---|---|---|
| Land 1:110m and 1:50m, land borders 1:110m and 1:50m, countries 1:50m, marine areas 1:50m, populated places 1:10m | [Natural Earth](https://www.naturalearthdata.com) | Public domain | map, "what is below", cities, French names |
| `airports.csv` | [OurAirports](https://ourairports.com/data/) | Public domain | large airports, and medium airports with scheduled service (3290) |
| `cities15000` | [GeoNames](https://www.geonames.org) | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) | time zone of each airport and place (nearest city of the same country) |
| IANA time zone rules | the PC's tzdata (2026f when built), through Python `zoneinfo` | public domain | UTC offset transitions 2026 to 2030 |

GeoNames data is used under CC BY 4.0: "Contains data from GeoNames
(www.geonames.org)". The app's Vols page carries the same credit. The
derived time zone indexes in `ui/data/airports.json` and `ui/data/places.json`
are adapted from it.

Natural Earth download links on naturalearthdata.com redirect to its CDN
`naciscdn.org`; the redirect answered HTTP 500 on 2026-12-04, so
`scripts/fetch.sh` calls the CDN directly. OurAirports' data page links its
CSV files on `davidmegginson.github.io/ourairports-data`, the maintainer's
mirror, which is what the script downloads.

## Data preparation

```sh
mise run fetch                         # -> data-src/<timestamp>/ (new, empty dir)
mise run data -- data-src/<timestamp>  # -> ui/data/*.json
```

`scripts/prepare.py` (standard library only, run with `python3 -I`) reads
the shapefiles with `scripts/shp.py`, simplifies the geometry
(Douglas-Peucker, 0.02 to 0.05 degree), and stores it pre-projected on an
equirectangular grid of hundredths of a degree, delta-encoded. The app
reprojects it (azimuthal equidistant) when it draws. Output, about 1.3 MB, bundled in the app:

| File | Content |
|---|---|
| `world.json` | land and borders at 1:110m, for the route view |
| `region.json` | land and borders at 1:50m, for the region view |
| `lookup.json` | countries (French names) and named seas, for "what is below" |
| `places.json` | 5729 places: 20 000 inhabitants or more, capitals, and the largest place of each empty region |
| `airports.json` | airports with time zone index and a folded search key |
| `tz.json` | UTC offset transitions of the 371 time zones used, their end and the tzdata version |

The time zone table ends on 2031-01-01: after that the last known offset
applies, so DST would be wrong, and "Heures" says so. Rerun the preparation
before then.

Time zones:

- Airports and places take the zone of the nearest GeoNames city of the
  same country. Natural Earth's own TIMEZONE column is wrong for dozens of
  cities (Prague in America/Chicago) and is only used far from any GeoNames
  city.
- `AIRPORT_TZ` in `scripts/prepare.py` overrides airports whose nearest
  large city lies in another zone (Easter Island, Galápagos, Chatham,
  Marquesas, parts of Canada, Russia and Australia). It was checked by hand
  against the 341 airports more than 150 km from such a city; the zones of
  a few small Canadian communities (Kasabonika, Sandy Lake, Pickle Lake)
  were left to the nearest city.
- "Sous l'avion" takes the zone of the nearest place of the country below
  within 600 km (overseas territories have their own places), else of any
  place within 300 km, else nautical time.

## Develop

```sh
mise run test     # qmllint, logic tests and UI tests (writes shots/)
mise run shots    # only the UI tests, pictures in shots/
mise run deploy   # build and install on the tablet (RESTART=1 to restart the UI)
mise run logs     # follow the tablet log
```

Layout:

| Path | Role |
|---|---|
| `ui/Geo.js` | great circle, flight profile, time zones, sun, projection |
| `ui/World.js` | data loading, airport search, country and sea lookup, crossings |
| `ui/Flight.js` | flight record, schedule, state at an instant, recalibration |
| `ui/Info.js` | every text the views show |
| `ui/Main.qml` | root item, rail, clock, settings (`/home/root/.config/hublot.ini`) |
| `ui/MapCanvas.qml` | the map, two `Canvas` layers |
| `ui/*View.qml`, `FlightEditor.qml`, `Keyboard.qml`, `Keypad.qml` | views and input |
| `tests/tst_logic.qml` | maths, data and lookup tests |
| `tests/tst_app.qml` | drives `Main.qml`, saves a picture per view |

The UI refreshes once a minute. The map's base layer (land, route, day/night
line) is repainted only when the view changes, when the region view
re-centres, or every 10 minutes; the aircraft layer every minute.

## On the tablet

- Storage: 1.5 MB installed in `/home/root/xovi/exthome/appload/hublot`
  (`resources.rcc` 1.5 MB with every map, airport, city and time zone
  table, `icon.png` 7 kB), plus a settings file of under 1 kB
  (`/home/root/.config/hublot.ini`). No cache, nothing grows at run time.
  Budget agreed for this app: 50 MB.
- Install with `mise run deploy`. A new app is listed after the next UI
  restart or reboot; an update of an app already listed is served the next
  time it is opened, no restart needed (seen on 2026-12-04).
- Nothing is downloaded at run time: the app works the same with or without
  Wi-Fi. Flights can be entered before the trip or on board.
- Checked on the device on 2026-12-04 with `rm-screenshot` and `rm-tap`:
  flight entry with the keyboard and keypad (two airports, a departure
  time, block time, previous day), map in both zooms with the route, aircraft, day/night line
  and cities, "Dessous" with cities and crossings, "Heures", "Vols", the
  takeoff keypad, closing with "Fermer". Data load and first paint take
  about 3 s.
