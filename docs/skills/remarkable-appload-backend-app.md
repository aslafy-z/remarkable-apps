---
title: "reMarkable 2: AppLoad app with a Go backend (Hacker News reader)"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/workflow
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T01:34:20Z
updated: 2026-12-04T02:40:00Z
summary: >-
  AppLoad backend protocol (SEQPACKET, two records per message, 180 kB cap), startup race, Go armv7 backend, paged e-ink reader with images and collapsible threads, the Reload zombie-window bug, tests without the tablet.
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-apps-in-sidebar]]"
    type: related_to
---

# reMarkable 2: AppLoad app with a Go backend

An AppLoad application can ship an executable next to its QML. The QML runs
inside the stock UI and the executable does what QML cannot do comfortably:
network requests in parallel, HTML parsing, text extraction. This page holds
what was learned building a Hacker News reader that way. The frontend-only
case is covered in [[skills/remarkable-appload-qml-app]]; the device is
described in [[entities/remarkable-2-tablet]].

Worked example: `apps/hackernews/`. QML frontend (story list and
paged reader) plus a static Go backend that calls the Hacker News APIs,
downloads linked pages and reduces them to plain text.

> [!note] Status on the device
> Deployed and launched on the tablet on 2026-12-02. The log confirmed the
> protocol end to end: backend started by AppLoad, `ready` answered to type
> `-2`, first request sent on `ready`, answer delivered, and the backend left
> idle (12 MB resident) after the window closed. Image rendering and
> collapsible threads were deployed afterwards and are confirmed by local
> tests and on-device timings only, not yet by a look at the screen.

## Which AppLoad version to read

The tablet runs `appload.so` dated 2026-03-21, which matches the upstream
release `v0.4.2` (2026-03-20). ^[inferred] Read the sources at that tag, not
`master`: `gh api 'repos/asivery/rm-appload/contents/<path>?ref=v0.4.2'`.
The files that matter are `src/management.cpp` (socket and message loop),
`src/library.cpp` (manifest, backend start), `resources/qml/window.qml`
(how the app is hosted) and `backends/appload-clients/rust-backend/src/lib.rs`
(reference client).

## Backend protocol

Set `"loadsBackend": true` in `manifest.json` and ship the executable as
`backend/entry`.

- AppLoad starts `backend/entry` with one argument: the path of a Unix socket,
  `/tmp/<app id>.sock`. The working directory is the application directory.
  `LD_PRELOAD` is removed from the environment. Standard output and error are
  forwarded to the log of the UI (`journalctl -u xochitl`).
- The socket is `AF_UNIX`, **`SOCK_SEQPACKET`**. The backend connects to it.
- A message is **two records**: an 8-byte header (`int32` type, `int32` body
  length, native little-endian), then the UTF-8 body.
- AppLoad always sends the body record, even when it is empty. A backend sends
  the body only when it is not empty (this is what the Rust client does).
- Negative types are reserved: `-1` terminate, `-2` a frontend endpoint
  appeared, `-3` a frontend endpoint went away. The body of `-2` and `-3` is
  the number of endpoints. Positive types belong to the app.
- Frontend side: `import net.asivery.AppLoad 1.0`, then
  `AppLoad { applicationID: "<id>"; onMessageReceived: (type, contents) => {} }`
  and `sendMessage(type, string)`. `terminate()` kills the backend.

### Record size cap

AppLoad reads a body with one `read()`, so a body must fit in one record. The
kernel refuses a record larger than the socket send buffer: `wmem_default` is
180224 bytes on the tablet. The protocol constant of 10 MiB is not reachable.
Large payloads are sent as several messages. The reader app sends documents
in slices of about 24 kB of text, with `seq` and `last` fields.

### Startup race

On first launch AppLoad starts the listening thread, starts the process, then
loads the QML. A message sent by the QML before the backend has connected is
dropped (`No active socket`). When the backend connects, or when an endpoint
registers, AppLoad sends type `-2` to the backend.

Pattern that avoids the race:

1. The frontend sends nothing at start.
2. The backend answers every `-2` with a `ready` event.
3. The frontend sends its first request on `ready`.
4. A 2 second watchdog in the frontend re-sends the first request for as long
   as no message at all came from the backend.

### Backend lifetime

Closing the window does not stop the backend. It stays connected and gets
`-3`. The next launch reuses it and sends `-2` again. A long press on the
window bar's X calls `terminate()`.

The README suggests calling `terminate()` from `unloading()`. The reader app
does not: when the backend goes away, AppLoad unloads the frontends from its
socket thread, not from the UI thread, and leaving the backend idle avoids
that path. ^[inferred] The cost is one idle process.

`broadcastMessageToControllers` also runs on the socket thread. QML queues
the signal to the UI thread, so handlers run on the UI thread. ^[inferred]

### One request at a time

Each request carries a number that the backend echoes. The frontend ignores
answers whose number is not the latest, and the backend cancels the request
in flight when a new one arrives (`context.WithCancel`). This removes every
ordering problem when the reader taps faster than the network answers.

## Do not use AppLoad's Reload with the sidebar patch

Observed on the device: after tapping **Reload** in the AppLoad launcher, a
tap on an application opened a small empty window titled
`<AppLoad Window>` whose X did nothing, left on top of the stock UI. The log
line is `appload.qml:64: Error: Cannot assign [undefined] to QString`.

Cause, from `src/AppLibrary.h`: the getter of `AppLoadLibrary.applications`
calls `loadList()` on every read, which deletes every `AppLoadApplication`
it handed out before and creates new ones. With two readers of the same
library (the launcher grid and the Repeater added by
[[skills/remarkable-appload-apps-in-sidebar]]), `applicationsChanged` makes
both bindings read again, and the first reader is left holding deleted
objects. `launchWindow` then gets a `modelData` whose properties are all
`undefined`: it creates the window, throws on `win.appName = modelData.name`,
and never reaches `win.closed.connect(...)`, so nothing can destroy the
window. ^[inferred]

