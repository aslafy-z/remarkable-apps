---
title: >-
  reMarkable 2: Bibliothèque, OPDS catalogs imported natively into xochitl
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/opds
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T06:00:00Z
updated: 2026-12-02T11:55:00Z
summary: >-
  OPDS client for the reMarkable 2 (AppLoad, Go + QML): BookOrbit and Streamline OPDS logins, and how to get a book into xochitl 3.24 (importer not reachable from QML, web upload needs USB, files + guarded restart).
provenance:
  extracted: 0.75
  inferred: 0.2
  ambiguous: 0.05
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-streamline-admin-client]]"
    type: extends
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-app-ux-preferences]]"
    type: related_to
---

# reMarkable 2: Bibliothèque, OPDS catalogs imported natively into xochitl

`apps/library/`, AppLoad id `library`. Browses OPDS catalogs
(BookOrbit and Streamline in the homelab, any OPDS 1.x or 2.0 catalog with
Basic auth), shows covers and metadata, and puts EPUB and PDF files into the
stock library. Same shape as [[skills/remarkable-streamline-admin-client]]:
QML talks over localhost HTTP to a Go companion (port **8397**) that keeps
the logins and serves a phone pairing page; built from the Ledger variant's
dense rows with the rail on the right
([[skills/remarkable-app-ux-preferences]]).

## Flat book list instead of OPDS menus (2026-12-02, 11:50)

alex: "we don't need BookOrbit, only Streamline, but it's not cool to
navigate in the OPDS menus". Streamline's root has just two navigation
feeds (Authors, Recently added) over 10 books, so drilling through them was
all friction. Now:

- The companion walks every feed reachable from the root (`/local/books`,
  at most 150 feeds, same-origin only, "recent" feeds and next pages first)
  and returns each book once. Every feed goes through the offline cache.
- The app opens on **All books**. Sort (Newest / Author by last name /
  Title), the **Authors** index (rail), the author filter ("More by X") and
  the search all run in QML on the full list: instant and offline. The
  search filters as letters are typed, ignoring case and accents
  (`String.normalize("NFD")` works in Qt 5.15 V4). Back unwinds: book,
  author list, search, author filter.
- BookOrbit preset and the "Other OPDS catalog" choice were removed from
  the phone page; the rail shows Account, Downloads, Authors, All books.
- ^[inferred] For a small personal catalog, a flat list with local
  filters beats OPDS navigation; OPDS stays only the transport.
- Deployed copy-only at 11:50; live after the next shared reboot (old
  backend has no `/local/books`). Device check pending.

## Getting a document into xochitl 3.24

xochitl reads its document folder only when it starts. Three paths were
tried on the device on 2026-12-02:

- **xochitl's own importer from QML: not reachable.** The strings of
  `/usr/bin/xochitl` (3.24.0.149) contain
  `xofm::libs::library::DocumentImporter` with
  `importFromUrls(QList<QUrl>, parentId)`, and `documentImporter` appears in
  lists with `windowNavigator`, `deviceInfo` and so on. Those lists are the
  `required property` injections of particular stock windows, not root
  context properties: the app logged `documentImporter missing` on the
  device. None of the 681 stock QML files extracted from the binary uses the
  importer; it is driven from C++ (web upload, integrations). The
  `LibraryLoader` (`requestLoadLibrary`, `requestLoadEntry`) is not exposed
  either.
