---
title: "reMarkable 2: Hacker News reader with offline pack store"
category: skills
tags:
  - topic/remarkable
  - topic/go
  - topic/qml
  - topic/offline
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T17:30:00Z
updated: 2026-12-04T17:30:00Z
summary: >-
  HN AppLoad app (apps/hackernews, id hackernews): offline pack of 90 stories (~21 MB) stored per-story; link cards, right rail; how to build packs over USB when the tablet has no Wi-Fi.
provenance:
  extracted: 0.9
  inferred: 0.1
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: uses
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: uses
  - target: "[[synthesis/remarkable-app-storage-audit]]"
    type: related_to
---

# reMarkable 2: Hacker News reader with offline pack store

Project: `apps/hackernews` (AppLoad id `hackernews`).

## Offline pack

Since 2026-12-04 the app downloads a **pack** before flights: Top 60 + Best 30 stories (~77 stories, ~21 MB), stored per story in `/home/root/.cache/hackernews-rm/docs/<id>/`. Pins keep selected stories indefinitely (up to the per-app 300-story / 295 MB limit). The right rail shows story metadata with French labels.

Link cards for GitHub, arXiv, Wikipedia, YouTube/Vimeo, PDF, and OpenGraph/JSON-LD pages live in `cards/` (~5 MB). The story store takes 295 MB of the app's 300 MB share.

## USB proxy for pack builds

The tablet often has no Wi-Fi. The pack is built server-side: start a CONNECT proxy on the USB address (`10.11.99.8`) and set `HN_RM_PROXY=http://10.11.99.8:<port>` before running `backend/entry cli pack` over SSH. The app's own backend has no proxy, so after the pack the app runs fully offline.

## Device checks

Follow [[skills/remarkable-ui-restart-rule]] for deploys. Use [[skills/remarkable-screenshot-and-tap-over-ssh]] for device verification.

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[synthesis/eink-constraints-x-llm-tablet-integration]] — offline-first design context
