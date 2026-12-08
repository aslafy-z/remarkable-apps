---
title: "reMarkable 2: pinball played with the stylus as an AppLoad app"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/game
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T04:10:00Z
updated: 2026-12-02T04:10:00Z
summary: >-
  Real-time pinball in pure QML/JS on the reMarkable 2 (apps/flipper): substepped disc/segment/capsule physics, stylus input through device-filtered PointHandlers, input zones for a single pen, e-ink speed setting, offscreen harness with physics invariants.
provenance:
  extracted: 0.7
  inferred: 0.3
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[skills/remarkable-appload-minesweeper]]"
    type: related_to
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: pinball played with the stylus as an AppLoad app

A frontend-only AppLoad app (method in [[skills/remarkable-appload-qml-app]]) running a real-time game loop on the e-ink tablet of [[entities/remarkable-2-tablet]]. Sources: `apps/flipper/` (`mise run test|build|deploy|logs`). App id `flipper`, installed in `/home/root/xovi/exthome/appload/flipper/`.

**State on 2026-12-02:** deployed, AppLoad logged `Loaded app root .../flipper`. A later redeploy pushed the UI past its restart limit and the tablet rebooted without xovi; the latest build is on disk, reachable again after a triple press on the power button. UX choices follow [[skills/remarkable-app-ux-preferences]]. Physics and input logic pass the PC harness. Not yet opened on the tablet, so stylus delivery and the e-ink frame rate are **unverified**.

## Stylus input in QML (design, unverified on device)

A pen is one point, so it cannot hold two flippers at once. The table is split in three vertical zones: left of x=400 lifts the left flipper, right of x=520 the right one, the band between lifts both. A press that starts in the plunger lane is a plunger drag until lift (pull = drag distance / 220 units, a plain tap launches at 70 %).

Each device has its own `PointHandler`, filtered with `acceptedDevices` (`Stylus | Airbrush`, `Mouse`, two for `TouchScreen` so two fingers hold both flippers). All feed one function `input(source, pressed, pos)`; a source map makes the flipper state the OR of all sources, so a stylus event that Qt also synthesizes as a mouse event is harmless. The rail shows which device Qt reported last ("Entrée : stylet / souris / doigt") to find out on the device how xochitl delivers the pen.

Buttons use `TapHandler { acceptedDevices: PointerDevice.AllDevices }` instead of `MouseArea`, so they answer the pen as well. ^[inferred]

## Physics in a `.pragma library` JS file

- Table units 1000 x 1600, y down; the QML multiplies by one scale factor `s`. Ball = disc, walls = segments, bumpers = discs, flippers = capsules (segment + radius).
- One `resolve(ball, contactPoint, radius, restitution, kick, surfaceVelocity)` handles every collision: push out along the normal, reflect the relative velocity. Flipper surface velocity is `ω × (contact - pivot)`.
- Substeps of about 2 ms and a speed cap (3200 units/s) keep each move below the ball radius, so no tunnelling.
- The game loop uses the measured time between `Timer` ticks (capped at 50 ms), so a slow device shows fewer frames without slowing the game.
- A "Vitesse" setting scales simulation time (35 to 100 %) for the e-ink refresh; saved with `Qt.labs.settings` in `/home/root/.config/flipper.ini`.

## Bugs found by the harness

- **Ball wedged at the flipper pivot.** An inlane guide that ended beside the pivot made a V notch with the round flipper cap; the ball rested there forever. Fix: end the guide on the cap surface (pivot + r x upward normal), where the cap slopes the same way.
- **Perpetual slingshot ping-pong.** A kick added on every contact kept the ball bouncing between the slingshots for minutes with no flipper. Fix: kick only on a real impact (normal speed below -250) and a smaller kick.
- **An autopilot that holds the flipper while the ball rests** cradles it forever. The harness autopilot flips only when the ball moves down.

## Testing on the PC

`test.qml` drives `Main` with its timer off and calls `advance(dt)` directly: input zone checks through `input()`, a full plunger pull must reach the top, 5 minutes of autopilot must keep the ball inside the walls and keep scoring, and with flippers down the game must end after three drains. Then screenshots of each state.

- `qml` hides `console.log` unless `QT_FORCE_STDERR_LOGGING=1` is set.
- Canvas `ctx.font` needs a fallback (`"26px 'Noto Sans', sans-serif"`): the PC has no Noto Sans and Context2D then ignores the size.
- `qmllint -I ui` was clean; QML errors on the device only appear when the app is opened.

## Open questions

- Does xochitl deliver the pen to QML as `Stylus` pointer events, as synthesized mouse events, or not at all?
- How many frames per second does an AppLoad window get on e-ink, and how much does the moving ball ghost?

## Related

- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-minesweeper]]
- [[entities/remarkable-2-tablet]]
