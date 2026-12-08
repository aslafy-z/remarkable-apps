---
title: >-
  reMarkable 2: how to give Tailscale a native-looking UI
category: synthesis
tags: [topic/remarkable, topic/tailscale, topic/qml, topic/networking]
sources:
  - conversation:2026-12-02
  - https://tailscale.com/kb/1325/device-web-interface
  - https://tailscale.com/kb/1080/cli
  - https://tailscale.com/kb/1112/userspace-networking
  - https://tailscale.com/kb/1193/tailscale-ssh
  - https://pkg.go.dev/tailscale.com/client/local
created: 2026-12-02T05:10:00Z
updated: 2026-12-02T06:30:00Z
summary: >-
  Tailscale on the reMarkable 2 (Vellum package, userspace networking, logged out) and the options for a UI: AppLoad app with a Go backend over the CLI, QR login, optional QMD hook. Research only.
provenance:
  extracted: 0.7
  inferred: 0.3
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: related_to
  - target: "[[skills/remarkable-app-ux-preferences]]"
    type: related_to
---

# reMarkable 2: how to give Tailscale a native-looking UI

## Context

Tailscale is installed on the tablet of [[entities/remarkable-2-tablet]] but
has no UI: only the `tailscale` CLI over SSH. The question was whether a UI
can be added that fits the stock interface. Research only: nothing on the
tablet was changed, every reading below is read-only (`systemctl cat`,
`tailscale version|status|debug prefs|--help`).

## State on the tablet (read 2026-12-02)

| Item | Value |
|---|---|
| Package | Vellum (`/home/root/.vellum/bin/tailscale`, `tailscaled`), not on `PATH` |
| Version | 1.104.5 (go1.27.3) |
| Unit | `/etc/systemd/system/tailscaled.service`, enabled, `Restart=on-failure`, `Requires=home.mount` |
| Flags | `/home/root/.vellum/etc/default/tailscaled`: `PORT=41641`, `FLAGS="--tun userspace-networking"` |
| State | `/home/root/.local/var/lib/tailscale/tailscaled.state` |
| Socket | `/run/tailscale/tailscaled.sock` |
| Login | `Logged out.`, `WantRunning: false`, `ControlURL` empty (default server) |
| TUN | `/dev/net/tun` absent, hence userspace mode |
| Memory | `tailscaled` shows 577 MB virtual in `ps` (virtual, not resident) |

## Finding: what the UI can drive

Three control surfaces exist. All of them need a process outside QML,
because QML cannot open a Unix socket or run a command.

1. **The CLI** (`tailscale ... --json`). Version always matches the daemon.
   Useful commands: `status --json` (format marked "subject to change"),
   `login --qr` (prints a QR for the login URL, `--qr-format small|large`),
   `up`/`down`, `set` (changes only the flags given: `--exit-node`,
   `--exit-node-allow-lan-access`, `--accept-routes`, `--ssh`,
   `--webclient`, `--hostname`), `exit-node list|suggest`, `switch --list
   --json` (alpha), `logout`.
2. **LocalAPI** through `tailscale.com/client/local`. Methods documented
   as stable: `Status`, `StatusWithoutPeers`, `GetPrefs`, `EditPrefs`,
   `StartLoginInteractive`, `SetUseExitNode`, `SwitchProfile`. Unstable:
   `WatchIPNBus` (which is how the login URL arrives), `DoLocalRequest`.
   Raw `/localapi/v0/*` paths are not documented. The Go module must be
   pinned to the daemon version (v1.104.5); pkg.go.dev shows v1.106.x.
3. **`tailscale web`**, the built-in web client (`--listen`, default
   `localhost:8088`, `--readonly`, `--prefix`, `--cgi`, `--origin`). Meant
   for NAS boxes. The tablet has no browser, so it only helps from a phone
   or PC, and changes there need a check-mode sign-in.

> [!note] Built on 2026-12-02
> The app exists: `apps/tailscale/`, see
> [[skills/remarkable-tailscale-appload-app]]. While building it the
> backend moved from the CLI to `tailscale.com/client/local` (reason in
> that page): the CLI cannot toggle `WantRunning` without `tailscale up`'s
> "mention every non-default flag" check.

## Decision: recommended shape (first plan)

An **AppLoad app with a Go backend that wraps the CLI**, built like
[[skills/remarkable-appload-backend-app]], laid out per
[[skills/remarkable-app-ux-preferences]].

Why the CLI rather than `client/local`: ^[inferred]
- no version skew with the Vellum-packaged daemon after an update;
- JSON outputs cover status, prefs and exit nodes;
- a smaller binary than one that links the Tailscale client packages.
- `client/local` stays the fallback if live updates are needed
  (`WatchIPNBus`), accepting its unstable label.

Screens (one hand, controls in one zone, swipe up from the bottom closes):

1. **Home**: big state line (Connected / Stopped / Logged out / Needs
   login), tailnet name, own `100.x` IP and MagicDNS name, one toggle
   Connect/Disconnect (`up` / `down`).
2. **Login**: runs `tailscale login`, reads the `https://login.tailscale.com/a/...`
   URL and shows it as a large QR rendered by the backend. Validation happens
   on the phone, which is the sign-in style alex already chose for the
   Streamline and GitHub apps. Poll `status --json` until `BackendState`
   is `Running`.
3. **Peers**: list from `status --json` (`Peer` map: name, IP, online,
   OS, last seen), drill-down to a detail page.
4. **Exit node**: list, "Suggested", "None", plus the LAN-access toggle.
5. **Settings**: accept routes, Tailscale SSH, hostname, account
   switch (`switch --list --json`, two tailnets exist), Log out (confirm, away from Back).

### Making it feel integrated

- **Sidebar entry**: already done for every AppLoad app by
  [[skills/remarkable-appload-apps-in-sidebar]].
- **Status in the stock UI**: a QMD patch could add a row in the stock
  Settings (or a small badge near the Wi-Fi indicator) that reads a state
  file written by the backend and opens the app on tap. Deeper and more
  fragile across firmware updates; second step, after the app.
  ^[inferred]
- Look: reuse stock fonts and the dense "Ledger" style of the other apps.

## Constraints and traps

- **Userspace networking**: inbound connections to the tablet work through
  tailscaled's netstack ^[inferred, not tested], but the tablet's own apps
  (xochitl, AppLoad backends) cannot reach tailnet addresses unless they go
  through a proxy started with `--socks5-server` /
  `--outbound-http-proxy-listen`. Adding those flags is a config change
  (not done). The UI should say "reachable from the tailnet" and not imply
  that the tablet can browse it.
- Tailscale SSH: the docs do not say whether the server side works in
  userspace mode. Unverified.
- `/` is 91 % full: the backend and any QR asset stay under `/home/root`.
- BusyBox: `head -5` fails, use `head -n 5`.
- Restarting `tailscaled` drops Tailscale SSH sessions; restarting
  xochitl more than 4 times in 10 min reboots the tablet (see
  [[skills/remarkable-app-ux-preferences]]).
- The xovi drop-in is a tmpfs, so the app vanishes after a reboot until the
  triple power press; `tailscaled` itself is a normal enabled unit and
  survives. ^[inferred]

## Not verified

- No UI was built. No login, `up`, or `set` was run.
- Inbound reachability and Tailscale SSH in userspace mode.
- Exact text printed by `tailscale login` on 1.104.5 (parse defensively,
  or use `--qr` output only as a fallback).

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-appload-apps-in-sidebar]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-github-client]] (QR sign-in from the phone)
