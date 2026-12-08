---
title: "reMarkable 2: Kubernetes dashboard app (k9s-like)"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/kubernetes
  - topic/workflow
sources:
  - "conversation:2026-12-02"
  - "conversation:2026-12-04"
created: 2026-12-02T10:00:00Z
updated: 2026-12-04T16:06:00Z
summary: >-
  k9s-like AppLoad app for the reMarkable 2 (apps/kube): right-edge rail, drill-down navigation, Alerts view via Alertmanager/vmalert. Go backend authenticates with the homelab kubeconfig pushed over SSH.
provenance:
  extracted: 0.75
  inferred: 0.25
base_confidence: 0.72
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-eink-touch-app-ux-rules]]"
    type: uses
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: uses
  - target: "[[skills/remarkable-homelab-diagnostics-and-briefing]]"
    type: related_to
---

# reMarkable 2: Kubernetes dashboard app

A k9s-like AppLoad app that browses the homelab cluster from the tablet.
Local checkout: `apps/kube/`. Build and deploy protocol follows
[[skills/remarkable-appload-backend-app]]; device access in
[[entities/remarkable-2-tablet]].

AppLoad id `kube`, installed in
`/home/root/xovi/exthome/appload/kube/`. README covers all tasks:
`mise run test|deploy|kubeconfig|probe|logs`.

> [!note] Device status (2026-12-02)
> Go tests and 63 QML tests pass. The user used the first two versions on the
> tablet. The rail layout, home page, overview and drill-down were deployed
> afterwards and checked locally only (screenshots, synthetic touch events).
> Backend `cli pulse` answers from the tablet. Alerts view deployed and
> `mise run probe:alerts` answers — not yet opened on the device.

## Architecture

The Go backend authenticates with a plain kubeconfig pushed by
`scripts/push-kubeconfig.sh <file>` to `/home/root/.kube/config`. The tablet
communicates over WiFi; the laptop is not in the loop.

**Target cluster:** the homelab cluster (kubeconfig with a cluster-admin
cert). See [[skills/remarkable-appload-backend-app]] for
read-only constraint: only `get`, `list`, `logs`, `describe`; no deletes or
writes while testing.^[extracted]

## UI: right-edge rail

The user iterated through several layouts and settled on a **single vertical
column of buttons along the right edge**, stacked from the bottom (`ui/Rail.qml`).
A row of buttons along the bottom was explicitly rejected.^[extracted]

Every view must have a **Close button** and a **swipe up from the bottom
edge** gesture (`ui/SwipeArea.qml`). When a view had neither the user was
upset.^[extracted]

Gestures: horizontal swipe = page, vertical drag = scroll or turn a list
page, long press on a row = its action menu. A passive `PointHandler` overlay
captures swipes app-wide; `ui/TapArea.qml` distinguishes tap, swipe, and long
press.^[extracted]

## Navigation

Home page summarises the cluster (node status, workload counts). From there
drill down to: workloads → pods, services, namespace list, container logs.
Name filter shows an on-screen AZERTY keyboard.

## Alerts view (added 2026-12-02 05:20)

Reads Alertmanager (pending + firing) and vmalert alerts through the API server
service proxy using the tablet's kubeconfig — same Go client as the rest of
the app.

```
GET /api/v1/namespaces/monitoring/services/alertmanager:9093/proxy/api/v2/alerts
GET /api/v1/namespaces/monitoring/services/vmalert:8080/proxy/api/v2/alerts
```

Silences are listed; silencing requires a write (not built to avoid accidental
prod silences). `mise run probe:alerts` checks the proxy path without the
tablet.^[extracted]

**Label convention:** kube-state-metrics alerts about jobs or deployments
(e.g. `KubeJobFailed`) carry the exporter pod name in the `pod` label
(`kube-state-metrics-...`), not the job name. The job name is in `job_name`.
^[extracted]

## QML gotchas learned

