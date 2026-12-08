# Server BMC for the reMarkable 2

A client for a Supermicro BMC (the IPMI / iLO-style management controller of
the server) that runs on a reMarkable 2 through AppLoad (app id `bmc`). It
talks to the BMC's Redfish API, plus the web interface's console preview for
the screen capture. Nothing is deployed beside the BMC, and the BMC needs no
change.

## What it does

| Section | Content | Actions |
|---|---|---|
| Overview | power state, health, model, serial, CPU, memory, BIOS and BMC firmware, power draw (now, hour average and peak), CPU and system temperature, slowest fan, last console capture, sensors out of their limits, chassis intrusion, the 10 latest events | power on, shut down, reset, force off, locator light |
| Console | the server's screen, captured by the BMC | capture now, capture every 30 s |
| Power | every reset type the BMC allows, boot override, locator light | reset, NMI, boot from a device next boot or every boot, boot override then restart, clear the override, locator blink / light / off |
| Sensors | temperatures, fans, power supplies and power draw, voltages, with thresholds | filter to the sensors with a problem |
| Events | system event log (SEL), BMC log, newest first | filter to warnings and errors, search, clear the SEL |
| Hardware | processors, memory slots, drives (SMART failure prediction), host network ports, PCIe devices, firmware inventory | |
| BMC | controller, clock drift, BMC network, network services, accounts, sessions, this tablet | restart the BMC, end a session, sign the tablet out |

Actions that stop or reset something ask for a second tap. Power on does not.

Offline: the companion keeps the last good answer of every read in
`/home/root/.config/bmc-rm/cache/` and the last console capture in
`screen.png`. When the BMC is unreachable it serves those instead, and the
header shows `HORS LIGNE · HH:MM`. Actions need the BMC. Any action clears
the cache, since the state it described changed.

Controls follow the other tablet apps: the rail on the right edge (sections,
tabs, Refresh), Previous, Next and Back next to Refresh, the power buttons in
the same bottom strip on the overview. Swipes: left or up for the next page,
right or down for the previous one, right on an open detail to go back, and
up from the very bottom edge to close the app.

## Reaching the BMC

The BMC is at `https://192.0.2.8`, on the home network. The tablet's
`tailscaled` runs in userspace-networking mode, so the companion reaches the
address through tailscaled's LocalAPI dial endpoint (the mechanism behind
`tailscale nc`), which needs a subnet router for `192.0.2.0/24` on the
tailnet (`gateway`). In `auto` mode (the default) it tries the tailnet first
and falls back to a direct connection, which works on the home Wi-Fi. The
route used shows in the header ("via tailnet" or "via direct") and in
`mise run probe`.

The BMC's certificate is self-signed. The tablet pins the certificate it sees
at pairing (or at its first connection, for credentials stored over SSH) and
refuses any other one later. Re-pair after replacing the BMC's certificate.

## Signing in

1. The tablet shows a QR code that points to a page it serves on the local
   network (`http://<tablet>:8459/p/<one-time code>`).
2. The page asks for the BMC's address, a user and a password. The tablet
   checks them against Redfish, pins the certificate and stores them in
   `/home/root/.config/bmc-rm/credentials.json` (mode 0600).

A dedicated BMC account with the Operator role is enough for everything but
clearing logs and restarting the BMC.

Without a phone, over SSH, user on the first line and password on the
second (the BMC may be unreachable at that moment; the credentials are then
stored unchecked):

```sh
printf '%s\n%s\n' "$BMC_USER" "$BMC_PASSWORD" | mise run pair
```

## Console capture

Redfish has no screenshot. The companion signs in to the web interface
(`/cgi/login.cgi`), asks for a preview (`/cgi/CapturePreview.cgi`) and
downloads it (`/cgi/url_redirect.cgi?url_name=Snapshot`), sending the CSRF
token the top menu page carries when the firmware has one. That is the X10 /
X11 web interface; other generations may answer differently, and the console
screen then shows the BMC's error.

## How it is built

```
ui/        QML frontend, loaded by AppLoad inside the tablet's UI
  Screens.js  every screen as data: loaders, rows, detail sheets, actions
  Main.qml    shell, pairing screen, list, detail panel
  Dash.qml    overview
  Console.qml console capture
backend/   companion service (Go, static armv7 binary), started by AppLoad
  fake.go     a fake Supermicro BMC, for the tests and the screenshots
tests/     QML tests, screenshot harness
scripts/   build, deploy, screenshots
```

The frontend only talks to the companion on `127.0.0.1:8459`. The companion
relays `/redfish/v1/*` with the stored credentials. Two query parameters are
its own: `rm_expand=1` returns a collection with its members' bodies, and
`rm_follow=Drives` replaces arrays of links by the linked bodies. A PATCH gets
the resource's ETag in `If-Match`, which Supermicro requires. The local
endpoints answer the loopback interface only and require a header a web page
cannot send; the console image, loaded by an `Image` element that cannot send
headers, requires a per-process key instead.

The companion never exits by itself: a backend that goes away while AppLoad
still writes to it crashes the tablet UI.

## Commands

```sh
mise run test     # companion and QML tests, against the fake BMC
mise run fake     # the fake BMC on https://127.0.0.1:18443 (ADMIN / fakepass)
mise run shots    # render every screen against the fake into build/shots
mise run build    # build/bmc
mise run deploy   # RM_RESTART=1 also restarts the tablet UI (rm-restart-ui)
mise run probe    # from the tablet: does the BMC answer, by which route
mise run pair     # credentials over SSH, see above
mise run logs
```
