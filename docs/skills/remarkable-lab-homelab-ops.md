---
title: >-
  reMarkable 2: Lab, homelab operations app (ntfy, GoAlert, Kener, ArgoCD, Forecastle)
category: skills
tags:
  - topic/remarkable
  - topic/homelab
  - topic/go
  - topic/qml
sources:
  - conversation:2026-12-02
created: 2026-12-02T06:40:00Z
updated: 2026-12-04T16:00:00Z
summary: >-
  Lab app in apps/lab: how each home.example source is read without typing secrets (GoAlert query-bound API key, ntfy token, Kener page data, kube proxy), UI, tests, device state.
provenance:
  extracted: 0.85
  inferred: 0.15
  ambiguous: 0
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-streamline-admin-client]]"
    type: derived_from
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: related_to
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
  - target: "[[skills/remarkable-homelab-diagnostics-and-briefing]]"
    type: related_to
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Lab, homelab operations app

AppLoad app `lab` in `apps/lab/`, built 2026-12-02 for the
tablet described in [[entities/remarkable-2-tablet]]. It shows the
home.example homelab: ntfy inbox, GoAlert alerts and on-call (with
acknowledge and close), Kener status page, ArgoCD applications and the
Forecastle service list, plus a home page summarising them. Alertmanager is
left to the Kube app ([[skills/remarkable-eink-touch-app-ux-rules]]).

Shape copied from the Streamline Ledger variant
([[skills/remarkable-streamline-admin-client]]): a Go companion on the
tablet answers the QML over `http://127.0.0.1:8393` and serves the phone
pairing page; the rail is on the right edge as the user asked for the Kube
app. The companion builds every row (title, second column, status word,
figure, detail sheet with fields, actions and a QR code), so the QML only
draws them and the Go tests cover the content.

## How each source is read

| Source | Path | Credential |
|---|---|---|
| GoAlert v0.35 | `POST /api/graphql`, `Authorization: Bearer` | GraphQL API key bound to one document |
| ntfy v2.38 | `GET /<t1,t2>/json?since=24h` stream, `/v1/account` | access token created in the web app |
| Kener 4.2.2 | `/__data.json`, `/dashboard-apis/monitor-bars`, `/dashboard-apis/notifications`, `/incidents/<id>/__data.json` | none, public page |
| ArgoCD v3.6 | `GET /apis/argoproj.io/v1alpha1/applications` on the API server | kubeconfig of the Kube app |
| Forecastle | `GET /api/v1/namespaces/forecastle/services/http:forecastle:80/proxy/api/apps` | same kubeconfig |

### GoAlert API keys hold their query

Read from `apikey/middleware.go` at v0.35.0: a GraphQL API key stores one
query document; a request whose `query` differs is refused with
`invalid_query`, and an **empty** `query` is filled in from the key. So:

- the pairing page shows the document (with a Copy button) to paste when
  creating the key in Admin, API Keys; the tablet sends only
  `operationName` and `variables`;
- one document may hold several operations: `LabAlerts` (alerts by status
  and schedules with their shifts for 7 days), `LabAlert` (log and
  metadata), `LabUpdate` (`updateAlerts` to acknowledged or closed). One
  key reads and writes;
- the key's context has a role but no user ID, so `currentUser` and
  per-user queries are not usable. ^[inferred]

Acknowledge and close were tested against the fake GoAlert only (the user
asked for no write to production); the real key and real GraphQL schema
validation of the document are unverified.

### Kener without a key

