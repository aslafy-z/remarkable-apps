---
title: "reMarkable 2: Immich photo client with server-side dithering (AppLoad)"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/e-ink
  - topic/immich
sources:
  - "conversation:2026-12-02"
  - "conversation:2026-12-04"
created: 2026-12-02T05:30:00Z
updated: 2026-12-04T01:40:00Z
summary: >-
  Read-only Immich 3.4 client for the rM2 (apps/photos): dithered PNGs rendered at the drawn size, albums, people, search, sleep screen, and albums or people pinned for offline use (plane).
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[skills/remarkable-streamline-admin-client]]"
    type: derived_from
  - target: "[[skills/remarkable-app-ux-preferences]]"
    type: applies
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Immich photo client with server-side dithering

Sources in `apps/photos`, AppLoad id `photos`, for the Immich
server at `photos.home.example` (Immich 3.4.2, Keycloak OIDC). Device: [[entities/remarkable-2-tablet]].

> [!note] Status on 2026-12-02
> Confirmed by alex on the device: paired from the phone, the timeline
> shows his photos from photos.home.example. Every route was also checked
> against the real server from the tablet. Not yet seen: the custom sleep
> screen at the next suspend.

## Architecture

Built from [[skills/remarkable-appload-backend-app]] (protocol, armv7 build,
images on e-ink), [[skills/remarkable-streamline-admin-client]] (localhost
HTTP companion, QR pairing with an API key) and the UX rules of
[[skills/remarkable-app-ux-preferences]] and
[[skills/remarkable-eink-touch-app-ux-rules]].

Same split as [[skills/remarkable-streamline-admin-client]]: a Go companion
started by AppLoad listens on TCP (port **8395**; 8787 was already taken on
the tablet), keeps the API key, serves the phone pairing page, and answers
the frontend on loopback. The AppLoad socket is only watched for
termination.

What is new here is images: QML `Image` elements load
`http://127.0.0.1:8395/img/<kind>/<id>?w=&h=` directly. An `Image` cannot
send headers, so image routes are restricted to loopback only; JSON routes
also require an `X-Photos-Rm` header that a web page cannot send without a
preflight.

## Images for e-ink

- Every image is rendered at the **exact pixel size** the QML draws it
  (grid cell, fitted view, zoom window, full screen), so Qt never rescales
  and never blurs the dithering. The frontend passes its sizes in the URL.
- Sources: Immich `thumbnail` (250 px WebP or JPEG) for cells,
  `preview` (1440 px JPEG) for the viewer, `fullsize` for zoom and the
  sleep screen, falling back to `preview` when the server does not generate
  full-size images. JPEG and lossy WebP decode to YCbCr: the Y plane is the
  luminance, copied without conversion.
- Downscale with a separable box (area) filter with weights precomputed per
  axis; upscale bilinear. Then Floyd-Steinberg, serpentine, integer error in
  sixteenths of a step, to exactly 16 levels (multiples of 17).
- First version (per-pixel float64 with `math.Ceil` and `math.Round` in the
  inner loops) took 2.1 s to fit a 1440 px preview on the Cortex-A7. With
  precomputed weights and integer dithering: **0.6 s** total (decode 170 ms),
  a thumbnail 0.2 s, a 12 MP image to full screen 2.4 s.
- Rendered PNGs are cached on disk (`/home/root/.cache/photos-rm`, 400 MB,
  LRU by mtime); the last three decoded sources stay in memory so panning a
  zoomed photo does not download again. Concurrent requests for one source
  share one download.
- The viewer prefetches the neighbours with hidden `Image` elements, which
  warms the disk cache.

## Immich 3.x API facts

- Read the OpenAPI spec at the server's tag:
  `gh api -H 'Accept: application/vnd.github.raw' 'repos/immich-app/immich/contents/open-api/immich-openapi-specs.json?ref=v3.4.2'`.
- `AlbumResponseDto` has no `assets` any more. Album and person contents
  come from `/timeline/buckets` and `/timeline/bucket` with `albumId` or
  `personId`. The main timeline passes `visibility=timeline` to leave out
  the archive.
