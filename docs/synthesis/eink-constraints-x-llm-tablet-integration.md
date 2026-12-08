---
title: "e-ink constraints × LLM tablet integration"
category: synthesis
tags:
  - topic/remarkable
  - topic/llm
  - topic/ux
  - topic/e-ink
sources:
  - "skills/remarkable-homelab-diagnostics-and-briefing"
  - "skills/remarkable-veille-tech-watch"
  - "skills/remarkable-lookout-k8s-talos-client"
  - "skills/remarkable-lab-homelab-ops"
  - "skills/remarkable-kube-appload-app"
  - "concepts/remarkable-app-ux-guidelines"
created: 2026-12-04T23:10:49Z
updated: 2026-12-04T23:10:49Z
summary: "e-ink physics forces LLM into exactly two roles on the tablet: pre-generated server-side annotator (Haiku, cached) or on-demand 15-second explainer (Opus). No middle ground exists."
provenance:
  extracted: 0.3
  inferred: 0.6
  ambiguous: 0.1
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[synthesis/remarkable-hardware-constraints-x-appload-ux]]"
    type: extends
---

# e-ink constraints × LLM tablet integration

## The Connection

Every tablet app that added an LLM component converged independently on the same structural choice: run it before the user arrives, or run it on explicit demand with a visible wait. The same hardware physics that determines layout and navigation (slow refresh, no hover, session brevity) also determines where AI fits — not as a design preference but as a constraint. ^[inferred]

## Where They Co-occur

Four apps built in late 2026 each reached an LLM integration decision:

| App | LLM use | Model | Trigger | Wait |
|---|---|---|---|---|
| **Veille** (tech watch) | "pourquoi ça compte" per story | Haiku 5.5 | Server-side, before screen | None — already on screen |
| **Lab/Kube diagnostics** | 3-incident briefing per problem set | Haiku 5.5 | Server-side, cached by hash | None — already on screen |
| **Lookout** (k8s/Talos) | "Explain" for selected object | Opus 5.5 | User tap | ~15 s, spinner shown |
| **Homelab briefing** (shared) | Ties Lab + Kube signals into incidents | Haiku 5.5 | Server-side, cached | None — pre-generated |

Veille, Lab, and Homelab all chose role 1 (pre-generated annotator). Lookout chose role 2 (on-demand explainer). No app chose anything in between. ^[extracted]

## Cross-cutting Insight

**e-ink eliminates the middle ground that most LLM UX relies on.**

On a standard screen, the design space for AI includes: instant autocomplete, 1–2 second suggestion, 5-second loading state with partial streaming, 15-second wait. The first two or three of these feel interactive; the last one feels slow but acceptable.

On e-ink with a ~500 ms full refresh and sessions measured in seconds (open app, check status, close), only the poles remain viable: ^[inferred]

- **Pre-generated:** the LLM result arrives before the app opens. The user sees the answer immediately, like any other data row. Cost and latency are hidden in the backend polling loop. This works only when the input set is bounded and cache-friendly (a fixed set of unhealthy nodes, a daily story batch).

- **On-demand, explicit, waited:** the user deliberately taps an "Explain" or similar button, sees a spinner for 10–15 seconds, and reads a full response. The deliberateness of the tap signals that the user accepted the wait. This works for rare single-object queries (one Kubernetes object, one Talos machine).

The absent middle — a 2–3 second inline suggestion appearing while the user browses — does not exist on the tablet. A 2-second wait with no spinner is worse than a 15-second wait with one: the user sees a frozen screen and assumes a crash. Partial streaming requires frequent partial refreshes, which cause visual flicker and consume battery. ^[inferred]

## Tensions and Trade-offs

**Pre-generated freshness vs. cost:** Haiku pre-generation is cheap enough to run on every backend poll, but the results go stale between refreshes. A "pourquoi" line written at 06:00 may be outdated by 14:00 if the story context changed. The Veille app accepts this; the homelab diagnostics app invalidates by input hash.

**On-demand depth vs. e-ink patience:** Lookout uses Opus 5.5 for Explain because the on-demand path justifies a heavier model — the user already chose to wait. Haiku would be faster but would give shallower answers on a complex Kubernetes object. The 15-second wait is acceptable because it replaced a mental query that would have taken longer. ^[extracted]

**Rule table vs. AI judgment:** Homelab diagnostics adds a deterministic rule table (one French cause line per unhealthy row) before calling Haiku. This is not a fallback — it is structurally first, and Haiku only runs when the rule table produces enough signals to justify a cross-app synthesis. AI never runs where a rule suffices. ^[extracted]

## Strongest Objection

The two-role claim (pre-generated vs. on-demand) is derived from four apps built by one developer in a short window. It is possible that the absence of a middle ground reflects personal preference or time constraints rather than a structural e-ink constraint — another developer might have shipped a 2-second streaming sidebar that works fine.

> test: does partial QML text streaming with ~500 ms e-ink refresh produce acceptable UX on the rM2, or does it cause visible flicker and user confusion? Build a minimal proof-of-concept with QML `Text { text: liveText }` updated every 300 ms and measure subjective feedback.

If streaming QML updates on e-ink prove smooth enough, the middle ground exists and this synthesis's central claim needs revision. ^[ambiguous]

## Open Questions

- Can the pre-generated and on-demand roles coexist in a single app without UX confusion? (Lookout has both Explain and potentially a future pre-generated briefing.)
- What is the right cache invalidation strategy when pre-generated content depends on live cluster state that changes between polls?
- Does Haiku vs. Opus choice follow the trigger (pre-generated = Haiku, on-demand = Opus) as a rule, or is it coincidental to the four apps?

## Related

- [[entities/remarkable-2-tablet]]
- [[synthesis/remarkable-hardware-constraints-x-appload-ux]]
- [[skills/remarkable-homelab-diagnostics-and-briefing]]
- [[skills/remarkable-veille-tech-watch]]
- [[skills/remarkable-lookout-k8s-talos-client]]
- [[skills/remarkable-lab-homelab-ops]]
- [[concepts/remarkable-app-ux-guidelines]]
