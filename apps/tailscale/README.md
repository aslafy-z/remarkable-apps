# Tailscale for reMarkable

A Tailscale client UI for the reMarkable 2, run as an
[AppLoad](https://github.com/asivery/rm-appload) application. It drives
the `tailscaled` already installed on the tablet (Vellum package, socket
`/run/tailscale/tailscaled.sock`); it does not install or configure
Tailscale itself.

## What it does

- **Home**: state (Signed out, Connected, Disconnected, Waiting for
  approval), this tablet's name, IPv4 and MagicDNS name, the exit node, the
  number of devices online, tailscaled's health warnings. Connect,
  Disconnect or Sign in from the first rail button.
- **Sign in**: tailscaled's login URL as a QR code. Sign in on the phone;
  the tablet goes on by itself, including when an admin has to approve the
  device.
- **Devices**: the tailnet's devices, online first, paged to the screen;
  All or Online only. A device page shows its addresses, OS, owner or tags,
  subnet routes, connection (direct or relay), traffic and key expiry, and
  can make it the exit node.
- **Exit node**: None or a device that offers it; Suggested asks
  tailscaled for the best one.
- **Settings**: subnet routes, Tailscale DNS, local network access with an
  exit node, Tailscale SSH, block incoming connections; switch between the
  accounts tailscaled knows; sign out (confirmed first).

Every control sits in one column on the right edge, stacked from the
bottom; Previous, Next, Back and Close keep their place. Swipes turn pages
(right on the first page goes back). Close and a swipe up from the very
bottom edge both stop the backend and close the app. The screen follows
changes of tailscaled's state and preferences made elsewhere (CLI, admin
console); the device list updates on Refresh, so the e-ink screen does not
redraw on every peer change.

When tailscaled does not answer, the home page keeps the last status read
from it, cached on the tablet in `/home/root/.cache/tailscale-rm/status.json`
(`TAILSCALE_RM_CACHE` overrides the directory). The header says
`synchro HH:MM` for a fresh status and `hors ligne · HH:MM` for the cached
one, HH:MM being when it was read. Actions (connect, settings, exit node)
are never cached and fail with tailscaled's error.

Close (rail button or a swipe up from the bottom edge) closes the window.
The backend stays running until the next UI restart, like other AppLoad
backends; it ignores AppLoad's terminate message and keeps running when
AppLoad's socket ends. `entry cli` commands are not affected.

tailscaled runs with `--tun userspace-networking` on the tablet: the
tailnet can reach the tablet, but the tablet's own apps do not go through
Tailscale. The app says so on the home page.

## Layout

- `backend/` is a Go program cross-compiled for the tablet. It talks to
  tailscaled with `tailscale.com/client/local`, pinned in `go.mod` to the
  version installed on the tablet (1.104.5): `daemon.go` is the part of the
  LocalAPI used, `app.go` the requests and the login, `snapshot.go` the
  status sent to the frontend, `appload.go` the AppLoad socket, `main.go` the
  message loop, `cache.go` the last good status.
- `ui/` is the QML frontend. `main.qml` owns the state and the exchange
  with the backend; the other files draw.
- `tests/` holds the frontend tests, a stand-in for the AppLoad QML module,
  shared fixtures and `shots/`, which renders every view to PNG files.

When Vellum updates tailscaled, bump `tailscale.com` in `backend/go.mod`
to the same version (`go get tailscale.com@vX.Y.Z && go mod tidy`).

## Tasks

```sh
mise run test                 # Go and QML tests
mise run shots                # build/shots/*.png
mise run deploy               # build, then copy the files to the tablet
mise run probe                # what the app would show, from the tablet
mise run logs                 # follow the tablet log
```

The deploy only copies files: a staging directory is moved in place once
complete. It never stops a running backend and never restarts the UI. A
backend that was running keeps its old binary until the app is closed;
AppLoad serves the new QML after its Reload button.

To remove the app: `ssh root@10.11.99.1 rm -rf /home/root/xovi/exthome/appload/tailscale`.
