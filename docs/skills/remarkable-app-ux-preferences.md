---
title: "reMarkable apps: UX preferences stated by alex"
category: skills
tags:
  - topic/remarkable
  - topic/ux
  - topic/e-ink
  - topic/workflow
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T03:07:03Z
updated: 2026-12-02T04:20:00Z
summary: >-
  What alex asked for while reviewing a tablet app on the device: one-handed control zone, gestures, dense layout, full drill-down, phone-validated sign-in, variants to compare, and how to deliver updates.
provenance:
  extracted: 0.75
  inferred: 0.25
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-streamline-admin-client]]"
    type: derived_from
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: related_to
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-pinball]]"
    type: related_to
---

# reMarkable apps: UX preferences stated by alex

Rules to apply from the first version of any app for the tablet described in
[[entities/remarkable-2-tablet]]. They come from alex's remarks while
using the Streamline client
([[skills/remarkable-streamline-admin-client]]) on the device on 2026-12-02.
Statements are his; the "how" lines are what satisfied them. Build notes for
QML apps are in [[skills/remarkable-appload-qml-app]].

## What he asked for

1. **Buttons close together, for one hand.** "Buttons must not be too far
   apart, to reduce the movement one hand needs, without changing the
   character of the interface."
   - How: every frequent control in one zone (bottom of the screen, or the
     bottom-left corner next to a rail), stacked from the most local to the
     most global. Keep the look, move the controls.
   - Back, Previous, Next and Refresh sit side by side. A button with nothing
     to do is dimmed, never hidden, so positions do not move.
   - A header button far from everything (Refresh in the top right corner)
     was the first thing that had to go. Close may stay apart.
2. **Gestures must work.** Swipes are expected, not optional.
   - Left or up: next page. Right or down: previous page. Right on an open
     detail: back.
   - A swipe must never trigger the tap of the row or button it started on.
3. **Close the app with a swipe up from the very bottom edge.** He asked for
   it by name, on top of the system gestures (four-finger tap, swipe down
   from the top edge).
4. **Dense over airy.** Shown two variants of the same app, he chose the
   dense one: twenty one-line rows in columns, a navigation rail, the detail
   as a panel that keeps the list visible. The large-type, ten-row version
   lost. ^[inferred] Default to density on this 1404 x 1872 screen and use
   the stylus-sized targets (about 56 px).
5. **Drill all the way down.** A series page that stopped at season counts
   drew "we do not have the list of episodes". If the data has a level below
   (episodes, tracks, files), the first version lists it.
6. **Sign-in validated from the phone.** Ideally single sign-on; otherwise a
   QR code opened on the phone that validates the login. No typing of
   secrets on the tablet.
7. **Everything bundled on the tablet.** No service to deploy beside the
   server being administered.
8. **Several versions as separate apps, then he picks.** He prefers a
   working version on the device quickly and variants installed side by side
   (one AppLoad app each) over a discussion of options.

## How to deliver updates to him

- "I do not see it" meant the tablet was still showing the old interface:
  AppLoad keeps the old QML until it rescans. After installing, make the new
  version actually visible (restart the UI when he says "reload") instead of
  leaving a manual step, and say that it closes what is open. ^[inferred]
- Installing over a running app closes it. Say so before, not after.
- Check the device log (`journalctl -u xochitl`) to see what he opened and
  which resource root was loaded before answering a "it does not work".

- Never restart the UI more than about once every 200 s. `xochitl.service`
  allows 4 starts per 10 minutes; the next failure reboots the tablet, which
  drops xovi and AppLoad until a triple press on the power button. Several
  agents deploying at once hit this on 2026-12-02. Copy the files, then
  restart only if `ActiveEnterTimestampMonotonic` is old enough (guard in
  `apps/flipper/scripts/deploy.sh`).
