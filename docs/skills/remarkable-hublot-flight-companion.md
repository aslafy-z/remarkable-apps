---
title: >-
  reMarkable 2: Hublot, offline flight companion (QML only)
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/geospatial
  - topic/aviation
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T01:20:00Z
updated: 2026-12-04T01:40:00Z
summary: >-
  Hublot (apps/hublot): position estimated from the clock and a typed flight, Natural Earth map in Canvas, offline time zones, airport search; data prep, tz pitfalls, rM2 behaviour.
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
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
---

# reMarkable 2: Hublot, offline flight companion

`apps/hublot`, AppLoad id `hublot`, QML only (no backend).
Built on 2026-12-04 for a flight; checked on the tablet described in
[[entities/remarkable-2-tablet]] with `rm-screenshot` and `rm-tap`
([[skills/remarkable-screenshot-and-tap-over-ssh]]). The tablet has no GPS:
the position comes from the tablet clock (UTC epoch) and the flight typed
in. Nothing is downloaded at run time, so there is nothing to cache before
a trip.

## What it does

- **Vols**: saved flights (departure and arrival by IATA, ICAO, city or
  name; optional via points; departure date and local time; block time or
  local arrival time). A new flight is a guided chain (departure, arrival,
  time, duration, keypad auto-accepts at the 4th digit): about 18 taps for
  AMS → SIN. "Vol retour" swaps the airports.
- **Carte**: time remaining and local arrival time in the largest type
  (what matters in a plane), then the country or sea below and the next
  crossing, then the map: route (flown part solid), aircraft, uncertainty
  band, day/night line, cities. Zooms: Route (north up) and Région (about
  1300 km, track up so left and right match the cabin).
- **Dessous**: country or sea, nearest airport, sun side and next sunrise or
  sunset along the route, cities within 300 km with their side, timeline
  of coasts, borders, equator, polar circle and antimeridian.
- **Heures**: local time at departure, destination and under the aircraft
  (method printed), UTC to check the tablet clock, sunrise and sunset at
  destination, modelled schedule.

## The model

- Taxi-out 15 min, taxi-in 5 min, climb 20 min with ground speed ramping
  linearly 20 → 100 % of cruise, descent 25 min ramping 100 → 30 %; both
  shrink for short flights; cruise speed covers the route in the rest.
  Linear ramps keep position and speed continuous, and `minuteAt` inverts
  the distance function by bisection.
- Recalibration is a **time shift of the whole airborne profile**: the real
  takeoff time ("Décollé", prefilled with now plus − 5 / − 1 min, since the
  tablet is stowed at takeoff), or "the aircraft is here now" by tapping a
  crossing twice in Dessous. Use the exact `Date.now()`, not the
  minute-floored display clock (a minute is 15 km at cruise).
- The gate and taxi states come from the shifted profile, not the planned
  off-block time, or a late departure shows "en vol" at the gate.
- Window side of a city only in cruise, beyond 150 km of both airports and
  more than 80 km off track; otherwise the route error can flip it.
- The great circle is not the flown route (airspace closures, tracks), hence
  the optional via points.

## Data (scripts/prepare.py, standard library only)

- Sources, fetched into a new `data-src/<timestamp>/`: Natural Earth
  (public domain; `naciscdn.org`, because the naturalearthdata.com download
  redirect answered HTTP 500 on 2026-12-04), OurAirports `airports.csv`
  (public domain; linked from ourairports.com on
  `davidmegginson.github.io/ourairports-data`), GeoNames `cities15000`
  (CC BY 4.0, credit in README and in the app). The GeoNames server
  delivered about 5 KB/s: 3.3 MB took over ten minutes.
- No GIS libraries on the PC: a 60-line shapefile reader (`shp.py`, .shp
  polygons and polylines, .dbf records) is enough. **dbf strings are padded
  with NUL bytes**, not only spaces: strip `"\x00 "` or every comparison
  with a country code fails silently ("FR" ≠ "FR\0\0").
- Geometry is Douglas-Peucker simplified (0.02 to 0.05 degree) and stored
  as delta-encoded integers in hundredths of a degree. 1.4 MB of JSON in
  total: land and borders at 1:110m (route) and 1:50m (region), countries
  and named seas for lookups, 5729 places, 3290 airports (large, plus
  medium with scheduled service), 371 time zones.
