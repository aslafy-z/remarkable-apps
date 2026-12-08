---
title: >-
  reMarkable 2: Voie, offline SNCF train companion (QML only)
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/gtfs
  - topic/geospatial
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T16:05:00Z
updated: 2026-12-04T16:05:00Z
summary: >-
  Voie (apps/voie): bundled SNCF GTFS, train found by number or stations, position from schedule along RFN track timed by line speed limits, delay model; data prep and pitfalls.
provenance:
  extracted: 0.85
  inferred: 0.15
  ambiguous: 0.0
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-hublot-flight-companion]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Voie, offline SNCF train companion

`apps/voie`, AppLoad id `voie`, QML only, built from
[[skills/remarkable-hublot-flight-companion]] on 2026-12-04 at the user's
request ("une app similaire pour le train", scope chosen: SNCF France).
Checked on the device with a TGV mid-route and a second long-distance
journey saved for later.

## Data (all ODbL from SNCF, plus GeoNames and Natural Earth)

- GTFS: `eu.ftp.opendatasoft.com/sncf/plandata/Export_OpenData_SNCF_GTFS_NewTripId.zip`
  (listed on transport.data.gouv.fr): TGV INOUI, OUIGO, Intercités, TER,
  ICE, Lyria; 6 MB, 180 days. Train number = `trip_headsign`. Only
  `calendar_dates` (no `calendar.txt` in the 2026 export). Times are Paris
  minutes after "noon minus 12 h" of the running day.
- Stop point id prefixes give the product ("OCETGV INOUI-…"); **"OCECar TER"
  trips run under rail routes**: drop them (3 200 coach trips).
- `pickup_type` / `drop_off_type` matter: 65 k drop-off-only rows, 1 100
  technical stops. Store a per-stop flag and filter boarding and alighting.
- Track: SNCF Réseau `vitesse-maximale-nominale-sur-ligne` (Opendatasoft
  export as GeoJSON) has geometry and `v_max` per section, better coverage
  (30 000 km) than `formes-des-lignes-du-rfn`. Join section ends within 60 m.
- **Route between stops by time at the speed limits, not by distance**:
  shortest distance sent Paris → Avignon TGVs through Lyon on the old line.
  94 % of 7845 stop pairs match the network; the rest (mostly abroad) are
  straight lines, drawn dotted without speed or sides.
- Size: 14 MB. The tablet reads a 2 MB index at start; patterns, per-station
  calls (for "from A to B" searches) and track paths are chunk files read
  on demand. A city search loads many call chunks: drop them afterwards.

## Model

- Position: along the leg's track, time spent per km ∝ 1/limit (capped by
  the train's top speed), scaled to the scheduled time, short ramps at
  stops. Displayed speed capped after the ramp factor.
- Delay calibrations: typed ("Retard", kept all along), "Départ" (left
  now, never early), "arrive ici" on a stop, "est ici" on a point. A late
  train catches up only at stops: leaves at max(scheduled, arrival + 2 min).
  "Est ici" measures against the schedule, not the current calibration, or
  the train jumps back after a recovered dwell.
- Night trains: search the date and the day before, keep trains whose
  boarding falls on the date.
- City search groups stations by first word within 15 km of the busiest
  cluster ("Aix" would otherwise join Aix-en-Provence and Aix-les-Bains).
- Saved journeys store `row`, but also number, date and station names, and
  are re-resolved when the bundled timetable changes.

## Lessons learned

- **What surprised**: the speed-limit dataset made position and speed
  credible (slow out of Paris, 300 km/h on the LGV); GeoNames answered fast
  this time (7 MB in seconds) after 5 KB/s the night before.
- **What failed**: async chunk loads answered out of order (a cached chunk
  answers synchronously), so another journey's train replaced the shown
  one; fixed with a request counter. `cmd | head` on the data prep killed
  it mid-write and left a truncated JSON chunk. Bindings on a
  `.pragma library` value ("horaires du …") stayed empty: pass values
  computed after load through QML properties.
- **For the next app**: the Fable review quota can run out; Opus reviews
  found the same class of bugs (races, date windows). The home grid cannot
  be scrolled by `rm-tap`: use the side menu → AppLoad launcher, which lists
  every app.

## Load times on the device (2026-12-04)

- Stations file (120 kB) 0.5 s, first screen about 1 s; train list (1.8 MB
  JSON plus an index of 57 000 trains) 2.2 s, so it is read only for a
  search, and saved journeys keep their pattern id to skip it; map data
  1.1 s after the first screen; map drawing 1.8 s with a flat local
  projection (the azimuthal one of Hublot costs trigonometry per point).
- The redraw blocks the screen: show a "Dessin de la carte…" label, then
  start the paint from a 150 ms timer so the label is on screen first.
- After an install over a listed app, reopening served the old code (it
  asked for a file the new build no longer had); a UI restart fixed it.
  Contradicts the "served at next open" note of Hublot: do not rely on it
  when JS changes. ^[ambiguous]

## Not verified

- A real trip, the "Départ" and
  two-tap calibrations on the device, stylus input.

## Related

- [[skills/remarkable-hublot-flight-companion]]
- [[skills/remarkable-appload-qml-app]]
- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[synthesis/remarkable-app-storage-audit]] — 50 MB budget, 14 MB used
- [[concepts/remarkable-app-ux-guidelines]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
