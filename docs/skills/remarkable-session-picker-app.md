---
title: "reMarkable 2: conference session picker AppLoad app (FOST Paris 2026)"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/appload
  - topic/conference
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T16:30:00Z
updated: 2026-12-02T16:30:00Z
summary: >-
  Frontend-only AppLoad QML app (apps/fost-paris, id: fost-paris) that lists 521 CNIT conference events, lets the user tick sessions on the tablet, and exports a QR code that opens a web page pre-ticking the same sessions; deployed and confirmed on the device.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-qml-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
---

# reMarkable 2: conference session picker

Frontend-only AppLoad QML app built for FOST Paris 2026 (CNIT, Dec 2–3).
Local checkout: `apps/fost-paris/`. AppLoad id `fost-paris`.

> [!note] Device status (2026-12-02)
> Deployed and confirmed: event list, Canvas-drawn room plan, and QR screen
> all work on the tablet. Canvas renders fine inside AppLoad on this device.

## Features

- Event list sorted by day and hour (521 CNIT events).
- Checkbox selection; state saved to `/home/root/.config/fost-paris.ini`
  (uses `Qt.labs.settings` with explicit `fileName`).
- Room plan drawn with `Canvas` (not `Shape` — see [[skills/remarkable-croquis-sketch-recognition]] for the Shape/PathLine blank issue).
- QR code screen: encodes `<companion web page URL>#sel-<ids>`;
  the web page ticks those events and offers a Google Calendar link per event.

## Deployment

```bash
# Regenerates the data, builds .rcc, copies over SSH, restarts xochitl
app/deploy.sh [host]
```

After deploy the journal shows:
```
[AppLoad]: Loaded app root …/fost-paris
```

## Local test harness

```bash
QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software /usr/lib/qt6/bin/qml \
  app/test.qml -- <out-dir>
```

Saves a screenshot of each view at 1404×1872. QR code decoding verified with
OpenCV. The user confirmed the app on the tablet.

## AppLoad facts applicable to future apps

- Resources are registered under a random root (e.g. `qrc:/ILCPSKLRYV/…` in the
  log), not the manifest id — use **relative imports only** in QML.
- The root item needs `signal close` and `function unloading()`.
- The tablet ships Qt 6.8.2 with `Qt.labs.settings` available; `QtQuick.LocalStorage`
  is not present.
- Glyphs such as check marks or arrows may be absent from the tablet fonts — draw
  them with `Canvas` or use words.

## PDF fallback (unused)

`make_pdf.py` + `rm_read.py` sketch a tick-box PDF round-trip over SSH. It was
set aside before being pushed to the tablet; tick detection passed only a
synthetic test. Kept in the repo as a reference approach.

## Related

- [[skills/remarkable-appload-qml-app]] — general AppLoad QML app authoring
- [[entities/remarkable-2-tablet]] — device access, deploy commands
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — checking the app after deploy
- [[skills/remarkable-croquis-sketch-recognition]] — Canvas vs Shape rendering on the device
