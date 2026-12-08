---
title: >-
  reMarkable 2: Agenda, Google Calendar through secret iCal addresses
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/oauth
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T05:40:00Z
updated: 2026-12-02T05:40:00Z
summary: >-
  AppLoad calendar app in apps/agenda: why Google OAuth is out (device flow has no Calendar scope), iCal secret addresses pasted from a phone page, Go RRULE expansion, offline cache, e-ink views.
provenance:
  extracted: 0.85
  inferred: 0.15
  ambiguous: 0.0
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[skills/remarkable-streamline-admin-client]]"
    type: related_to
  - target: "[[skills/remarkable-app-ux-preferences]]"
    type: related_to
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Agenda, Google Calendar through secret iCal addresses

Worked example: `apps/agenda/`, AppLoad id `agenda`. QML
frontend (month, week, day, list, event panel, calendars) and a Go backend
(armv7, static) that downloads the calendars, caches them and expands
recurrences. Same skeleton as [[skills/remarkable-tailscale-appload-app]]
(AppLoad socket, rail, `TapArea`, `SwipeArea`, mise tasks) and the phone
page idea of [[skills/remarkable-streamline-admin-client]]. Protocol details
are in [[skills/remarkable-appload-backend-app]].

## Sign-in choice: iCal, not OAuth

- **Google's OAuth device flow allows no Calendar scope.** The "Allowed
  scopes" list of the limited-input device flow is only `openid`, `email`,
  `profile`, `drive.appdata`, `drive.file`, `youtube`, `youtube.readonly`
  (read on developers.google.com, 2026-12-02). A sample response on the
  same page shows `calendar.readonly`, which is only an example.
- Other OAuth flows need a Google Cloud project and client owned by the
  user, and a redirect the tablet cannot receive: Google accepts loopback
  or public HTTPS redirects, not a LAN IP. An app left in "Testing" also
  gets refresh tokens that expire after 7 days. ^[inferred]
- **Secret iCal address** ("Adresse secrète au format iCal" under each
  calendar's "Intégrer l'agenda" in the web settings; the mobile app does
  not show it): no setup, no expiry, read-only. Revocation is "reset the
  secret address". This is what the app uses; event creation is out.
- Public Google calendars work the same with their public address:
  `https://calendar.google.com/calendar/ical/fr.french%23holiday%40group.v.calendar.google.com/public/basic.ics`
  (82 kB, 209 events) served as the end-to-end test feed.

## Phone page served by the backend

- Opened only on request (rail button Ajouter, or automatically at first
  launch when no calendar exists), on `:8391`, for 15 minutes, with a
  10-character one-time path; ten refused submissions close it.
- The QR carries `http://<wlan0 IPv4>:8391/p/<code>`. A phone on the same
  Wi-Fi reaches it: checked from the PC over Wi-Fi, no firewall on the
  tablet (no `iptables`, no `nft`).
- The phone pastes any number of addresses (one per line); each is fetched
  and parsed before being saved, so a Google login page (HTML) is refused
  with a readable message. Saved in
  `/home/root/.config/agenda-rm/calendars.json` and `cache/*.ics`, 0600.
- BusyBox `nc` on the tablet has no listen mode and there is no `timeout`
  or `pkill`: to test LAN reachability, give the backend its own mode
  (`entry page` prints the address and serves for 15 minutes).

## iCalendar handling that matters for Google feeds