- `/timeline/bucket` answers **columnar arrays** (`id[]`, `isImage[]`,
  `fileCreatedAt[]`, `localOffsetHours[]`...).
- `duration` is an **integer in milliseconds** (nullable) in both
  `/timeline/bucket` and `AssetResponseDto`, not the `"0:00:12.000"` string
  of older versions. A Go `[]*string` field made every month fail with
  `cannot unmarshal number into .duration.0 of type string`, seen on the
  tablet at first pairing; the mock had copied the old shape. Check field
  types against the spec, not memory.
- `/api-keys/me` needs no permission and returns the key's `permissions`:
  use it to verify a pasted key and list what is missing. A read-only key
  needs `asset.read`, `asset.view`, `album.read`, `person.read`
  (`user.read` optional, for the name). The pairing page links to
  `<server>/user-settings?isOpen=api-keys`.
- Smart search: `POST /search/smart` with `query`, `page`, `size`;
  `assets.nextPage` is deprecated since 3.2 but still returned.

## Sleep screen, reversibly

`/usr/share/remarkable/suspended.png` is the path named in the `xochitl`
binary. The root partition is ext4, read-write, with about 20 MB free. The
companion copies the original once to `/home/root/.config/photos-rm/`,
writes the dithered photo atomically (temp file in the same directory,
fsync, rename), refuses if less than 4 MB would remain, and Account offers
Restore. ^[inferred] Whether xochitl reads the file at each suspend or
caches it at start was not checked.

## UI

Right-edge rail from [[skills/remarkable-github-client]] and kube: Account
apart at the top; from the bottom up Close, Back, Next, Previous, four
view-dependent slots (empty slots keep their place), then the sections.
Dense grid of six columns (54 cells per page). Swipes: left/up next page or
photo, right/down previous, right at the start goes back, bottom-edge swipe
up closes; zoomed, swipes pan by half a window and a tap recentres.

Pitfall (already in [[skills/remarkable-streamline-admin-client]], hit
again): a QML file named `Keys.qml` collides with the attached type
`Keys` of QtQuick (`Member "visible" not found on type "Keys"`); the
keyboard is `Keyboard.qml`.

## Checked against the real server

After pairing, the new binary ran on the tablet on a spare port with the
real credentials (`PHOTOS_RM_PORT=18396 entry serve`) and every route was
called with BusyBox `wget --header`: months, buckets, details, albums,
people, faces, smart search (108 results), thumbnail 0.5 s, fitted view
1.7 s, zoom 2.2 s including download. This catches decoding errors without
a UI restart.

The redeploy's `rm-restart-ui --wait` at 05:41 still rebooted the tablet:
xochitl failed to write to three other apps' backends while stopping,
exited 1, and `remarkable-fail` rebooted it, leaving xovi unloaded until a
triple press on power. See [[skills/remarkable-app-ux-preferences]].

Deploy rules adopted after it (set by the coordinating session, enforced by
`tools/restart-ui.sh`):

1. `restart-ui.sh` no longer kills backends. Without `--wait` it refuses
   (exit 7, lists the open apps); with `--wait` it waits until every
   AppLoad app is closed.
2. A deploy script never kills a running backend. `scripts/deploy.sh` of
   this app swaps the directory by renames, leaves a running companion on
   its old binary and prints that Photos must be closed.
3. No deploy or restart while xovi is unloaded; check with
   `cat /proc/$(pidof xochitl)/environ | tr '\0' '\n' | grep LD_PRELOAD`.

## Checked on the device, and not

Checked at 06:35 with one batched route under the screen lock
([[skills/remarkable-screenshot-and-tap-over-ssh]]), real library (177
items, 2 albums, 5 people):

- opened from the side menu (AppLoad entry at (153, 660), Immich icon at
  (1020, 426) in the launcher); the strip on the home screen does not
  scroll with a swipe;
