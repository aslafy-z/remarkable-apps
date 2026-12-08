# Bibliothèque for the reMarkable 2

An AppLoad app that shows the books of the homelab's Streamline
(`streamline.home.example`) on the tablet and puts EPUB and PDF files straight
into the stock library. It reads Streamline over OPDS, so another OPDS 1.x
(Atom) or 2.0 (JSON) catalog with a user name and a password can replace it
(`presets` in `/home/root/.config/library-rm/config.json`). Everything runs
on the tablet: nothing is deployed beside the catalog.

## What it does

| Screen | Content | Actions |
|---|---|---|
| Screen | Content | Actions |
|---|---|---|
| All books | every book of the catalog as twenty dense rows: cover thumbnail, authors, series, files offered, "In library" once imported | sort (newest, author, title), search, open a book |
| Authors | one row per author with the number of books | show that author's books |
| Book | cover, authors, series, publication date, publisher, language, subjects, files, summary | Get EPUB, Get PDF, More by the author |
| Downloads | the last 30 downloads with their progress and outcome | |
| Account | a QR code for the phone, the login in use | forget it |

The app never shows the catalog's OPDS menus. The companion walks every feed
reachable from the catalog's root (at most 150, the "recently added" feed
first, so "Newest" is the server's order) and returns each book once
(`/local/books`). Sorting, the author filter and the search run on the
tablet, so they are instant and work offline; the search matches title,
authors and series, ignoring case and accents, and filters as letters are
typed. MOBI, AZW3, CBZ and audio files are listed but not offered: xochitl
opens EPUB and PDF only.

Controls sit in the bottom-right corner, next to the rail, for the right
thumb: Sort and Search, then Back, Previous and Next (or Up and Down in a
long summary), then Refresh at the bottom of the rail. Back closes the open
book, then leaves the author list, then clears the search, then the author
filter. Swipes: left or up turns to the next page, right or down to the
previous one, right on the first page does what Back does, right on a book
closes it, and a swipe up that starts on the bottom edge of the screen
closes the app.

## Signing in

OPDS servers take HTTP Basic with a login made for readers, so the tablet
never sees the account password and nothing is typed on the tablet:

1. Tap **Account** (it opens by itself on the first launch). The tablet shows a QR code that points to a page it
   serves on the local network (`http://<tablet>:8397/p/<one-time code>`).
2. On the phone, create the OPDS login on Streamline (the page links to
   it): account page (`/account`), Players & readers, OPDS, create a token.
   The user name is the account's email address.
3. Type it on the phone page. The tablet reads the catalog with it, stores it
   in `/home/root/.config/library-rm/catalogs.json` (mode 0600) and opens the
   books.

The login crosses the local network once, in clear text over HTTP. The
pairing link changes at every start of the companion and after ten refused
attempts. Revoke the tablet by deleting its OPDS login on the server.

## Getting a book into the library

The companion downloads the file into
`/home/root/.local/share/library-rm/inbox/<title>.epub` and checks that it is
an EPUB or a PDF (not a login page). Then:

1. **USB web interface**, when it answers (Settings, Storage, USB web
   interface on, and the USB cable plugged in: xochitl serves it on
   10.11.99.1 only). The file is posted to `http://10.11.99.1/upload`;
   xochitl imports it at once and converts EPUBs itself. The download is
   marked done once the new `<uuid>.metadata` appears.
2. **Otherwise, written into xochitl's folder**:
   `/home/root/.local/share/remarkable/xochitl/<uuid>.epub|.pdf`,
   `<uuid>.content`, then `<uuid>.metadata`. xochitl reads its folder only
   when it starts, so the book shows after the next UI restart. The app
   offers **Show in library (N)** at the bottom right; two taps run the
   restart guard (`restart-ui.sh` from `tools`, shipped in
   the app: lock, xovi check, 200 s since the last start, AppLoad backends
   stopped first). It closes the app.

xochitl's own document importer cannot be reached from an AppLoad app: the
app looks for `documentImporter` and logs `missing` on firmware 3.24. Remove
a book from the stock library like any other document.

## How it is built

```
ui/         QML frontend, loaded by AppLoad inside the tablet's UI
  Main.qml    state, list, pairing screen, downloads, import hand-off
  Rail.qml    right rail: catalogs, downloads, add a catalog, refresh
  Detail.qml  book panel under the list
backend/    companion service (Go, static armv7 binary), started by AppLoad
  opds.go     OPDS 1.x and 2.0 parsing, OpenSearch templates
  fetch.go    HTTP with the catalog's login, kept on the catalog's origin
  covers.go   covers scaled to gray JPEGs under /tmp/library-rm/covers
  jobs.go     downloads, hand-off to xochitl, history of imported books
  xochitl.go  web upload, writing a document, pending books, UI restart
  server.go   local API on 127.0.0.1:8397 and the pairing page
tests/      mock catalog (Python), screenshot harness, QML tests
scripts/    build, deploy, screenshots
```

The frontend only talks to the companion on `127.0.0.1:8397`. Its local
endpoints answer the loopback interface only and require a header a web page
cannot send; the pairing page is the only route other devices reach. The
companion never sends a catalog's login to another host, redirects included.

## Commands

```sh
mise run test     # Go tests and QML tests
mise run shots    # render every screen on the PC into build/shots
mise run build    # build/library
RM_RESTART=1 mise run deploy   # install, then restart the tablet UI
CATALOG=streamline-home-example-extensions-opds mise run probe   # read a feed over SSH
mise run logs
```

`deploy` copies the application over SSH (`RM_HOST`, default
`root@10.11.99.1`). AppLoad lists a new or updated app only after the UI
restarts; `RM_RESTART=1` does it through `tools/rm-restart-ui`,
which closes the open app.

The companion's journal lines start with `[library-rm]`. On the first launch
the app logs whether `documentImporter` is visible and whether the USB web
interface answers.

## Requirements

On the PC: Go, Qt 6 (`qmake6`, `rcc`, `qml`, `qmltestrunner`),
`rsvg-convert`, Python 3. On the tablet: xovi with AppLoad, and Wi-Fi.
