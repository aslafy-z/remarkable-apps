---
title: "reMarkable 2: Lookout, a Kubernetes and Talos client (design canvas to device)"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/kubernetes
  - topic/talos
  - topic/claude-api
  - topic/workflow
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T16:20:00Z
updated: 2026-12-04T17:30:00Z
summary: >-
  AppLoad app `lookout` (apps/lookout) adapted from Android "Orrery" design: attention home, typed/handwritten search, object hub, paged logs/events, Claude Explain, Talos machine/etcd/KubeSpan/upgrade/Ceph. Talos typed decoders fail on armv7; read COSI from YAML spec.
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-kube-appload-app]]"
    type: extends
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: uses
  - target: "[[skills/remarkable-eink-touch-app-ux-rules]]"
    type: uses
  - target: "[[skills/remarkable-croquis-sketch-recognition]]"
    type: uses
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: uses
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Lookout, a Kubernetes and Talos client

Checkout: `apps/lookout/` (README covers features, controls,
writes, access files and tasks). AppLoad id `lookout`. Design: the Claude
Design canvas "Lookout reMarkable", an e-ink adaptation of the Android
canvas "Orrery". alex found "Orrery"
"bof" and picked the English name Lookout.

## How the session went

1. Canvas first, code only after approval: 14 artboards at 702×936 (the
   1404×1872 screen at half scale), one per screen plus a design-language
   sheet. alex approved it in one message ("go start") and asked for this
   page.
2. Go backend, then QML, then a local render of every view from **real
   backend answers** captured with `entry cli <op>` (fixtures kept outside
   the repo), then the device.

## Decisions worth reusing

