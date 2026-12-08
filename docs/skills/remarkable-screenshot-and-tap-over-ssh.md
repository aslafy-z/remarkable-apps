---
title: "reMarkable 2: see the screen and tap it over SSH (rm-screenshot, rm-tap)"
category: skills
tags:
  - topic/remarkable
  - topic/debugging
  - topic/evdev
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T05:45:00Z
updated: 2026-12-02T06:20:00Z
summary: >-
  Check a deployed tablet app yourself: grab the xochitl frame from /proc/<pid>/mem and inject finger taps into /dev/input/event2. Two scripts in tools, nothing installed on the tablet.
provenance:
  extracted: 0.9
  inferred: 0.1
base_confidence: 0.9
lifecycle: draft
lifecycle_changed: 2026-12-02
---

# reMarkable 2: see the screen and tap it over SSH

**Rule for every agent working on a tablet app:** after a deploy, open the
app and look at it with these tools before saying it works. QML test
screenshots (see [[skills/remarkable-appload-backend-app]]) do not show the
real data or the real device; on 2026-12-02 the user had to send a photo of
a broken Agenda day view ([[skills/remarkable-agenda-google-calendar]]) that
no agent had seen.

```sh
tools/rm-screenshot /tmp/s.png     # 1404 x 1872 PNG
tools/rm-tap X Y                   # tap, screen pixels
tools/rm-tap X1 Y1 X2 Y2 [steps]   # swipe
```

Both default to `root@10.11.99.1` (USB), `RM_HOST` overrides. Nothing is
installed on the tablet ([[entities/remarkable-2-tablet]]).

## Checking an app after building it

Do this after every deploy, before telling the user the app works.
alex's rule (2026-12-02): **hold the screen lock as briefly as
possible**. Plan the whole route first, run it as one batch of tap +
screenshot steps, release the lock, and only then read the images and fix.
Never fix or redeploy while holding the lock, and do not read every image
between two taps.

0. Before the lock: read one fresh screenshot of the home screen only if
   you need the icon position; write the full route (taps, swipes, waits).
1. `export RM_LOCK_OWNER=<your app>; rm-lock take --wait`, then **one
   screenshot inside the lock, read it, and abort (release) unless it shows
   the screen your route starts from.** A screenshot taken before the lock
   is stale: on 2026-12-02 the launcher had changed by the time a batch
   ran, its first tap opened another app and later taps opened one of the
   user's documents. This is the only image to read before the batch.
2. Run the route in one command, a screenshot after each step:

   ```sh
   T=tools; d=$(mktemp -d)
   s() { sleep 1.5; $T/rm-screenshot "$d/$1.png"; }
   $T/rm-tap 200 300; s 01-open
   $T/rm-tap 1305 1136; s 02-day
   $T/rm-tap 1300 900 200 900; s 03-swipe
   $T/rm-tap 1305 1786; s 04-closed      # close with the app's own button
   $T/rm-lock release
   ```

   alex uses the tablet while agents work (on 2026-12-02 he read a book
   and opened apps during several checks). The lock does not stop him: if
   the first screenshot shows something you did not open, or pages move
   between two captures, stop, release, and ask the coordinator or him
   before tapping.
3. Release the lock (end of the batch above), then read the screenshots.
   Look for: text cut or overlapping, items in the wrong place, elements
   outside their container, buttons out of the one-hand zone
   ([[concepts/remarkable-app-ux-guidelines]]), stale data, a blank screen
   (QML error: `journalctl -u xochitl`). If a step went off route (a
   screenshot shows the wrong screen), the later ones are void: note it and
   fix the route, not the app.
4. Fix and deploy without the lock, then run the batch again.
5. Write in the app's docs page what was checked on the device and what
   was not (for example "pairing not tested, needs the phone").

A closed app's backend keeps running, and a UI restart with any backend
alive can crash xochitl; `rm-restart-ui --reboot` reboots the tablet and
starts xovi over SSH instead ([[skills/remarkable-app-ux-preferences]]).

Opening an app reliably (Immich session, 2026-12-02): the side menu
(hamburger at (54, 54), then "AppLoad" at (153, 660)) lists every app in
a stable place; a swipe on the home strip does nothing, and the strip's
icon order changes after a UI restart.

Example: for the Agenda (2026-12-02) the loop was: tap the Agenda icon,
screenshot of the month view, tap `Jour` at (1305, 1136), screenshot of the
day view, tap `Fermer` at (1305, 1786).

## Keep the tablet awake

