---
title: "reMarkable 2: restart the UI safely with rm-restart-ui"
category: skills
tags:
  - topic/remarkable
  - topic/workflow
  - topic/linux
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T12:00:00Z
updated: 2026-12-02T12:00:00Z
summary: >-
  Never run systemctl restart xochitl directly. Use tools/rm-restart-ui —
  all deploy scripts call it, and triggering more than 4 xochitl starts in 10 min reboots the tablet.
provenance:
  extracted: 0.9
  inferred: 0.1
base_confidence: 0.95
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: related_to
---

# reMarkable 2: restart the UI safely with rm-restart-ui

## The rule

**Never run `systemctl restart xochitl` directly on the tablet.** Use
`tools/rm-restart-ui [--wait] [host]` instead. Every deploy
script in this repository calls it, and any new tablet app's deploy script must too.

## Why direct restarts are dangerous

`xochitl.service` has `StartLimitBurst=4` per 10 minutes, then
`OnFailure=remarkable-fail.service`, which reboots (no partition switch while
`upgrade_available=0`). Incidents on 2026-12-02:

- Two direct `systemctl restart` calls triggered the start limit and rebooted the tablet; xovi was gone until a triple press on the power button.
- With AppLoad apps open (github, kube, chessmarkable), xochitl logged `We crashed` during shutdown, exited 1, and `remarkable-fail` rebooted.
- **A backend that exits on its own or is killed while AppLoad has the socket open** crashes xochitl (exit 1 → reboot). Rule: backends never exit on their own; `Close()` is a plain close(), never `terminate()` or `os.Exit`; deploy scripts must not kill a running backend.
- **`terminate()` on close also crashes xochitl** (observed 06:51 with the Tailscale app). `close()` only.

## How rm-restart-ui works

`rm-restart-ui` guards against the reboot loop:

- Exits 6 while another process holds the `rm-lock` (see [[skills/remarkable-screenshot-and-tap-over-ssh]]).
- With `--wait`: waits until all AppLoad apps are closed by the user before restarting. (Note: `flock -w` is not in the tablet's BusyBox; the `--wait` mode may fail — call without `--wait` and retry on exit status 3 or 4.)
- Deploy scripts should wait at least 200 s between consecutive restarts (observed: a restart guard in `apps/flipper/scripts/deploy.sh`).
- When xovi is gone after a reboot, bring it back over SSH with `/home/root/xovi/start` (same 200 s guard) instead of asking the user to triple-press the power button.

## Backend liveness rules (from 07:20 on 2026-12-02)

A backend that parks after the AppLoad socket closes:

```go
for { time.Sleep(time.Hour) }  // correct — parks; use select{} also ok
```

Keeps `log.Fatal`/`os.Exit` to `cli` subcommands only. Has no `/quit` endpoint. Ships a Go test that runs the real binary against a closed socket, a missing socket, and (if it listens) a taken port, and fails if the binary exits.

This was applied retroactively to: hackernews, github, tailscale, streamline (+ledger).

## Deploy script pattern

```bash
#!/usr/bin/env bash
set -euo pipefail
HOST=${RM_HOST:-root@10.11.99.1}
RESTART=${RM_RESTART:-}

# ... build and copy binary/resources ...

[[ -n "$RESTART" ]] && tools/rm-restart-ui "$HOST"
```

Do not kill a running backend in the deploy script.

## Bring xovi back without user action

If xochitl crashed and xovi is gone:

```bash
ssh root@10.11.99.1 '/home/root/xovi/start'
# Wait 200 s before the next restart
```

The user asked for reversible changes only on this tablet; the xovi tmpfs means any reboot returns to the stock UI until the triple-press sequence.

- 2026-12-04 (photos): an unattended loop running `rm-restart-ui --wait
  --reboot` was refused by the agent permission check. Install files
  without a restart and let the coordinator's single reboot bring every
  pending build live; files swapped in after a reboot were used at the
  app's next open (the companion was not running yet). ^[inferred] See
  [[skills/remarkable-immich-photos-client]].

- 2026-12-04 (GitHub app): with many sessions checking apps, the screen lock passes from one holder to the next without a gap, and `rm-restart-ui --wait` gives up after 15 min with exit 6. Coordinate one shared `--wait --reboot` at a fixed time through the coordinating session instead of each app restarting; an unattended background loop that ends in `--reboot` was refused by the permission check, so run the reboot as one explicit command. See [[skills/remarkable-github-client]].
- 2026-12-04 (Hacker News): `ssh host 'pgrep -f "entry cli"'` matches its own remote shell, so a loop waiting for a process to end never sees it end; compare `readlink /proc/<pid>/exe` instead. A reboot run by another session loads whatever files you copied before it: deploy early and check after the announced reboot. See [[skills/remarkable-appload-backend-app]].

- 2026-12-04 (Atelier): to try a newly installed app, the home grid's Refresh tile is enough (no restart); the home strip only lists it after a UI restart. AppLoad also keeps an app's `resources.rcc` until its library is reloaded, so a changed QML app needs Refresh or a restart before a test.
