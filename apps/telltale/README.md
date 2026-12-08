# TelltaleDNS for the reMarkable 2

A client for a [TelltaleDNS](https://github.com/paimonsoror/telltaledns)
resolver that runs on a reMarkable 2 through AppLoad (app id `telltale`).
Built and tested against TelltaleDNS 0.9.0, the version the lab runs.
Nothing is deployed beside the server, and the server needs no change.

## What it does

| Section | Content | Actions |
|---|---|---|
| Home | queries per second, last hour (queries, blocked share, cache hits, devices), last 24 hours hour by hour, 1 h / 24 h / 7 d totals, sites (groups) with their pause state, cluster nodes, top domains, top blocked, top devices | every block opens its screen |
| Log | the 200 newest queries: all, blocked, allowed; by site; search on the name | allow (device for 1 h, site, everywhere), block (device, everywhere), open the device |
| Devices | active devices of the last hour, named devices, sites | a device's queries and blocked queries, its identity, top domains and blocked names; pause a site 15 min or 1 h, resume |
| Rules | quick rules, blocking pauses | remove a rule made through the API, resume a pause |
| System | nodes (or the standalone host), lists, upstreams, account | sign the tablet out |

Writes are the ones TelltaleDNS 0.9.0 offers to an operator token:
`PUT /api/v1/rules/{id}` (allow or block a domain for a device address, a
group or everyone, optionally for a while) and
`POST /api/v1/blocking/pause|resume` (per group or everyone). The API has no
per-device pause: pausing applies to the device's group, which is a site in
the lab. Actions that last ask for a second tap.

Offline: the companion keeps the last good answer of every read in
`/home/root/.config/telltale-rm/cache/` (300 answers at most, cleared on
sign-out). When the server or the network is unreachable it serves that
answer instead, and the header shows `HORS LIGNE · HH:MM` (when it was
fetched) instead of `SYNCHRO HH:MM`. Actions need the server.

The companion never exits by itself: a backend that goes away while AppLoad
still writes to it crashes the tablet UI. It stops with the UI or a reboot.

The log and the devices list refresh every 30 s on their first page, the
home screen every 60 s, while no detail is open.

Controls sit along the right edge and at the bottom right: the rail
(sections, tabs, Refresh), then Previous, Next and Back next to it, then the
filters and the actions of an open row. Swipes: left or up for the next page,
right or down for the previous one, right on an open detail to go back, and
up from the very bottom edge to close the app.

## Reaching the lab

`https://telltale.home.example` is routed on the home gateways (local tier)
and on the tailnet (vpn tier) only. From anywhere else the public DNS name
leads to the public edge, which answers 404.

The tablet's `tailscaled` runs in userspace-networking mode, so the kernel
has no route to the tailnet. The companion reaches it through tailscaled's
LocalAPI dial endpoint (the mechanism behind `tailscale nc`), and resolves
lab names through the same path with the DNS servers of `TELLTALE_DNS`,
tried in order: the home LAN's (`192.0.2.202`, reached through the
`gateway` subnet router of the personal tailnet) and the lab tailnet's
(`100.64.1.53`). Both answer on UDP only. In `auto` mode (the default) it
tries the tailnet first and falls back to a direct connection, skipping the
tailnet for a minute after a failure. The route used shows on the home
screen ("via tailnet" or "via direct") and in `mise run probe`, with the
tailnet error when there is one.

So the tablet needs one of: the home Wi-Fi, or Tailscale signed in to the
personal tailnet with `gateway` routing `192.0.2.0/24`, or to the lab
tailnet.

## Signing in

The tablet cannot run the Keycloak login itself. It borrows the phone's
session instead:

1. The tablet shows a QR code that points to a page it serves on the local
   network (`http://<tablet>:8453/p/<one-time code>`).
2. The page links to TelltaleDNS's API tokens page
   (`/#/settings?tab=tokens`), where the usual sign-in applies.
3. A token with the `write` scope (or `read` for a view-only tablet) is
   pasted into the page. The tablet checks it with `/api/v1/auth/me`, stores
   it in `/home/root/.config/telltale-rm/credentials.json` (mode 0600) and
   opens the dashboard.

The phone must reach both the tablet and TelltaleDNS. Without a phone, the
token can be handed over SSH (read from standard input):

```sh
mise run pair < token.txt
```

## How it is built

```
ui/        QML frontend, loaded by AppLoad inside the tablet's UI
  Screens.js  every screen as data: loaders, rows, detail sheets, actions
  Main.qml    shell, pairing screen, list, detail panel
  Dash.qml    home screen
backend/   companion service (Go, static armv7 binary), started by AppLoad
tests/     QML tests, screenshot harness, local TelltaleDNS node
scripts/   build, deploy, screenshots
```

The frontend only talks to the companion on `127.0.0.1:8453`. The companion
keeps the token, relays `/api/v1/*` to the server and serves the pairing
page. Its local endpoints answer the loopback interface only and require a
header a web page cannot send.

## Commands

```sh
mise run test     # companion and QML tests
mise run local    # throwaway local TelltaleDNS node with traffic (TELLTALE_BIN)
mise run shots    # render every screen against that node into build/shots
mise run build    # build/telltale
mise run deploy   # RM_RESTART=1 also restarts the tablet UI (rm-restart-ui)
mise run probe    # from the tablet: does the server answer, by which route
mise run logs
```

`shots` and `local` need a TelltaleDNS binary (`TELLTALE_BIN`, default
`build/telltaledns`), for example from `cargo build --release -p telltale` in a
checkout of the `v0.9.0` tag. The screenshot run performs real writes
(allow rule, site pause) against that local node only.

`deploy` writes `/home/root/.config/telltale-rm/config.json` from
`TELLTALE_URL` (default the lab), `TELLTALE_ROUTE` (`auto`, `direct`,
`tailscale`) and `TELLTALE_DNS` (default `100.64.1.53:53`).

## Requirements

On the PC: Go, Qt 6 (`qmake6`, `rcc`, `qml`), `rsvg-convert`, Python 3,
`dig`, `curl`. On the tablet: xovi with AppLoad, Wi-Fi, and for the lab from
outside the home, Tailscale signed in.
