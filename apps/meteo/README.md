# Météo for the reMarkable 2

AppLoad application (`id: meteo`) showing Open-Meteo forecasts in French,
drawn for e-ink. No account, no key, no backend: the QML calls
`api.open-meteo.com` and `geocoding-api.open-meteo.com` with
`XMLHttpRequest` from inside the tablet's UI process.

## Screens

- **Maintenant**: current conditions, six tiles (wind, rain today, the next
  two hours from the 15-minute forecast, UV, sunrise and sunset, humidity
  and pressure), the next twelve hours, the next six days.
- **48 h**: one chart with pictograms, temperature (felt temperature in
  gray), rain amount as bars and probability as a line, wind and gusts,
  wind arrows, UV. Night hours are shaded.
- **10 jours**: one row per day; a tap opens the day with its 24 hours on
  the same chart.
- **Lieu**: saved places, each with its cached temperature. Add one by name
  with the on-screen AZERTY keys (accents included), move it up, remove it.
  Paris is the default until another place is added.

Gestures: swipe left or up for the next screen (next day in a day view),
right or down for the previous one (back from a day), swipe up from the
bottom edge to close. Controls sit on the right-edge rail.

## Offline behaviour

Each place's last answer is kept in `/home/root/.config/meteo.ini` with the
time it was fetched. The header says "mis à jour il y a ..." and switches to
"Hors ligne (...)" when a fetch fails, keeping the cached forecast. A
forecast older than 30 minutes is fetched again when shown, and every minute
while the app is open.

## Tasks

| Task | What it does |
|---|---|
| `mise run test` | `qmllint`, then the QML tests (formatting, decoding, app flows against recorded answers) |
| `mise run shots` | screenshots of every screen in `build/shots` (`SHOTS_LIVE=1` for real data) |
| `mise run build` | `build/meteo` (manifest, icon, `resources.rcc`) |
| `mise run deploy` | install on the tablet, then restart the UI with `rm-restart-ui --wait` (closes the open app) |
| `mise run probe` | ask Open-Meteo from the tablet with `wget` |
| `mise run cache` | places and cached forecasts saved by the app on the tablet |
| `mise run logs` | follow the app's lines in the UI log |

Tests and screenshots render with the tablet's Noto Sans, copied once from
the tablet into `build/fonts`.

## Layout

```
manifest.json, icon.svg, application.qrc
ui/Main.qml        state, requests, cache, rail, gestures
ui/meteo.js        URLs, decoding, French formatting (tested directly)
ui/NowView.qml, DaysView.qml, DayView.qml, DayRow.qml, HoursChart.qml
ui/PlacesView.qml, SearchView.qml
ui/Picto.qml       weather pictograms drawn on a Canvas
ui/Rail*.qml, KButton.qml, TapArea.qml, SwipeArea.qml   shared with remarkable-kube
tests/             tst_*.qml, shots.qml, fixtures/ (recorded Open-Meteo answers)
scripts/           build, deploy, shots, fonts, cache
```
