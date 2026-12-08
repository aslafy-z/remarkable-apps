---
title: >-
  reMarkable 2: Veille, a tech-watch edition built on the tablet
category: skills
tags:
  - topic/remarkable
  - topic/go
  - topic/qml
  - topic/rss
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T03:00:00Z
updated: 2026-12-04T16:06:00Z
summary: >-
  Veille AppLoad app: 344 verified feeds (40 French, 3 La Une slots reserved for French) plus HN, Lobsters, GitHub and HF votes, clustered and ranked into a 25-story Une with Haiku 5.5 "pourquoi" lines, offline prefetch, source discovery.
provenance:
  extracted: 0.8
  inferred: 0.15
  ambiguous: 0.05
base_confidence: 0.8
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
---

# reMarkable 2: Veille, a tech-watch edition built on the tablet

Veille (`apps/veille`, AppLoad id `veille`, Go backend + QML,
UI in French) replaces two weak routines of alex: a ChatGPT scheduled
"Brief tech quotidien" (long prose, thin vendor sources) and a daily
open-source picks task driven by an `oss-trend-picks` taste profile.
The backend fetches every source, merges near-duplicates into stories,
ranks them and keeps a daily edition of 25 one-line stories ("La Une"),
grouped by section, each with signal badges (`HN 412 · Lob 58 · 3 src`)
and a French "pourquoi ça compte" written by Claude Haiku 5.5.

Built on the patterns of [[skills/remarkable-appload-backend-app]] (protocol,
paged reader with images, collapsible threads) and the rail/gesture rules
of [[skills/remarkable-eink-touch-app-ux-rules]].

## Sources

- 344 feeds in `backend/data/sources.opml` (embedded), 8 sections, tier
  1/2/3. Each feed was fetched and parsed by the backend's own
  `cli checkfeeds` (the real parser, not just an HTTP 200), with feed
  autodiscovery from the site when the guessed URL failed, and dropped
  when its newest item was older than 18 months.