- Unfold continuation lines before anything; skip properties inside
  `VALARM` (its `DESCRIPTION` would overwrite the event's).
- `TZID` values are IANA names; embed `time/tzdata` because the tablet
  has few zone files. Strip a path prefix such as
  `/mozilla.org/20050126_1/Europe/Paris` by trying suffixes.
- All-day events: `VALUE=DATE`, `DTEND` exclusive.
- Recurrences with `github.com/teambition/rrule-go`
  (`StrToROptionInLocation(rule, start.Location())`, set `Dtstart`,
  `Between(from-duration, to, true)`): generated in the event's zone, so a
  09:30 weekly meeting stays 09:30 across the DST change. Then drop
  `EXDATE` instants and instants replaced by a `RECURRENCE-ID` override
  (matched by Unix time), and show overrides unless `STATUS:CANCELLED`.
- Google descriptions are HTML once edited on the web: convert `<br>`,
  `</p>`, `<li>` to text, strip tags, unescape entities.
- The tablet's `/etc/localtime` is `Europe/Paris`, so `time.Local` in Go
  and `Date` in QML agree on midnight.

## Backend-to-frontend shape

- The backend lays events out per day (`{d, i:[{k,c,t,l,ad,s,e,sm,em,b,a}]}`):
  multi-day events become one item per day with "began before" and
  "goes on after" flags, minutes clamped to the day for the grid. Go tests
  cover it, the QML only draws.
- A month is 42 days in one message; a size guard drops locations then
  caps items per day (`more`) to stay under one SEQPACKET record.
- A `gen` counter in every state push tells the frontend to ask for the
  shown period again after a download.
- Downloads: on open if older than 10 minutes, every 30 minutes while
  open, on Actualiser; `If-None-Match` makes unchanged feeds a 304. On
  failure the cached copy stays and the title says "Hors ligne".

## QML gotchas hit

- A delegate property named `data` shadows `Item.data`, the default
  property: every child then becomes a "duplicate binding on data".
  `qmllint` caught it; renamed `info`.
- Month cells are 172 px wide: `9h30 Titre` (French short time) leaves
  more of the title than `09:30 Titre`.
- Relative "il y a 3 min" labels redraw the e-ink screen every minute;
  absolute "synchro à 05:12" does not.

## Status on 2026-12-02

- Go and QML tests green, screenshots of every view checked.
- On the tablet: backend fetched and parsed the holidays feed (1.1 s,
  13 ms parse); the phone page answered over Wi-Fi and added that feed in
  a temporary home; app listed by AppLoad; opened once at 05:22 with no QML
  error, backend connected, before the deploy restart closed it.
- Not seen by the user yet: the screens on the device and a real
  private Google address.

## Related

- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-streamline-admin-client]]
- [[skills/remarkable-tailscale-appload-app]]
- [[skills/remarkable-app-ux-preferences]]
- [[entities/remarkable-2-tablet]]

## First look on the device (2026-12-02, 05:27)

The user paired a real Google calendar and photographed the day view. The
data was right (three all-day conference entries, back-to-back 25-minute
talks, parallel tracks), but text in short boxes was cut mid-line: a
clipped `Column` with a time line plus a bold title does not fit 45 px.
Fixed by a one-line form (`09:30 Title`) under one title line of room,
whole-line title counts with `lineHeightMode: Text.FixedHeight`, the
place shown only when two lines are left, and a grid that starts at the
first event's hour (ten hours minimum) instead of 7:00.

## Deploy rules after the 05:41 reboot

The fix above was deployed with `RESTART=1` while Agenda (and Library,
Telltale) were open. The restart helper then killed the open apps'
backends, AppLoad wrote to their dead sockets, xochitl crashed and the
tablet rebooted (xovi gone until a triple press on power). Rules since
then, from the coordinating session:

- `rm-restart-ui` never kills backends: it refuses (exit 7, listing the
  open apps) or, with `--wait`, waits until every AppLoad app is closed.
- A deploy script never kills its own running backend: it replaces the
  files by `mv` (the running process keeps its deleted inode) and asks
  the user to close the app. `apps/agenda/scripts/deploy.sh`
  does this and also refuses when xovi is not loaded
  (`grep -a xovi.so /proc/$(pidof xochitl)/environ`).
- No deploy or restart until the user has triple-pressed power and xovi
  is back.

## Checked on the device with rm-screenshot and rm-tap (2026-12-02, ~05:55)

Method: [[skills/remarkable-screenshot-and-tap-over-ssh]], lock owner
`agenda`. Real data: two calendars paired by the user (about 2,500 events
in all), synced at 05:55.

Seen working: launch from the home icon, Mois (December and, after a
left swipe, January 2027), Semaine, Jour (the one-line short events fix
holds with the real conference day), event panel (page 1/2 on a long
invitation), Liste (page 1/4), Agendas, Retour, Fermer back to the home
screen.

Found with real data and fixed (tests green, installed, not yet served:
see below):

- One event delivered several times (one copy per invitation) showed
  three identical lines. `buildDays` now shows identical title, place
  and times once, across calendars.
- In the week planner, all-day items (a conference plus a running
  multi-day entry) took four lines per day. They now share one
  "journée" line; a tap on it opens the day.
- Moved occurrences of a series said "Occurrence modifiée…": they now
  give the series' rule. Attendees listed twice are shown once.

Not checked on the device: phone pairing from the tablet's QR (the user
paired before this check, so it worked once, unobserved), the new build
(see next point), the offline state, hiding and removing a calendar.

AppLoad keeps a backend running after the app's own Close (Fermer), so a
closed Agenda still counts as open for `rm-restart-ui` (exit 7). At 05:58
the backends of agenda, photos, tailscale, telltale and a deleted
`lab.old` were all still running with their apps closed, so no UI restart
was possible and the new QML waits for the next one. ^[inferred] Making
the backend exit after its frontend leaves (type `-3`) is untested: AppLoad
logs "Resources unloaded" when a backend ends, and whether the app can be
launched again before a rescan is not known.