- **Health is a shape, layers are fills.** Filled circle, triangle,
  diamond, open circle; Kubernetes surfaces plain gray (#ebebeb), Talos
  surfaces hatched. Text on a hatch sits on a white box.
- **Hatching is a Canvas clipped to the rounded rect**, not a tiled
  Image: the tiled PNG spilled past rounded corners (`clip` ignores
  `radius`). `ui/Hatch.qml` takes `radius` (half the width gives a circle)
  and `leftOnly` for a card's edge strip.
- **No animation, explicit reads.** Every view prints "lu à HH:MM" and has
  Actualiser in the rail. Events poll every 60 s but only update a "N
  nouveaux" banner; followed logs poll every 15 s but redraw only once 40
  new lines (a full page) have arrived.
- **Writes: two holds and a marker file.** A write button (double border)
  only hints on a tap; a 900 ms press shows the target name and opens the
  sheet; the sheet's black button fills four boxes over 2 s, release
  cancels. The backend refuses every write until
  `~/.config/lookout/writes` exists, so agents can press anything on the
  device. Writes were tested only against an `httptest` fake API server.
- **Secrets and ConfigMaps are listed as PartialObjectMetadataList**, so
  their values never reach the tablet; Explain never sends env vars.
- **Talos access: a talosconfig signed locally** with
  `secrets.LoadBundle` + `GenerateTalosAPIClientCertificateWithTTL` on the
  lab's decrypted `secrets.yaml` (`backend/cmd/talosconfig`), role
  `os:reader`, refuses `os:admin`. No API call to the cluster. The tablet
  dials apid on the control plane's public address and targets other
  nodes with `client.WithNode`; no tailnet needed for this lab.
- **No client-go**: a 150-line kubeconfig parser and REST client keep the
  Kubernetes part small. The Talos machinery client still makes the
  binary 39 MB (budget 60 MB).
- **Claude**: `claude-opus-5-5`, effort low, Beta Messages with
  server-side fallbacks (`AnthropicBetaServerSideFallback2026_07_01`,
  `BetaFallbacksParamOfDefault()`), key from the Croquis path. Answers are
  asked as JSON and parsed leniently (first `{` to last `}`); null lists
  are replaced before they reach QML. Cost printed from usage at $4/$20
  per million tokens. Explain took 15 s and about 2 cents on the device.
- **Handwriting**: Croquis's `DrawingCanvas.qml` reused as is; strokes go
  to the backend, which renders the PNG (QML `grabToImage` crashes
  xochitl). Reading starts 1.5 s after the last stroke.

## Traps met

- **Talos machinery typed decoders fail on armv7** ("error while
  unmarshalling field 'State' of struct ...PeerStatusSpec", same for
  `block.DiskSpec.IOSize` and `runtime.SecurityStateSpec.SELinuxState`).
  The same code works on amd64 and on a GOARCH=386 build, so a 386 build
  does not reproduce it. Fix: do not import `machinery/resources/*`
  packages (the client itself does not); `tc.COSI.List` then returns raw
  `protobuf.Resource`s, and `goyaml.Marshal(r.Spec())` gives the YAML
  spec the server sends, decoded into local structs. Check with
  `go list -deps . | grep machinery/resources`.
- `Item.right` is FINAL: a component property named `right` makes the
  type unavailable ("Cannot override FINAL property"). An id `top`
  shadows `Item.top` (lint warning, known to break loading on the device).
- `app.store[key]` is `undefined`, not `null`, before the first answer;
  guards written as `d !== null` let it through. Normalise with
  `|| null`.
- A handler that writes a property read by a binding being evaluated
  (onDChanged setting `filters` read by `line`) is a binding loop; derive
  instead (`removed` list, `filters` computed).
- Pod logs reject `Accept: text/plain` (406); send `*/*`.
- The Argo CD revision of an OCI source is `sha256:<digest>`; cutting to
  7 characters printed "sha256:".
- `qml` printed nothing on QML errors until `QT_FORCE_STDERR_LOGGING=1`.
- The local render harness kept showing "Actualisation…": main's start
  timer re-sent requests because no backend answered; set `backendSeen`.
- zsh does not split `$k` in `rm-tap $k`: a batch of key taps sent
  nothing. Use separate arguments or `${=k}`.
- **alex was using the app during the device batch** (he wrote
  a site name in the pen search and browsed the results). The lock does not
  stop him; the batch was not checked against an in-lock screenshot and
  its later taps landed on his screens. Read the in-lock screenshot before
  every batch, and stop when the screen is not the expected one.

## Checked on the device (2026-12-04, 16:00 to 16:15)

- Backend on the tablet: `entry cli home` in 5.6 s (all kinds listed,
  vmalert, etcd through Talos), `machine`, `sites`, `etcd`, `upgrade`,
  `explain` (15 s, real answer). After the armv7 fix, KubeSpan (4 peers
  up), Secure Boot, disks and extensions read without error.
- Screens seen in device screenshots: Home, pen search (driven by
  alex: Claude read the handwritten word), Results, Object (an Argo CD
  Application), Events, Sites, Upgrade plan, etcd, Machine, the write
  hint ("Maintiens Cordon pour atlas."), Close back to the launcher.
- One QML error in the log, fixed: `containers` was null for an object
  without pods.

## Not checked on the device

- The confirmation sheet and its 2-second hold, and any write (writes
  are off on the tablet; tested only against the fake API server).
- The keyboard search typed by an agent (the zsh batch sent no keys),
  the Logs view, the Explain screen itself (the backend call was checked
  from the CLI), pins and recents.
- The armv7 fix, the null-containers fix and the placement diff went
  live with the reboot alex approved at 16:20 (installed binary
  checked against the build); their screens were not looked at after it.
- Swipes (page, back, close from the bottom edge) on the device; the QML
  tests cover them with synthetic touch.
- Long use: memory of the 39 MB backend over hours, and the 60 s and 15 s
  polls.

## Ceph/Rook screen (2026-12-05)

Added after initial device check: `CephCluster` status and per-host OSDs, read from Kubernetes (Rook CRDs). No new traps reported; design and backend pattern follow the existing Hub architecture.^[extracted]

## Related

- Lookout for Android, the Android version of the same concept
- [[skills/remarkable-kube-appload-app]] — the earlier k9s-like app; the
  AppLoad glue, deploy guard and keyboard come from it.
- [[skills/remarkable-eink-touch-app-ux-rules]] and
  [[skills/remarkable-app-ux-preferences]] — rail, gestures, density.
- [[skills/remarkable-croquis-sketch-recognition]] — shared key, pen
  canvas, stroke renderer.
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — device checks.
- [[synthesis/remarkable-app-storage-audit]] — budget row (60 MB).
- [[synthesis/eink-constraints-x-llm-tablet-integration]] — synthesis