- The start limit is not the only path to that reboot. At 04:43 on
  2026-12-02 a single `systemctl restart xochitl`, 10 minutes after the
  previous one, rebooted the tablet: while stopping, xochitl closed the
  sockets of two connected AppLoad backends (github, kube), exited with
  status 1, and `OnFailure=remarkable-fail.service` rebooted. Earlier
  restarts with at most one backend connected stopped cleanly. Kill the
  AppLoad backends (`/proc/<pid>/exe` under `exthome/appload/`) before
  restarting the UI. ^[inferred] The link to the number of backends is a
  hypothesis from one failure; see [[skills/remarkable-github-client]].
- **Rule since 2026-12-02 04:55: never run `systemctl restart xochitl`
  directly.** Call `tools/rm-restart-ui --wait [host]`
  (lock, xovi check, 200 s spacing, AppLoad backends stopped first, check
  that xovi came back). Every deploy script in `apps/` uses it; a new app's
  deploy script must too. Chosen by alex over disabling the reboot
  handler, which would remove reMarkable's recovery.

- **Since 2026-12-02 05:45: never restart the UI or kill a backend while
  an AppLoad app is open.** At 05:41 `rm-restart-ui` killed the backends of
  three open apps (library, telltale, agenda); AppLoad logged "Failed to
  send message header", xochitl logged "We crashed" before any restart,
  exited 1 and the tablet rebooted without xovi. `restart-ui.sh` now
  refuses with exit 7 (or waits with `--wait`) while a backend runs, and a
  deploy must copy files without killing a running backend, then ask
  alex to close the app.
- **06:15 correction: closing an app does not stop its backend**, so
  "wait until no backend runs" never ends. `restart-ui.sh` exits 7 at once
  when a backend runs; `rm-restart-ui --reboot` then reboots the tablet
  (no AppLoad at boot) and runs `/home/root/xovi/start` over SSH, so no
  triple press is needed. alex allowed these reboots on 2026-12-02.
- **06:51 correction: a backend must never exit while AppLoad may still
  talk to it.** Close calling `terminate()` (backend exits) crashed xochitl
  at 06:51 from the Tailscale app: "exiting: terminated by appload", then
  AppLoad "Failed to send message header to ID:tailscale", "double free or
  corruption (fasttop)", "We crashed", reboot without xovi. Lab's clean
  exit at 06:26 was a lucky race. Rule since 06:55: Close is a plain
  `close()`, backends ignore terminate and never exit on their own (no
  exit on EOF, idle or window count 0); lingering backends are accepted
  and updates go live through `rm-restart-ui --wait --reboot`.

## Games and other pen-driven apps

Applied in [[skills/remarkable-appload-pinball]]; these extend the rules
above, they were not stated by alex and are not yet confirmed on the
device. ^[inferred]

- **The pen is one point.** Anything that needs two simultaneous inputs
  (two flippers) gets a zone that does both, plus finger multitouch as a
  bonus. Label the zones on the screen in plain words.
- **Gestures the content uses stay the content's.** The bottom-edge close
  swipe is limited to fingers when the pen plays near that edge, and the
  Close button stays at the bottom of the rail.
- **Let him slow the app down.** E-ink cannot show fast motion; a speed
  setting (saved) beats guessing the right pace.
- **Show what the device reports.** A small line naming the last input
  device (pen, finger, mouse) turns "it does not react" into a precise
  answer on the first test.
- **Buttons answer every device**: `TapHandler` with
  `PointerDevice.AllDevices`, not only `MouseArea`.

## Checklist for the next app

- [ ] One control zone reachable by one hand, stable positions.
- [ ] Page swipes, back swipe, bottom-edge swipe up to close; tap and swipe
      told apart by one shared component.
- [ ] Dense list by default, detail without losing the list.
- [ ] Every level of the data reachable.
- [ ] Phone-validated sign-in if there is an account.
- [ ] No extra service to host.
- [ ] Two variants on the device if the direction is open.
- [ ] Pen apps: one-pen zones, fingers-only edge gesture, speed setting,
      input-device indicator.
- [ ] Deploy without restarting the UI twice within 200 s.

## Related

- [[skills/remarkable-streamline-admin-client]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]]
- [[entities/remarkable-2-tablet]]
- [[synthesis/remarkable-hardware-constraints-x-appload-ux]] — hardware physics → UX conventions synthesis
