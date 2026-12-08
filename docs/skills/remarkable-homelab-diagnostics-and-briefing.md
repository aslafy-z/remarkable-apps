---
title: "reMarkable 2: per-row diagnostics and a shared Haiku incident briefing (Kube and Lab apps)"
category: skills
tags:
  - topic/remarkable
  - topic/kubernetes
  - topic/homelab
  - topic/llm
  - topic/go
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T16:00:00Z
updated: 2026-12-04T16:00:00Z
summary: >-
  How the Kube and Lab tablet apps put the answer on screen before it is asked for: a rule table writes one French cause line per unhealthy row (no AI), and a shared Claude Haiku briefing, called once per set of problems and cached per hash, ties signals from both apps into up to three incidents. Redaction, budget, no-action and offline rules.
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-kube-appload-app]]"
    type: extends
  - target: "[[skills/remarkable-lab-homelab-ops]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: uses
  - target: "[[synthesis/remarkable-app-storage-audit]]"
    type: related_to
---

# Per-row diagnostics and a shared incident briefing

Added on 2026-12-04 to [[skills/remarkable-kube-appload-app]] (`apps/kube`)
and [[skills/remarkable-lab-homelab-ops]] (`apps/lab`), both on
[[entities/remarkable-2-tablet]].

## The user's choice

alex picked "per-row deterministic diagnostics + Haiku incident briefing"
over an on-demand "Expliquer" button: on e-ink the answer must already be on
screen when the app opens, and AI only where it adds something (small,
cheap model, never for its own sake). ^[extracted]

## Diagnostics: a rule table, no AI

- One French line per unhealthy row, under its name (Kube) or in place of
  the second column (Lab), and at the top of the object page or as the
  first `Cause` field of the detail.
- Kube (`backend/diag.go`): pods (stuck deletion, eviction, Pending from
  the scheduler message, OOMKilled with count/time/limit, CrashLoopBackOff
  with exit code and the last log line, image pull classified, config
  errors, volume attach/mount, failing probe), nodes (NotReady since,
  pressure, cordoned), PVCs, workloads, jobs, ArgoCD Applications. Lab:
  ArgoCD, GoAlert (age, escalation step), Kener (down since which day from
  the daily bars). Unknown cases print the raw reason.
- Kube reads the whole objects with `includeObject=Object` on the Table
  request, the namespace's warning events once, and at most six last log
  lines per list (`tailLines=5`, only the last kept, redacted, 80 chars).
  The line is cached with the list, so it shows offline.
- Tested on fixtures: `backend/testdata/diag/*.json` (object, events, log
  line, expected line), one file per case, run by `diag_test.go`.

## Briefing: shared, hashed, budgeted

- `backend/brief.go` is the same file in both repos (copied, like
  `pruneDir` in [[synthesis/remarkable-app-storage-audit]]).
- Each app writes its unhealthy things as signals (source, kind, ns, name,
  stable reason, diagnostic line, since, rank, which app opens it) to
  `/home/root/.local/share/homelab-brief/signals-<app>.json`; the other
  app's file counts when under an hour old.
- The hash covers source, kind, ns, name and reason only, so counts in the
  lines do not change it. Reasons are buckets (`unhealthy` for every pod,
  `problem` for ArgoCD and Kener, `open` for GoAlert), a pod counts only
  after 5 minutes unhealthy, and a signal stays 10 minutes after it was
  last seen: a flapping pod, an auto-sync flip or one failed read does not
  start a new call. A new hash starts one Haiku call in the
  background (`claude-haiku-5-5`, thinking off, max 900 tokens), never on a
  timer, at most every 3 minutes, flock-guarded across apps with a
  `pending.json` marker; the answer is kept per hash (30 newest) plus
  `last.json` for offline.
- Shared daily budget 80,000 input + 10,000 output tokens (about 0.013 USD),
  shown under the title, reserved before each call and settled after, so a
  backend that stops mid-call never leaves tokens uncounted. A set whose
  call failed waits 30 minutes. One problem: no call, its line is the
  briefing.
- The model returns only signal ids, a title and a cause (`<` and `>`
  stripped; every Text that shows it is `Text.PlainText`, or Qt's AutoText
  would load an `<img src>` URL from the model). The steps shown
  are rendered from the signals ("5 Pod Pending (rook-ceph-osd-1…)"), so no
  name or time on screen comes from the model; an id it invents is dropped.
