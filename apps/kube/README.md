# Kube for reMarkable

A Kubernetes browser for the reMarkable 2, in the spirit of k9s, driven by
touch: no keyboard is needed. It runs as an [AppLoad](https://github.com/asivery/rm-appload)
application and talks to the cluster directly from the tablet over WiFi.

## What it does

- Opens on a summary of the cluster: counts of nodes, pods and workloads
  with how many need attention, pods by status, latest warning events. Each
  of them opens the list it summarises.
- Lists any resource type, with the columns `kubectl get` prints, one page
  at a time. Context, namespace and kind are chosen in full-screen pickers;
  long pickers have a letter bar, and the kinds used last come first.
- Marks the rows that look unhealthy, can show only those (`Problems`), and
  filters on a part of the name typed on large on-screen keys (`Filter`).
- Says why an unhealthy row is unhealthy, in one line under its name and at
  the top of its overview (see Diagnostics).
- Opens the home page on an incident briefing that ties together what is
  wrong across the homelab, when the briefing key is installed (see
  Incident briefing).
- Opens an object on an overview laid out in parts: identity, containers of
  a pod as cards, conditions, plain spec and status fields, latest events.
  Its YAML and, for a pod, the last 500 log lines of a container (current
  or previous run, optionally reloaded every few seconds) are text pages.
- Drills down: a deployment, statefulset, daemonset, job, service, node or
  namespace opens its pods, a container card opens its logs, and Back walks
  the same way up.
- Offers the actions of a row on a long press, without opening it.
- Acts on the cluster, after a confirmation: delete a pod or a job, restart
  a deployment, statefulset or daemonset, scale a deployment or statefulset.
  Nothing else can be changed from the tablet.
- Remembers the context, namespace and kind it was last browsing.
- Keeps the last summary, lists and alerts it read on the tablet. When the
  cluster cannot be reached (no WiFi, away from home) it shows them, marked
  `offline · synced HH:MM`; otherwise headers say `synced` and the time of
  the read. Copies are in `~/.config/kube-appload/cache/`.
- Lists the alerts (`Alerts` on the home page): firing, silenced and
  inhibited ones from Alertmanager, pending ones from vmalert, grouped by
  severity then alert name. An alert opens on a page with its summary,
  description, runbook, start time and labels; its rail opens the pod,
  workload, node or namespace it names in the object views, and Back
  returns to the alert. `Silences` lists the active silences, read-only.
  The home page counts the firing alerts; those without a severity
  (Watchdog, InfoInhibitor) are listed but not counted.

Every control sits in one column along the right edge, stacked from the
bottom, so that a thumb resting on that edge reaches them by moving up and
down. The page buttons, Back and Close keep the same place in every view.

Gestures, with one finger, anywhere on the screen:

- swipe left or right: next or previous page of a list, a picker or a
  document;
- drag up or down: an object follows the finger (redrawn once, when the
  finger lifts), a list or a picker turns one page;
- swipe from the very bottom edge up over a fifth of the screen: closes the
  application;
- long press on a row: its actions.

The detector only watches the touches (`ui/SwipeArea.qml`) and leaves
vertical gestures that start at the top edge alone, so the gestures AppLoad
handles over an application, such as a swipe from the top, keep working.

## Diagnostics

Every unhealthy pod, node, persistent volume claim, deployment,
statefulset, daemonset, replicaset, job and ArgoCD Application gets a short
line in French computed from data the app already reads, without AI:
OOMKilled with the restart count, the time of the last kill and the memory
limit; CrashLoopBackOff with the exit code and the last log line of the
previous run; ImagePullBackOff classified (tag absent, registry refused or
unreachable); Pending summarised from the scheduler's message (nodes,
taints, affinity, resources, unbound PVC); a volume that does not attach or
mount; a failing readiness probe; a node NotReady and since when; a PVC
that does not bind; a workload's ready count and blocked rollout; a failed
job; an ArgoCD app that failed to sync, its failing resource, or its count
and kinds of drifted resources. A case no rule knows shows its raw reason.

The rules are a table in `backend/diag.go`; `backend/diagnostics.go`
fetches what they read: the whole objects (`includeObject=Object` on the
list), the warning events of the namespace, and for at most six crashed
containers per list the last five log lines, of which only the last one
is kept, redacted and clipped to 80 characters. The lines are part of the
cached list, so they show offline too. Each rule has a fixture in
`backend/testdata/diag` (object, events, log line, expected line).

## Incident briefing

When `/home/root/.config/croquis/anthropic-key` exists (the Croquis app's
key), the home page starts with a briefing: up to three incidents, each a
title, the chain of signals that make it (for example node NotReady, then
OSD pods Pending, then volumes not attached), the likely cause, and the
object a tap opens (Back returns home). An incident whose object belongs
to the Lab app says `dans Lab` and opens nothing here. Without the key
nothing is shown, written or sent.