After the 06:2x reboot that serves the new build, the Week re-check was
not run: a screenshot showed the user reading a book, and taps would have
landed on it. The same screenshot showed `rm-screenshot`'s fixed offset
(0x282000) was wrong after that boot (frame about 0x5c1a78 into the
mapping); reported to the coordinating session. The dedupe and all-day
fixes are served but not yet seen on the device.

## Re-check on the device after the 06:15 reboot (06:22)

One batched route under the screen lock (open from the home strip,
Semaine, Jour, Mois, Fermer), lock released before reading. Seen:
duplicates are gone (2 December went from "+11 autres" to "+8 autres",
the triple all-day conference is one entry), all-day items share one
"journée" line in the week planner, the day view and the month view
are unchanged and correct, and Fermer leaves the tablet on the home
screen. Two all-day bands of the same conference remain on 2 December:
they differ in times, so they are not merged.

Still not checked on the device: the QR pairing seen from the tablet
side, the offline state, hiding and removing a calendar.

## Close stops the backend (installed 06:3x, waits for a reboot)

Following [[skills/remarkable-lab-homelab-ops]]: Fermer and the bottom-edge
swipe call `AppLoad.terminate()`, then `close()` after 1.5 s, so a closed
Agenda leaves no backend behind to block UI restarts. QML test with a
mock that counts `terminate()` calls. Installed by copy only; not yet
confirmed on the device (needs the next shared reboot, then a route that
closes the app and `pidof entry`).

## Backend self-exit and offline header (installed 06:4x, waits for a reboot)

- `serveConn` reads the AppLoad socket in a goroutine and selects on an
  idle timer: it returns at once on EOF or type `-1`, and after 5 minutes
  without a frontend (timer armed at start and re-armed on each `-3`,
  stopped on `-2`). This covers four-finger close and any path that
  skips Fermer's `terminate()`. Tested with the socketpair fake AppLoad
  (left, never came, socket closed, open stays open). ^[inferred] The
  self-exit after `-3` happens with no frontend loaded, so AppLoad's
  "unload the frontends from the socket thread" path has nothing to
  unload; not yet seen on the device.
- Offline: feeds were already cached in `~/.config/agenda-rm/cache` and
  parsed at startup. The header now reads `Synchro 05:12`, or
  `Hors ligne · 05:12` when every download failed (`2 déc. 05:12` once
  the day changed), `Synchro … · 1 agenda en échec` when some did.

## Reverted: terminate-on-close and backend self-exit (06:5x)

At 06:51 Tailscale's Close called `terminate()`: its backend exited,
AppLoad logged "Failed to send message header", then "double free or
corruption", xochitl crashed and the tablet rebooted without xovi. Both
ideas above are unsafe with AppLoad 0.4.2 and were removed from Agenda:
Fermer and the closing swipe call plain `close()`, and `serveConn` never
returns (terminate message ignored, `for { time.Sleep(time.Hour) }`
after EOF or a read error, no idle timer). Not `select {}`: with no other
goroutine left Go aborts with "all goroutines are asleep", which is an
exit. A test runs the real binary on a SEQPACKET socket closed at once
and checks it is alive 5 s later (the `select {}` variant also passed it
there, some goroutine was still alive; the sleep loop does not depend on
that). A Go test asserts the backend is still running
after `-3`, `-1` and EOF; a QML test that Close calls no `terminate()`.
The offline cache and header stay. A closed Agenda therefore still
blocks UI restarts until a reboot, which the coordinating session runs
for all apps.

Exit audit (07:0x): AppLoad mode had a `log.Fatal` when the socket could
not be reached (dial retries 5 s); it now logs and sleeps forever. The
other `log.Fatal`/`os.Exit` calls belong to CLI modes AppLoad never runs.
`TestBinaryNeverExits` runs the real binary for a closed socket, a
missing socket and a taken pairing port (error event to the frontend,
process alive).

## Final device check after the 07:05 shared restart (07:08)

Guarded batch (lock, start screenshot showed the home strip, route,
release, then reading): Mois, Semaine, Jour, Liste (page 1/4), Agendas,
Mois, Fermer. Every view drew real data with the new header "Synchro
07:08"; Fermer returned to the home screen; the Agenda backend was still
running afterwards, as intended since the revert. Not checked on the
device: the "Hors ligne" header (needs the network cut), QR pairing from
the tablet side, hiding and removing a calendar.
