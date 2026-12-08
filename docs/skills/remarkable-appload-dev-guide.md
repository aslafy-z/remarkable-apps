---
name: remarkable-appload-dev-guide
title: reMarkable AppLoad Developer Guide (Public Gist)
category: skills
tags:
  - topic/remarkable
  - topic/appload
  - topic/qml
  - topic/open-source
summary: "Public onboarding guide for building AppLoad apps on the reMarkable 2, published as a GitHub Gist. 13 files: README, SKILL.md, 5 reference notes, 6 tablet scripts."
sources:
  - "conversation:2026-12-04"
created: 2026-12-05
updated: 2026-12-05
base_confidence: 0.90
lifecycle: draft
lifecycle_changed: 2026-12-05
provenance:
  extracted: 1.0
  inferred: 0.0
---

# reMarkable AppLoad Developer Guide

A public onboarding resource for anyone who wants to build apps for the
reMarkable 2 using the xovi/AppLoad ecosystem.

## Published Gist

**URL:** https://gist.github.com/example-user/<gist-id>

Created 2026-12-04 from the accumulated notes (now `docs/`) and the apps in
`apps/`. Contains 13 files:

| File | Description |
|---|---|
| `README.md` | Newcomer guide: xovi/AppLoad, SSH setup, dev prerequisites, e-ink basics, the five rules against a reboot |
| `SKILL.md` | Claude Code skill: dev loop, strict rules, tools table. Install via `git clone <gist>.git ~/.claude/skills/remarkable-appload-apps` |
| `reference-device.md` | Device facts, paths, AppLoad backend |
| `reference-qml.md` | QML constraints for e-ink, pen input, AppLoad specifics |
| `reference-backends.md` | Go companion pattern, ports, deploy |
| `reference-ux.md` | E-ink UX principles, one-hand zone, tap targets |
| `reference-testing.md` | rm-screenshot, rm-tap, rm-lock, rm-restart-ui |
| `restart-ui.sh`, `screen-lock.sh` | Tablet utility scripts |
| `rm-restart-ui`, `rm-screenshot`, `rm-tap`, `rm-lock` | Wrapper commands |

**Private details removed before publishing:** no names, domains, homelab
references, or dated incidents.^[extracted]

## Local copy

`skills/remarkable-dev/` — mirrors the published gist content.

## What is not yet published

`new-app.sh` — a QML template scaffolder with optional Go backend, tests, and
safe deploy. Mentioned in the README as "coming in the next revision"; not yet
written.^[extracted]

## Related

- [[entities/remarkable-2-tablet]] — the device
- Lookout, a Kubernetes client app, generated much of this knowledge
- [[concepts/remarkable-app-ux-guidelines]] — UX guidelines captured in the wiki
