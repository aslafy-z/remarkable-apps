---
title: "reMarkable 2: Streamline admin client (QML + local HTTP companion, phone QR pairing)"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/streamline
  - topic/auth
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T02:08:28Z
updated: 2026-12-02T07:20:00Z
summary: >-
  Admin client for a Streamline server on the reMarkable 2: why the tablet cannot run the OIDC login, API-key pairing through a QR page served by the tablet, QML to localhost HTTP companion, data-driven screens, gotchas.
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Streamline admin client

An AppLoad application that administers a Streamline server (self-hosted
media manager) from the tablet described in
[[entities/remarkable-2-tablet]]. Sources: `apps/streamline/`.
It builds on [[skills/remarkable-appload-qml-app]] (QML side) and
[[skills/remarkable-appload-backend-app]] (Go binary started by AppLoad), and
replaces the AppLoad message socket with plain HTTP on localhost.

> [!note] What was verified
> On 2026-12-02 the owner opened the app on the tablet and paired it with
> the production server through the phone flow below (seen in the tablet
> log). The screens were rendered on the PC against a mock server and
> against an empty local instance built from Streamline's current sources.
> The write actions (pause, approve, run a job and so on) were not
> exercised against a real server.

## Signing in without a browser

Constraint: no service deployed beside Streamline, no change to Streamline.

Why the tablet cannot run the Keycloak (OIDC) login itself:

- `GET /auth/oidc/<provider>/start` sets `_oidc_state`, `_oidc_nonce`,
  `_oidc_pkce_verifier` and `_oidc_next` cookies (httpOnly, path
  `/auth/oidc/`) and redirects to the identity provider with
  `redirect_uri=<streamline>/auth/oidc/<provider>/callback`.
- The callback needs those cookies, so only the browser that called `/start`
  can finish. A phone that logs in from a QR code of the authorize URL lands
  on the callback without them, and has no way to hand the authorization
  code to the tablet.
- The resulting `streamline_session` cookie is httpOnly, so a phone page
  cannot read it and pass it on either.
- A device authorization grant on Keycloak would give the tablet Keycloak
  tokens, which Streamline does not accept as credentials. ^[inferred]

What works: the phone's own session creates an **API key** (account page,
`POST /api/v1/auth/me/api-keys` needs a session, never a key), and the key is
carried to the tablet.

Pairing flow:

1. The companion on the tablet listens on port 8377 on every interface and
   holds a random one-time code (12 bytes, hex).
2. The frontend shows `http://<wlan address>:8377/p/<code>` as a QR code.
3. The phone, on the same network, opens that page: a form with the server
   address (prefilled from a config file written at deploy time), a link to
   `<server>/account`, and a field for the key.
4. On submit the companion calls `GET <server>/api/v1/auth/me` with
   `X-API-Key`. On 200 it stores `{server, api_key, user, role}` in
   `/home/root/.config/streamline-rm/credentials.json` (0600) and rotates
   the code. Ten refused attempts also rotate it.
5. The frontend polls `/local/state` every 1.5 s while unpaired and switches
   to the dashboard.

A Streamline API key is 64 characters, so typing it on the tablet is not an
option. Fallback without a phone on the same network: `entry pair <url>`
over SSH, the key on standard input.

Limits of an API key in Streamline: no write under `/auth/me`, `/users`,
`/auth/invites`, `/config/auth`, `/config/oidc`, `/extensions` (reads work).
`/posters/...` is cookie-only, so no artwork. A `read` key makes the whole
client view-only.

## Frontend to companion over localhost HTTP

The QML uses `XMLHttpRequest` against `http://127.0.0.1:8377`. Confirmed on
the device: XHR to localhost works from an AppLoad app inside the stock UI.

- `/local/state`, `/local/unpair`, `/local/quit`: loopback only.
- `/api/v1/*`: relayed to the server with the key added. The companion
  follows no redirect, so the key never goes to another host.
- `/p/<code>`: the only route other devices can use.

Guard on the local routes: remote address must be loopback, a custom header
(`X-Streamline-Rm`) must be present and `Origin` must be absent. A web page
cannot send a custom header without a CORS preflight, which is never
answered.

Why HTTP instead of the AppLoad socket: no 180 kB record cap, no startup
race handling, and the same binary runs on the PC (`entry serve`) for the
screenshot harness. The binary still connects to the AppLoad socket, only to
exit on the terminate message or when the UI process goes away.

Port handling: the port comes from a `port` file beside `manifest.json`, so
two variants of the app can each ship the same binary. If the port is taken
by an instance left from an earlier UI session, the new one asks it to quit
through `/local/quit` and retries.

## Screens as data

`ui/Screens.js` (`.pragma library`) describes every screen: a loader turns
one API answer into rows `{title, sub, right, chip, progress, detail}`; a
detail carries `fields`, `actions` (`{label, method, path, body, confirm}`)
and an optional second request. One QML list, one detail sheet and one
button row render all of it. A generic `kv()` flattens any JSON object into
label and value pairs, which covers the settings sections without writing a
screen for each. About thirty endpoints were covered in one session this
way.

E-ink choices that held up: ten fixed rows per page with Previous and Next
instead of scrolling, a second tap to confirm destructive actions (the
button turns black and reads "Tap again: ..."), a black band for the result
of an action, auto refresh every 45 s only on the dashboard, the queue and
the torrents.

## One-handed layout and gestures

Feedback from the owner after the first on-device session: controls must sit
close together for one-handed use, swipes must work, and a swipe up from the
bottom edge must close the app.