- timeline with dithered thumbnails and video lengths, swipe to the next
  month, month index, viewer (screen recording and photos), metadata
  panel, Next across a month boundary, zoom 2x, Back to the right grid
  page, albums list and an album grid, people faces and a person grid,
  AZERTY keyboard typing, smart search results (108+), Account;
- Close returned to the launcher.

Not checked on the device: pan of a zoomed photo, the sleep screen (set
and restore), pairing again (done once by alex), the empty states. The
video length in search results was added after the route; that companion
build waits for the next shared reboot.

Route guards that worked: compare the first screenshot inside the lock to
a reference image (mean absolute difference under 6 on a quarter-size
grey copy) and abort otherwise; after the tap on the icon, check over SSH
that the app's backend process exists before going on.

## Failed tap route (06:18)

A batched route (open Immich from the AppLoad launcher, then rail taps)
went off course from the first tap: the launcher seen in the screenshot
taken before the lock was no longer on screen when the batch ran, so the
tap at the Immich icon opened Streamline Ledger, and later taps opened one of the
user's documents and its pencil menu. Nothing was written (finger
taps, no new page files); only the document's metadata (last opened)
changed. Lesson: inside the lock, take a screenshot first and abort the
batch unless it shows the expected screen; open the app from a known
state. Immich itself was not seen on the device by any agent yet.

## Companion lifecycle and offline copy

