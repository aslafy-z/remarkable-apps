# Streamline for the reMarkable 2

An admin client for a [Streamline](https://github.com/DataHearth/streamline)
server that runs on a reMarkable 2 through AppLoad. Everything it needs is
installed on the tablet: nothing is deployed beside the Streamline server and
the server needs no change.

## What it does

| Section | Content | Actions |
|---|---|---|
| Home | library totals, downloads in progress, what waits for a decision, coming releases, recent imports, storage, the week's pipeline | every block opens its section |
| Activity | queue, history, events, pending adoptions, transcodes | pause, resume, cancel, retry, import, ignore |
| Torrents | the built-in client's torrents, by state | pause, resume, remove, remove with files |
| Library | movies, series with their seasons and episodes, music, books (status filters, search), recent, missing files | search now, refresh metadata, monitor or stop monitoring an episode |
| Requests | pending, approved, available, denied | approve, deny, reopen |
| System | status and disks, scheduled jobs, indexers, download clients, media servers, settings, users, stats | run, pause and resume a job, test a connection, sign out |

Destructive actions ask for a second tap. Lists are paged, nothing scrolls
and nothing animates. The four library lists can be searched with an
on-screen AZERTY keyboard.

Every control sits in one zone at the bottom of the screen, so that one hand
reaches all of them: filters and search, then Refresh, Previous and Next (or
Back and the actions of an open detail), then the section's tabs, then the
sections. Only Close stays in the header.

Swipes: left or up turns to the next page of a list, right or down to the
previous one, right closes an open detail, and a swipe up that starts on the
bottom edge of the screen closes the application. They are one-finger swipes
inside the app, so the tablet's own gestures over AppLoad apps (four fingers
to close, swipe down from the top edge) keep working.

Close and the edge swipe close the window. The companion keeps running
(see below).

## Offline

The companion keeps on disk the last good answer of every read (`GET`) it
relays. When the server cannot be reached (connection error, or a 502, 503
or 504 from a proxy in front of it), a read is answered from that copy, so
the last data still shows, at startup too. Writes and actions are never
cached and fail offline.

The header says where the data comes from: `synchro 06:40` when it was
fetched just now, `hors ligne · 06:40` when it is the copy fetched at 06:40.
The companion marks its answers with the headers `X-Streamline-Offline`
(`true` or `false`) and `X-Streamline-Synced-At` (Unix seconds); JSON objects
also get the fields `offline` and `syncedAt`.

The copies live in `/home/root/.config/streamline-rm/cache/<port>/`, one
directory per application (8377, 8378), written atomically. Each directory
keeps the 200 most recently fetched answers within 40 MB. They are
deleted when the tablet is paired again or unpaired. `STREAMLINE_RM_CACHE`
moves the cache root elsewhere.

## Companion lifecycle

Closing the window leaves the companion running, as with other AppLoad
apps; it stops at the next UI restart. It never exits by itself: it ignores
AppLoad's terminate message (-1), and when AppLoad closes its socket it
stops reading and keeps serving HTTP. The frontend never asks AppLoad to
terminate the application.

## Variants

Two frontends share the companion, `ui/Screens.js` and the credentials, so
pairing once serves both:

| Application | Sources | Port | Character |
|---|---|---|---|
| Streamline | `ui/` | 8377 | large type, ten two-line rows, controls stacked at the bottom |
| Streamline Ledger | `variants/ledger/ui/` | 8378 | twenty one-line rows in columns, left rail, detail as a panel under the list |

```sh
scripts/build-variant.sh ledger
scripts/shots-variant.sh ledger
RM_APP=streamline-ledger scripts/deploy.sh
```

## Signing in

The tablet has no browser, and Streamline's OIDC callback only completes in
the browser that started the flow, so the tablet cannot run the Keycloak
login itself. It borrows the phone's session instead:

1. The tablet shows a QR code that points to a page it serves itself on the
   local network (`http://<tablet>:8377/p/<one-time code>`).
2. The phone opens it. The page links to the Streamline account page, where
   the usual sign-in applies, single sign-on included.
3. An API key created there (scope `full`, or `read` for a view-only tablet)
   is pasted into the page. The tablet checks it against the server, stores
   it and opens the dashboard.

The tablet and the phone must be on the same network for step 2. The key
crosses that network once, in clear text over HTTP. It is stored in
`/home/root/.config/streamline-rm/credentials.json` (mode 0600). The pairing
link stops working once used, after ten refused attempts and at every start.

Without a phone on the same network, the key can be handed over SSH instead.
It is read from standard input:

```sh
STREAMLINE_URL=https://streamline.example.org mise run pair < key.txt
```

Limits that come from Streamline's API-key policy: a key cannot change users,
invites, sign-in providers, the auth configuration or extensions. Those
screens are read-only here. Posters are not shown, since the poster routes
only accept a browser session.

## How it is built

```
ui/         QML frontend, loaded by AppLoad inside the tablet's UI
  Screens.js   every screen as data: loaders, rows, detail sheets, actions
  Main.qml     shell, pairing screen, list, detail sheet
  Home.qml     dashboard
backend/    companion service (Go, static armv7 binary), started by AppLoad
variants/   other frontends over the same data layer and companion
tests/      mock Streamline server, screenshot harness, QML tests
scripts/    build, deploy, screenshots
```

The frontend only talks to the companion on `127.0.0.1:8377`. The companion
keeps the API key, relays `/api/v1/*` to the server and serves the pairing
page. Its local endpoints answer the loopback interface only and require a
header a web page cannot send; the pairing page is the only thing other
devices can reach.

## Commands

```sh
mise run test      # companion and QML tests (QML against both companions and the mock server)
mise run shots     # render every screen on the PC into build/shots
mise run build     # build/streamline
STREAMLINE_URL=https://streamline.example.org mise run deploy
STREAMLINE_URL=https://streamline.example.org mise run probe
mise run logs
```

`deploy` copies the application over SSH (`RM_HOST`, default
`root@10.11.99.1`): it uploads to a staging directory and moves it in place.
It never stops a running companion and never restarts the tablet's UI; a
running companion keeps its old binary until the next UI restart. A new application
shows in AppLoad after the next UI restart (never use its Reload button). `STREAMLINE_URL` prefills the
server address on the pairing page.

`scripts/shots.sh` accepts `SHOTS_SERVER` and `SHOTS_KEY_FILE` to render
against a real server instead of the mock.

## Requirements

On the PC: Go, Qt 6 (`qmake6`, `rcc`, `qml`), `rsvg-convert`, Python 3. On the
tablet: xovi with AppLoad, and Wi-Fi.