- Natural Earth has French names (`NAME_FR`, `name_fr` on seas); the ocean
  names need " Nord" / " Sud" added, and a few names shortened ("République
  populaire de Chine" → "Chine").

## Time zones without a tz library on the tablet

- QML's JS has no IANA data. The prep script walks each zone with Python
  `zoneinfo` (daily steps, bisection to the minute) and ships
  `[offset0, t1, offset1, ...]` per zone for 2026-2030, plus the tzdata
  version and the end date; the app warns past the end.
- `localToUtc` tries the offsets of the day before and after and keeps the
  candidates whose wall time round-trips: a time in a DST gap lands after
  the gap, a repeated time takes the first. A review checked it on 27 000
  wall times around every transition.
- Arrival typed as a local time: take the first instant after departure,
  label J+n (LAX → SYD is J+2), and reject block times over 20 h.
- **Natural Earth's populated places TIMEZONE column is wrong for dozens of
  cities** (Prague in America/Chicago, Cardiff in Australia/Sydney). Take the
  zone of the nearest GeoNames city of the same country instead.
- Nearest large city fails for remote islands (Easter Island got Santiago,
  2 h off; Galápagos, Chatham, Marquesas, Wake, Noronha) and for thinly
  populated regions (Labrador, Manitoba, Yamal, Ust-Nera, Queensland
  outback): `AIRPORT_TZ` overrides about 40 airports, found by listing the
  341 airports more than 150 km from a city of 15 000.
- Local time under the aircraft: nearest place of the country below within
  600 km (overseas territories such as Réunion sit inside the French
  polygon but have their own towns), else any place within 300 km, else
  nautical time (longitude ÷ 15). A "single zone per country" shortcut gave
  Paris time over Guyane.
- Use the tablet's own time zone only for a default date before an airport
  is chosen; afterwards "today" means today at the departure airport.

## QML and the device

- `Canvas` draws everything (land fill with `Qt.OddEvenFill`, dashed lines
  with `setLineDash`, text with a white `strokeText` halo). It renders on the
  device; first open with data load and paint takes about 3 s.
- Azimuthal equidistant projection computed in JS at draw time: cull rings
  by the distance from the view centre to their bounding box, lift the pen
  for points more than 2.6 rad from the centre (antipode tear), and skip
  points closer than 1.5 px.
- Two layers: the base (land, route, day/night line) repaints only when the
  view changes, the region view re-centres, or every 10 minutes; the
  overlay (aircraft) every minute. Defer paints while the map is hidden and
  repaint once in `onVisibleChanged`.
- Per-minute work stays small: the map view skips what only Dessous and
  Heures show, crossings are cached per route (500 lookups at most, about
  75 ms on the PC), the sun walk is remembered 5 minutes, airports are
  indexed by ICAO, distance loops use a cheap bound before trigonometry.
- **Read saved settings after the data loads**: list delegates that call
  JS on a `.pragma library` do not re-evaluate when the library fills
  later, so a flight list read in `Component.onCompleted` stayed "… → …"
  forever. Caught by the code review, covered by a test that writes the
  settings file first.
- Ids named `view`, `top` or `right` clash with members of child items
  (`MapCanvas.view`, anchors): `qmllint` warns with `id-shadows-member` and
  the binding silently reads the wrong object. Name page ids `page`.
- Airport search: look for exact IATA and ICAO matches in the whole list
  before any cut-off, or "CAN" (Guangzhou) is drowned by city prefixes.
  Fold ø, ł, ı, đ, æ, œ, ß explicitly; NFKD does not.
- The grid of the home screen does not scroll with `rm-tap` swipes, so its
  Refresh tile was out of reach; a new app was opened from the AppLoad
  launcher after a shared reboot. **An update of an already listed app is
  served the next time it opens** (AppLoad unloads its resources at close),
  no UI restart needed. ^[inferred] Same finding in
  [[skills/remarkable-tactiques-chess-puzzles]].
- The window bar of an AppLoad window hides again within about 3 s: to
  close another app's window, swipe from the top and tap X in the same
  command, without a pause.

## Process

- A Fable design review before building changed the hierarchy (time
  remaining and arrival first), added via points, the recalibration, the
  track-up region view and the two-layer map. A Fable code review found 15
  issues, 5 of them wrong data (time zones, search, cold start).
- Device check route: open from the launcher, type AMS / SIN with the
  keyboard, a time the previous day, block time, save, then map, region,
  Dessous, Heures, Vols, Fermer; one batch, lock held only for it.

## Lessons learned

- **Surprised on the device**: Canvas with a few thousand projected points,
  `setLineDash`, `strokeText` halos and odd-even fills rendered exactly like
  the PC; the risk flagged from Croquis (blank `Shape` and `clip`) did not
  apply to `Canvas`. A reopened app served the new `resources.rcc` without a
  restart.
- **What failed and why**: the first data run compared NUL-padded dbf
  strings; Natural Earth's TIMEZONE column put Prague in Chicago; nearest
  large city gave Easter Island Santiago time; a "one zone per country"
  shortcut gave Paris time over Guyane; the saved flight list was read
  before the data and never refreshed; the region zoom restored from
  settings hit a null centre (a TypeError seen only in the device log).
  Unit tests passed for all of them; the code review and the device log
  found them.
- **Would do differently**: start from GeoNames for every time zone and
  list remote airports before trusting a nearest-city rule; test a cold
  start from a pre-filled settings file from the first day; read
  `journalctl` after every device route, even when the screenshots look
  right.
- **For the next tablet app**: the tablet's own time zone is Europe/Paris,
  so never format times with `Date` local getters; bundle offset tables
  instead. Keep per-minute work away from hidden views. Plan the device
  route so that one batch covers setup and every view; with 12 sessions
  sharing the tablet the lock is the scarce resource.

## Not verified

- Ground truth in a real flight (position, sides, local time under the
  aircraft).
- Stylus input (taps were simulated fingers).
- The 10-minute base repaint and minute updates over hours on the device.

## Related

- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]] — tests with a mock AppLoad, rail and swipe patterns
- [[skills/remarkable-ui-restart-rule]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[synthesis/remarkable-app-storage-audit]] — 50 MB budget, 1.5 MB used, no cache
- [[skills/remarkable-kube-appload-app]] — Keyboard, KButton, SwipeArea, Rail copied from it
- [[skills/remarkable-appload-minesweeper]] — mise tasks, build and deploy scripts copied from it
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-tactiques-chess-puzzles]]