- Tried at 06:45 and reverted at 06:54: Close calling `AppLoad.terminate()`
  and a companion that exits on socket EOF, `-1` or five idle minutes. At
  06:51 the same `terminate()` on Close in the Tailscale app made its
  backend exit, AppLoad then failed to write to the dead socket ("Failed to
  send message header", "double free or corruption"), xochitl crashed and
  the tablet rebooted. The Immich build with that change was installed but
  never opened. Now Close only calls `close()`, and the companion reads and
  ignores every AppLoad message, `-1` included, and never exits by itself.
  The other exit paths went too: `log.Fatal` on a busy port (now retried
  forever) and a `/local/quit` route a new instance used to stop the old
  one. `backend/lifetime_test.go` re-runs the test binary as the real
  `main` (switch in `TestMain`) against a SEQPACKET socket that is accepted
  then closed, and checks the process still serves TCP five seconds later;
  an `os.Exit` after EOF makes it fail. Two more cases run the same way:
  a socket path that does not exist (dial gives up after 5 s, the process
  stays) and a TCP port held by another process (retried every 2 s, taken
  once freed). `main` ends with `for { time.Sleep(time.Hour) }`. The only
  `os.Exit`/`log.Fatal` left are in the `probe`, `pair` and `dither`
  commands, never on the path AppLoad starts.
- Every JSON route goes through a wrapper that records the handler's
  answer: a 200 is stored in `~/.config/photos-rm/offline/<sha1 of path and
  query>.json` with its time; a 502 for a network failure or an Immich 5xx
  serves the stored copy with `"offline": true`. A refused key (401/403)
  is never hidden. Every answer carries `"synced"` ("15:04", or
  "2 Jan 15:04" on another day); the header shows "synced HH:MM" or, in
  bold, "offline · HH:MM". Images viewed before come from the PNG cache.
  Unpairing deletes the copies. Unit-tested only; not yet seen on the
  device, and the tablet's Wi-Fi was never cut to try it.

## Offline albums (pinning), 2026-12-04

Built for a flight. The UI is now French. Télécharger in the rail of an
album or a person pins it; Téléchargé (selected) asks before removing,
with Retirer and Annuler in two different rail slots so a double tap
cancels. A Hors ligne section lists the pins with size, state and
progress.

How it is built (`backend/pins.go`, `backend/prefetch.go`):

- **One render key for viewer and prefetch.** `newImagePlan(kind, id, w,
  h, zoom, cx, cy)` gives the source size, layout and cache key; the image
  route and the prefetch both use it, and the UI sends its drawn sizes
  (cell 191, viewer 1204 x 1788, cover 130 on the device) with every pin
  and sync request. A size change re-renders. Without this, the offline
  grid is grey.
- **Pinned store apart from the LRU** (`/home/root/.local/share/photos-rm/pinned`):
  `pins.json`, `img/xx/<sha1 of key>.png` shared between pins,
  `json/<sha1 of path?sorted query>.json` stored answers (months, buckets,
  info per photo, the albums or people list). GC deletes what no pin
  references. Cap 600 MB (budget set by alex on 2026-12-04 for about
  ten apps sharing the 6.5 GB `/home`), and no large write while less
  than 1.5 GB would stay free on `/home`: pinning answers 507 with the
  reason, a running sync stops in state full with the reason, and the
  LRU image cache stops keeping new images.
- **JSON answers are keyed by path plus `url.Values.Encode()`**, so the
  frontend's `b=...&album=...` and the prefetch's query map to one file.
- **Two passes**: details and thumbnails of every photo, then the viewer
  images in grid order. An interrupted or capped pin is still a complete
  grid with a browsable prefix.
- **Yield to the user**: the `paired` wrapper counts requests in flight
  (except the `/local/pins` poll); the worker waits until none for 1 s
  before each download and render, and takes one of the two CPU slots.
- **Only the companion holding the port runs the worker.** Companions
  never exit (AppLoad crash rule), so a reopened app can leave a second
  process waiting for the port; with its own in-memory index it would GC
  the other's new pins. The worker and the index reload start in a
  `sync.Once` after the first successful `net.Listen`. Found by the Fable
  code review, not by a test.
- **Transient failures never delete**: a 4xx on the collection or a list
  that suddenly comes back empty sets an error state and keeps the files;
  GC runs only after a complete listing, with old and new lists both
  referenced while answers are replaced.
- **Offline detection**: a captive portal shows as a 3xx (redirects are
  not followed) or an HTML page (`bad_answer`); both count as offline,
  with 5xx and network errors. After a failure, pinned answers are served
  at once for 30 s; any answer from Immich ends that window. Only a
  `*url.Error` or a deadline marks offline, never `context.Canceled`
  (an aborted QML request) or a decode error. A shared download
  (`sourceCache` flight) runs on `context.WithoutCancel` plus a timeout,
  so the first requester's abort does not fail the others.
- **One bad photo does not block a pin**: 4xx and undecodable photos are
  skipped, and a photo failing three syncs in a row too.
- PNGs are now 4-bit paletted (16 grey entries): 20 to 35 % smaller than
  8-bit grey for dithered photos. Go's decoder returns `*image.Paletted`
  for them (tests convert).
- Debug: `/home/root/.config/photos-rm/simulate-offline` makes every
  Immich call fail as unreachable; ignored when older than 1 h; the
  header shows "hors ligne simulé".

Measured on the tablet against the real server (2026-12-04, slow link):
44 photos in 7 min 44 s (pass 1 77 s, then about 8.6 s per viewer image,
mostly the 1440 px preview download), 12.2 MB. Viewer image 260 to
390 KB, thumbnail about 11 KB: 28 to 40 MB per 100 photos, so the 600 MB
cap holds 1,500 to 2,100 photos. A 20 s
per-step timeout was too short on that link (3 timeouts in 30 photos);
it is 60 s.

### Testing against the real server without the tablet's Wi-Fi

On 2026-12-04 the PC was on a Wi-Fi network away from home and the
tablet only knows the home network (wpa_state SCANNING). What worked:
a read-only HTTP proxy on the PC (`127.0.0.1:18398`, refuses anything but
GET) to `https://photos.home.example`, an SSH reverse tunnel over USB
(`ssh -N -R 18397:127.0.0.1:18398 root@10.11.99.1`), and the new binary
run by hand on the tablet on port 18396 with `PHOTOS_RM_HOME` pointing at
a copy of `credentials.json` whose server is `http://127.0.0.1:18397`.
The key never leaves the tablet except through that tunnel. Pinning into
the real `PHOTOS_RM_PINS` directory, then stopping that process, leaves
the pin for the deployed companion to load at its next start. The test
copy was deleted afterwards.

### Checked on the device (2026-12-04 01:16)

The build went live with a reboot by another session at 00:59. With the
tablet genuinely offline (no Wi-Fi), one batched route under the screen
lock showed: Immich opening straight on Hors ligne ("1 prêt", one
album, 44 éléments, 12 Mo, à jour); the album grid with all 44 thumbnails
and Téléchargé selected; a full photo; its details panel in French;
Agrandir and Veille dimmed; the album list with the unpinned album dimmed
and "pas en cache", the pinned one tagged HORS LIGNE; Fermer back to the
AppLoad launcher. So the prefetch keys (cell 191, viewer 1204 x 1788,
cover 130) match what the device draws.

At 01:27 the budget build (600 MB cap) was live: the Hors ligne header
read "12 Mo sur 600 Mo". It was installed a minute after a reboot and
picked up at the next open of the app: AppLoad reads an app's
`resources.rcc` and starts its backend when the app opens, so files swapped
in after the scan are used without another restart, as long as the
companion is not already running. ^[inferred] From this one observation.

Found on the device: after Actualiser with the simulate flag, the header
still read "hors ligne" instead of "hors ligne simulé", because the flag
is only read with the pins list; `reload()` now refreshes it (installed,
live at the next UI restart). Not seen on the device: tapping Télécharger
and watching a download (needs Immich reachable from the tablet), the
removal prompt, Pause, a re-sync with added or deleted photos. Those are
covered by Go and QML tests and the PC renders.

## Lessons learned (offline pinning, 2026-12-04)

What surprised on the device:

- The tablet had no Wi-Fi at all: the PC was away from home and the
  tablet only knows the home network. Every "test against the real server" plan
  assumed Wi-Fi. The way out was a GET-only proxy on the PC plus an
  `ssh -R` tunnel and a hand-run companion with a credentials copy
  pointed at the tunnel (section above).
- On that slow link, the 1440 px preview download (about 8 s), not the
  0.7 s render, set the prefetch time. A 20 s per-request timeout failed
  three times in 30 photos.
- The prefetch keys matched the device on the first try only because the
  UI sends its drawn sizes with every pin; hard-coding 191 / 1204 x 1788
  would have broken on any layout change.

What failed and why:

- My unattended `rm-restart-ui --wait --reboot` loop was refused by the
  agent permission check. The coordinator's single reboot from another
  session brought the build live instead.
- The first screen lock attempt landed on a blank GitHub window left open
  by another session; per the route rule I aborted and waited rather than
  closing someone else's app. Polling `rm-lock status` lost the lock to
  others for 15 minutes; `rm-lock take --wait` got it at once.
- The simulated-offline header label only refreshed with the pins list, a
  bug only the device route exposed.

What I would do differently:

- Ask for the design review before writing any backend: it moved the
  prefetch to two passes, stopped GC on transient failures and caught the
  captive-portal case, all cheaper before code.
- Run a code review before the first device test: it found the "second
  companion on the same pin store" bug that no test covered.
- Check the tablet's network (`wpa_cli -i wlan0 status`) at the start,
  not when the first real request fails.

Gotchas for the next tablet app:

- A companion that never exits can coexist with a newer one waiting for
  the port: start background workers only once `net.Listen` succeeded.
- Share one function for cache keys between what the UI asks and what a
  prefetch stores, and let the UI send its sizes.
- Treat redirects (3xx with redirects off) and non-JSON pages as offline:
  plane and hotel Wi-Fi portals answer that way.
- Never let a transient failure (network, 4xx on the collection, an empty
  list) delete an offline copy; only the user's removal does.
- Respect the shared budget: check free space on `/home` before large
  writes (1.5 GB floor) and say why on screen when refusing.

## Lab context

The tablet reaches the server over plain Wi-Fi without Tailscale. When the
route sits behind a WAF, a refused request from the tablet shows as a 403
from the edge, not from Immich. ^[inferred] Not observed so far.

## Related

- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[synthesis/remarkable-app-storage-audit]]
- [[skills/remarkable-github-client]] — sibling offline design (pack, availability marks) read before this one
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-streamline-admin-client]]
- [[skills/remarkable-app-ux-preferences]]
- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
