---
title: "reMarkable 2: Croquis — sketch recognition app (Claude API)"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/claude-api
  - topic/workflow
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T14:00:00Z
updated: 2026-12-02T17:00:00Z
summary: >-
  Draw with stylus or finger on the tablet → Go backend exports the canvas as PNG → Claude API describes or SVG-redraws it. Key gotcha: QML Shape/PathLine silently doesn't render on the e-ink device; use Canvas per segment instead.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: related_to
---

# reMarkable 2: Croquis — sketch recognition

Draw on the tablet with the stylus or a finger, tap "Décrire", and the Go
backend sends the canvas PNG to the Claude API; Claude's response (description
or SVG redraw) appears as rendered markdown. Local checkout:
`apps/croquis/`. AppLoad id `croquis`.

> [!note] Device status (2026-12-02)
> Deployed and confirmed working end to end: canvas renders strokes, backend
> returns a description in ~5 s, markdown is displayed. Canvas items (each
> segment as its own `Canvas`) work; `Shape`/`PathLine` does not render on the
> device (see [Canvas Shape bug](#canvas-shape-bug) below).

## Stack

- **Frontend**: QML (`main.qml`, `Canvas` for drawing, `Text` with
  `textFormat: Text.MarkdownText` for the response).
- **Backend**: Go binary on armv7, calls `api.anthropic.com`, key stored at
  `/home/root/.config/croquis/anthropic-key`.
- Tests: `mise run test` → Go unit tests + QML offscreen harness (16 tests).

## Claude API key on the tablet

The key is placed directly on the tablet — no PKCE flow needed:

```bash
ssh root@10.11.99.1 'umask 077; mkdir -p /home/root/.config/croquis; \
  cat > /home/root/.config/croquis/anthropic-key'
# paste the key, press Enter, Ctrl-D
```

The backend reports the missing key gracefully (shows an error in the response
area) so a missing or wrong key will not crash anything.

## Drawing smoothness

The canvas is split into small segments rather than one `Shape`. Each new
pointer event appends a short `Canvas` item to a list in a `Repeater`; each
`Canvas` draws its one segment in `onPaint`. This keeps the perceived input
lag low by limiting what needs to be repainted on each event.^[extracted]

## Canvas Shape bug

`Shape` / `PathLine` from QtQuick.Shapes does **not** render on the reMarkable
2's e-ink compositor (xochitl). The element compiles and shows no error, the
canvas stays blank. Replace every drawing `Shape` with a `Canvas { onPaint { ctx.beginPath(); ... } }`. This affects any app that draws custom paths — not
just Croquis.^[extracted]

Add this to the check list after any drawing-related QML change: screenshot
the app on the real device and confirm the strokes appear.

## Markdown rendering

Claude's response text goes through `Text.MarkdownText`:

```qml
Text {
    textFormat: Text.MarkdownText
    text: backendResponse
    wrapMode: Text.WordWrap
}
```

The response time (reported by the backend) is appended in italic below the
answer.

## AppLoad Refresh tile

A "Refresh" tile in the AppLoad grid triggers an app reload without rebooting
the tablet. It uses the AppLoad library directly — this avoids the
zombie-window bug that the built-in Reload button creates. The tile is at
`apps/croquis/refresh/`.^[extracted]

When AppLoad backends are running (Croquis, Spotify, etc.) `rm-restart-ui`
refuses a simple UI restart; a full `rm-restart-ui --reboot` is needed to pick
up new builds in that case.

## Photo generation (future step)

Photo generation was explicitly scoped out of Croquis during the build
(2026-12-02). ChatGPT image generation was separately validated via Codex on
the PC and works; it is a candidate for a later iteration if the user wants
to generate images from sketches rather than text descriptions.^[extracted]

## Related

- [[skills/remarkable-appload-backend-app]] — backend protocol, never-exit
  rule, deadlock-free sleep loop, terminate crash incident (2026-12-02)
- [[skills/remarkable-appload-qml-app]] — Canvas usage, test harness, deploy
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — verify on real device after deploy
- [[entities/remarkable-2-tablet]] — device specs, fonts, xovi layout

- 2026-12-04: [[skills/remarkable-esquisse-co-drawing]] reuses this input path and the Anthropic key for AI co-drawing.

- 2026-12-04: [[skills/remarkable-atelier-drawing-app]] draws with pen pressure and tilt by running as a qtfb app that reads evdev; an AppLoad QML app gets the pen without pressure.

- 2026-12-04: [[skills/remarkable-monde-generated-world]] uses the same Anthropic key for a world Claude Haiku draws as streamed SVG.