- A second-opinion review of the list (Fable subagent) removed vendor
  marketing and news mills (InfoQ, The New Stack, CNCF, HashiCorp,
  BleepingComputer, Phoronix, Tom's Hardware, Adafruit, NASA), fixed
  mis-pointed feeds (SemiAnalysis moved to `newsletter.semianalysis.com`,
  OpenWrt "news" was the wiki recent-changes feed, a Proxmox "tags" feed
  was the commit log, llama.cpp tags every commit), deflated tier 1 (ia
  and dev had three quarters of their feeds at tier 1) and added ~100
  feeds, a fifth of them French (Bortzmeyer, Vincent Bernat, Zwindler,
  Bootlin, CERT-FR, Sekoia, CNRS Le Journal, Bon Pote...). Hardware went
  from 19 to 34 feeds.
- Vote sources each refresh: HN through Algolia (front page, >100 points in
  36 h, Show HN >30 in 48 h), Lobsters (hottest pages 1-3, newest), GitHub
  search + the trending page filtered by the oss-trend-picks profile
  (license, no forks/archived/awesome lists, star-farm clusters, Go/Rust
  and infra keywords boosted, Python demoted, descriptions mostly in
  non-Latin scripts dropped), Hugging Face daily papers (>= 5 upvotes,
  linked to arXiv).

## Ranking

- Clustering keys: canonical URL (tracking parameters, `www.`,
  `index.html` dropped; arXiv abs/pdf/version and HF paper pages folded to
  `arxiv:ID`), a release name + version in the title, or most title words
  (>= 3 shared, Jaccard >= 0.6). The story's title and link come from its
  best feed (the author's own words).
- Score: votes 35 (log scale per site, young stories extrapolated),
  cross-source 20, tier 20, freshness 15 (halves every 18 h), feedback
  ±20 (tanh of section, source and title-word weights).
- La Une: 48 h window, 2 stories guaranteed per section, then by score,
  at most 6 per section, 2 per source, 1 per tier-3 source, floor of 25
  points so a lone tier-3 item never makes it.
- Section of a vote-only story comes from Lobsters tags, else from title
  keywords with weights: one unambiguous keyword ("kubernetes", "cve",
  "llm", "fpga") or two generic ones. A single generic word let an Nvidia
  gossip story into IA and a police raid ("laptop farm") into hardware.
- A vote-only link to big media or a vendor gets tier 0.1: news, not
  insight. ^[inferred]

## Discovery of sources

- 12 months of links: Algolia `search_by_date` with `points>=20` in windows
  of 3.5 days (1000 hits max per query), ~35k HN links; Lobsters
  `/newest/page/N.json`, ~400 pages for a year, ~7k links.
- **Lobsters rate-limits**: HTTP 429 after ~100 pages at 1.2 s per page.
  Resume from the last page, wait a minute on 429, 2 s per page; the
  local DNS also timed out mid-run, so the miner resumes from a page.
- Sites keyed by host, or subdomain/first path segment on multi-author
  platforms (`*.substack.com`, `*.github.io`, `medium.com/@user`);
  Mastodon-style `/@user/123` links are social posts, not sites.
- Ranking: median points × log volume × sqrt(active months / 12), ×1.15
  on both HN and Lobsters. Without an independence signal the top was
  media and products (euronews, pcgamer, cursor.com, githubstatus). Kagi
  Small Web (`kagisearch/smallweb/smallweb.txt`) and the HN Popularity
  Contest domains CSV (`mtlynch/hn-popularity-contest-data`) as a ×1.4
  boost turned the top into people (shkspr.mobi, dbushell.com, geohot,
  gwern, fzakaria.com, matduggan.com, bcantrill).
- Ranking 40k links costs ~1 s on the PC (10-15 s on the Cortex-A7):
  the app ships a precomputed ranking (400 sites, 100 kB gz) beside the
  raw seed (2.6 MB gz), and only re-mining reads the links.

## LLM notes

- Key shared with Croquis (`/home/root/.config/croquis/anthropic-key`),
  official Go SDK, `claude-haiku-5-5`, thinking disabled, 10 stories per
  request, notes cached by canonical URL 14 days, hard daily budget
  250k input / 40k output tokens.
- Vote-only stories have no excerpt: notes for them are written after the
  prefetch, from the stored article's first paragraphs. A note is never
  written from less than 80 characters of text.
- On the device: 25/25 notes for 4.2k input tokens in 4 calls. Asking for
  70 characters gave lines that elide in the 868 px column; 60 is asked.

## Timings and state on the device

- Full refresh on the tablet (328 feeds, 6 at a time, conditional GET,
  plus votes): 1 min 45 s on a public Wi-Fi (3 min on the first run without
  validators); prefetch of 25 articles with images and both discussions:
  about 1 min; cache 7.5 MB. Binary 17 MB (SDK and seeds embedded).
- Offline was simulated without touching the tablet's Wi-Fi: the backend
  reads a proxy address from `~/.local/share/veille/proxy` at each request,
  and `http://127.0.0.1:9` (refused) makes every source fail. With every
  feed failing, the refresh marks the app offline; the feed errors of that
  run must be restored, or État reads "329 échecs".

## Checked on the device (2026-12-04, 02:20-02:45)

La Une (pages 1 and 2, French notes, `hors ligne prêt · 25/25`), long
press row menu, section list, article with images, HN discussion, Avis
panel, Découvrir with Ajouter and undo, État, Fermer back to the home
grid, offline refresh (bold `hors ligne · 02:33`) with stored article.
Not checked on the device: À lire with stored items, the feedback effect
on a later edition, the Relancer mining on the tablet, a full day of
hourly refreshes.

## Lessons learned

- Another session can close your app between two steps of a route (the
  Hacker News session opened its own app during the wait); the backend
  kept working because it never depends on a window.
- `rm-tap` writes all events at once, so it cannot long-press. Two SSH
  writes to `/dev/input/event2` (down, sleep 1.2 s, up) give a real long
  press that `MouseArea.pressAndHold` sees.
- The home grid lists a newly installed app at once (it has its own
  library); the AppLoad launcher keeps its stale list, and its Reload is
  off-limits ([[skills/remarkable-appload-backend-app]]).
- A property named `data` (or `top`, `right`) on an `Item` shadows the
  base member; qmllint reports `top`/`right`, use `entry`, `count`,
  `best` instead.
- Encoding/xml with `Strict=false` and `AutoClose=xml.HTMLAutoClose` closes
  `<link>` at once, and the stray `</link>` then ends the RSS item: every
  RSS feed parsed as empty. Leave AutoClose off for feeds.

## Storage budget

200 MB in all on the tablet (user's budget for the shared `/home`):
stored documents get what the cache and state files leave, at most 300
documents, oldest first, after 7 days. Nothing large is written below
1.5 GB free on `/home` (prefetch stops, État shows the reason). Measured
after a day: 7.5 MB cache, 36 kB state, 16.6 MB app.

## French sources (2026-12-04 afternoon)

alex asked where the French sources were: 28 were followed but none
reached La Une, because HN and Lobsters rarely carry French articles and
votes weigh 35 of 100 points (best French story 47, Une cut ~45). Fix:
16 more French feeds (Korben, Next, IT-Connect, WeScale, OCTO, Carl
Chenet, Sebsauvage, Le Hollandais Volant, Zataz, LeMagIT, Interstices...),
a `lang="fr"` attribute in the OPML, and 3 places of La Une reserved for
French stories scoring at least 15. On the PC: 190 French stories in the
pool, 3 in La Une. Korben and next.ink stay excluded from discovery
(media), but are followed as sources.

## What I would do differently

- Check that each audience the user cares about (here French content) actually reaches La Une, not only the source list.
- Verify feeds with the app's own parser from the start: a parser bug
  made 228 of 288 valid feeds look empty on the first pass.
- Ask for the independence lists (Kagi Small Web, HN Popularity) before
  ranking discovery, not after a first top-50 full of media and products.
- Pace the Lobsters miner at 2 s per page from the start.
- Simulate offline with the refused-proxy file before the first device
  route, so the offline check fits in the same locked batch.

## Related

- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-app-ux-preferences]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[skills/remarkable-appload-apps-on-home-screen]]
- `oss-trend-picks` taste profile (reused for GitHub, not in this repository)
- [[skills/remarkable-appload-backend-app]] (Hacker News app: reader, extraction, images, protocol reused)
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[skills/remarkable-wiki-zim-reader]] (also uses Haiku with a daily budget)
- [[entities/remarkable-2-tablet]]
- [[synthesis/remarkable-app-storage-audit]] (Veille row)
- [[synthesis/eink-constraints-x-llm-tablet-integration]] — synthesis