Kener has no external auth (per the lab's deployment notes), and
its `/api/v4` needs an API key. The public page's own endpoints are enough.
`__data.json` is SvelteKit's "devalue" encoding: a flat array where objects
and arrays hold indexes into it, root at 0, `["Date", iso]` for dates,
negative numbers for undefined/NaN. A 60-line decoder (`devalue()` in
`backend/kener.go`) turns it into maps. The page data gives `monitorTags`
and the status summary; monitor-bars gives name, status, uptime and daily
counts.

Found while checking: on 2026-12-02 the status page listed 842 incidents
with no end date, the oldest from March 2026: the bridge that feeds Kener
from alerts apparently never resolves them. ^[inferred]

### ArgoCD and services through the kubeconfig

The ArgoCD Keycloak client is public with PKCE, but its redirect URIs are
`https://argocd.home.example/auth/callback`, `http://localhost:8085/...` and
`argocd://...`: a login started by the tablet cannot land anywhere the
tablet can read. The Application custom resources carry the same sync and
health status, and the Kube app already pushed a client-certificate
kubeconfig (`/home/root/.kube/config`, API server on a public address), so
the companion reads them with GET only. Forecastle's own `/api/apps` is
reached through the API server's service proxy, which also avoids its
oauth2-proxy.

Problems: not `Synced`, not `Healthy`, a failed last operation, or a
condition whose type ends in `Error`. 19 apps carried
`SharedResourceWarning` (namespace shared by several apps), which is noise;
`ComparisonError` (OCI `deploy-local` sources) is a problem.

The services list probes each URL from the tablet: `up`, `not routed` (the
gateways answer 404 for a host not exposed on that tier), `timeout`,
`no route`, `HTTP 5xx`. From the tablet's Wi-Fi on 2026-12-02: 17 of 40
answered; every local/vpn-only service was `not routed`.

## Diagnostics and incident briefing (2026-12-04)

ArgoCD, GoAlert and Kener rows that need a look carry a French cause line
(in place of the second column and as the detail's first `Cause` field),
from `backend/diag.go` with fixtures in `backend/testdata/diag`. The home
page opens on the Haiku briefing shared with the Kube app when the Croquis
key is on the tablet; a tap opens the row in its list, and the briefing
never acknowledges or closes anything. `/local/home` now answers
`{cards, brief, targets}`. Details in
[[skills/remarkable-homelab-diagnostics-and-briefing]].
- Device check 2026-12-04 16:10: home with the shared briefing, incident
  tap to the ArgoCD row (`cilium`) with its cause line and `Cause` field,
  Close. GoAlert rows not seen (not paired).

## Reachability from the tablet

- The tablet's Tailscale runs in userspace networking, so its own apps do
  not go through the tailnet (shown by the Tailscale app). GoAlert
  (`oncall.home.example`, tiers local and vpn) is therefore reachable only
  when the tablet is on the home LAN, unless the companion dials through
  tailscaled like [[skills/remarkable-telltale-dns-client]] does. Not done.
- ntfy, Kener and the Kubernetes API answer from anywhere.

## UI

- Sections in the right rail with tabs under the open one and a count badge
  (unacked alerts, urgent messages, monitors down, apps with problems);
  Close at the top, Refresh at the bottom next to Back, Previous, Next.
- Lists of 20 dense rows in four columns; a detail panel under the list
  with fields, actions right-aligned near the rail and a QR code for the
  web page of the item.
- Drill stack: alert log, schedule shifts, ntfy topic, ArgoCD resources;
  swipe right on the first page goes back.
- Close asks for a second tap; Acknowledge does not.
- Filter with the AZERTY keyboard from Streamline; swipe up from the bottom
  edge closes.
- The frontend polls `/local/state` every 5 s; a revision that changes on
  each ntfy message reloads Home, Inbox and Setup.

## Testing

- `backend/fake.go` plays all five services on one local server; Go tests
  use it, and `entry demo` serves the UI against it.
- `mise run test`: 17 Go tests and 27 QML tests (the real `Main.qml`
  driven against `entry demo`, with real taps and swipes).
- `mise run shots`: 23 screenshots at 1404 x 1872.
- `entry cli <section> [tab]` printed the real Kener, ArgoCD and
  Forecastle views from the laptop and over SSH from the tablet.

## Device state on 2026-12-02

Checked on the tablet at 05:57 with `rm-lock`, `rm-tap` and
`rm-screenshot` ([[skills/remarkable-screenshot-and-tap-over-ssh]]), build
of 05:38 (port 8391):

- Opened from the home grid; Home with real data (status page 0/9 up,
  843 open incidents, ArgoCD 9 of 82, services 17/40 from the tablet).
- Status, Monitors and Incidents with the incident detail fetched live
  (state, affected monitor); ArgoCD Problems, detail with QR code,
  Resources drill (15 rows); swipe right back to the list; Services with
  detail; Setup with the pairing QR code; Close returned to the home grid.
- Defects seen there and fixed in the 06:00 build: every list opened row 1
  by itself (Go zero value of `View.Open`); the last detail field was cut
  (field rows taller than the step used to fit them); monitor type `NONE`
  shown raw; `INVESTIGATING` and `local+vpn+public` truncated.
- Not checked on the device: Alerts and Inbox with data (not paired),
  acknowledge and close against the real GoAlert, the pairing page on a
  phone, the 06:00 build itself (it loads at the next UI restart).
- One tap on Setup was ignored and worked when repeated. ^[ambiguous]

Second check at 06:26, build of 06:00 (port 8393) after the 06:15 reboot,
run as one batch (`scripts/check-device.sh <icon x> <icon y>`, lock held
only for the route): Home, Alerts and Inbox (not paired message), Monitors
with no row opened by itself, monitor detail with every field whole,
Incidents with `INVESTIGATING` in full and the live incident detail,
ArgoCD Problems, detail, Resources drill, swipe back, Services
(`lan+vpn+web`), Setup with the pairing QR code on :8393, Close. After
Close no Lab backend was running: `terminate()` from the frontend stopped
the companion and xochitl stayed up that time; the same path crashed
xochitl at 06:51, so it was removed (see below).

Screenshots taken right after a reboot were garbled until `rm-screenshot`
learned that the frame address moves at each xochitl start; one of them
looked like an open book and was misread as the user reading.

## Companion lifecycle

AppLoad 0.4.2 (`src/management.cpp`) keeps a backend after its window
closes; only `terminate()` (long press on the window's X) or a UI restart
stops it.

**A backend must never go away while xochitl runs.** At 06:51 on
2026-12-02 Close in the Tailscale app called `terminate()`, the backend
exited, AppLoad logged "Failed to send message header", then "double free
or corruption", xochitl crashed and the tablet rebooted. Lab had shipped
the same two mechanisms (terminate() on Close, then a companion exiting
on socket end, terminate message or 5 idle minutes); its one clean exit at
06:26 (`Process for "lab" finished with exit code 0`) was luck in a race,
not proof. Both were removed: Close and the closing swipe emit plain
`close()`, and `backend/main.go` only drains the AppLoad socket, ignoring
-1 and staying up after the socket ends. The companion stops with the UI;
a reboot through `rm-restart-ui --reboot` clears idle backends.

Other ways a Go companion can exit, all closed in Lab: `log.Fatal` when
the HTTP port is taken (now `serveForever` retries every 10 s), an HTTP
route that calls `os.Exit` to make an older instance quit (removed), and
a panic in a goroutine (goroutines go through `safeGo`, which logs the
panic). An empty `select{}` or a receive nobody sends to would also end
the process with Go's "all goroutines are asleep" panic; Lab's HTTP
server keeps it runnable, and `main` ends in `for { time.Sleep(time.Hour) }`
with the server in its own goroutine. The only `os.Exit` left is the `cli`
mode. Two tests build the real binary, take its HTTP port, and check it
is alive after 5 s: one against an AppLoad socket that closes right after
accept, one with no socket at all. The first fails if an `os.Exit` is put
back after the socket ends.

## Offline cache

`fetch()` in `backend/offline.go` wraps every source read: a success is
written to `/home/root/.config/lab-rm/cache/<key>.json` with its time; a
network failure returns that copy without error and marks the source
offline. ntfy keeps its messages and the last time the stream was up in
`cache/ntfy.json` (written 2 s after the last change). Views and home
blocks carry `synced`: `synchro 06:40`, `synchro live` for ntfy, or
`hors ligne · 06:40`, shown in the title strip and at the top right of
each block. A missing key or kubeconfig never falls back to old data.
Tested by reading a fake lab once, closing it and starting a new companion
on the same directory.

AppLoad also keeps serving the QML registered at its last scan: reopening
the app after a deploy showed the previous build, so a new build becomes
visible only after a UI restart (or Reload).

The port moved from 8391 to 8393 after finding that Agenda also uses 8391
for its pairing page.

## Mistake to avoid

At 05:41 the tablet rebooted during this app's first deploy: the
`RM_RESTART=1` path ran the then-current `rm-restart-ui`, which stopped the
backends of open apps (library, telltale, agenda) before restarting;
xochitl crashed and `remarkable-fail` rebooted. The deploy script now never
kills a backend and the restart tool waits until every app is closed (see
[[skills/remarkable-app-ux-preferences]]). If `pidof entry` shows Lab's
backend, the deploy copies the files and the user closes the app before
any restart. No deploy or restart while xovi is missing:
`cat /proc/$(pidof xochitl)/environ | tr '\0' '\n' | grep LD_PRELOAD`.
Also: pick a companion port by
grepping the other apps' sources, not only the shared notes.

## Related

- [[skills/remarkable-homelab-diagnostics-and-briefing]]

- [[skills/remarkable-streamline-admin-client]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-telltale-dns-client]]
- [[skills/remarkable-app-ux-preferences]]
- [[entities/remarkable-2-tablet]]
- [[synthesis/eink-constraints-x-llm-tablet-integration]] — synthesis