The tablet dropped off USB twice on 2026-12-02 (light sleep,
`LightSleepEnabled=true`, `IdleSuspendDelay` is 1 h), stalling every
agent. Before a long multi-agent stretch run
`tools/rm-keepawake 120`: a loop on the tablet sends a
pen hover in the top left corner every 45 s until the deadline (`status`,
`stop`). ^[inferred] That a hover resets the light-sleep timer is not yet
verified; if the tablet still drops, the fallback is a timed change of
`LightSleepEnabled`, which is a settings change to ask alex about.

## Screenshot

- The rM2 has no readable `/dev/fb0` image: xochitl draws the screen into
  a malloc'ed 1404 x 1872 ARGB32 image, an anonymous `rw-p` mapping of
  that size plus allocator slack, pixels 8 bytes in, alpha byte at 0xff.
- **Its address changes at every xochitl start.** Before the 06:15 reboot
  on 2026-12-02 it sat 0x282000 into the mapping after `/dev/fb0`; after,
  that offset gave a garbled image. `rm-screenshot` now reads
  `/proc/<pid>/maps` each time, keeps mappings of the right size, and takes
  the first one after `/dev/fb0` whose alpha bytes are 0xff. A second
  image of the same size exists (a page cache, seen holding the previous
  EPUB page), which is why proximity to `/dev/fb0` decides.
  `RM_FB_ADDR=<hex>` (and `RM_FB_OFFSET`) skip the lookup.
- At the 06:53 boot the frame sat inside a ~14 MB mapping instead of one
  of exact size, so the tool now reads every anonymous mapping of at least
  one frame (up to 64 MB), nearest to `/dev/fb0` first, and takes the first
  run of 1404 x 1872 pixels whose alpha byte is 0xff. About 3 s per shot.
- AppLoad QML apps appear in it. qtfb apps (Chessmarkable) draw into
  `/dev/shm/qtfb_<id>` instead ([[skills/remarkable-qtfb-shim-touch-debugging]]).
- Checked on firmware 3.24 after one reboot only. ^[inferred] If a
  screenshot looks shifted or stale, compare both candidate mappings.

## Tap

- Write `struct input_event` (16 bytes on armv7: 32-bit timeval, type,
  code, value) to `/dev/input/event2` (`pt_mt`): `ABS_MT_SLOT 0`,
  `ABS_MT_TRACKING_ID`, then `POSITION_X/Y`, `PRESSURE`, `TOUCH_MAJOR`,
  `SYN` per point, then `TRACKING_ID -1`, `SYN`. xochitl takes it like a
  finger.
- Axis mapping: X matches the screen, Y is mirrored (`raw_y = 1871 - y`).
  Verified by tapping an app's Close button and the Agenda rail buttons
  and reading the result back. Mirroring both axes is wrong.

## Screen lock (rm-lock)

Several agents work on the tablet at once; on 2026-12-02 one deploy
restarted the UI while another agent was tapping, and its taps landed in
another app. So one holder at a time:

- `rm-lock take|renew|release|status`, owner in `RM_LOCK_OWNER` (name it
  after the app), file `/tmp/rm-screen.lock` on the tablet (`owner
  expiry`), guarded by BusyBox `flock` (blocking; `flock -w` does not
  exist there). Expires after `RM_LOCK_TTL` (300 s) without a tap.
- `rm-tap` refuses without the lock and renews it on each tap.
- `rm-restart-ui`, so every deploy script, refuses with exit 6 while
  another owner holds it (`--wait` waits up to 15 min). Set
  `RM_LOCK_OWNER` when deploying so your own lock does not block you.
- `rm-screenshot` is read-only and needs no lock.
- The user can hold it for an hour (`RM_LOCK_OWNER=me RM_LOCK_TTL=3600
  rm-lock take`) to keep agents off while using the tablet. A user simply
  touching the tablet is not detected.
- Tested 2026-12-02: second owner refused, tap without owner refused,
  restart check sees the other holder and ignores its own.

## Gotchas

- Deploys by sessions that predate the lock may still restart the UI: take a
  screenshot before tapping, the home screen may be the boot splash or
  another app may be open. A restart can also reorder the home icons.
- Tapping drives the user's real tablet: open only the app under test and
  close it after.
- 2026-12-04 (photos): with several agents on the tablet the lock passes
  from one to the next without a gap, so polling `rm-lock status` can
  wait 15 min; `rm-lock take --wait` queues and got it at once. If the
  first screenshot shows another session's app (a blank window), release
  and wait; do not close it. See [[skills/remarkable-immich-photos-client]].

## Related

- [[skills/remarkable-homelab-diagnostics-and-briefing]] — checked on the device with this loop (2026-12-04)
- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-ui-restart-rule]]
- [[synthesis/remarkable-appload-pipeline-x-agent-verification]] — synthesis