- Only `systemctl restart xochitl` removes such a window.
- Deploy scripts should restart the UI instead of asking for a Reload. The
  restart also kills the backend, which is a child of the UI process.
- A fix on the patch side would be a separate `AppLoadLibrary` instance for
  the sidebar, refreshed from the launcher's `applicationsChanged`. Not done.
  ^[inferred]

## Go backend for armv7

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
  go build -trimpath -ldflags='-s -w' -o backend/entry .
```

- No cross-compiler is needed. The binary is static, 8 MB with an HTML
  parser and a readability library.
- `SOCK_SEQPACKET` in Go: use raw `syscall.Socket`, `Connect`, `Read` and
  `Sendto` on a blocking descriptor. `net.Dial("unixpacket", ...)` reports a
  zero-length record as `io.EOF`, which breaks on AppLoad's empty bodies.
  ^[inferred]
- Send with `MSG_NOSIGNAL`.
- Retry `connect` for a few seconds on `ENOENT` and `ECONNREFUSED`: the
  socket is bound by another thread while the process starts.
- The pure Go resolver and the CA bundle at
  `/etc/ssl/certs/ca-certificates.crt` work on the tablet: HTTPS requests to
  the Hacker News APIs succeeded there. Without Wi-Fi the DNS lookup fails,
  which the app reports as "No network".
- Give the binary a `cli` mode that runs one request and prints text. It
  tests the same code from a PC terminal and, later, over SSH on the tablet
  without the UI.

Fetching pages chosen by strangers from a device on the home network: refuse
loopback, private and link-local addresses in the dialer's `Control` hook,
which sees the resolved IP. Keep a switch for tests that use a local server.

## Text extraction

- `codeberg.org/readeck/go-readability/v2` is the maintained successor of
  `go-shiori/go-readability`. `Parser.ParseDocument` works on a clone and
  returns an `Article` whose `Node` is the cleaned HTML tree.
- Decode the charset yourself (`golang.org/x/net/html/charset.NewReader`
  with the `Content-Type`), parse with `html.Parse`, then hand the tree to
  readability.
- When readability returns less than about 250 bytes, use the whole `<body>`
  minus `nav`, `footer`, `aside`, scripts and forms.
- Flatten the tree to typed blocks (`p`, `h`, `pre`, `li`, plus a depth for
  quotes, nested lists and comment replies). The frontend renders blocks with
  `Text.PlainText`, so nothing from the page is interpreted.
- Hacker News: Firebase gives lists and items. The Algolia endpoint
  `hn.algolia.com/api/v1/items/<id>` returns a whole comment tree in one
  request, but not in Hacker News order: reorder the top level with the
  story's `kids`. Algolia lags on very recent stories, so keep a Firebase
  fallback.

## Where the time goes on the device

Measured on the tablet with the backend's `cli` mode:

| Operation | Time |
|---|---|
| 30 stories (31 HTTPS requests, 8 in parallel) | 1.6 s |
| Article fetch and text extraction | 1.8 s |
| 510-comment thread through Algolia | 2.0 s |
| Decode, scale and encode a 2860 x 1812 PNG | 3.0 s |
| Same for a 1720 x 968 JPEG | 1.0 s |

The backend was never the slow part of a long discussion. The frontend was:
a thread of 400 comments is more than a thousand `Text` items, and appending
them all inside the message handler froze the screen until the last one was
laid out. Queue the blocks and lay them out 30 at a time from a 20 ms
`Timer`: the first page shows at once.

## Images on e-ink

- The UI's Qt only has the gif, ico, jpeg and svg image plugins (PNG is
  built in). WebP needs converting, so the backend does all the work:
  download, decode (`image/*`, `golang.org/x/image/webp`), scale to the text
  column, convert to 8-bit gray, write a JPEG under `/tmp`, send the path.
- Reserve the final box before the image exists. The backend waits up to
  2.5 s for downloads, reads the size with `image.DecodeConfig`, and sends
  the box size with the text. A late image is fitted into its box, so the
  text never moves and page numbers stay valid.
- Scaling: `draw.BiLinear` from `golang.org/x/image` took 5 s for a 5 MP
  image on the Cortex-A7. Halving with `draw.ApproxBiLinear` (an exact 2x2
  average) until less than a factor of two remains, then one last step, took
  3 s with the same visual quality.
- Give image rendering its own time budget, separate from the request
  timeout, and still cancel it when a new request arrives.
- In QML, set `Image.source` only for blocks within a page of the current
  one and use `cache: false`: 24 decoded images would not fit comfortably in
  the UI process. Never reuse a file name, the image cache is keyed by path.
- An image block that would straddle a page boundary gets top padding equal
  to what is left of the page. The padding is a function of the block's own
  `y`, which a `Column` sets from the blocks above, so there is no binding
  loop.

## Collapsible comment threads

The backend flattens the tree: a header block per comment with its depth and
reply count, then its text blocks. Collapsing is one pass over the model
with a stack of collapsed depths: a comment header pops every depth greater
than or equal to its own, the size of the stack is the block's `hide` count,
and a collapsed header pushes its depth. `visible: hide === 0` is enough,
because a `Column` skips invisible children. Recomputing from scratch on
each tap keeps nested collapsed threads correct.

The whole comment is the tap target, header and text. The first version
only reacted on the header line and the user asked for the text too: on a
finished comment the finger is on the text, not on a 52 px header. In the
discussion view pages are then turned with the Previous and Next buttons; in
an article a tap on the text still turns the page.

After a toggle, show the page of the comment's header. A comment that runs
over two pages, collapsed from its second page, leaves the next comment
starting on the first one, and the reader would land in the middle of it.
The header's `y` does not change when its own thread collapses, so the page
can be computed at once, without waiting for the layout.

## One-handed use: gestures, not button placement

The user asked for buttons close enough for one hand "without distorting
the interface", and, asked which hand, answered "do what other apps do".
Reading apps (the stock reader, KOReader, Kindle) do not move buttons: the
whole page is the control and the bar is for rare actions.

- Swipe left or up anywhere on the content for the next page, right or down
  for the previous one, in the list and in the reader. Swiping right on the
  first page of the reader returns to the list.
- Buttons go where the thumb of the holding hand is. The user holds the
  tablet with the right hand and asked for Back on the right: the reader's
  bottom bar ends with `Comments`, `Previous`, `Next`, `Back` in the right
  corner, the page number moves to the left, and the top bar only shows the
  title. A first attempt that centred Previous and Next was still too far.
  Before that they sat at the two ends of the bar, 12 cm apart.
- A swipe that starts on a tappable item must not trigger it.
  `MouseArea.clicked` fires whenever press and release are both inside the
  area, however far the finger went in between. `TapArea.qml` is a
  `MouseArea` that records the press position and, on release, emits
  `tapped` under 70 px of travel (about 8 mm) or `swiped(direction)` above.
  A `MouseArea` keeps receiving moves and the release after the finger
  leaves it, so each area can detect the swipe on its own.
- The stock gestures of the patched AppLoad window (four-finger tap, swipe
  from the top edge, see [[skills/remarkable-appload-apps-in-sidebar]])
  keep working over the app: they use passive pointer handlers. The log
  showed the top swipe firing inside the app.
- Closing gesture, asked by the user: swipe from the very bottom upwards.
  A `PointHandler` with `target: null` on the root item watches every touch
  through a passive grab, above the buttons and the swipe areas. A press in
  the bottom bar (110 px) released 250 px higher emits `close()`; the same
  movement started in the content is a page turn.
- Test swipes with `mousePress`, two `mouseMove` and `mouseRelease`.

## Sharing to a phone with a QR code

Asked by the user: "a share via qrcode option, that shares the article + hn
link or hn link with title". A Share button in the reader opens a screen
with the story title, one QR code and its address in clear, and two buttons
that choose what the code holds: the article's address or the Hacker News
page (`https://news.ycombinator.com/item?id=<id>`), the only choice for a
post without a link. One address per code, because a phone opens a URL code
directly and only offers to copy a text code. The code is drawn with the
vendored `qrcode.js` and the run-merging `Repeater` described in
[[skills/remarkable-appload-qml-app]]; `zbarimg` decodes the offscreen
screenshot as a check. Checked on the device on 2026-12-02 with `rm-screenshot` and
`rm-tap`: both codes decode from the tablet's own frame, and the swipe up
from the bottom bar closes the app.

SSH to the tablet over Wi-Fi: the tablet answers pings on its Wi-Fi address
but refuses port 22 there; SSH only listens on the USB interface. The
stock `rm-ssh-over-wlan on|off` enables it on every Wi-Fi network (marker
file plus `dropbear-wlan.socket`); there is no firewall on the tablet, so
limiting it to one network would need a custom service keyed on the SSID.
The user chose a list of networks: see [[skills/remarkable-ssh-over-wifi-listed-networks]].

## Reader mode: read what a browser would show

Reported by the user on a real article (a Wireshark walkthrough on
xetera.dev): 36 pages of packet fields glued together ("Type: 1Code:
Session Data"). Three causes, all about markup that only makes sense with
its style sheet:

- **Collapsed `<details>`**: 148 of them, closed in a browser, all unfolded
  by the extraction. Keep only the `<summary>` of a `<details>` without the
  `open` attribute, followed by " […]".
- **Hidden elements**: table rows with `class="hidden"`. Drop elements with
  the `hidden` attribute, `aria-hidden="true"`, an inline `display:none` or
  the class `hidden`. Do it on the parsed page **before** the readability
  pass, which strips the class attributes.
- **Stacked spans**: `<div class="flex flex-col"><span>..</span><span>..`
  is one line per span on screen and one glued string as inline text. A
  `<div>` whose children are only spans, two or more, is read with a line
  break between them.

The article went from 35 kB to 13 kB of text, and from 36 pages to 11 on
the tablet (checked there with `rm-screenshot`). Table rows are a block kind
of their own, monospace and without blank lines between rows. When the user
points at a badly rendered page, fetch that page and read its HTML around
the bad passage before changing the extractor.

## Paged reader on e-ink

- No `Flickable`: a clipped `Item` holds a `Column` whose `y` is
  `-page * pageHeight`. Nothing scrolls and no bounds logic interferes.
- Line grid: every `Text` uses `lineHeightMode: Text.FixedHeight`, block
  heights and gaps are multiples of the line height, and the page height is
  rounded down to a whole number of lines. A page turn never cuts a line.
- Tap zones on the text: left third goes back, the rest goes forward.
- `supportsScaling: true` with every size multiplied by `width / 1404`.
  With `supportsScaling: false` AppLoad lays the app out at 1620 x 2160 (the
  Paper Pro size) and scales it down, which blurs text on the rM2.
- `pragma ComponentBehavior: Bound` silences `qmllint` about ids used inside
  delegates and works on Qt 6.5 and later.

## Testing without the tablet

These tests do not replace a look at the device: see [[skills/remarkable-screenshot-and-tap-over-ssh]].

- Go: `syscall.Socketpair(AF_UNIX, SOCK_SEQPACKET)` plays AppLoad, sending
  header and body as two records exactly like `management.cpp`. An
  `httptest` server plays Firebase, Algolia and a web page.
- QML: a mock module in `tests/mock/net/asivery/AppLoad/` (`qmldir` plus an
  `AppLoad.qml` that records `sendMessage` calls) lets `qmltestrunner` load
  the real `main.qml`. The test emits `messageReceived` to play the backend.

  ```sh
  QT_QPA_PLATFORM=offscreen /usr/lib/qt6/bin/qmltestrunner \
    -import tests/mock -input tests
  ```

- `grabImage(item).save(path)` in a test gives screenshots at 1404 x 1872 to
  check the layout by eye.
- Gotcha: a `Column` positions its children on the next polish. A
  `mouseClick` sent right after the model changed hits rows that are all
  still at `y = 0`. Wait with `tryVerify(() => row.y > 0)`. This is a test
  artefact, not a bug of the app.
- On this PC `/usr/bin/rcc` and `/usr/bin/qmllint` are Qt 5. The Qt 6 tools
  are `/usr/lib/qt6/rcc` and `/usr/lib/qt6/bin/{qmllint,qmltestrunner}`;
  `qmake6 -query QT_INSTALL_LIBEXECS` and `QT_INSTALL_BINS` give the paths.

## Deploying an app that has a backend

- Upload to a staging directory outside `exthome/appload/`, then `mv` it in
  place. Writing over the binary of a running backend fails with "Text file
  busy". ^[inferred]
- Stop the old backend by matching `/proc/<pid>/exe`, not by name: every
  AppLoad backend is called `entry`.
- `tar | ssh tar` avoids depending on `scp` behaviour; pass
  `--owner=0 --group=0`.
- After an update, restart the UI (`systemctl restart xochitl`). AppLoad
  then scans its applications again and draws a new random resource root,
  so no stale QML is served. Reload in the launcher also rescans, but see
  the zombie-window section above.

## Check on the device

After deploying, open the app on the tablet and read it back with
`tools/rm-screenshot` and `rm-tap`, view by view, before
calling it done. Procedure: [[skills/remarkable-screenshot-and-tap-over-ssh]].

## How the session went

- The request was "build it, do not test on the tablet, reading the tablet
  over USB is fine". Read-only SSH was used to learn the AppLoad build date,
  Qt version, fonts, `wmem_default`, DNS and CA files before writing code.
- Reading the upstream sources at the installed tag replaced on-device trial
  and error: the record cap, the startup race and the thread behaviour are
  not in the README.
- The tablet had no Wi-Fi carrier at first. Running the backend's `cli`
  mode over SSH separated "no network" from "protocol broken" before anyone
  touched the screen.
- A background `journalctl -f` over SSH, ended by a `grep` for the app's
  QML path, gave the launch log without asking the user to report anything.
- A photo from the user settled what no log could: the leftover window on
  the home screen.
- User feedback after the first launch: comments felt slow to load,
  threads should collapse like on Reddit, and articles should show images.

## Related

- [[skills/remarkable-homelab-diagnostics-and-briefing]] — Kube and Lab: rule-based cause lines and a shared, hashed, budgeted Haiku briefing
- [[concepts/remarkable-app-ux-guidelines]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-apps-in-sidebar]]
- [[entities/remarkable-2-tablet]]
- mise tasks (`mise.toml`) drive test, build and deploy
- [[synthesis/remarkable-appload-pipeline-x-agent-verification]] — synthesis
- [[synthesis/remarkable-hardware-constraints-x-appload-ux]] — hardware physics → UX conventions synthesis
- [[skills/remarkable-ui-restart-rule]] — restarts, reboots and backend liveness
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — device checks with the screen lock
- [[skills/remarkable-app-ux-preferences]] and [[skills/remarkable-eink-touch-app-ux-rules]] — the rail, swipes and closing rules the app follows since 2026-12-04
- [[synthesis/remarkable-app-storage-audit]] — the app's 300 MB budget row
- [[skills/remarkable-kube-appload-app]] — `Rail.qml` reused for the right rail
- [[skills/remarkable-github-client]] — `prune.go` reused for the card cache, and the parallel offline work

## Addendum 2026-12-02: Alertmanager in the Kube app

Added to `apps/kube` (k9s-like app) as an Alerts view; worked
for the homelab's VictoriaMetrics stack.

- **No extra credentials**: Alertmanager and vmalert are read through the
  API server service proxy with the kubeconfig already on the tablet,
  `/api/v1/namespaces/<ns>/services/http:<svc>:<port>/proxy/api/v2/alerts`
  (and `/api/v2/silences`; vmalert `/api/v1/alerts`). Works on the headless
  `vmalertmanager-*` service too. The backend finds the services by name
  and port once per context and forgets them when a read fails.
- **Pending alerts are not in Alertmanager**: only the rule evaluator
  (vmalert, Prometheus) has them. Take firing, silenced and inhibited from
  Alertmanager, and only `state == "pending"` from vmalert, or firing
  alerts appear twice.
- **The `pod` label can name the exporter**: kube-state-metrics alerts
  about jobs or deployments (KubeJobFailed) carry the kube-state-metrics
  pod in `pod`. Drill-down skips `pod` when `job` contains
  `kube-state-metrics` and the pod name starts with `service + "-"`, and
  offers `job_name`, `deployment`, `statefulset`, `daemonset`, `node`,
  `namespace` instead. ^[inferred] For other exporters the pod is kept.
- **Back from a drilled object returns to the alert**: the drill-down trail
  gets a frame marked `alert`; Back of the object view pops it to the
  Alerts view, whose open alert and page survive because the view is only
  hidden, not destroyed.
- **Variable-height paging**: group headers and alert rows have two fixed
  heights; the QML cuts pages by summing them, never leaves a header alone
  at the bottom, and repeats the group header at the top of a page that
  continues a group.
- **Home count**: alerts without a severity (Watchdog, InfoInhibitor) are
  listed but not counted as firing.
- **`rm-restart-ui --wait` is broken on the tablet**: BusyBox `flock` has
  no `-w`, so `--wait` exits 3 at once ("Another UI restart held the lock
  for 15 min"). Call it without `--wait` and retry on exit 3 or 4.
  Fixed later on 2026-12-02: `restart-ui.sh` now polls `flock -n` every
  5 s for up to 15 min, so `--wait` works again.
- Check from the laptop: `mise run probe:alerts` (backend `cli alerts`
  over SSH). On 2026-12-02 it listed 21 firing, 1 pending and 13 silenced
  or inhibited alerts from the tablet.
- **Checked on the device (06:21, one batched route with `rm-tap` and
  `rm-screenshot`, see [[skills/remarkable-screenshot-and-tap-over-ssh]])**:
  home banner and rail count, Alerts list page 1 and a swipe to page 2,
  an alert page (facts, description, labels, Pod and Namespace targets),
  drill to the namespace overview, Back to the same alert, Back to the
  list, Silences (empty state), Close. Found on real data and fixed: rows
  of one group looked identical (13 CephPGImbalance on the same exporter
  pod), so each row now shows the labels that differ within its group
  (`ceph_daemon=osd.22`); groups where every alert is silenced or
  inhibited now come after the live ones of the same severity; the empty
  silences page said "Page 0 / 1"; the home page said "silenced" for
  inhibited alerts. The last two are installed but wait for a UI restart
  to be served; not re-checked on the device. Not checked on the device:
  a pod or node target, and a non-empty silence list (none exists).
- **Killing the backend of a closed app was harmless (once)**: around
  06:23 on 2026-12-02, `scripts/deploy.sh` killed the Kube backend while
  the Kube app was closed (backend idle after Close, as AppLoad leaves it);
  xochitl did not crash and xovi stayed loaded. The 05:41 crash may have
  involved apps that were open. One observation, not a rule. ^[inferred]

## Rule since 2026-12-02 06:51: a backend never ends

An earlier rule here said Close should call `AppLoad.terminate()`, and a
later addendum made the Kube backend exit after 10 minutes without a
window. Both are withdrawn. At 06:51 Close in the Tailscale app called
`terminate()`; its backend exited, AppLoad logged "Failed to send message
header", then "double free or corruption", xochitl crashed and the tablet
rebooted.

- Close calls plain `close()` only, never `terminate()`.
- The backend never exits on its own: it ignores the terminate message
  (`-1`), keeps running after socket EOF or a read error (Kube sleeps in a
  loop, since an empty `select {}` makes the Go runtime report a
  deadlock), and has no idle exit.
- An idle backend therefore stays until a UI restart or a reboot; UI
  restarts go through `rm-restart-ui --reboot` when backends run
  ([[skills/remarkable-screenshot-and-tap-over-ssh]]).
- Lab's terminate-on-close ([[skills/remarkable-lab-homelab-ops]]) ran
  once without a crash; the Tailscale crash shows it is not safe.

## Addendum 2026-12-02: offline copy (Kube)

- **Offline copy**: the last good summary, each list (per context,
  namespace, kind and selectors) and the alerts are kept as JSON in
  `~/.config/kube-appload/cache/` (written to a temp file, then renamed).
  Only a failure to reach the cluster (`describeError` code `network`)
  falls back to them; an answer of the cluster (403, 404) is shown as an
  error, never hidden by the copy. Headers say `synced HH:MM:SS` or, in
  bold, `offline · synced HH:MM` (with the date when not today). Tests cut
  the cluster off by rewriting the kubeconfig server to `127.0.0.1:1`.

## 06:51 crash: Close with terminate() is reverted (2026-12-02)

At 06:51:19 a tap on the Tailscale app's Close (`terminate()` then
`close()`) crashed xochitl and rebooted the tablet. Log of the previous
boot: `[tailscale-rm] exiting: terminated by appload`, then
`[AppLoad]: Failed to send message header to ID:tailscale`,
`double free or corruption (fasttop)`, `We crashed`. The coordinator
reverted the rule of the section above in every app: Close is a plain
`close()`, nothing calls `terminate()`, and backends ignore `-1` and never
exit on their own (no exit on EOF, idle or window count 0). A closed
app's backend stays alive until the next reboot, so UI restarts go
through `rm-restart-ui --reboot`.

Reading of `src/management.cpp` at v0.4.2 that explains it:

- `terminate(id)` runs on the UI thread: `sendMessageTo(id, -1)`, then
  `sockets.erase`, `close(fd)`, a write to the socket thread's wake-up
  pipe, then `closeUIInstance(id, true)`.
- A backend that exits as soon as it reads `-1` gives the socket thread an
  EOF while the UI thread is still between the send and the erase. The
  socket thread leaves its loop and calls `terminate(id)` too, finds the
  socket still in the map, and both threads erase and close it and unload
  the frontend. Lab's backend exits on `-1` the same way: its successful
  Close at 06:26 won the race. ^[inferred]
- Even without that, the woken socket thread always calls `terminate(id)`
  → `closeUIInstance(id, true)` while the UI thread runs its own
  `closeUIInstance`; the `currentlyUnloading` guard is a plain bool with
  no lock. So the stock long press on the window's X is racy too.
  ^[inferred]

Candidate fix, **not tested**; to try later on purpose, on one app, with
the user's go, ready for a reboot:

1. Close calls only `close()`, never `terminate()`.
2. The backend exits by itself only once AppLoad reports no window
   (`-3` body `0`) for some seconds, or no `-2` for minutes after start.
   (15 s after `-3 "0"`, a `-2` cancels it; 5 min with no `-2` since
   start). That exit runs only the socket thread's `terminate()`, with no
   frontend loaded and the UI thread not inside `terminate()`. Not proven
   safe either: the 05:41 crash followed killing backends, possibly of
   closed apps.
3. On `-1` the backend does not exit: it reads until AppLoad closes the
   socket (EOF, done inside the same `terminate()` call) and exits then.
   No timed fallback: a fallback exit can recreate the race.

Code for points 2 and 3 existed briefly in the Hacker News, GitHub,
Streamline and Tailscale backends (`backend/lifecycle.go`, tested over a
SEQPACKET socketpair) before the revert.

### Kube checked on the device after the 07:05 restart

One batched route at 07:08 (start screenshot inside the lock, then
Kube from the home strip, alert banner, first alert, Back, Silences,
Close): headers show `synced 07:08:03`; the list puts the live groups
(CephHealthWarning, KubeJobFailed) before the all-inhibited
CephPGImbalance; the empty silences page says "Page 1 / 1"; the home
banner says "13 silenced or inhibited". Close was a plain `close()`: the
frontend unloaded, the Kube backend stayed alive as intended, and the log
showed no "Failed to send" or crash. Not checked on the device: the
offline display (would need the tablet off the network) and a pod or node
drill-down.

## 2026-12-02: Hacker News app, offline copy and lifecycle

**Offline.** Cache in `/home/root/.cache/hackernews-rm/` (`HN_RM_CACHE_DIR`): each feed page, and the 20 most recent articles and threads without their images. On a network failure the cached copy comes back with `offline: true` and its `syncedAt`. The story list header shows `synchro HH:MM` or, in bold, `hors ligne · HH:MM`; the reader does not show it.

Lifecycle after the 06:51 crash (see [[skills/remarkable-appload-backend-app]],
section "06:51 crash"): Close and the bottom-edge swipe call plain
`close()`; nothing calls `terminate()`. The backend ignores `-1`, never
exits on its own and parks with `for { time.Sleep(time.Hour) }` once the
socket ends; `log.Fatal` remains only in `cli` modes.
`TestBinarySurvivesClosedSocket` and `TestBinarySurvivesMissingSocket`
build the real binary and fail if it exits within 5 s (8 s for a missing
socket). The deploy script only copies files (staging + `mv`), never
kills a backend and never restarts the UI.

**On the device (07:10 to 07:15, one locked route per app, after the 07:05 UI restart).** Hacker News opened from the home strip: top stories with `synchro 07:10`; the swipe up from the bottom edge closed it back to the home screen; its backend stayed alive and xochitl did not restart.
Not checked on the device: the offline header (needs the network cut), the Close button itself (the swipe was used), the builds installed at 07:09 (they load at the next UI restart).

## Offline pack (2026-12-04)

Built for reading on a plane. Design reviewed and code reviewed by a Fable
subagent before building and before the final deploy; both reviews changed
the design, see the list below.

**Store.** One directory per story under
`~/.cache/hackernews-rm/docs/<id>/`: `story.json` (the Firebase item, the
list row), `article.json` (blocks with image boxes, image file names,
`complete`, the box size it was rendered for), `article-failed.json` (why
the page could not be read, only when no readable copy exists),
`comments.json`, and the JPEG files. Every live open writes there too, so
the old `/tmp/hackernews-images` and the flat `doc-*.json` cache are gone.
Bounds are applied per directory, not per file: 300 stories or 300 MB
(the app's share of /home, set for all tablet apps on 2026-12-04; nothing
large is written when /home would keep less than 1.5 GB free),
least recently used first (directory mtime, touched on open), pinned
stories, the open story and the running pack's stories kept but counted.
`pruneDir` from the GitHub/Photos/Streamline backends works on flat files;
a story's article, comments and images must go together. ^[inferred]

**Pack.** Top 60 + Best 30, deduplicated (77 stories on 2026-12-04).
Listing first (feed ids, then every item, `story.json` written for all),
so an interrupted pack already shows every row, the missing ones grey.
Then 2 workers, each story under a 4 minute limit, and one image at a time
across workers (download, decode, render under one mutex) so that at most
one image is in memory. Image renders wait while the reader has a request
in flight. State in `pack.json` (feed ids, image box, finished, cancelled,
error); resume needs no queue: the six-hour freshness check skips what is
done.

**Measured on the tablet** (firmware 3.24, through a USB proxy on the PC
because the tablet had no Wi-Fi): the shipped build (2 workers) packed 75
stories in 11 min 52 s, 18.0 MB, 154 images, 2 without article, using
2 min 48 s of CPU: the pack is bound by network latency, not by the
Cortex-A7. A build with 4 workers took 4 min 30 s for 77 stories and
20.6 MB; it was cut to 2 on the code review's memory argument (4 pages of
up to 6 MB plus their DOM, with the UI's 1 GB). Serialising image
downloads under the render mutex as well made it slower still (43/77 after
9 min), so only decode and render are serialised. ^[inferred]

**Checked on the device (01:26 on 2026-12-04, no Wi-Fi, so genuinely
offline):** Top list from the pack (`hors ligne · 00:20 · pack 00:24 ·
21 Mo · 4 sans article`, bars on stored rows), an article with its images
over two pages, Garder → Gardé, the comments, the list row saying `gardé`,
the feed picker, the En cache feed with the pinned story first and a
`commentaires seuls` row, Fermer. The log showed the list's live fetch
failing (`dial tcp`) and served from the store; the documents were served
store-first without a network attempt. Not checked on the device: the pack
button's progress and cancel (the app's backend had no network), auto
refresh, pruning, grey `pas en cache` rows (every Top row was stored).

**Shared tablet incident.** While this session held the screen lock, the
launcher's application list was re-read (a new app appeared) and the next
tap on an icon opened `<AppLoad Window>` zombies (`appload.qml:64: Cannot
assign [undefined] to QString`), the Reload bug described above. A UI
restart is the only way out; `rm-restart-ui --wait --reboot` did it. Take a
fresh screenshot of the launcher inside the lock right before tapping an
icon, and stop if icons moved. ^[inferred]

**Rules from the reviews.**

- Requests that run beside the view (pack, pin, status) must not go
  through the "new request cancels the old" path on either side: no
  request number in QML, no cancel in Go. Their events skip the stale
  filter.
- A failed or partial fetch never replaces a complete stored copy:
  `complete` is false when an image or a Firebase comment failed for a
  transport reason, and the store keeps the complete one. A page that
  fails with an HTTP status or a non-text type is recorded as failed; a
  time-out is left for the next run.
- Events that answer no request are only sent while a frontend is open
  (`-2` / `-3` with body "0"): with nobody reading on AppLoad's side, 95
  progress events could fill the 180 kB socket buffer and block every send,
  including the answer to the next `-2`. Not verified that AppLoad stops
  reading; the guard costs nothing. ^[inferred]
- `hnClient.feedIDs` returns its cached slice: copy it before trimming or
  compacting, or the live Top list shows shifted ids.
- Auto start only once the user ran a pack by hand, once per app open
  (armed on `-2`, consumed by the first list fetched online), never after
  the user stopped one.
- Once a list came back from the store, documents are asked "store first"
  (`offline: true`): a captive portal would otherwise make every tap wait
  for a time-out.

**UI.** The app moved to the right rail (Kube's `Rail.qml`), French labels,
fixed bottom slots Précédent, Suivant, Retour, Fermer in every view (a
disabled Retour in the list keeps them aligned), feed picker as a
full-screen view behind a `Fil` rail button. Offline marks: thick bar on
the left edge for article + comments, thin bar for one of them; offline,
rows with nothing stored are `#666` text, say `pas en cache` and take no
tap (40 % opacity dithers badly on e-ink). `commentaires seuls` rows open
the comments. The pack button shows `Hors ligne / Télécharger`,
`Arrêter / 12/90`, `Reprendre / 40/90` or the time of the last pack, with a
1.5 s debounce.

**Testing without Wi-Fi.** A 40-line Go HTTP/CONNECT proxy on the PC's USB
address plus `HN_RM_PROXY=http://10.11.99.8:8899` (the dialer's
private-address guard lets that one address through) runs the pack from
the tablet's command line; BusyBox `wget` takes `http_proxy`. The backend
AppLoad starts has no proxy, so the app itself is genuinely offline.

**Gotcha in tests.** A passive `PointHandler` on the root did not see a
swipe that started on a rail button in `qmltestrunner`, while the old
bottom-bar buttons did; the close swipe test now starts under the last
button. Not checked on the device. ^[ambiguous]

**Background workers and lingering companions (2026-12-04, photos).** A
companion never exits, so reopening an app can leave a second process
waiting for the port with its own in-memory state. Start background work
(prefetch, GC) only after `net.Listen` succeeds, the port acting as the
lock, and reload state from disk at that moment. Found by code review in
[[skills/remarkable-immich-photos-client]], not by a test.

**Real server without the tablet's Wi-Fi (2026-12-04, photos).** When the
tablet cannot join any known network, a GET-only reverse proxy on the PC
plus `ssh -N -R <port>:127.0.0.1:<proxy> root@10.11.99.1` and a hand-run
companion whose credentials point at `http://127.0.0.1:<port>` reach the
real API over USB; the key stays on the tablet. Delete the credentials
copy afterwards.

- 2026-12-04 (GitHub app): when the tablet has no Wi-Fi, a backend CLI run can still reach an HTTPS API through the PC: a CONNECT-only proxy bound to `127.0.0.1` on the PC, `ssh -R 127.0.0.1:<port>:127.0.0.1:<port> root@10.11.99.1`, and `HTTPS_PROXY=http://127.0.0.1:<port>` for the run (Go honours it; TLS stays end to end, so the proxy never sees credentials). Restrict the proxy to the API hosts. See [[skills/remarkable-github-client]].

## Link cards (2026-12-04)

Asked by the user: enrich stories by link type, like mobile HN clients, with
public APIs and page metadata only. A small italic line under each title in
the list, a boxed card at the top of the article.

| Link | Source | Notes |
| --- | --- | --- |
| GitHub repo, PR, issue, release | REST API without token | 60 calls an hour; see below |
| arXiv | `export.arxiv.org/api/query?id_list=` (Atom) | answered HTTP 429 on the second call within a minute from the same address |
| Wikipedia | `<lang>.wikipedia.org/api/rest_v1/page/summary/<title>` | `description` makes a good list line |
| YouTube | oEmbed (title, channel) | no duration in oEmbed: `"lengthSeconds":"N"` in the watch page |
| Vimeo | oEmbed | has `duration` |
| PDF | the file itself, first 4 MB | `/Type /Pages ... /Count N`, else count `/Type /Page`; 0 when the page tree is in a compressed object stream |
| Other pages | OpenGraph, `<meta name=author>`, JSON-LD (`@graph`, lists, `author` as string, object or list) | reading time at 230 words a minute from the extracted text |

**Design rules that held up in review.**

- The card is not stored inside the article: it lives in a small cache
  (`cards/<id>.json`, 3000 files, 5 MB, `pruneDir`) and is prepended when
  the article is sent, live or offline. Articles stored before cards
  existed show them too, and the article store stays card-free.
- Only permanent answers are remembered as "no card": 404, 410, a non-text
  file, an unsupported link. A 403, 429 or 5xx keeps the last card and is
  retried later. The first version cached every non-200 as "none" for
  24 hours and erased good cards.
- GitHub without token: block calls until `X-RateLimit-Reset` when
  `X-RateLimit-Remaining` is 0, on 429, or on 403 with remaining 0 or a
  `Retry-After`. A bare 403 is a blocked repository, not the limit. Clamp
  the block to [1 min, 1 h]: the reset is GitHub's clock, the tablet's may
  be off. Never borrow another app's token.
- Every field that comes from a page is clipped (line 200 bytes, title and
  facts 300, text 1500), or a pathological `og:site_name` makes the whole
  `stories` record exceed the socket's 180 kB.
- A card belongs to a URL: compare the cached card's URL with the story's
  everywhere it is shown, since HN stories can change link.
- Lazy fetch for the list: one `meta` side request with the ids on screen,
  three workers, cancelled when a document opens and sent again on Back.
  The frontend applies `meta` events in batches from a 1 s timer: each
  change of the list's model rebuilds every row, a full e-ink redraw.
- PDF reads take one slot at a time (4 MB each), so list workers, the pack
  and the reader never hold several.
- An article opened online waits at most 6 s for an API card, fetched in
  parallel with the page.

Row height went from 150 to 172 px for the card line: 10 rows per page
instead of 11. The GitHub owner avatar was left out: an image per row costs
a download, a render and an e-ink redraw for little information.
^[inferred]

- 2026-12-04 (Esquisse): request ownership needs a backend-side counter (frontend ids restart at 1 with each new frontend while the backend lives on); a cancelled Claude stream reports only the `message_start` output count, so estimate output for budgets. [[skills/remarkable-esquisse-co-drawing]]

**Checked on the device (02:35 on 2026-12-04, tablet back on Wi-Fi):** the
Top list fetched live with a card line on every row, the En cache feed,
and one article per kind opened from it: GitHub repository (stars,
language, license, last push, open issues, description), arXiv (authors,
categories, abstract), Wikipedia (summary), YouTube (channel, 52:37), PDF
(4 pages, 239 ko, comments kept), and an ordinary page (site, author,
date, 12 min). Cards for the 75 packed stories took 42 s through the USB
proxy (articles were fresh, only cards were fetched): 77 cards, 312 KB.
To show each kind first in En cache, the five test stories were pinned by
writing `pins.json` while the app's backend was not running, then
unpinned from the reader during the route. Not checked on the device:
GitHub PR, issue and release cards, Vimeo, the rate-limit path, and the
lazy fetch filling cards in while the list is on screen.

## Lessons learned (2026-12-04, offline pack and link cards)

**What surprised on the device.**

- The tablet had no Wi-Fi for most of the session. That made the offline
  check genuine but blocked every on-device fetch; a small HTTP/CONNECT
  proxy on the PC's USB address plus a debug environment variable in the
  backend (`HN_RM_PROXY`) solved it without touching the tablet's network.
- The pack is bound by network latency, not by the Cortex-A7: 2 min 48 s
  of CPU for a 12 minute run. Workers, not CPU, set the duration.
- The AppLoad launcher's list can be re-read under you (another session
  installing an app): the next icon tap opened unclosable `<AppLoad
  Window>` zombies, and only a UI restart cleared them.

**What failed and why.**

- Serialising image downloads under the render mutex (review advice taken
  too far) slowed the pack to 43/77 after 9 minutes; only decode and render
  need to be serialised.
- The first card cache remembered every non-200 as "no card" for 24 hours
  and erased good cards on a 503. Only 404, 410 and non-text answers are
  permanent.
- A test that started a background pin fetch left files in `t.TempDir()`
  after it ended; cleanup failed once in ten runs. Side requests in tests
  must not start work the test does not wait for.
- `pgrep -f "entry cli"` run through `ssh host '...'` matches its own shell
  command line: a wait loop believed the CLI was still running for ten
  minutes.
- A `cat >> /dev/null` before a heredoc in the same command swallowed the
  heredoc: test additions silently did nothing. Check that a test count
  went up after adding tests.

**What I would do differently.**

- Ask for a design review before writing the backend, not halfway: the
  review moved side requests out of the cancel path and changed the store
  layout, both expensive to retrofit. ^[inferred]
- Keep cards and other derived data out of stored documents from the
  start and add them at send time: no migration, old copies benefit too.
- Plan for the 20-minute reboot rule: copy files early and let the
  coordinator's announced reboot load them instead of waiting on
  `rm-restart-ui`.

**Gotchas for the next tablet app.**

- Every event that answers no request should only be sent while a
  frontend is open (`-2`/`-3`), or an idle socket can fill and block the
  backend.
- Copy cached slices before trimming them (`slices.Clone`): an in-place
  compaction of a shared cache corrupts the live list.
- Clip every field that comes from a web page before it goes into a socket
  record: one huge `og:site_name` can push a list past 180 kB.
- A model change in a QML `Repeater` rebuilds every delegate: batch
  background updates (a 1 s timer) and never hold a reference to a
  delegate across one in tests.
- Respect the shared storage rule: 300 MB per app, nothing large written
  below 1.5 GB free on `/home`, with a visible message.

- 2026-12-04 (Veille): offline can be tested on the device without touching the tablet's Wi-Fi when the backend reads a proxy address from a file at each request: `http://127.0.0.1:9` (refused) makes every fetch fail, the app goes offline and serves its store; remove the file after. When every source fails, restore the per-source error states of that run, or the UI counts every source as broken. See [[skills/remarkable-veille-tech-watch]].

- 2026-12-04 (Monde): "a new request cancels the one in flight" is not enough when requests queue: number them in the backend and skip any dequeued request older than the latest, or a walk queued behind a slow scene still runs and spends tokens. Commit state (position, cache) only after the answer is shown. [[skills/remarkable-monde-generated-world]]