- **USB web interface: works only with the cable.** With Settings, Storage,
  USB web interface on, xochitl logs `HttpListener: Listening on port 80`
  and binds **10.11.99.1 only** (`/proc/net/tcp` `01630B0A:0050`), so it
  needs the USB link. Its server rejects a chunked request ("received broken
  HTTP request, invalid first line", answered 400): Go's client chunks a
  body read from a pipe, so the multipart body is built in a temporary file
  and sent with a Content-Length. `GET /documents/` lists the library as
  JSON (`VissibleName`, sic). Field name `file`; rmtool's "native import"
  uses the same endpoint.
- **Writing the files, then a guarded UI restart: works without USB.** The
  companion writes `<uuid>.epub|.pdf`, `<uuid>.content`
  (`fileType`, `documentMetadata.{title,authors}`, reader defaults) and last
  `<uuid>.metadata` (`type: DocumentType`, `visibleName`, `parent: ""`,
  times in ms as strings). The book shows after the next UI restart. A
  "Show in library (N)" button (two taps, it closes the app) runs the
  restart guard `restart-ui.sh` from `tools`, shipped
  inside the app and started in its own session so it survives the script
  stopping the backend. Pending books are those written after xochitl's
  start time (from `/proc/<pid>/stat`).
- Not used: the xovi extension `rm-librarian` (`importDocument`,
  `rescanLibrary` over xovi-message-broker) would import live but means
  installing two xovi extensions.

The app tries the web interface when it answers, else writes the files;
chosen by alex ("I want it to work without USB").

An existing EPUB on 3.24 is stored as `.epub` plus a generated `.pdf`,
`.epubindex`, `.pagedata` and `.content` with `fileType: "epub"` and
`documentMetadata.{title,authors}`.

## OPDS servers of the homelab

Both serve OPDS 1.2 Atom only and take HTTP Basic with a login made for
readers; neither accepts an API key on OPDS. Read from the sources (BookOrbit
v3.10.0, streamline-opds v2.0.0), checked as 401 with a Basic challenge from
the tablet.

| | BookOrbit | Streamline OPDS extension |
|---|---|---|
| Root | `https://bookorbit.home.example/api/v1/opds` | `https://streamline.home.example/extensions/opds` (an extension's `/` is mounted at `/extensions/<name>`) |
| Login | OPDS user (name + password) created at `/settings/opds`, needs `opds_access`; works for Keycloak-only accounts | account email + OPDS token created at `/account`, Players & readers |
| Feeds | All, Recent, Random, Libraries, Collections, Smart scopes, Authors, Series; `/catalog` paged 50 with `next` | Authors, Recently added; no paging |
| Search | inline `rel=search` template `/catalog?q={searchTerms}` and `search.opds` | only OpenSearch `search.xml` |
| Books | several acquisition links (EPUB, PDF, KEPUB, MOBI…), titles like "EPUB (text only)"; series as `rel="http://opds-spec.org/sort/series"` titled `Name #2`; summary in `<content type="text">` | one acquisition link (EPUB > AZW3 > MOBI > PDF); others at `/download/<id>/<fmt>` |
| Covers | `?t=<hmac>` links, valid without Basic | `/cover/<id>` |

Facts from the vault that shape the client:

- BookOrbit mounts Streamline's `streamline/books` read-only as a library,
  so both catalogs list largely the same books; BookOrbit adds series,
  libraries, several formats and paging (lab infrastructure notes).
- BookOrbit's `defaultAccess` is off: an account sees books only through a
  Keycloak group (admin or consumer) mapped by the role-sync CronJob. An
  OPDS user inherits its parent account's access, so an empty feed means a
  missing group, not a client bug (lab infrastructure notes).
  ^[inferred]
- KOReader on the tablet was set up to read the Streamline library over OPDS
  ([[skills/remarkable-appload-apps-in-sidebar]]); its stored OPDS login was
  not reused, the tablet pairs its own.

## Gotchas met

- **Mutated objects in a `var` stack do not notify.** Reassigning
  `stack = stack.slice()` leaves `level` (`stack[stack.length-1]`) pointing at
  the same object, so bindings on `level.entries` never re-run and the list
  stayed empty. Levels are replaced (`Object.assign({}, x, changes)`), keyed
  by a sequence number for late answers. Same lesson as
  [[skills/remarkable-appload-minesweeper]].
- **QML method names cannot start with a capital** (`S_join`): the whole
  component fails to load, and `qml` only says "Did not load any objects"
  unless `QT_FORCE_STDERR_LOGGING=1` is set (logs go to journald otherwise).
- **Port registry.** Agenda and Lab both picked 8391; Library moved to 8397.
  Check `apps/*/backend/*.go` before choosing a port.
- `rtk` truncates long single-line SSH output (JSON): use `rtk proxy ssh`.
- Covers are scaled in Go to gray JPEGs at the drawn size under
  `/tmp/library-rm/covers` and loaded by path; a 300x450 cover took about 1 s
  on the tablet, a 38 kB feed well under 1 s.
- Paging mixes server pages and screen pages: the list keeps the loaded
  entries, shows 20 rows, and fetches `next` as soon as the page shown is not
  full.

## Companion lifecycle and offline copy

- Tried and reverted on 2026-12-02: Close calling `AppLoad.terminate()`
  and a companion that exits by itself (socket end, -1, 5 minutes without
  a frontend). At 06:51 the same pattern in another app crashed the tablet:
  the backend exited, AppLoad logged "Failed to send message header", then
  "double free or corruption", xochitl crashed and remarkable-fail
  rebooted. The companion now reads the AppLoad socket and never exits on
  its own (`drain` in `backend/main.go`, tested with a socketpair); Close
  and the bottom-edge swipe only call `close()`. A lingering backend is the
  price: UI restarts need the coordinated reboot.
- No exit path is left in the AppLoad mode: no `/local/quit` (a new
  instance no longer evicts an old one; it retries the taken port every
  10 s), no `log.Fatal`, and `main` ends in `for { time.Sleep(time.Hour) }`
  so the Go runtime never declares a deadlock once the socket reader has
  returned. `tests/alive.sh` (`mise run test:alive`) runs the real binary
  against a closed socket, a missing socket and a taken port; it was still
  alive in all three. Before that fix a taken port made it exit.
- Every feed and search answer is kept in
  `/home/root/.config/library-rm/cache/<hash>.json` (keyed by catalog,
  user and address). A network failure returns that copy marked `offline`;
  a 401, 403 or 404 never does. The title strip shows `synchro 06:40` or
  `hors ligne · 06:40`. Covers moved to `/home/root/.cache/library-rm/covers`
  so they survive reboots; both caches drop files older than 60 days.

## Deploying among other agents

Rules in force since the 05:41 reboot on 2026-12-02 (killing the backends of
open apps made AppLoad write to dead sockets; xochitl crashed and
remarkable-fail rebooted the tablet):

- Never kill a running AppLoad backend. `scripts/deploy.sh` moves the old
  tree to `/home/root/.library.old` (outside AppLoad's directory; the running
  binary survives) and puts the new one in place.
- `rm-restart-ui` refuses (exit 7) while any backend runs, and closed apps
  keep theirs; `rm-restart-ui --wait --reboot` reboots and starts xovi over
  SSH. One agent coordinates those reboots; the new build goes live then.
- Check xovi before deploying:
  `tr '\0' '\n' < /proc/$(pidof xochitl)/environ | grep LD_PRELOAD`.
- Check on the device with [[skills/remarkable-screenshot-and-tap-over-ssh]]:
  plan the route, run taps and screenshots as one batch under the screen
  lock, release it, then read the images.
- An in-app "restart the UI to show the books" button cannot work: the
  app's own backend is running when it is pressed, so the guard refuses.

## State on 2026-12-02

- Checked on the device at 07:12 (after the 07:05 shared restart), one
  batch under the screen lock: Streamline root (Authors, Recently added)
  with `synchro 07:12`; Recently added with real covers and "In library" on
  the three imported books; a book panel with cover and summary;
  Next page dimmed on a one-page feed; Downloads empty after the reboot;
  Close back to the launcher, then home. The backend stays after Close, as
  intended. An imported novel sits in the stock library with its
  cover (web upload, USB plugged).
- Found there and fixed: Streamline overviews carry `&#xA;` once the XML is
  decoded; summaries now go through `html.UnescapeString`. Confirmed on the
  device after the 07:18 reboot: the book's summary shows two clean
  paragraphs.
- Reaching the app: the home strip pages with arrows since 07:18 (before,
  the Tailscale badge hid the last icons). The side menu route works either
  way. Open the ☰ menu (54, 58), then
  "AppLoad" (153, 660); Bibliothèque is at (360, 426) in the launcher, Back
  at (90, 54).
- Not checked: BookOrbit pairing (needs an OPDS user created on the phone);
  importing without the USB cable (10.11.99.1 borrowed on lo, else file
  write shown after the next restart), since SSH over Wi-Fi is refused;
  the offline copy on the device.
- Tests: Go tests (fixtures for both servers, pairing, cover, web upload
  with Content-Length, file write, fallback, wrong file, offline cache,
  AppLoad socket never ends the companion), `tests/alive.sh`, QML tests,
  15 screenshots against a mock catalog.

## Related

- [[skills/remarkable-streamline-admin-client]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-app-ux-preferences]]
- [[entities/remarkable-2-tablet]]
