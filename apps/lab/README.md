# Lab for the reMarkable 2

AppLoad application (id `lab`) to watch and operate the home.example homelab
from the tablet: ntfy inbox, GoAlert alerts and on-call, Kener status page,
ArgoCD applications and the Forecastle service list, with a home page that
summarises them.

## What it shows

| Rail section | Source | Tabs | Drill-down and actions |
|---|---|---|---|
| Home | all | | incident briefing (with the key), then one block per source, tap to open it |
| Alerts | GoAlert GraphQL (API key) | Open, Unacked, Closed, On call | alert log; Acknowledge, Close (tap twice); schedule shifts for 7 days |
| Inbox | ntfy (access token) | All, Urgent, Topics | messages of one topic; live stream, last 24 h kept by the server |
| Status | Kener public page data | Monitors, Incidents, Maintenance | 7 days per monitor; incident state, affected monitors, updates |
| ArgoCD | `applications.argoproj.io` through the Kubernetes API | Problems, All | resources of an application, off ones first |
| Services | Forecastle `/api/apps` through the API server's service proxy | All, Unreachable | address as QR code; whether the tablet gets an answer from where it is |
| Setup | | | pairing QR code, state of each source, forget a token |

Every detail with a web page carries a QR code to open it on the phone.
Alertmanager is not here: the Kube app covers it.

ArgoCD Applications counted as problems: not synced, not healthy, a failed
last operation, or a condition whose type ends in `Error`. Warnings such as
`SharedResourceWarning` are shown in the detail but are not problems.

## Diagnostics

A row that needs a look shows, in place of its second column and as the
first field (`Cause`) of its detail, one line in French computed from the
data the companion already reads, without AI (so from the disk cache too
when offline):

- ArgoCD: a failed sync with its time and message; an error condition with
  the innermost gRPC description; for a degraded or missing app, the
  failing resource (or the resources ArgoCD names in "Caused by"); for an
  app out of sync, the count and kinds of the drifted resources
  ("OutOfSync : 3 ressources (2 Deployment, 1 ConfigMap)").
- GoAlert: acknowledged or not, open for how long, escalation step and
  pass, last escalation.
- Kener: down or degraded since which day (no minute up in the daily
  bars), or the minutes down and degraded today.

Rules in `backend/diag.go`, one fixture each in `backend/testdata/diag`
(the service's own JSON and the expected line). A status no rule knows
shows itself.

## Incident briefing

When `/home/root/.config/croquis/anthropic-key` exists (the Croquis app's
key), the home page starts with up to three incidents, each a title, the
chain of signals across sources (for example a node NotReady seen by the
Kube app, then a degraded ArgoCD app, then a GoAlert alert), the likely
cause, and a tap that opens the row in its list (`ouvrir`). An incident
whose object belongs to the Kube app says `dans Kube`. Without the key
nothing is shown, written or sent.

`backend/brief.go` is the same file as in the Kube app, and the briefing is
shared: each app writes its unhealthy things to
`/home/root/.local/share/homelab-brief/signals-<app>.json`, the other
app's are used when less than an hour old, and the set is hashed (source,
kind, name and a stable reason: one word per source, so an ArgoCD app
flipping between Progressing and OutOfSync does not change it; a signal
stays 10 minutes after it was last seen). Claude Haiku (`claude-haiku-5-5`) is called in the
background only for a new hash, never on a timer, at most every 3 minutes,
within a daily budget of 80,000 input and 10,000 output tokens shared by
both apps and shown under the title (counted before the call, settled
after; a failed set is retried after 30 minutes). Answers are kept per hash (30 newest),
so the last one shows offline. A single problem needs no model. When the
answer arrives the revision changes and the frontend reloads the home page.

Only names, kinds, reasons, start times and the diagnostic lines are sent,
through `redact()`. A GoAlert alert is named by the rule before the first
`:` of its summary and its `#id`; its summary, details, ntfy messages and
service URLs are not sent. Every Text of the frontend is plain text. The model picks signal numbers, a title and a cause; the steps are
rendered from the signals and nothing in the answer is run. The briefing
never acknowledges or closes anything. Writes are refused when `/home`
would keep less than 1.5 GB free; the directory stays under 5 MB.

## Layout

- `ui/` QML frontend: `Main.qml` (lists, detail panel, drill stack),
  `Rail.qml` (right edge), `Dash.qml` (home), `Detail.qml`, `Qr.qml`, and
  the shared pieces from the Streamline app (`Touch`, `Btn`, `Tag`,
  `EdgeClose`, `SearchKeys`, `qrcode.js`).
- `backend/` Go companion, shipped as `backend/entry`. It listens on port
  8393: `/local/*` answers the frontend only (loopback plus the `X-Lab-Rm`
  header), `/p/<nonce>` is the phone pairing page. It builds ready-made rows
  (`views.go`, `home.go`), so the QML only draws them. `diag.go` writes the
  diagnostic lines, `brief.go` the briefing.
- `backend/fake.go` plays every lab service on one local server for the Go
  tests, the QML tests and the screenshots (`entry demo`), with a canned
  briefing model (`LAB_DEMO_NOKEY=1` runs the demo without the key).
- `scripts/` build, deploy, probe, shots, frontend tests.

Credentials live in `/home/root/.config/lab-rm/credentials.json` (mode
600). The Kubernetes access reuses `/home/root/.kube/config`, installed by
the Kube app (`mise run kubeconfig` there); the companion only sends GET
requests with it.

## Pairing (on the phone, nothing typed on the tablet)

1. Phone on the same Wi-Fi as the tablet. On the tablet: Lab, Setup. Scan
   the code.
2. ntfy: in the ntfy web app, Account, Access tokens, create one, paste it
   on the page. Leave the topics empty to follow the account's
   subscriptions on ntfy.home.example, or list them.
3. GoAlert: Admin, API Keys, create a key (role User, an expiry date) with
   the query the page shows (Copy button), paste the token GoAlert shows
   once. GoAlert binds a key to one document, so the tablet sends only an
   operation name and variables. The same key lists, acknowledges and
   closes alerts.
4. Kener needs nothing (public page). ArgoCD and Services need the
   kubeconfig above.

Single sign-on is not used: the ArgoCD Keycloak client only allows
redirects to its own host and `localhost:8085`, and Kener has no external
auth. The tokens are created from Keycloak sessions on the phone instead.

GoAlert (`oncall.home.example`) and ArgoCD's web page are on the `local` and
`vpn` tiers only: the tablet reaches GoAlert from the home LAN or the
tailnet. ntfy, Kener and the Kubernetes API answer from anywhere.

## Tasks

```sh
mise run test      # Go tests, then QML tests against the demo companion
mise run shots     # screenshots of every screen in build/shots
mise run deploy    # build and install (RM_RESTART=1 to restart the UI)
mise run probe     # print every view as the tablet sees it, read only
mise run logs      # follow the tablet's AppLoad and companion logs
```

On-device check (screen lock held only for the route):
`scripts/check-device.sh peek`, read `build/device/00-start.png`, then
`scripts/check-device.sh <Lab icon x> <Lab icon y>` or
`scripts/check-device.sh abort`; read the screenshots afterwards.

`entry cli <section> [tab] [--json]` prints one view from a terminal, on the
PC (`LAB_RM_HOME=<dir>`) or over SSH on the tablet. It never writes to a
service. `entry cli brief` updates the briefing as the home page does (one
model call for a new set, only where the key exists) and prints it.

The deploy script restarts the UI only through
`tools/rm-restart-ui`, refuses when `/home` would keep
less than 1.5 GB free, and never stops a running companion: the new one
starts at the next UI restart or reboot.