The same briefing is shared with the Lab app (`backend/brief.go` is the
same file in both repositories). On each home refresh the app writes the
unhealthy things it sees (signals) to
`/home/root/.local/share/homelab-brief/signals-kube.json`, adds the Lab
app's signals when they are less than an hour old, and hashes the set
(source, kind, name and a stable reason: every pod is `unhealthy`, so a
pod cycling through its phases or a growing restart count does not change
it). A pod counts after 5 minutes unhealthy, so a rollout does not either,
and a signal stays 10 minutes after it was last seen. Claude Haiku (`claude-haiku-5-5`) is called in the background
only for a hash never seen, never on a timer, at most every 3 minutes, and
within a daily budget of 80,000 input and 10,000 output tokens shared by
both apps (at most about 0.013 USD a day), shown under the briefing; the
tokens are counted before the call and settled after. A set whose call
failed is retried after 30 minutes. The
answer is kept per hash (30 newest), so it shows again offline. One
unhealthy thing needs no model: its diagnostic line is the briefing.

What is sent: names, kinds, reasons, start times and the diagnostic lines,
each passed through `redact()` (keys, tokens, passwords, URL credentials,
JWTs, PEM blocks and long opaque strings removed, one line, clipped).
Alert annotations and exec probe output are not sent. The briefing is
drawn as plain text. The
model only picks signal numbers, a title and a cause; the steps shown are
rendered from the signals, and nothing in the answer is ever run or turned
into a request. `entry cli prompt` prints what would be sent, without
sending or writing anything. Writes are refused when `/home` would have
less than 1.5 GB free; the directory stays under 5 MB.

## Layout

- `backend/` is a Go program, cross-compiled for the tablet. It reads the
  kubeconfig, queries the API server and answers the frontend over the
  AppLoad socket (`appload.go`). `app.go` documents the messages.
  `diag.go` and `diagnostics.go` write the diagnostic lines, `brief.go`
  the briefing.
- `ui/` is the QML frontend. `main.qml` owns the state and the exchange
  with the backend; the other files draw it.
- `tests/` holds the frontend tests, a stand-in for the AppLoad QML module
  and `screens.qml`, which renders every view to PNG files.
- `scripts/` builds, installs and pushes a kubeconfig.

## Requirements

On the computer: Go, Qt 6 (`qmake6`, `rcc`, `qmllint`, `qmltestrunner`),
`rsvg-convert`, `kubectl`, and SSH access to the tablet as root.

On the tablet: xovi with AppLoad, and WiFi to reach the API server.

## Install

```sh
mise run deploy                      # build and copy to the tablet
mise run kubeconfig -- path/to/file  # copy a kubeconfig to the tablet
```

Then, on the tablet, tap the home grid's Refresh tile (or wait for the next
UI restart) and start Kube.

`deploy` refuses when `/home` would keep less than 1.5 GB free. It never
stops a running backend: a new backend replaces the old one at the next UI
restart or reboot, and a new frontend shows after a Refresh.

The backend never exits on its own: Close only closes the window, and the
backend ignores AppLoad's terminate message and stays after its socket
closes. Under AppLoad 0.4.2 a backend that ends while AppLoad still holds
its socket made xochitl crash ("double free or corruption"). A UI restart
or a reboot of the tablet stops it.

`RM_HOST` selects the SSH destination of every task; it defaults to
`root@10.11.99.1`, the USB address.

## Kubeconfig

`scripts/push-kubeconfig.sh [file]` copies a kubeconfig to
`/home/root/.kube/config` on the tablet, readable by root only. The file
defaults to `$KUBECONFIG`, then `~/.kube/config`. Certificates referenced by
path are embedded. The app reads the file on every request, so a new push
applies without restarting it.

The tablet has no cloud CLI: contexts whose user authenticates through an
`exec` plugin or an auth provider (EKS, GKE, OIDC login helpers) do not work
there. Client certificates and tokens do.

The copy carries the same rights as the original. Remove it with
`ssh root@10.11.99.1 rm /home/root/.kube/config`.

## Alerts

The backend finds the alerting services among the services of the cluster:
one whose name contains `alertmanager` (port 9093, `web` or `http`), and
optionally one whose name starts with `vmalert` (port 8080 or 8880, or
`http`). It reads them through the API server's service proxy
(`/api/v1/namespaces/<ns>/services/http:<name>:<port>/proxy/...`), so the
kubeconfig needs `get` on `services/proxy` and nothing else is exposed.
Without vmalert the pending alerts are missing and the page says so. Only
GET requests are sent: silences cannot be created or expired from here.

## Check the path to the cluster

```sh
mise run probe          # lists the nodes from the tablet, without the frontend
mise run probe:alerts   # lists the alerts and silences from the tablet
mise run logs    # follows the AppLoad and backend logs
```

The backend also runs on the computer:
`cd backend && go run . cli list pods kube-system` (rows print their
diagnostic line after `→`), and `go run . cli prompt` prints the briefing
input built from the live cluster without sending it. On the tablet,
`entry cli brief` updates the briefing as the home page does (one model
call for a new set) and prints it.

## Tests

```sh
mise run test
```

The backend tests run against a scripted API server; the frontend tests
drive the QML with the test playing the backend. `diag_test.go` runs every
fixture of `backend/testdata/diag`; `brief_test.go` (shared with Lab)
covers redaction, the hash, the budget, the 3-minute gap, the missing key,
free space and the offline copy. To look at the views:

```sh
QT_QPA_PLATFORM=offscreen qml -I tests/mock tests/screens.qml -- /some/dir
```
