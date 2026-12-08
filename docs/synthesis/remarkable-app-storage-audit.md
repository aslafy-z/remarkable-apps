---
title: >-
  reMarkable 2 AppLoad apps: storage and cache audit
category: synthesis
tags: [remarkable, appload, storage, caching]
sources:
  - conversation:2026-12-02
created: 2026-12-02T18:30:00Z
updated: 2026-12-04T16:00:00Z
summary: >-
  Where each AppLoad app on the tablet keeps caches and state, which caches are capped, which grow without bound, and the measured usage on 2026-12-02.
provenance:
  extracted: 0.8
  inferred: 0.2
  ambiguous: 0.0
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-02
---

# reMarkable 2 AppLoad apps: storage and cache audit

## Context

22 AppLoad apps are installed on [[entities/remarkable-2-tablet]]. Several keep offline copies and image caches. The question was whether any of them can fill the tablet's storage.

## Finding

Measured on 2026-12-02 over SSH (Wi-Fi, `192.0.2.50`):

| Partition | Size | Free | Notes |
|---|---|---|---|
| `/` | 256 MB | 21.8 MB (91 %) | Stock. Only Photos writes there (sleep screen). |
| `/home` | 6.5 GB | 5.8 GB (7 %) | All app code, state and caches. |
| `/tmp` | 502 MB tmpfs | RAM | Shares the 1 GB of RAM with xochitl. |

App caches and state together: about 13 MB. AppLoad app code: 270 MB, of which KOReader 88 MB and Kube 26 MB. `~/.vellum` (Tailscale and other packages) 75 MB. xochitl documents 40 MB.

Cache policy per app, read from the sources in `apps/*/backend`:

| App | Location | Bound | Verdict |
|---|---|---|---|
| Hacker News | `~/.cache/hackernews-rm/docs/<id>/` (article, comments, JPEGs per story), `pack.json`, `pins.json` | 300 stories or 300 MB (budget set for all apps on 2026-12-04), LRU by directory, pinned kept but counted (pins capped at half); no large write below 1.5 GB free on /home; offline pack ~18 to 21 MB for 75 to 77 stories (2026-12-04) | Bounded |
| Veille | `~/.cache/veille/` (`feeds.json`, `pool.json`, `edition.json`, `mine.json`, `docs/<story>/` article, discussions, JPEGs), `~/.local/share/veille/` (sources, feedback, reads, saved, LLM notes) | 200 MB in all; stored documents get what the other files leave, 300 max, oldest first, 7 days for stories out of the pool, edition and À lire; no large write below 1.5 GB free on /home; 7.5 MB after the first day (2026-12-04) | Bounded |
| GitHub | `~/.cache/github-rm`, offline pack in `~/.cache/github-rm/pack`, drafts, bookmarks and history in `~/.config/github-rm/`, images in `/tmp/github-images` | One file per request; 300 newest within 30 MB; pack 100 MB / 4000 answers, replaced by each complete run; history 300 entries; writes refused below 1.5 GB free; cache and pack cleared at sign-out | Bounded since 2026-12-02; pack since 2026-12-04 (9 MB on the real account) |
| Photos | `~/.cache/photos-rm` PNGs | 400 MB LRU, trimmed to 80 % | Bounded, largest budget |
| Photos | `~/.config/photos-rm/offline` | One file per URL with query; 300 newest within 30 MB | Bounded since 2026-12-02 |
| Photos | `/usr/share/remarkable/suspended.png` on `/` | `enoughRoom` checks size + 4 MB first | Guarded |
| Photos | `~/.local/share/photos-rm/pinned` (offline albums, 2026-12-04) | 600 MB cap, no write under 1.5 GB free on `/home`, GC of unreferenced files | Bounded |
| Streamline, Ledger | `~/.config/streamline-rm/cache/<port>` | One file per GET path with query, up to 8 MB each; 200 newest within 40 MB per port; cleared at re-pairing | Bounded since 2026-12-02 |
| Spotify | `~/.cache/spotify-rm/img` | 80 MB LRU | Bounded |
| Spotify | `~/.config/spotify-rm/cache/caches.json` | Maps keyed by artist, TTL on read, no eviction | Slow growth, small |
| Library | `~/.cache/library-rm/covers`, `~/.config/library-rm/cache` | Files older than 60 days, pruned only at backend start | Mostly bounded |
| Telltale, BMC | `~/.config/<app>-rm/cache` | 300 newest files, 2 MB each | Bounded |
| Kube | `~/.config/kube-appload/cache` | One file per view key, no prune | Bounded by cluster shape |
| Kube + Lab briefing | `~/.local/share/homelab-brief/` (signals per app, briefings per hash, usage, lock) | 30 briefings of a few kB, oldest removed; writes refused below 1.5 GB free on /home; under 5 MB (2026-12-04), see [[skills/remarkable-homelab-diagnostics-and-briefing]] | Bounded |
| Lab, Tailscale, Agenda | fixed keys; Agenda one `.ics` per subscription (32 MB max each) | Bounded by configuration |
| Météo, Mots, Démineur, Flipper, FOST, Hublot | `Qt.labs.settings` `.ini` | Tiny |
| Tactiques | app 4.6 MB (puzzles in `resources.rcc`), `~/.config/tactiques.ini`: rating, 1000-entry history, 8 kB seen set | About 100 kB of state at most; deploy refuses below 1.5 GB free (2026-12-04) | Bounded |
| KOReader | `appload/koreader/cache` (656 KB) | KOReader's own policy, not checked ^[inferred] |
| Patience | `~/.config/patience.ini` (`Qt.labs.settings`) | Move list of at most six games plus statistics, tens of kB | Bounded |
| Casse-têtes | `~/.config/cassetetes.ini` (`Qt.labs.settings`): games with undo history, 2 ready puzzles per level; bundled sets inside the 0.9 MB app | About 10 KB; solved games drop their history | Bounded |
| Wiki | `/home/root/zim` ZIM files + `.idx`; `~/.cache/wiki-rm` (library.json, icons, indexes built on the tablet, summaries); `/tmp/wiki-images` | ZIM set 1766 MB under the 2.0 GB budget, push refused past it or under 1.5 GB free; summaries 10 MB oldest-first; index builds and summary writes check free space; `/tmp` emptied at every article | Bounded (2026-12-04) |
| Atelier | `~/.local/share/atelier` (drawings as compressed tiles, `strokes.jsonl`, `undo.bin`), PNG exports `~/atelier-*.png`, notebook PDFs it created | 200 MB in all, refuses writes below 1.5 GB free, never deletes; drawings and PNGs deleted by the user in the app (2026-12-04) | Bounded |