- Every control lives in one zone at the bottom, stacked from the most local
  to the most global: filters and search, Refresh / Previous / Next (or Back
  and the detail's actions), the section's tabs, the sections. Buttons that
  have nothing to do are dimmed, not hidden, so positions never move.
- `Touch.qml`: a `MouseArea` that records the press and, on release, emits
  `tapped()` (travel under 40 px), `swiped(direction)` (140 px or more, mostly
  along one axis) or nothing. Used for every row and as a background, so a
  swipe never opens the row it started on. Left or up is the next page, right
  or down the previous one, right closes a detail.
- `EdgeClose.qml`: an `Item` over the whole app with one `PointHandler`
  (`target: null`, passive grab). A press in the bottom 110 px lifted 280 px
  higher emits `swipedUp`, wired to the root's `close()`. Buttons under it
  still work: a `MouseArea` does not click when the release falls outside it.
- Both are covered by `qmltestrunner` tests with synthetic mouse events
  (`PointHandler` accepts the mouse when no pointer type is filtered). Not
  yet confirmed with a finger on the tablet. ^[ambiguous]

## Gotchas

- **A component file named `Keys.qml` does not load.** `Keys` is a QtQuick
  attached type. The only symptom is `qml: Did not load any objects`, with
  no error line. Renamed to `SearchKeys.qml`.
- **Killing the companion closes the app.** AppLoad unloads the frontends
  of an application whose backend exits. A deploy script that kills the old
  binary therefore closes the app under the user's hands. Ask before
  deploying while the app is in use.
- **`grabToImage` is asynchronous.** A harness that grabs and then runs the
  next step in the same tick saves the next screen under the previous name.
  Chain the next step from the grab callback.
- **Unknown `/api/v1` routes on an older Streamline answer 200 with the web
  page.** The client treats a 2xx body that is not JSON as "this server does
  not offer that screen".
- **Empty states are part of the API**: `/torrents` answers 404 with a
  message when no built-in client exists, `/transcoding/queue` answers 409
  when transcoding is off. Both are shown as the message.
- Streamline's `progress` is 0 to 100 on queue items and 0 to 1 on
  torrents. Job intervals come as Go durations (`24h0m0s`).
- The tablet's keyboard setting is `fr_FR` (`xochitl.conf`), so the search
  keyboard is AZERTY.
- A wrapped, elided `Text` whose `height` is bound to its own
  `implicitHeight` logged a binding loop on the device. Size a parent `Item`
  from `contentHeight` instead. ^[inferred]

## Testing without the tablet

- `tests/mock_server.py`: canned answers shaped like the OpenAPI spec.
- `scripts/shots.sh`: mock server, companion built for the PC, offscreen QML
  at 1404 x 1872, pairing done with `curl` through the real pairing page,
  one PNG per screen. `SHOTS_SERVER` and `SHOTS_KEY_FILE` point it at a real
  server.
- Response shapes: a small script walked `api/openapi.yaml` and printed the
  fields of each answer, which was faster than reading a 580 kB spec.
- A real instance for shape checks: `streamline config init -o config.yaml`,
  then run with `STREAMLINE_DATA_DIR`, `STREAMLINE_SERVER__PORT` and the
  `STREAMLINE_LIBRARY__*_PATH` variables pointing at a scratch directory.
  The seeded admin password is printed once on standard output;
  `POST /auth/login` returns the session JWT in the `streamline_session`
  cookie, usable as a Bearer token to create the API key.
- Running the `streamline` binary without `--config` from the repository
  creates `./data` there. Run it from a scratch directory.

## Related

- [[skills/remarkable-app-ux-preferences]]
- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-appload-apps-in-sidebar]]

## 2026-12-02: offline copy and lifecycle (both apps)

**Offline.** The companion caches every proxied GET in `/home/root/.config/streamline-rm/cache/<port>/` (8377 default, 8378 Ledger; `STREAMLINE_RM_CACHE`), keyed by server and path with query. A transport error or a 502/503/504 serves the copy; JSON objects get `offline` and `syncedAt`, and every answer carries `X-Streamline-Offline` and `X-Streamline-Synced-At` (some endpoints return arrays). Writes are never cached. The home query of upcoming items starts at local midnight so it can come from the cache. Default app: `synchro HH:MM` / `hors ligne · HH:MM` left of Close; Ledger: in the title strip (`HOME · synchro 07:15`), replacing its AS OF clock. Neither QML has an AppLoad element any more. The companion has no `/local/quit` endpoint: a taken port is retried every 5 s.

Lifecycle after the 06:51 crash (see [[skills/remarkable-appload-backend-app]],
section "06:51 crash"): Close and the bottom-edge swipe call plain
`close()`; nothing calls `terminate()`. The backend ignores `-1`, never
exits on its own and parks with `for { time.Sleep(time.Hour) }` once the
socket ends; `log.Fatal` remains only in `cli` modes.
`TestBinarySurvivesClosedSocket` and `TestBinarySurvivesMissingSocket`
build the real binary and fail if it exits within 5 s (8 s for a missing
socket) and `TestBinarySurvivesTakenPort`. The deploy script only copies files (staging + `mv`), never
kills a backend and never restarts the UI.

**On the device (07:10 to 07:15, one locked route per app, after the 07:05 UI restart).** Streamline and Streamline Ledger opened from the AppLoad launcher: dashboards with real data, `synchro 07:14` and `synchro 07:15`; swipe up closed each to the launcher; both companions alive, xochitl up.
Not checked on the device: the offline header (needs the network cut), the Close button itself (the swipe was used), the builds installed at 07:09 (they load at the next UI restart).
