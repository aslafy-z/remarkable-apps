---
title: >-
  reMarkable 2: TelltaleDNS client, and reaching the tailnet from a userspace tailscaled
category: skills
tags:
  - topic/remarkable
  - topic/dns
  - topic/tailscale
  - topic/qml
sources:
  - conversation:2026-12-02
created: 2026-12-02T05:55:00Z
updated: 2026-12-02T11:50:00+01:00
summary: >-
  TelltaleDNS client on the tablet (AppLoad, Go + QML): lab only on LAN and tailnet, so the companion dials through tailscaled's LocalAPI; 0.9.0 API facts for clients; local test node.
provenance:
  extracted: 0.8
  inferred: 0.2
  ambiguous: 0.0
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-streamline-admin-client]]"
    type: derived_from
  - target: "[[skills/remarkable-tailscale-appload-app]]"
    type: related_to
---

# reMarkable 2: TelltaleDNS client

Sources in `apps/telltale/`, AppLoad id `telltale`, companion
port 8453. The shell is the Streamline Ledger variant
([[skills/remarkable-streamline-admin-client]]) mirrored: rail on the right
edge, Previous / Next / Back at the bottom right next to it, row actions
right-aligned above them. Screens are data in `ui/Screens.js`. Server side:
TelltaleDNS itself, deployed in the lab.

## Where the lab instance is reachable

- TelltaleDNS 0.9.0 runs in the lab (controller `telltale-0`, three
  resolvers). Its HTTPRoute `telltale.home.example` is attached to the
  site-a, site-b and site-c gateways (local tier) and `vpn-gateway`
  (tailnet, `100.64.1.80`), not to the public gateway.
- Public DNS still resolves `telltale.home.example` to `public-edge`, which
  answers an empty 404. A client that is neither at home nor on the tailnet
  gets that 404, not a connection error.
- Lab names on the lab tailnet resolve through `coredns-vpn` at `100.64.1.53`
  (UDP only).
  The lab notes list the tailnets and their MagicDNS
  suffixes but no split DNS for `home.example`, hence the explicit resolver
  below. ^[inferred] The vpn gateway and `coredns-vpn` are on the shared
  lab tailnet (`tail0000b.ts.net`), not on the personal one: the tablet's
  Tailscale must be signed in to the lab tailnet for this path to work.

## Reaching the tailnet from the tablet

The tablet's tailscaled (Vellum 1.104.5) runs `--tun=userspace-networking`
with no SOCKS5 or HTTP proxy, so no process on the tablet has a route to
`100.x`. ([[skills/remarkable-tailscale-appload-app]])

- tailscaled's LocalAPI offers `POST /localapi/v0/dial` on
  `/run/tailscale/tailscaled.sock`: headers `Upgrade: ts-dial`,
  `Connection: upgrade`, `Dial-Host`, `Dial-Port`, `Dial-Network`. On
  `101 Switching Protocols` the Unix socket carries the TCP stream. This is
  what `tailscale nc` uses. It needs no extra Go dependency (about 60 lines
  in `backend/tsdial.go`).
- For an address that is not a tailnet route, tailscaled answers `200` with
  `Dial-Self: true` and `Dial-Addr`: the caller must dial itself.
- tailscaled resolves `Dial-Host` names itself, but with the OS resolver
  unless the tailnet has split DNS for the domain. The companion resolves
  lab names first with a Go `net.Resolver` whose `Dial` returns a ts-dial
  TCP connection to `100.64.1.53:53`. The returned conn must not be a
  `PacketConn`, so the Go resolver frames DNS for TCP.
- `auto` mode: tailnet first, direct on failure, and no tailnet attempt for
  60 s after a failure: with Tailscale logged out the attempt costs about
  4 s (`entry probe` took 4.5 s).

### Reaching the lab from the personal tailnet (checked 07:10)

On 2026-12-02 the tablet's Tailscale was signed in to the **personal**
tailnet (`tail0000a`), with `gateway` as exit node and subnet router for
`192.0.2.0/24` (the site-a LAN). The lab tailnet's `100.64.1.53` does not
answer from there. What works, all through tailscaled's ts-dial:

- DNS: `coredns-site-a` at `192.0.2.202` resolves `telltale.home.example`
  to `192.0.2.201` (the site-a gateway, to which the HTTPRoute is
  attached). It listens on **UDP only**, like every lab DNS LoadBalancer,
  so a TCP DNS query times out. ts-dial with `Dial-Network: udp` relays a
  UDP exchange over the stream, one datagram per write: the companion sends
  a hand-built A query and parses the answer (`udpLookup` in
  `backend/tsdial.go`).
- HTTPS to `192.0.2.201:443` through ts-dial (gateway's subnet route).
- `entry probe https://telltale.home.example` on the tablet: `200 OK in
  636ms`, `route: tailnet`.
- Order in `config.json`: `192.0.2.202:53,100.64.1.53:53`.

- After the 07:18 reboot (new binary serving): opening the app showed the
  pairing screen with the QR code and `https://telltale.home.example`; the
  pairing page answered from another device on the Wi-Fi; `entry probe`
  on the tablet reached the lab in 0.5 s by the tailnet route; Close left
  the home screen. Pairing itself needs a token created from alex's
  account (a write to the lab), so it was left to him.

## TelltaleDNS 0.9.0 API facts for a client

Checked against a local 0.9.0 node built from the tag.

- Auth: `Authorization: Bearer <token>`; tokens are created per user under
  Settings, API tokens (`/#/settings?tab=tokens`), scope `read`, `write` or
  `admin`. `GET /api/v1/auth/me` gives `username`, `role`, `via`.
- `GET /stats/summary?from=-1h|-24h|-7d`: queries, blocked, percents,
  `activeClients`.
- `GET /stats/timeseries?step=hour` (`second|minute|hour|day`, not `1h`):
  the hourly rollup lags, so on a fresh node the current hour is missing.
- `GET /stats/top?kind=domains|blocked|clients`: `client=` works only with
  `kind=domains`; `kind=clients&hour=rolling` gives exact counts, names and
  groups of the last hour.
- `GET /queries`: `status`, `statusNot=true` (allowed = `status=blocked&statusNot=true`),
  `group`, `client`, `name` (substring), `limit` up to 1000, cursor paging.
- `GET /explain?name=&client=` gives a one-line `summary` of the decision.
- Writes with a `write` token, no `If-Match` needed:
  `PUT /rules/{id}` with `{action, domain, devices|groups, forMinutes, note}`
  (devices are configured names, IPs or CIDRs; a router-given name is
  refused with 422); `POST /blocking/pause {minutes, group}` and
  `/blocking/resume {group}`. There is no per-device pause: the closest is
  pausing the device's group. Write answers carry an `impact` sentence.
- Unknown API routes answer `problem+json` 404, which tells a real
  TelltaleDNS 404 from a proxy's empty one.

## Testing without the lab

`tests/local-telltale.sh <binary> <dir>` starts a throwaway node with one
group per lab site (networks `127.0.N.0/24`), two named devices, two inline
block lists and local records, creates the first admin through the setup
token, makes a `write` token and sends traffic with `dig -b 127.0.N.x`. The
screenshot run (`mise run shots`) performs real writes (allow rule, site
pause) against it, never against the lab. Building 0.9.0 from the tag took
8 min (`cargo build --release -p telltale`).

## Gotchas

- A QML id named `top` (here a component of the home screen) silently
  shadowed the `top` anchor line: the three "top" tables stayed empty.
  `qmllint` reports it as `id-shadows-member`. Already noted as a rule in
  [[skills/remarkable-appload-qml-app]]; it bit anyway.
- The search keyboard copied from Streamline had no `.` key: domains need
  it.

## Deploying among other agents

At 05:41 on 2026-12-02 the tablet rebooted: a UI restart killed the backends
of open apps (library, telltale, agenda), AppLoad wrote to their dead
sockets and xochitl crashed. Rules since then (enforced by
`tools/restart-ui.sh`, which refuses with exit 7 or, with
`--wait`, waits until every AppLoad app is closed):

- `scripts/deploy.sh` never kills a running backend. It swaps the app
  directory (the running process keeps the old binary) and warns that the
  app must be closed before any UI restart.
- No deploy or restart after a reboot until the user has triple-pressed
  power and xovi is back:
  `cat /proc/$(pidof xochitl)/environ | tr '\0' '\n' | grep LD_PRELOAD`.

## Checked on the device (2026-12-02, 06:05 to 06:15)

Method from [[skills/remarkable-screenshot-and-tap-over-ssh]]. The lab is
unreachable from the tablet (Tailscale logged out), so the tablet was paired
for the test with the local 0.9.0 node on the PC through a reverse SSH
tunnel (`ssh -R 26853:127.0.0.1:26853 root@10.11.99.1`, then
`entry pair http://127.0.0.1:26853` with the token on stdin). The test
pairing was removed afterwards.

- Seen working with real answers: app opened from the home icon, home
  screen (figures, chart, totals, sites, tops), log (all, allowed), a query
  detail with the explain line, device list, device detail (identity, top
  domains, blocked names), the site pause action (toast "done", then the
  Pauses tab shows it), quick rules (empty), lists.
- Two defects found on the device, fixed and covered by tests:
  - **One tap on the rail counted twice.** Tapping a section made the rail
    rebuild under the finger, and the same tap also hit the tab that took
    its place (System opened on Upstreams, Log on Allowed), with two
    overlapping loads. A shared `ui/Guard.js` drops a second tap within
    300 ms. Not seen in the PC harness, where a synthetic click is
    delivered once. ^[inferred] Probably affects every app whose rail
    expands under the finger.
  - The 24 h chart counted the last hour twice when the last 60 minutes
    fell in the previous hourly bucket: the current hour now only gets
    what exceeds that bucket.
- Re-checked at 06:24 after the shared reboot, in one batched route
  (lock, taps and screenshots, release, then read): Log opens on All,
  System on Nodes, Rules on Quick rules, so the doubled tap is gone; a row
  detail and Back work; the swipe up from the bottom edge closes the app.
  The home screen was captured while still loading, so the chart fix is
  seen in tests only.
- After the reboot the AppLoad strip on the home screen did not scroll to
  TelltaleDNS with an injected swipe; the app was opened through the
  sidebar, AppLoad, then its icon.
- Paired with the lab from the phone at 11:45 (user's own token, role
  admin). Through the companion, auth/me, summary, cluster and blocking
  answered with lab data in 0.1 to 0.4 s, route tailnet.
- Not checked on the device: the lab views on screen, allow and block rules from a log row, the search keyboard,
  swipes, the bottom-edge close.

## Companion lifetime and offline mode

- **The companion never exits by itself.** Exiting on Close through
  `AppLoad.terminate()`, on AppLoad's `-1` or EOF, or after an idle delay
  was tried and reverted: at 06:51 on 2026-12-02 a Close that called
  `terminate()` (in the Tailscale app) made its backend exit, AppLoad then
  failed to send a message header, glibc reported "double free or
  corruption", xochitl crashed and the tablet rebooted. Close is a plain
  `close()`; `watchAppLoad` keeps reading the socket and ignores every
  message; a test checks it survives `-1` and EOF without exiting. The
  cost is one idle backend per opened app until the next reboot.
- Two other exit paths were removed with it: `log.Fatal` when serving
  failed, and `/local/quit`, by which a new instance asked an old one
  holding the port to exit. Under AppLoad the process now ends its `main`
  in `for { time.Sleep(time.Hour) }`. An empty `select {}` or a receive on a
  channel nobody writes would not do: with no other runnable goroutine the
  Go runtime aborts with "all goroutines are asleep - deadlock", an exit.
  `backend/alive_test.go` runs the built binary against a socket that
  closes at once, a missing socket and a taken port, and checks it still
  runs after 5 s.
- Offline: every GET that answered 200 is stored as the last good answer
  (`cache/` next to the credentials, 300 files, cleared on sign-out). When
  the server is unreachable (network error, a proxy's 404, a 5xx other than
  503) the companion serves it with `X-Telltale-Cached: <unix time>`; the
  header then reads `HORS LIGNE · HH:MM`, otherwise `SYNCHRO HH:MM`. Writes
  are never served from the cache. The screenshot run stops the local node
  before its last shot to render the offline home screen.
- Offline mode installed by copy at 06:54 (with the revert above), live
  after the next shared reboot, not yet checked on the device.

## State on 2026-12-02

- Go tests and QML tests (28) pass; 27 screenshots against the local node.
- Installed on the tablet, paired with the lab (11:45, via the phone page).

## Related

- [[skills/remarkable-streamline-admin-client]]
- [[skills/remarkable-tailscale-appload-app]]
- [[skills/remarkable-app-ux-preferences]]