## Reasoning

No app writes custom data to `/`, so the nearly full root partition is not at risk beyond the Photos sleep screen, which checks free space. `/home` has 5.8 GB free and the hard caps add up to under 500 MB (Photos 400 MB, Spotify 80 MB). The unbounded caches (GitHub, Photos offline JSON, Streamline) store small JSON answers; reaching hundreds of MB would take thousands of distinct views or searches. ^[inferred]

`/tmp` is RAM. Hacker News and GitHub keep only the current document's images there, so the RAM cost stays at a few MB.

## Implications

- GitHub, Photos offline and Streamline grew without bound, one file per query and page. Since 2026-12-02 each calls `pruneDir(dir, maxFiles, maxBytes)` (`backend/prune.go`, same code in the three repos) after every write: newest files by mtime kept, newest always kept, hidden `.tmp-*` files skipped. Unit tests in `prune_test.go`; deployed, the three apps opened on the device and wrote cache files with the new binaries. The pruning itself was not triggered on the device (needs more than 200 to 300 views).
- New backends with an offline cache should cap both file count and bytes, like `pruneDir`.
- Library prunes only when its backend starts, and backends never exit on their own ([[skills/remarkable-ui-restart-rule]]), so pruning happens only after a UI restart or reboot.
- Leftovers worth reviewing, not removed: `spotify` ("Spotify v1", 7.6 MB, next to `spotify-app`), `~/.library.old` (10 MB), `~/sleep-screen-dont-panic*.png` (3.3 MB), `~/appload-sidebar.qmd.bak`.
- Not checked: KOReader's cache limit, real JSON sizes after months of use.

## Budget per app (set 2026-12-04)

The user asked that no app fill the tablet: every app has a hard budget on `/home` (6.5 GB), and every app refuses a large write, with a visible message, when `/home` would drop below 1.5 GB free.

| App | Budget |
|---|---|
| Wiki (ZIM files, all together) | 2.0 GB |
| Immich | 400 MB LRU + 600 MB pinned albums |
| Hacker News (pack, read docs, images, pinned) | 300 MB |
| Veille | 200 MB |
| Atelier (drawings; refuses new saves, never deletes) | 200 MB |
| GitHub | 30 MB views + 100 MB offline pack |
| Spotify images | 80 MB (unchanged) |
| Tactiques, Casse-têtes, Patience, Hublot | 50 MB each |
| Voie (timetable included, 14 MB, no cache) | 50 MB |
| [[skills/remarkable-monde-generated-world|Monde]] (12 MB app, worlds and cached scenes stop at 80 MB, never auto-deleted) | 100 MB |
| Esquisse (app 13 MB + sessions, engine B images, PNG exports; refuses new writes, never deletes) | 100 MB |
| [[skills/remarkable-lookout-k8s-talos-client|Lookout]] (app 40 MB, Talos client in the backend; state.json only) | 60 MB |
| Kube + Lab shared briefing (`~/.local/share/homelab-brief`) | 5 MB |

Sum of budgets with the existing app code (about 0.5 GB): about 4.2 GB, leaving more than 2 GB free. A new app gets a budget here before it ships.

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-immich-photos-client]]
- [[skills/remarkable-streamline-admin-client]]
- [[skills/remarkable-github-client]]
- [[skills/remarkable-telltale-dns-client]]
- [[synthesis/remarkable-appload-pipeline-x-agent-verification]] — development pipeline and deployment invariants
- [[skills/remarkable-hublot-flight-companion]] — Hublot, 1.5 MB, no cache
- [[skills/remarkable-voie-train-companion]] — Voie, 14 MB, no cache