- A tap opens the object read-only (Kube: the object page, Back returns
  home; Lab: the list and the row's detail). An incident owned by the other
  app shows `dans Lab` / `dans Kube` and opens nothing.
- Without `/home/root/.config/croquis/anthropic-key` nothing is shown,
  written or sent.

## Redaction

`redact()` in `brief.go` runs on every signal field before the signals file
and the prompt: PEM blocks, URL credentials, `Bearer`/`token` values,
`password=`/`DB_PASS=`/`api_key:`/`=>`/`--password x`/`secret`/`cookie`
pairs (quoted, with escapes, or not), JWTs, known key prefixes (`sk-ant-`,
`ghp_`, `glpat-`, `xox?-`, `AKIA`, `tskey-`), and opaque runs (a 16+
character part mixing letters and digits, or 32+ with no separator);
folded to one line and clipped. Dashed and snake_case names such as PVC
UUIDs stay. Alertmanager annotations, GoAlert summaries (only the rule
name before `:` and `#id` are sent) and exec probe output are not sent. `entry cli prompt` (Kube) prints the real input
from the live cluster without sending or writing anything; on 2026-12-04
it held 64 signals, about 10 kB, names and causes only.

## Device check (2026-12-04)

- Both apps installed by file copy between 15:47 and 15:53 (neither
  backend was running, so no UI restart); `/home` kept 4.17 GB free.
- From the tablet shell, `entry cli list` printed the cause lines on the
  real unhealthy objects: node lyra NotReady for 2 days, OSD pods Pending
  on an untolerated taint, monitoring volumes not attaching, readiness
  timeouts, failed musicbrainz jobs, ArgoCD comparison errors on the
  deploy-local registry.
- `entry cli brief` from Lab (Lab signals only), then from Kube (both apps,
  63 signals): 2 Haiku calls, 8,507 tokens, 44 kB on disk. The Kube
  briefing tied node lyra NotReady to the stuck pods and volumes, put the
  ArgoCD and Kener problems down as its likely consequence, and isolated
  the registry digest errors. The 3-minute gap held a call tried at 15:52.
- On screen at 16:07 to 16:10 (`rm-lock`, `rm-tap`, `rm-screenshot`):
  Kube opened on the briefing (`15:53 · 63 problèmes`, budget line), a tap
  on the first incident opened node lyra with its cause line on top,
  Back returned home, Close to the grid. Lab showed the same briefing with
  `DANS KUBE` on the Kube-owned incident (a tap there does nothing) and
  `OUVRIR` on the others; a tap opened ArgoCD › All with `cilium` selected,
  its italic cause line in the row and `Cause` first in the detail.
  Opening the apps made no new call (cache hit). No QML error in the log.
- Not seen on screen: Kube list rows with their cause line (checked with
  `entry cli list` on the tablet and in the PC render), the Lab GoAlert
  rows (GoAlert not paired), a briefing generated while an app is open
  (the `brief` event and the Lab revision reload are covered by tests).

## Lessons learned

- A QML property named `top` (Dash) and one named `focus` (Main) made Lab
  fail with "Did not load any objects": both shadow `Item` members. The
  known trap list now includes `focus`.
- A shell command denied by the safety check (an `rm` of a glob on a
  variable) also skipped the edits chained after it: re-run them and check
  the file before trusting a render. Use `"${S:?}"/*.png`.
- Kube's deploy script still killed a running backend when the binary
  changed; it now moves the tree aside like Lab and never kills.
- Real data shaped the rules: Kubernetes 1.36 scheduler messages say
  "untolerated taint(s)" without the taint name, ArgoCD 3.x keeps the
  causing resources in the app's health message ("Caused by
  apps/Deployment:ns/name") rather than in `status.resources`, and
  comparison errors bury the useful part after the last `desc = `.
- Order signals so the informative ones survive the cap: pods (which carry
  the causes) before their workloads.
- The requested Fable reviewer hit its usage limit; the review ran on Opus
  and found real issues: AutoText rendering of model text (remote image
  fetch), a hash keyed on pod phases that would have burned the budget,
  free-text alert summaries in the prompt, redaction gaps (URL passwords
  with `/`, `DB_PASS=`, `--password x`, dashed API keys), and tokens lost
  when a backend stops mid-call.
- Kener's bars are rolling 24-hour windows ending now, not calendar days.
- With bucketed reasons the steps must not print the bucket word: a single
  signal shows its diagnostic line, a group its count and kind.

## Related

- [[skills/remarkable-kube-appload-app]]
- [[skills/remarkable-lab-homelab-ops]]
- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-ui-restart-rule]]
- [[synthesis/remarkable-app-storage-audit]]
- [[skills/remarkable-veille-tech-watch]] — same Haiku client pattern and key file
- [[synthesis/eink-constraints-x-llm-tablet-integration]] — synthesis