## Addendum 2026-12-04 (Hublot session)

- A white screenshot with a thin black frame was a real blank AppLoad window (another app's QML error), not a stale buffer: the log line `[appload-home-gesture] swipe from the top` confirmed the gesture, and the window bar was in a screenshot taken without a pause. The bar hides again within about 3 s, so swipe from the top and tap X (short tap: plain close) in the same command. Read `journalctl -u xochitl` before doubting `rm-screenshot`.
- `rm-tap` swipes do not scroll the home grid (`GridView`), so tiles below the fold, the Refresh tile included, are out of reach for an agent; open new apps from the AppLoad launcher after a restart.
- 2026-12-04 (Casse-têtes session): an `rm-tap` swipe reaches QML as the press and the end point only (all events are written at once), so app drags must fill in what lies between and use the release position. Before tapping in a locked batch, compare the region you are about to tap with a reference screenshot and abort on a difference: the screen changed under three of four batches that evening.
- 2026-12-04 (Tactiques): never `pkill -f` a pattern matching the shared tools (`rm-lock take --wait`): about nine sessions run them at once, and one such pkill ended three other sessions' lock waits. Stop only your own process by PID or task id. See [[skills/remarkable-tactiques-chess-puzzles]].
- 2026-12-04 (Wiki): `rm-tap "996 1560"` (X and Y quoted as one argument) prints its usage and taps nothing, and the batch goes on; pass two words and check the output. Rows that depend on state (a "resume" row that appears after the first read) shift every row below it: take a fresh screenshot before a route that taps list rows. See [[skills/remarkable-wiki-zim-reader]].

- 2026-12-04 (Esquisse): `rm-tap` is finger only; `apps/esquisse/tools/rmpen` draws pen strokes by writing to `/dev/input/event1` (`rmpen x,y x,y / x,y`, cross-compile, copy to `/tmp`, hold the lock). [[skills/remarkable-esquisse-co-drawing]]
- 2026-12-04 (Hacker News): at 01:18 the AppLoad launcher's list was re-read while this session held the lock (another app had just been installed); the next icon tap opened unclosable `<AppLoad Window>` zombies (`appload.qml:64: Cannot assign [undefined]`), cleared only by a UI restart. Take the launcher screenshot inside the lock right before tapping an icon, and stop if the icons moved. When the lock frees, another session can take it within a second: retry `rm-lock take` in a loop rather than relying on one `--wait`. See [[skills/remarkable-appload-backend-app]].

- 2026-12-04 (Atelier): pen strokes can be injected too: write `EV_KEY BTN_TOOL_PEN` (or `BTN_TOOL_RUBBER`), `ABS_X/Y` in raw digitizer units (`rawY = x * 15725 / 1404`, `rawX = 20966 - y * 20966 / 1872`), `ABS_PRESSURE` 0-4095, `ABS_TILT_X/Y`, `BTN_TOUCH` to `/dev/input/event1`, a few ms per report. `apps/atelier/spike/probe wave X0 Y0 X1 Y1 P0 P1 TX TY [rubber]` does it with a pressure ramp, `probe swipe` is a one-finger drag with real timing (an instant `rm-tap` swipe does not scroll a GridView), `probe latency|line` times ink against xochitl's screen image. Apps reopen with their last settings: reset them before measuring.

- 2026-12-04 (Veille): `rm-tap` sends every event at once, so it cannot long-press. Two SSH writes to `/dev/input/event2` (touch down with `ABS_MT_TRACKING_ID`, sleep 1.2 s, then `TRACKING_ID -1` and `SYN`) give a long press that `MouseArea.pressAndHold` receives. See [[skills/remarkable-veille-tech-watch]].

- 2026-12-04 (Monde): `apps/monde/tools/rm-pen X1 Y1 X2 Y2 ...` (pen stroke with real timing, streamed over SSH) and `rm-hold X Y [s]` (long press) need the lock like `rm-tap`. `tools/device-walk.sh` reads object and exit positions from the app's own files over SSH, so a whole route runs in one lock without reading screenshots in between. [[skills/remarkable-monde-generated-world]]

- 2026-12-04 (Atelier): guard each batched route: after opening the app, check its process runs and its own UI is in a fresh screenshot, and stop (release the lock) otherwise. An app that crashed at launch let a batch tap the home screen, open a book and inject pen strokes into it; the reader's undo removed them. See [[skills/remarkable-atelier-drawing-app]].

- 2026-12-04 (Esquisse): rm-lock does not stop the user, who was drawing in the same app during a check; read the app's log for recent input before a route, and screenshot inside the app before tapping a rail that may have moved. [[skills/remarkable-esquisse-co-drawing]]
