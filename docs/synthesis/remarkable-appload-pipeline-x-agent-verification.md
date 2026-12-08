---
title: "reMarkable AppLoad pipeline × agent screen verification"
category: synthesis
tags:
  - topic/remarkable
  - topic/workflow
  - topic/qml
  - topic/debugging
sources:
  - "skills/remarkable-appload-qml-app"
  - "skills/remarkable-appload-backend-app"
  - "skills/remarkable-screenshot-and-tap-over-ssh"
  - "skills/remarkable-ui-restart-rule"
  - "skills/remarkable-app-ux-preferences"
  - "skills/remarkable-eink-touch-app-ux-rules"
  - "skills/remarkable-appload-apps-in-sidebar"
  - "skills/remarkable-appload-apps-on-home-screen"
  - "entities/remarkable-2-tablet"
  - "concepts/remarkable-app-ux-guidelines"
created: 2026-12-03T11:30:00Z
updated: 2026-12-03T11:30:00Z
summary: "The AppLoad app development cycle has three shared invariants — UI restart gate, screen lock gate, agent verification gate — that no single skill page states as a system but every app must respect to ship safely."
provenance:
  extracted: 0.3
  inferred: 0.6
  ambiguous: 0.1
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-03
---

# reMarkable AppLoad pipeline × agent screen verification

## The Connection

Every reMarkable AppLoad app goes through the same loop: write QML, optionally
add a Go backend, deploy over SSH, restart the UI, then confirm it works on
the device. What no individual skill page states is that the loop has three
hard invariants — a UI restart gate, a screen lock gate, and an agent
verification gate — that exist independently but mutually reinforce each
other. Violate any one and either the tablet reboots, two agents collide on
the screen, or a broken view ships unchecked.

## Where They Co-occur

Twelve or more skill pages were created during the 2026-12-02 reMarkable
development burst. Every one touches the deployment loop:
- [[skills/remarkable-appload-qml-app]] and [[skills/remarkable-appload-backend-app]]
  document the app format and compilation
- [[skills/remarkable-ui-restart-rule]] documents the restart gate
- [[skills/remarkable-screenshot-and-tap-over-ssh]] documents the screen lock
  and verification step
- [[skills/remarkable-app-ux-preferences]] and
  [[skills/remarkable-eink-touch-app-ux-rules]] document the design constraints
  that make verification necessary (e-ink quirks that only show up on device)

The pattern across all twelve pages: they were each written after an incident
or surprise discovered on the device, not before.

## Cross-cutting Insight

**The agent verification step (`rm-screenshot` → look at every view) is the
trust anchor of the entire pipeline.** ^[inferred]

The UI restart gate (`rm-restart-ui`) prevents crashes; the screen lock
(`rm-lock`) prevents race conditions; but neither tells anyone whether the app
actually looks correct. Before the screenshot tooling was added on 2026-12-02,
every new skill page ended with "deployed but not yet seen on the device" —
which means no agent had verified it. The user had to send a photo of a broken
Agenda day view that no agent had caught.

Once `rm-screenshot` and `rm-tap` became standard, "deployed" changed meaning:
it now means "file transfer + UI restart + at least one look at every main
view." All three gates are required; the third is the one that closes the
verification gap.

The three invariants as a system:

| Gate | Tool | Failure mode if skipped |
|---|---|---|
| UI restart | `rm-restart-ui` | >4 starts in 10 min → reboot |
| Screen lock | `rm-lock take` | Two agents drive the screen simultaneously |
| Agent verification | `rm-screenshot` + look | Broken UI shipped without anyone noticing |

## Tensions and Trade-offs

**Speed vs. correctness.** The screen lock should be held as briefly as
possible (the display rules say so), but reading screenshots takes time. The
resolution is to plan the whole tap route before acquiring the lock, run it in
one batch, then release and read. This turns a slow interactive session into
one held lock with a burst of reads after.

**Backend liveness rule vs. graceful shutdown.** Backends must never exit on
their own (a backend exit crashes xochitl), but `close()` from AppLoad also
must not call `terminate()` (that crashes xochitl too). The only safe pattern
is: backends park in `for { time.Sleep(time.Hour) }` and respond to
`Close()` with a plain `close(ch)`, not `os.Exit`. This constrains how backend
errors can be handled — a backend that hits a fatal state must write a visible
error to the QML layer and park, not exit.

**Verification depth vs. tablet battery / screen wear.** Looking at every view
means multiple full-screen refreshes. For apps with deep navigation trees, the
agent should verify the golden path and one error path, not every leaf. The
skill page says "every main view" — interpret that as every view the user will
see on first launch.

## Strongest Objection

The claim that agent verification is the trust anchor overstates it: the
backend protocol tests (run on the PC against a mock AppLoad socket) already
catch most logic bugs, and the on-device check catches only rendering and
layout issues. If the QML is a thin presenter over a well-tested backend, the
verification step is a polish check, not a correctness gate.

> test: on how many reMarkable app skill pages does "not yet seen on the
> device" appear, and was the subsequent on-device look the only place where
> a bug was caught? If most catches were from tests, the trust-anchor claim
> is weak; if most were from device looks, it holds.

## Open Questions

1. Can `rm-tap` drive the full verification route without a human in the loop?
   The current tooling supports swipes and taps but requires a human to read
   the screenshots and judge correctness.
2. Should the screen lock be integrated into every deploy script (take on
   deploy, release after the first screenshot), or kept as a separate
   agent-driven step?
3. The 200-second restart guard between consecutive deploys means rapid
   iteration is slow. Is there a faster path (hot-reload of QML without
   restarting xochitl) that the AppLoad API supports? ^[ambiguous]
4. Backend liveness (park loop) means crash-loop detection requires explicit
   health signalling to QML. What is the lightest protocol for a backend to
   tell QML "I am alive and ready" vs. "I encountered an error"?

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[concepts/remarkable-app-ux-guidelines]]
