---
title: "reMarkable 2: Supermicro BMC client (Redfish + console preview)"
category: skills
tags:
  - topic/remarkable
  - topic/homelab
  - topic/redfish
  - topic/ipmi
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T15:45:00Z
updated: 2026-12-02T15:45:00Z
summary: >-
  Server BMC app in apps/bmc (AppLoad id bmc, port 8459): controls the Supermicro BMC at 192.0.2.8 over Redfish through the tablet's tailscaled, with a console capture from the web UI CGI. Built and tested against a fake BMC; the real BMC was unreachable during the build.
provenance:
  extracted: 0.7
  inferred: 0.3
base_confidence: 0.7
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-telltale-dns-client]]"
    type: derived_from
  - target: "[[skills/remarkable-app-ux-preferences]]"
    type: related_to
  - target: "[[skills/remarkable-screenshot-and-tap-over-ssh]]"
    type: related_to
---

# reMarkable 2: Supermicro BMC client

alex asked on 2026-12-02 for a "full featured" tablet client for the
iLO-equivalent of his Supermicro server: the BMC at `https://192.0.2.8`,
reached over Tailscale. Source in `apps/bmc/`, AppLoad id
`bmc`, companion port 8459. The shell (rail, dense list, detail panel,
swipes, QR pairing, offline cache, never-exiting backend) is copied from
[[skills/remarkable-telltale-dns-client]], which also supplies the
`ts-dial` route through the tablet's userspace tailscaled. UX follows
[[skills/remarkable-app-ux-preferences]].

## What it covers

Overview (power state in large type, identity, draw, CPU and system
temperature, slowest fan, last console capture, sensors out of limits, 10
latest SEL entries, power buttons and locator in the bottom strip), Console
capture, Power (every allowed `ResetType`, boot override once / always /
then restart, locator), Sensors (temperatures, fans, PSUs, voltages),
Events (SEL and BMC log, search, clear), Hardware (CPU, DIMMs, drives with
SMART prediction, NICs, PCIe, firmware), BMC (controller and clock drift,
network, services, accounts, sessions, sign-out).

## Facts and decisions

- **Redfish with Basic auth**, no session tokens. Supermicro answers a
  PATCH without `If-Match` with 428, so the companion GETs the ETag first.
  ^[inferred] From Supermicro behaviour reported for X12; the fake enforces
  it, the real board was not tried.
- **Member expansion in the companion** (`rm_expand=1`, `rm_follow=Drives`)
  instead of `$expand`, which older Supermicro firmware lacks. Four
  requests in flight at a time.
- **Certificate pinning (TOFU)**: BMCs ship self-signed certificates. The
  SHA-256 of the leaf is stored at pairing, or at the first connection when
  credentials were stored over SSH while the BMC was unreachable.
- **Console capture** is not Redfish: `/cgi/login.cgi` (name, pwd → SID
  cookie), CSRF token from `url_redirect.cgi?url_name=topmenu`,
  `CapturePreview.cgi`, then `url_redirect.cgi?url_name=Snapshot`. The
  image (BMP or JPEG) becomes a gray PNG. ^[inferred] This is the X10/X11
  web UI flow from memory; unverified on the real BMC, the app shows the
  BMC's error when it differs.
- The QML `Image` cannot send the local header, so the screenshot endpoint
  takes a per-process key from `/local/state` instead.
- Credentials were given in chat and stored only on the tablet
  (`/home/root/.config/bmc-rm/credentials.json`, 0600) with
  `mise run pair` over SSH; nothing in the repository.

## State on 2026-12-02

- Go tests (fake BMC over TLS: pairing, pinning, expand, ETag PATCH, reset,
  offline cache, console capture, backend never exits) and QML tests green;
  39 screenshots against the fake in `build/shots`.
- Installed, UI restarted with `rm-restart-ui --wait --reboot`, listed as
  "Server BMC", opened on the device: overview and sensors render, the
  "BMC does not answer" state shows, Close works.
- **Not verified against the real BMC**: `gateway`, the personal tailnet's
  subnet router for `192.0.2.0/24`, was offline for over an hour, and the
  tablet was on another network (direct connection reset). First real use:
  `mise run probe`, then open the app. Things most likely to need a fix:
  the console capture flow and the PATCH ETag on this firmware.

## Related

- [[skills/remarkable-telltale-dns-client]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-appload-backend-app]]
