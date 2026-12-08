# Agenda for reMarkable

The user's Google calendars on the reMarkable 2, as an
[AppLoad](https://github.com/asivery/rm-appload) application. Read-only:
the tablet downloads each calendar from its secret iCal address, keeps a
copy for offline use and expands recurring events itself.

## What it does

- **Mois**: six weeks, one line per event (`9h30 Titre`), all-day events
  as black bars, today inverted. A tap on a day opens it.
- **Semaine**: a paper planner, Monday to Thursday on the left, Friday to
  Sunday and the month on the right. A tap on an event opens it, a tap on
  a day header or on the small month opens that day.
- **Jour**: all-day events on top, then an hour grid (7:00 to 21:00,
  widened to the events); overlapping events share the width.
- **Liste**: four weeks, a header per day with events, paged to the
  screen.
- **Event**: a panel over the lower 60 % of the view: when, recurrence,
  place, calendar, organizer, guests, description (HTML from Google
  turned into text), paged with Précédent and Suivant when long.
- **Agendas**: the calendars with their event count, last download or
  error; a tap shows or hides one, Retirer (tapped twice) removes it,
  Ajouter shows the QR code of the phone page.

Controls sit in one column on the right edge, stacked from the bottom:
Fermer, Retour, Suivant, Précédent, Aujourd'hui, then the four views, then
Actualiser and Agendas. Swipe left or up for the next period (or page),
right or down for the previous one; right on an open event closes it; a
swipe up from the very bottom edge closes the app. Closing only closes the window: the backend stays until the UI
restarts, because stopping it from the app (or letting it exit) crashed
the tablet UI. Calendars are told apart by a marker (black, grey, outlined, outlined with a dot) when
more than one is shown.

Downloads happen when the app opens (if the last one is older than 10
minutes), every 30 minutes while it is open, and on Actualiser. Each
request sends the previous `ETag`, so an unchanged calendar costs a 304.
Without network the cached copy is shown and the title says so.

## Why iCal addresses and not OAuth

- Google's OAuth device flow (the "enter this code on your phone" kind)
  only allows `openid`, `email`, `profile`, two Drive scopes and YouTube:
  no Calendar scope
  ([allowed scopes](https://developers.google.com/identity/protocols/oauth2/limited-input-device#allowed-scopes)).
- Any other OAuth flow needs a Google Cloud project and OAuth client owned
  by the user, plus a redirect that cannot land on the tablet (Google only
  accepts loopback or public HTTPS redirects), and a "Testing" app's
  refresh token expires after 7 days.
- The secret iCal address needs nothing but copying it once from Google
  Calendar's settings. The cost: read-only, so no event creation.

## Adding calendars

1. On the tablet: Agendas, then Ajouter (shown by itself at the first
   launch). A QR code appears.
2. On the phone, on the same Wi-Fi: scan it. The page (served by the
   tablet on port 8391 for 15 minutes) links to Google Calendar's
   settings.
3. In Google Calendar's web settings (the mobile app does not show it):
   Paramètres de mes agendas, pick a calendar, Intégrer l'agenda, copy
   **Adresse secrète au format iCal**. Paste it in the page, one address
   per line, then Ajouter à la tablette. The tablet shows the agenda.

The addresses cross the local network once, over HTTP, and are stored in
`/home/root/.config/agenda-rm/calendars.json` (mode 0600), the downloaded
copies in `/home/root/.config/agenda-rm/cache/`. Anyone with an address
can read that calendar: to revoke the tablet, reset the secret address in
Google Calendar. The page only accepts addresses, never shows them, and
closes after ten refused submissions.

Without a phone, over SSH from the PC:

```sh
mise run add < addresses.txt   # one address per line
```

## Layout

- `backend/`: Go, cross-compiled for the tablet. `ical.go` parses
  iCalendar (folding, escapes, TZID, all-day, alarms skipped),
  `expand.go` expands `RRULE`/`RDATE`/`EXDATE` and replaced or cancelled
  occurrences (`RECURRENCE-ID`) with `rrule-go`, `agenda.go` lays events
  out per day and writes the French detail, `store.go` holds
  subscriptions, cache and download, `pair.go` the phone page, `app.go`
  the messages, `appload.go` the AppLoad socket.
- `ui/`: QML. `main.qml` owns state, messages, navigation and gestures;
  `MonthView`, `WeekView`, `DayView`, `AgendaList`, `DetailPanel` and
  `Calendars` draw; `Dates.js` holds the date arithmetic and wording.
- `tests/`: `tst_app.qml` drives `main.qml` against the AppLoad stand-in
  in `tests/mock`, `fixtures.js` plays the backend, `shots/` renders
  every view.

## Tasks

```sh
mise run test                 # Go and QML tests
mise run shots                # build/shots/*.png
RESTART=1 mise run deploy     # build, install, restart the tablet UI
mise run probe                # the coming week, from the tablet's cache
mise run sync                 # download now on the tablet, then the week
mise run logs                 # follow the tablet log
```

The backend also runs from a shell on the tablet: `entry page` opens the
phone page and prints its address, `entry probe <address>` downloads and
parses an address without saving it.

`deploy` refuses while xovi is not loaded, replaces every file by a
rename and never stops a running backend (a killed backend whose socket
AppLoad still writes to crashed the UI and rebooted the tablet on
2026-12-02). Close Agenda first; `RESTART=1` then restarts the stock UI
through `tools/rm-restart-ui --wait`, which waits until
no AppLoad app is open, so that AppLoad serves the new QML.

To remove the app: `ssh root@10.11.99.1 rm -rf /home/root/xovi/exthome/appload/agenda /home/root/.config/agenda-rm`.