- Properties named `top`, `data`, `states`, or `scale` shadow `Item` members;
  an id `text` or `status` clashes inside delegates. Symptom: "Did not load
  any objects".^[extracted]
- QML tests (`qmltestrunner`): `Row`/`Column`/`Grid` place children on the
  *next* polish, so a test must call `waitForPolish(window)` before
  `mouseClick`, or the tap hits an overlapping sibling.^[extracted]
- AppLoad only lists a newly copied app after its Reload button or a xochitl
  restart. Avoid restarting during multi-app sessions (see
  [[skills/remarkable-appload-backend-app]] UI restart rule).^[extracted]

## Deployment

```bash
mise run deploy        # build + push; leaves backend running if binary unchanged
mise run kubeconfig    # push ~/.kube/config to /home/root/.kube/config
mise run probe         # read-only health check (nodes list, cluster info)
mise run probe:alerts  # alerts via API server proxy
```

Fonts available on the tablet: Noto Sans, Noto Mono. Nothing else monospace.
^[extracted]

## Diagnostics and incident briefing (2026-12-04)

Every unhealthy row says why in one French line (rule table in
`backend/diag.go`, fixtures in `backend/testdata/diag`), also at the top of
the object page; the home page opens on a Haiku briefing shared with the
Lab app when the Croquis key is on the tablet. Details, redaction, budget
and lessons in [[skills/remarkable-homelab-diagnostics-and-briefing]].

- Lists of pods, nodes, PVCs, workloads, jobs and ArgoCD Applications now
  ask the Table with `includeObject=Object`; the home summary does too.
- `entry cli prompt` prints the briefing input from the live cluster
  without sending or writing anything.
- `scripts/deploy.sh` no longer kills a running backend (it did when the
  binary changed) and refuses when `/home` would keep under 1.5 GB.
- QML traps: `focus` joins `top`, `data`, `states` and `scale` as a
  property name that shadows an `Item` member.
- Device check 2026-12-04 16:07: home with the briefing, incident tap to
  node lyra with its cause line, Back home, Close. List rows with cause
  lines checked by `entry cli list` on the tablet, not on screen.

## Offline cache

`~/.config/kube-appload/cache/` — written atomically (temp file → rename).
When the backend has no network it serves stale cache. The kubeconfig server
address can be rewritten to `127.0.0.1:1` to test the offline path
(`scripts/offline-test.sh`).^[extracted]

## Orrery reMarkable canvas (2026-12-04)

An Orrery-inspired redesign of the reMarkable kube app was designed as a separate AppLoad QML
app, adapted from the canvas of Orrery, an Android Kubernetes client design. The reMarkable
canvas ("Orrery reMarkable") was completed on 2026-12-04 at ~16:00:

- **Kubernetes row (9 screens):** Home, Search/Results, Namespace, Workload, Pod, Service, PVC,
  Job, ArgoCD Application.
- **Machine row:** Node overview with Talos machine status.
- **Upgrade row:** Cluster upgrade flow.
- **etcd row:** etcd cluster health view.
- **Sites row:** KubeSpan site topology.
- **Visual language page:** spacing, color, e-ink contrast guidelines.

The canvas is adapted from the Android design but uses e-ink gesture conventions from
[[skills/remarkable-eink-touch-app-ux-rules]]. No code written yet.^[extracted]

A shared `brief.go` module was prototyped to add Haiku-powered diagnostics to both the kube and
lab apps (per-app `diag.go` rule tables with fixture tests, then UI). Not yet deployed.^[inferred]

## Related

- [[skills/remarkable-homelab-diagnostics-and-briefing]] — cause lines and the shared briefing

- [[skills/remarkable-appload-backend-app]] — AppLoad socket protocol, startup
  race, Go armv7 cross-compile, UI restart safety
- [[skills/remarkable-eink-touch-app-ux-rules]] — right-edge rail, Close in
  every view, swipe conventions
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — how to check the app on
  the real device (rm-lock, rm-screenshot, rm-tap)
