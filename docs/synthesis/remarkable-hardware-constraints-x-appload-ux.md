---
title: reMarkable 2 Hardware Constraints × AppLoad UX Conventions
category: synthesis
tags:
  - topic/remarkable
  - topic/ux
  - topic/qml
  - topic/hardware
sources:
  - "[[entities/remarkable-2-tablet]]"
  - "[[concepts/remarkable-app-ux-guidelines]]"
  - "[[skills/remarkable-eink-touch-app-ux-rules]]"
  - "[[skills/remarkable-app-ux-preferences]]"
  - "[[skills/remarkable-appload-backend-app]]"
  - "[[skills/remarkable-appload-qml-app]]"
created: 2026-12-04T00:00:00Z
updated: 2026-12-04T00:00:00Z
summary: "The reMarkable 2's hardware physics — e-ink, armv7, 20 MB free root, SEQPACKET 180 KB cap, single-window AppLoad — are not limits around which UX is designed; they determine which UX is correct."
provenance:
  extracted: 0.2
  inferred: 0.75
  ambiguous: 0.05
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-04
---

# reMarkable 2 Hardware Constraints × AppLoad UX Conventions

## The Connection

[[entities/remarkable-2-tablet|The tablet's]] hardware facts — grayscale e-ink display at
226 dpi, armv7 two-core CPU with ~820 MB RAM available, 20 MB free on the root partition,
the AppLoad SEQPACKET protocol's 180 KB per-message cap, and the single-window
sandbox — are documented as technical constraints. What the individual skill pages don't
say explicitly is that these constraints are **deterministic**: each one maps
to exactly one correct UX decision. ^[inferred]

The UX conventions described across [[concepts/remarkable-app-ux-guidelines]],
[[skills/remarkable-eink-touch-app-ux-rules]], and [[skills/remarkable-app-ux-preferences]]
are not personal preferences that happened to be validated — they are the design
that the hardware forces on any application that wants to feel native.

## Where They Co-occur

Every AppLoad app page in the wiki revisits the same hardware/UX mapping:

| Hardware fact | UX implication that follows |
|---|---|
| E-ink refresh is slow and partial refresh is per-rectangle | No CSS transitions, no sliding panels, no opacity fades; only instant flips. Animated state changes feel broken on e-ink because the screen cannot refresh fast enough for them to look like motion. |
| Screen is 1404 × 1872 px grayscale at 226 dpi — tall, narrow | Vertical layouts dominate. A horizontal button row spans the full width of a narrow portrait screen and pushes controls far from the thumb. A right-edge vertical rail packs the same controls into one thumb zone. |
| ARM v7 two-core at ≤1 GHz under real load | Heavy QML animations cause frame drops visible on e-ink as ghost frames. Keep render cycles cheap: static layouts with discrete state changes, not continuous animations. |
| AppLoad sandbox is single-window; no background refresh | There is no concept of "background fetch while another screen is visible". The backend must serve the visible screen immediately or queue requests while the window is gone. Each view must be self-contained with its loaded data. |
| SEQPACKET message cap 180 KB per record | A backend cannot stream a large response in one shot. It must page data before sending. Paged content is therefore the only architecture that works at scale — not a UX choice. |
| Root partition 20 MB free; `/home` 2 % used | App binaries go under `/home/root`, not `/usr`. Every app page specifies this as a build/deploy constraint. |
| AppLoad starts the backend at app launch, kills it at close | No persistent daemon state across sessions. Any app that relies on background computation must rebuild it at startup. This forces apps toward stateless per-session models with caching. ^[inferred] |

## Cross-cutting Insight

The reMarkable 2 UX pattern — right-edge vertical rail, all controls in one thumb column,
paged content, gestural navigation, instant-flip transitions, go-backend for data work —
is not a style guide. It is the unique fixed point of the hardware constraints.
^[inferred]

For any app that deviates from this pattern, the hardware will punish it:
- Horizontal button rows require wide thumb travel on a narrow screen.
- Animations and transitions lag visibly on e-ink.
- Oversized single messages hit the SEQPACKET 180 KB cap.
- Large binaries fill the 20 MB root.
- Stateful backgrounds cannot survive AppLoad window close/reopen.

Future app development can treat this synthesis page as a requirements document:
given the tablet hardware, the UX is not a design question — it is a physics question.

## Tensions and Trade-offs

**One-hand rail vs. familiar bottom-row:** alex confirmed the right-edge vertical rail
through explicit feedback on the Kube app. But the "one hand no travel" preference in
[[skills/remarkable-app-ux-preferences]] initially pointed toward a bottom corner cluster.
The tension resolves by separating *one-handed reachability* (thumb zone) from *axis
of travel* (vertical, since the display is tall). The right-edge rail satisfies both:
it is in the thumb zone and uses the natural vertical travel direction.

**Paging vs. infinite scroll:** The 180 KB SEQPACKET cap forces paging at the data layer.
But paging at the UI layer also suits e-ink because a full-screen flip on page change
causes less visual disruption than a partial scroll that leaves ghost frames mid-screen.
The two constraints reinforce each other — paging wins at both the protocol and the display
physics levels.

**Offline cache vs. fresh data:** The armv7 CPU makes on-the-fly parsing expensive.
Pre-fetching and caching parsed data in `/home` sidesteps this, but the AppLoad
single-window model means the cache window is one session. Apps must balance cache
freshness against cold-start latency for every view.

## Strongest Objection

The claim that the UX conventions are *forced* by hardware physics overstates it: users
adapt to suboptimal interfaces on slow hardware all the time, and "feels wrong" is not
the same as "is impossible". A horizontal button row on a reMarkable 2 would work —
it would just be uncomfortable. The hardware rules out some choices (e.g. 500 KB
messages) but does not uniquely determine others (e.g. button placement). The correct
weaker claim is that the hardware *eliminates the wrong answers fast*, leaving a narrow
corridor of viable designs — the rail being the best of that corridor, not the only one.

> test: build a reMarkable app with a bottom-row button layout and a smooth-scroll list
> and ask alex to use it for a week — does the discomfort actually prevent use, or just
> reduce preference? The difference matters for whether "hardware forces UX" is a physical
> claim or a usability claim.

## Open Questions

- Does Qt 6.8.2's `PathView` or `Flickable` with `clip: true` produce fewer e-ink ghost
  frames than a manual paged flip? None of the app skill pages benchmark this directly.
- How does the 180 KB SEQPACKET cap interact with image data? The Hacker News reader
  [[skills/remarkable-appload-backend-app]] sends images, but the actual image encoding
  and size management per record are not documented explicitly.
- The root partition (20 MB free) will eventually fill. What is the eviction policy for
  app binaries when space is tight, and how should apps signal this condition gracefully?
- Does the `Reload` zombie-window bug (documented in [[skills/remarkable-appload-backend-app]])
  affect all apps that reload data, or only apps that use a specific QML pattern?

## Related

- [[entities/remarkable-2-tablet]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[skills/remarkable-app-ux-preferences]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-appload-qml-app]]
- [[synthesis/remarkable-appload-pipeline-x-agent-verification]]
- [[synthesis/remarkable-app-storage-audit]]
