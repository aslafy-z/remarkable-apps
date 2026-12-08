---
title: >-
  reMarkable 2: Météo, a frontend-only AppLoad weather app on Open-Meteo
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/e-ink
  - topic/workflow
sources:
  - conversation:2026-12-02
created: 2026-12-02T05:30:00Z
updated: 2026-12-02T05:30:00Z
summary: >-
  Weather app in apps/meteo: QML-only XMLHttpRequest to Open-Meteo, Canvas pictograms and hourly chart, offline cache in Qt.labs.settings, harness gotchas (journald logs, async grab, Settings flush).
provenance:
  extracted: 0.8
  inferred: 0.2
  ambiguous: 0.0
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[skills/remarkable-app-ux-preferences]]"
    type: related_to
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Météo, a frontend-only AppLoad weather app

Weather for saved places, in French, drawn for e-ink, on the tablet
described in [[entities/remarkable-2-tablet]]. Sources in
`apps/meteo/`, AppLoad id `meteo`. It follows the method of
[[skills/remarkable-appload-qml-app]] and the rules of
[[skills/remarkable-app-ux-preferences]] (right-edge rail, swipes, bottom
edge closes, dense rows, drill-down from a day to its hours).

> [!note] Status, checked on the device on 2026-12-02 06:00
> With `rm-screenshot` and `rm-tap` ([[skills/remarkable-screenshot-and-tap-over-ssh]]):
> app opened from the home icon; Maintenant, 48 h, 10 jours, day detail
> (tap on a row), next day by left swipe, back by right swipe, place list,
> a city search typed on the AZERTY keys (10 real results), adding a place
> (real forecast), choosing a place, removing one, closing with
> Fermer. Every view showed live Open-Meteo data, no QML error in the log.
> Found there and fixed: the day title read "Samedi, samedi 5 décembre",
> and the place hint said the first place opens at start (it is the last
> chosen one). Both fixes confirmed on the device at 06:30 after the shared
> reboot, in one batched route (cache reused at 28 min, as designed). Not checked on the device: offline display (the PC test
> covers it), bottom-edge close swipe, Monter, long data age texts.

## No backend needed

- Open-Meteo needs no account and no key: `api.open-meteo.com/v1/forecast`
  for current, hourly (240 h), daily (10 days) and 15-minute precipitation
  in one request of about 15 kB; `geocoding-api.open-meteo.com/v1/search`
  with `language=fr` for place search.
- The tablet reaches both over Wi-Fi: BusyBox `wget` on the tablet fetched
  them (it does not validate TLS, so this proves the route, not Qt's TLS).
- QML `XMLHttpRequest` over HTTPS works from an AppLoad frontend: the UI
  process uses `/usr/lib/plugins/tls/libqopensslbackend.so` with
  `libssl.so.3`. Confirmed on the device on 2026-12-02.
- `timeformat=unixtime` plus `utc_offset_seconds`: add the offset to the
  Unix time and read the wall clock of the place with the `getUTC*`
  methods of `Date`. No dependency on the tablet's time zone or on Qt's
  locale data.
- QML `XMLHttpRequest` has no timeout here; a `Timer` created per request
  aborts it after 20 s. A new request of the same kind aborts the previous.

## E-ink drawing without symbol glyphs

- Pictograms are a `Canvas` in a 100 x 100 unit box: sun (circle and eight
  rays), moon (two arcs), cloud (three arcs closed by a line), rain
  strokes, drizzle dots, snow asterisks, fog lines, a filled bolt. Black
  strokes, two grays for the back cloud and dark storm clouds.
- The WMO weather code maps to a French label and a pictogram kind in one
  table in `meteo.js`.
- One `HoursChart` serves the 48 h view and the day detail: shaded night
  hours, day separators, temperature with written values every `step`
  hours, felt temperature in gray, rain bars plus probability line with 50
  and 100 % guides, wind and gust lines, wind arrows, UV row.
- Numbers use `,` as decimal separator and a plain space for thousands:
  `toLocaleString` with `fr_FR` would insert a narrow no-break space whose
  glyph is not guaranteed. ^[inferred]

## Offline cache

- `Qt.labs.settings` with `fileName: /home/root/.config/meteo.ini` holds the
  places (JSON), the current index and a JSON map from `lat,lon` to the last
  raw answer and its fetch time. About 15 kB per place; entries of removed
  places are dropped.
- On open: show the cached answer at once, fetch again if older than
  30 minutes. The header follows the wording shared by the tablet apps:
  "synchro HH:MM (il y a X)" after a successful fetch, "hors ligne · HH:MM"
  when a fetch fails, with the cached forecast kept on screen. HH:MM is the
  tablet's clock time of the last successful fetch (`Qt.formatTime`), not
  the place's time zone.

## Deploy

`scripts/deploy.sh` checks that xovi is loaded (`LD_PRELOAD` of xochitl),
copies the tree into place with one `mv`, then calls
`rm-restart-ui --wait`. The app has no backend, so the script never kills
a process. Since the reboot of 2026-12-02 05:41 (UI restart while other
apps with backends were open), `restart-ui.sh` no longer kills backends:
it refuses while an AppLoad app is open, or with `--wait` waits until all
are closed. No deploy or restart after a reboot until xovi is back
(triple press on power).

A new `resources.rcc` copied while the UI runs is not picked up when the
app is reopened: AppLoad keeps the QML registered at its last scan, so
the old screens came back. Only a UI restart (`rm-restart-ui --wait`)
loads the new file.

For a batched check that does not know where the icon is (home grid, home
strip scrolled or not, AppLoad launcher left open by someone), the route
finds the icon inside the lock by template matching a crop of it against
the screenshot (binarised, dark-pixel IoU, a few scales) and taps nothing
if no match. Script kept in the session scratchpad only; the idea is the
point. ^[inferred]

Someone used the tablet by hand during the check (a place was
added between two of the agent's taps, lock or not): `rm-lock` does not
stop a person, so read each screenshot before the next tap.

## Harness gotchas on the PC

- **Qt logs go to journald** when `qml` or `qmltestrunner` runs without a
  terminal (agent shells): no error, no `console.log`, the run just hangs.
  Set `QT_FORCE_STDERR_LOGGING=1`.
- **`grabToImage` is asynchronous**: changing the view in the same tick as
  the grab captures the next state. Change the state in the grab callback,
  after `saveToFile`, then wait for the next timer.
- **Settings are written when the object goes away**. A test that
  restarts the app must destroy the old instance and `wait()` before
  creating the new one, otherwise the new one reads the file before the
  flush. ^[inferred] On the device the same holds when AppLoad unloads the
  frontend.
- **Canvas text needs the font installed**: `Context2D: The font families
  specified are invalid: Noto Sans` on a PC without it. The scripts copy
  the tablet's `NotoSans-*.ttf` once into `build/fonts` and point
  `FONTCONFIG_FILE` at a config that adds that directory, so text widths
  match the device.
- A property named `top` in an inline component clashes with the final
  `Item.top` anchor line: `Cannot override FINAL property`, and every type
  using the component becomes "unavailable".
- `pkill -f <pattern>` from an agent shell kills the shell itself when the
  pattern appears in its own command line.

## Related

- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-minesweeper]]
