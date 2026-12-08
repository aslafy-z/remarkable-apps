---
title: >-
  reMarkable 2: Tailscale client UI as an AppLoad app (Go LocalAPI backend + QML)
category: skills
tags: [topic/remarkable, topic/tailscale, topic/qml, topic/go]
sources:
  - conversation:2026-12-02
created: 2026-12-02T06:30:00Z
updated: 2026-12-02T07:20:00Z
summary: >-
  Tailscale UI for the tablet in apps/tailscale: Go backend on tailscale.com/client/local pinned to the daemon version, QR login via the IPN bus, rail UI. Not yet opened on the tablet.
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[synthesis/remarkable-tailscale-ui-options]]"
    type: derived_from
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[skills/remarkable-github-client]]"
    type: related_to
  - target: "[[skills/remarkable-eink-touch-app-ux-rules]]"
    type: related_to
---

# reMarkable 2: Tailscale client UI as an AppLoad app

AppLoad app `tailscale` in `apps/tailscale/` that drives the
`tailscaled` already on the tablet ([[entities/remarkable-2-tablet]]). The
options and the state of Tailscale on the tablet are in
[[synthesis/remarkable-tailscale-ui-options]]. The AppLoad protocol and
the Go backend pattern are in [[skills/remarkable-appload-backend-app]];
the socket code, rail, sheet, swipe and QR pieces were copied from
[[skills/remarkable-github-client]].

## Backend: LocalAPI, not the CLI

The research page proposed wrapping the `tailscale` CLI. The build used
`tailscale.com/client/local` instead, because:

- Connect/Disconnect is `EditPrefs{WantRunning, WantRunningSet}`. The CLI
  has no way to do that except `tailscale up`/`down`, and `tailscale up`
  refuses to run when non-default prefs were set with `tailscale set`
  unless every one is repeated on its command line.
- The login URL arrives on the IPN bus (`Notify.BrowseToURL`). The CLI
  only prints it as text to parse.
- Each settings toggle is one `MaskedPrefs` field with its `...Set` flag,
  so a toggle never touches another preference.

Pin the module to the daemon's version (`go get tailscale.com@v1.104.5`,
needs Go ≥ 1.27.3). The static armv7 binary is 8.3 MB.
`local.Client{Socket: "/run/tailscale/tailscaled.sock", UseSocketOnly: true}`.

### Login sequence (same order as `tailscale up`)

1. Start `WatchIPNBus(ctx, ipn.NotifyInitialState)` **before** anything
   else, or the URL notification can be missed.
2. `EditPrefs(WantRunning=true)`, then `StartLoginInteractive`.
3. On `BrowseToURL` show it as a QR code; on state `NeedsMachineAuth`
   say an admin must approve; on state `Running` the login is done.

A callback that wants to stop the bus loop must return a value; do not
panic out of it (the panic would kill the backend from its goroutine).

### Pushes

While a frontend is connected the backend keeps a second bus watch and
sends a fresh status when `Notify.State` or `Notify.Prefs` changes. Peer
churn is ignored (Refresh only), so the e-ink screen does not redraw on
every peer change. ^[inferred]

### Snapshot

One `status` event holds everything drawn: BackendState, prefs, self,
peers (online first, short MagicDNS name, Direct/Relay, "Seen 3 h ago"),
exit node, profiles. Lists are always encoded as `[]`, never `null`, so
QML can call `.filter` on them. Even when logged out `Status.Self` is
set (hostname `reMarkable`).

## Frontend

Views: home, login (QR), devices (paged), device, exit node, settings
(five toggles, accounts, sign out). Controls in the right-edge rail per
[[skills/remarkable-eink-touch-app-ux-rules]]. Sign out and account
switch go through a confirmation sheet; Disconnect does not.

Test trap: after a view change the rail's Column has not laid out yet, so
`mouseClick` lands on the old position. Call `waitForPolish(window)` (the
`settle()` helper) before every tap.

## State on 2026-12-02

- Go tests (fake daemon) and QML tests (14) pass; screenshots in
  `build/shots/`.
- `entry cli status` on the tablet read the real daemon:
  `NeedsLogin`, userspace networking, health "Tailscale is stopped."
- The `RESTART=1` deploy never reached the tablet: its first `ssh`
  already timed out, so the UI was not restarted. The tablet had most
  likely gone to sleep (USB network drops on suspend, idle delay 5 min)
  between the probe and the restart. ^[inferred] AppLoad does not list the
  app until the next UI restart.
- Later the same day the UI was restarted and alex confirmed the app
  is listed in AppLoad. The log shows it opened, its backend connected,
  and no QML error from its files. (A UI restart ends the backend with
  signal 15, which AppLoad logs as `QProcess::Crashed`: expected.)
- Not verified: a real login, Tailscale SSH
  and settings changes in userspace mode.

## Related

- [[synthesis/remarkable-tailscale-ui-options]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-github-client]]

## 2026-12-02: offline copy and lifecycle

**Offline.** The last good status is kept in `/home/root/.cache/tailscale-rm/status.json` (`TAILSCALE_RM_CACHE`). When the LocalAPI or the status read fails, the backend serves it with `offline: true` and its `syncedAt`; actions are never cached. The home header shows `synchro HH:MM` or `hors ligne · HH:MM`. The `cli home` mode used by the home-screen timer is unchanged.

Lifecycle after the 06:51 crash (see [[skills/remarkable-appload-backend-app]],
section "06:51 crash"): Close and the bottom-edge swipe call plain
`close()`; nothing calls `terminate()`. The backend ignores `-1`, never
exits on its own and parks with `for { time.Sleep(time.Hour) }` once the
socket ends; `log.Fatal` remains only in `cli` modes.
`TestBinarySurvivesClosedSocket` and `TestBinarySurvivesMissingSocket`
build the real binary and fail if it exits within 5 s (8 s for a missing
socket). The deploy script only copies files (staging + `mv`), never
kills a backend and never restarts the UI.

**On the device (07:10 to 07:15, one locked route per app, after the 07:05 UI restart).** Tailscale opened from the AppLoad launcher: Connected, exit node gateway, `synchro 07:13`; swipe up closed it to the launcher; xochitl up. Its backend was an earlier build still running (`tailscale.old`), so the 07:09 build (park loop) starts only after the next UI restart.
Not checked on the device: the offline header (needs the network cut), the Close button itself (the swipe was used), the builds installed at 07:09 (they load at the next UI restart).
