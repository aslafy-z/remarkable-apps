---
title: "reMarkable 2: Chessmarkable — Chess AppLoad app"
category: skills
tags:
  - topic/remarkable
  - topic/appload
  - topic/debugging
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T17:00:00Z
updated: 2026-12-02T17:00:00Z
summary: >-
  Chessmarkable 0.8.1 runs via the qtfb shim as a reMarkable AppLoad app. Known bugs and fixes: evdev panic on first tap (shim fix); left/right axis inversion on rM2 (shim device-type fix); stylus not supported upstream.
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-qtfb-shim-touch-debugging]]"
    type: derived_from
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-apps-on-home-screen]]"
    type: related_to
---

# reMarkable 2: Chessmarkable Chess App

Chessmarkable 0.8.1 runs as an AppLoad app via the qtfb shim.

## Bug: Exit button missing + buttons don't start a game

**Root cause:** the evdev thread in Chessmarkable panics on the first tap.
Journal entry at startup (~3 s after launch):

```
panicked at evdev-0…
```

After the panic, the touch-reading thread is dead and no button (including
Exit) responds.^[extracted]

**Fix:** apply the qtfb shim fix that prevents the evdev panic. After
installing the fixed shim, close Chess with the four-finger gesture, relaunch
it, and test.^[extracted]

## Bug: Left/right axis inverted

**Root cause:** shim 0.4.2 defaults to telling the app it is running on a
reMarkable 1. Chessmarkable then applies the rM1 rotation, which mirrors the
horizontal axis relative to actual rM2 coordinates.^[extracted]

**Fix:** set the shim device type to rM2 so it passes coordinates that match
the physical display orientation.^[extracted]

## Stylus not supported (upstream limitation)

Chessmarkable 0.8.1 has the stylus-reading code commented out in `main.rs`.
The UI only processes finger (touch) events. This is an upstream limitation
— it is not fixable via the shim without patching Chessmarkable itself.^[extracted]

Playing Chess on the reMarkable 2 therefore requires finger touch, not the
stylus.^[extracted]

## Related

- [[skills/remarkable-qtfb-shim-touch-debugging]] — shim debugging, evdev, axis mapping
- [[skills/remarkable-appload-apps-on-home-screen]] — AppLoad app deployment
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — verify on real device after deploy
- [[entities/remarkable-2-tablet]] — device specs
