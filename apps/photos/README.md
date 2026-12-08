# Immich for the reMarkable 2

A read-only [Immich](https://immich.app) client that runs on a reMarkable 2
through AppLoad, listed as "Immich" (application id `photos`). Nothing is
deployed beside the Immich server and the server needs no change. The
interface is in French.

## What it does

| Section | Content |
|---|---|
| Timeline | every photo by month, six columns of thumbnails, a month index |
| Albums | owned and shared albums, then each album by month |
| People | named faces first, then each person's photos by month |
| Search | Immich smart search (CLIP), typed on an AZERTY keyboard |
| Viewer | one photo fitted to the screen, zoom up to 4x, metadata (date, camera, exposure, place, people, tags, description) |
| Hors ligne | albums and people kept on the tablet, their size and download progress |
| Account | who the tablet is paired as, unpairing, sleep screen restore |

Every image is rendered by the companion at the exact size the screen draws
it, from Immich's thumbnail, preview or full-size image, then dithered
(Floyd-Steinberg) to the panel's 16 grey levels. Rendered images are 4-bit
paletted PNGs, cached in `/home/root/.cache/photos-rm` (400 MB, least
recently used first).
Videos show as a thumbnail marked VIDEO; they do not play.

The last answer of every list (months, a month's photos, albums, people,
search pages, photo details) is kept in
`/home/root/.config/photos-rm/offline` (the 300 most recent answers within
30 MB). When Immich cannot be reached, the
app shows that copy and the header reads "hors ligne · HH:MM" instead of
"synchro HH:MM"; images already viewed come from the image cache. A
refused key is shown as an error, never hidden by the copy. Unpairing
deletes the copies, the pinned collections and the image cache.

### Offline albums

Télécharger, in the rail of an album or a person, keeps the whole
collection on the tablet for use without a network (a plane): its months
and photo lists, each photo's details, the grid thumbnails and the viewer
images, rendered at the sizes the screen draws them. Téléchargé (the same
button, selected) asks before removing it; the answer is given in the
rail, Retirer and Annuler in different slots, so a double tap cancels.

- Pinned content lives in `/home/root/.local/share/photos-rm/pinned`,
  apart from the 400 MB image cache, and is never trimmed. Images are
  stored once and shared between collections. The total is capped at
  600 MB (`PHOTOS_RM_PIN_CAP_MB`), this app's share of `/home`, which
  about ten tablet apps use. Nothing large is written while less than
  1.5 GB would stay free on `/home`: pinning is refused with the reason
  on screen, a running download stops with "moins de 1,5 Go libres sur la
  tablette", and the image cache stops keeping new images. A collection
  that reaches the cap shows "limite hors ligne de 600 Mo atteinte" and
  keeps a usable prefix (the most recent photos first); removing another
  collection resumes it.
- One background worker downloads one collection at a time, in two
  passes: details and thumbnails of every photo first, so that an
  interrupted download still leaves a complete grid, then the viewer
  images in grid order. Before each image it waits until the user has had
  no request in flight for a second, and it uses one of the two CPU cores
  at most. It keeps running after the window closes, until the tablet
  sleeps; it resumes on wake and after a restart.
- Opening a pinned collection while Immich answers checks it again:
  photos added in Immich are downloaded, photos removed are deleted. A
  collection that suddenly comes back empty, or that Immich no longer
  gives (deleted, unshared), keeps its copy and shows Immich's answer;
  only Retirer deletes it.
- The Hors ligne section lists the collections with their size, state
  and progress, the space used against the cap, and an estimate of the
  time left. Actualiser checks all of them with Immich; Pause stops all
  downloads and Reprendre resumes them.
- Without a network, pinned collections open fully (grid, photo,
  details); the album list dims the others and marks them "pas en
  cache". Zoom and the sleep screen need Immich and are dimmed. When the
  app starts without Immich and something is pinned, it opens on Hors
  ligne. A captive portal (a redirect or an HTML page in place of the
  API) counts as offline, and after a failure pinned collections are
  served at once for 30 s instead of waiting for the network again.

Measured on the tablet against the real server on 2026-12-04, through a
slow public Wi-Fi link: an album of 44 photos took 7 min 44 s (details and
thumbnails 77 s, then about 8.6 s per viewer image, mostly the download of
Immich's 1440 px preview) and uses 12.2 MB. A viewer image is 260 to
390 KB and a thumbnail about 11 KB, so 100 photos take 28 to 40 MB and the
600 MB cap holds roughly 1,500 to 2,100 photos. Rendering alone costs
about 0.9 s per photo on the tablet, so on a fast home network 100 photos
should take two to three minutes (not measured).

To try the offline mode without cutting the Wi-Fi, create
`/home/root/.config/photos-rm/simulate-offline` on the tablet: every call
to Immich then fails as if the network were down and the header reads
"hors ligne simulé". The file is read at each call and ignored once older
than an hour; delete it to go back online.

Close only closes the window. The companion keeps running until the UI
restarts and never exits by itself: when a backend goes away, AppLoad
0.4.2 writes to its dead socket, which crashed the tablet's UI and
rebooted it. A port still held is retried rather than taken from the
other instance, and `backend/lifetime_test.go` runs the real binary
against a socket that closes at once and checks it is still serving five
seconds later.

### Controls

Everything sits in the rail on the right edge: the sections (Chronologie,
Albums, Personnes, Recherche, Hors ligne), four buttons that depend on the
view (Mois, Actualiser, Télécharger in an album or a person; Infos,
Agrandir, Réduire, Veille in the viewer; Actualiser, Pause in Hors ligne),
then Précédent, Suivant, Retour and Fermer, always at the same place.
Compte is apart at the top.

- Swipe left or up: next page, or next photo. Right or down: previous.
  Right on the first page or photo: back.
- In the viewer, a tap shows or hides the metadata. Zoomed in, swipes pan
  by half a screen and a tap centres the view on that point.
- A swipe up from the bottom edge closes the application.

### Sleep screen

Veille in the viewer replaces `/usr/share/remarkable/suspended.png` with the
photo, cropped to fill the screen and dithered. The first time, the original
is copied to `/home/root/.config/photos-rm/suspended.orig.png`; Compte,
"Remettre l'écran de veille d'origine", puts it back. A firmware update also
restores it. The root partition has about 20 MB free; the companion refuses
to write when less than 4 MB would remain.

## Signing in

The tablet never sees a password. It borrows the phone's session:

1. The tablet shows a QR code pointing to a page it serves itself on the
   local network (`http://<tablet>:8395/p/<one-time code>`).
2. The phone opens it. The page links to the API keys page of Immich, where
   the usual sign-in applies, Keycloak single sign-on included.
3. A key created there is pasted into the page. Read-only permissions are
   enough: `asset.read`, `asset.view`, `album.read`, `person.read`, and
   `user.read` to show the user's name. The tablet checks the key, stores it
   and opens the timeline.

The key is stored in `/home/root/.config/photos-rm/credentials.json` (mode
0600) and crosses the local network once, in clear text over HTTP. The
pairing link stops working once used, after ten refused attempts and at
every start. Without a phone on the same network:

```sh
mise run pair < key.txt
```

## How it is built

```
ui/        QML frontend, loaded by AppLoad inside the tablet's UI
backend/   companion (Go, static armv7 binary), started by AppLoad
tests/     mock Immich server, screenshot harness, QML tests
scripts/   build, deploy, screenshots
```

The frontend only talks to the companion on `127.0.0.1:8395`. JSON routes
answer the loopback interface only and require a header a web page cannot
send; image routes (`/img/...`, loaded by QML `Image` elements) answer the
loopback interface only. The pairing page is the only thing other devices
can reach. The companion follows no redirect, so the key is only sent to
the paired host.

Rendering times measured on the tablet: a 1440 px preview fitted and
dithered in 0.6 s, a 250 px thumbnail in 0.2 s, a 12 MP image cropped to the
full screen in 2.4 s.

## Commands

```sh
mise run test      # companion and QML tests
mise run shots     # render every screen on the PC into build/shots,
                   # including pinning an album and the offline screens
mise run build     # build/photos
RM_RESTART=1 mise run deploy
mise run probe     # can the tablet reach Immich?
mise run logs
```

`deploy` copies the application over SSH (`RM_HOST`, default
`root@10.11.99.1`) and writes `IMMICH_URL` (default
`https://photos.home.example`) as the address offered on the pairing page.
`RM_RESTART=1` restarts the tablet UI through
`tools/rm-restart-ui --wait`, which waits until every
AppLoad application is closed. Deploying never stops a running companion:
AppLoad writing to a dead backend socket crashes the UI and reboots the
tablet. Close Photos on the tablet before deploying.

## Requirements

On the PC: Go, Qt 6 (`qmake6`, `rcc`, `qml`), `rsvg-convert`, Python 3 with
Pillow for the mock server. On the tablet: xovi with AppLoad, and Wi-Fi.

The launcher icon is the Immich logo (`design/immich-logo.svg` of
immich-app/immich v3.4.2, AGPL-3.0 repository) inside the frame the other
tablet apps use.
