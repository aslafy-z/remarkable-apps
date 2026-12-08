# Veille for the reMarkable 2

An [AppLoad](https://github.com/asivery/rm-appload) application that builds a
daily tech-watch edition on the tablet: about 330 verified feeds and five
vote-based sources are fetched, near-duplicates are merged into stories,
stories are ranked, and the best 25 become "La Une", one line each with
the sources that carried them and, when a Claude API key is present, a
one-line French "pourquoi ça compte".

Interface in French; articles and comments stay in their language.

- **La Une**: about 25 stories of the last 48 hours, grouped by section
  (Infra/SRE/K8s, Linux/systèmes, Sécurité, Dev/langages, IA,
  Électronique/hardware, Sciences, Open source). Each row: title, why it
  matters (LLM line, or the feed excerpt in « »), source, signal badges
  (`HN 412 · Lob 58 · 3 src`).
- **Rubriques**: every story of a section over the last 3 days, by score.
- **Lecteur**: the article as paged text with its images, and the Hacker
  News and Lobsters threads of the story as two other modes of the same
  reader (collapsible threads).
- **À lire**: stories kept for later, stored for offline reading.
- **Avis**: "plus de ce genre", "moins de ce genre", "masquer la source",
  from a long press on a row or the reader's `Avis` button. They change
  the ranking at the next edition.
- **Découvrir**: independent blogs and newsletters ranked from 12 months
  of Hacker News and Lobsters links, with one-tap `Ajouter`; and the list
  of followed sources (tier, mute, remove).
- **État**: last fetch, failing sources, offline readiness, LLM budget.

Every story of La Une and of À lire is stored with its article, images
and both discussions after each refresh, so the edition reads without
network (plane mode). The tablet needs Wi-Fi to fetch.

## How it works

| Part | Location | Role |
| --- | --- | --- |
| Frontend | `ui/` | QML loaded by AppLoad inside xochitl. Draws the views, holds the view state. |
| Backend | `backend/` | Static Go binary started by AppLoad: fetching, clustering, ranking, discovery, article extraction, image rendering, LLM notes, storage. |
| Sources | `backend/data/sources.opml` | The shipped feed list, embedded in the binary. |
| Discovery seed | `backend/data/discover-seed.json.gz` | 12 months of mined HN and Lobsters links, embedded. |

Frontend and backend exchange JSON messages over the AppLoad socket
(`SOCK_SEQPACKET`, 180 kB per record on the rM2, so documents travel in
24 kB slices). Requests carry `op` and a `req` number; answers echo it and
the frontend drops answers to a request it has moved on from. Side events
(`story`, `status`, `editionReady`) carry no number.

Refresh: when a window opens and the last refresh is older than 30
minutes, then every hour while a window stays open. Feeds are fetched 6
at a time with conditional GET (ETag, Last-Modified). The edition, the
pool of stories and the feed states are stored, so the next open shows
the last edition at once. A refresh never reflows the screen: the footer
says `Nouvelle édition prête` and `Actualiser` shows it.

Lifecycle: the backend never exits by itself (AppLoad crashes xochitl when
a backend exits); it ignores AppLoad's terminate message and parks when
the socket ends. Close is a plain `close()`.

## Sources

`backend/data/sources.opml` holds 344 feeds, each fetched and parsed on
2026-12-04 (`tools/check-final.tsv` has the item count and newest date of
each). Grouped by section, each with a tier:

| Tier | Meaning | Score weight |
| --- | --- | --- |
| 1 | Must-read: independent experts, research groups, primary sources | 1.0 |
| 2 | Good, more volume or vendor engineering | 0.6 |
| 3 | High-volume news or "à l'essai" (every discovered source starts here) | 0.25 |

Policy, applied with a second-opinion review of the whole list:

- People and research groups first; vendor blogs only when they publish
  real engineering (Cloudflare, Fly.io, Oxide, Tailscale), never product
  marketing (CNCF member posts, HashiCorp, Stripe, InfoQ, The New Stack
  were dropped).
- No low-quality aggregators or press-release mills (BleepingComputer,
  Phoronix, Tom's Hardware, Adafruit and NASA were dropped).
- A feed must answer, parse, and have posted in the last 18 months.
- A third of a section at tier 1 at most, so the tier still discriminates.
- French sources (40, marked `lang="fr"` in the OPML): LinuxFr,
  Bortzmeyer, Vincent Bernat, Zwindler, Bootlin, IT-Connect, WeScale,
  OCTO, Korben, Next, Carl Chenet, Sebsauvage, Le Hollandais Volant,
  CERT-FR, Sekoia, Lexfo, Zataz, LeMagIT, MiniMachines, Framboise314,
  CNRS Le Journal, Bon Pote, Binaire, Interstices, The Conversation,
  Framablog, Journal du hacker, Human Coders News, Ezratty and others.
  Their stories rarely collect HN or Lobsters votes, so La Une keeps 3
  places for them (see Ranking).
- Release feeds (Kubernetes, Talos, Cilium, Argo CD, Flux, k3s, Ceph,
  CoreDNS, Prometheus, Helm, OpenTofu, Go, Rust, OpenWrt...) drop alpha,
  beta, rc and nightly tags.
- Excluded on purpose: Rachel by the Bay (bans polling clients), feeds
  whose last post is older than 18 months (Gwern, without.boats, Chip
  Huyen, Bartosz Ciechanowski...).

Vote-based sources, fetched at each refresh:

| Source | What | Requests |
| --- | --- | --- |
| Hacker News (Algolia) | front page, stories over 100 points of the last 36 h, Show HN over 30 points of the last 48 h | 3 |
| Lobsters | hottest pages 1 to 3 and newest, with tags | 4 |
| GitHub | new repositories of the week with stars, Go and Rust of the last two weeks (search API), and the trending page | 4 |
| Hugging Face | daily papers with at least 5 upvotes (linking to arXiv) | 1 |

GitHub repositories go through an open source picks profile: open source license required
(NOASSERTION, BUSL, SSPL, Elastic rejected), not archived or a fork, a
description, no awesome-lists, roadmaps, crypto or cheat repos, star-farm
clusters rejected (three repos created within two minutes with the same
star count), then a taste boost (Go, then Rust; Kubernetes, CLI/TUI,
security, self-hosted, observability, agents as infrastructure).

To re-verify every feed and rebuild the OPML: `mise run sources`
(candidates in `tools/candidates.tsv`).

## Ranking

Items about the same thing are merged into one story when they share:

- the canonical URL (scheme, `www.`, tracking parameters, trailing slash,
  `index.html` dropped; arXiv abs/pdf/version and Hugging Face paper pages
  folded to `arxiv:ID`; YouTube ids);
- a release name and version in the title (`release:talos 1.12`);
- or most title words (at least 3 significant words in common and a
  Jaccard similarity of 0.6).

The story takes its title and link from its best feed (the author's own
words), else from the first vote source. Its section comes from the feed,
else from Lobsters tags, else from title keywords; a story with no
section never reaches La Une.

Score, out of 100 before feedback (`backend/score.go`):

| Part | Weight | Computation |
| --- | --- | --- |
| Votes | 35 | best of log(points) / log(scale) with scales HN 500, Lobsters 60, GitHub 1500, HF 80, plus a third of the others; under 12 hours old, points are extrapolated (at most tripled) |
| Cross-source | 20 | each independent source after the first adds a third (feeds of different hosts, HN, Lobsters, GitHub, HF) |
| Tier | 20 | best feed tier: 1.0, 0.6, 0.25; vote-only stories 0.4 |
| Freshness | 15 | halves every 18 hours |
| Feedback | ±20 | tanh of the sum of the section, source and title-word weights |

La Une takes the 48 last hours: each section first gets its two best stories,
then the best stories by score, at most 6 per section, 2 per source and 1
per tier 3 source; a tier 3 story alone (no votes, no second source)
cannot reach the 25-point floor. Three places go to the best stories of
French-language sources (`lang="fr"`) scoring at least 15, which would
otherwise never reach La Une. Stories already in the morning edition
keep their place at later refreshes of the same day.

Feedback (`plus`, `moins`) moves the story's section by 0.25, its feeds by
0.5 and its first four title words by 0.6, each weight capped at ±3.
`masquer la source` hides the story's best feed, or its host when it only
came from vote sources. Every mark can be undone from the same menu.

## Discovery

`Découvrir` ranks sites from 12 months of links:

- Hacker News stories with at least 20 points (Algolia, windows of 3.5
  days) and every Lobsters story (newest pages, paced at one page every
  1.2 to 2 seconds, with a one-minute wait on HTTP 429).
- Links are keyed by site: the host, or the subdomain or first path
  segment on multi-author platforms (`*.substack.com`, `*.github.io`,
  `medium.com/@user`, `dev.to/user`, `buttondown.com/user`...).
- Big media, platforms, paper hosts, vendors and corporate engineering
  blogs are excluded (`discoverDeny` in `backend/discover.go`), and so are
  sites already followed.
- A site needs 3 posts over 2 months at least; more than 200 posts a year
  is a publication and is left out.
- Score = 100 × quality × volume × consistency, where quality is the
  median HN points on a log scale (300 = 1) or the median Lobsters score
  (30 = 1), volume grows with log2(posts) up to 1.2, consistency is the
  square root of the active months over 12; ×1.15 when the site appears
  on both HN and Lobsters, ×1.05 when it is in the kilimchoi
  engineering-blogs list.

Independence lists then weigh in: a site listed in Kagi's Small Web or in
the HN Popularity Contest domains (personal blogs) gets ×1.4.

The seed shipped with the app was mined on the PC on 2026-12-04 (`mise run
mine`, about 40,000 links) together with its ranking (400 sites, feeds
found for most), so opening Découvrir on the tablet reads a small file.
The tablet extends the window with `Relancer` (HN since the last run,
Lobsters back to the last run, 60 pages at most), then ranks it again.
`Ajouter` follows a site at tier 3 with the feed found at mining time,
or looks the feed up on the site.

## LLM notes

When `/home/root/.config/croquis/anthropic-key` exists (the Croquis app's
key; `VEILLE_KEY_FILE` overrides it), the backend asks Claude Haiku 5.5
(`claude-haiku-5-5`, official Go SDK, thinking off) for a short
French "pourquoi ça compte" (60 characters asked) and a three-line summary of each story of La
Une that has none. Ten stories per request, notes cached by canonical URL
for 14 days, hard daily budget of 250,000 input and 40,000 output tokens
(at most about 0.05 USD a day at Haiku 5.5 prices). Without a key, or
once the budget is spent, rows show the feed excerpt in « ». The key is
never logged.

## Storage

| Path | Content |
| --- | --- |
| `/home/root/.local/share/veille/` (`VEILLE_DATA`) | `sources.json` (added, removed, tiers, muted, dismissed), `feedback.json`, `reads.json`, `saved.json`, `llm.json` |
| `/home/root/.cache/veille/` (`VEILLE_CACHE`) | `feeds.json`, `votes.json`, `pool.json`, `edition.json`, `meta.json`, `mine.json`, `docs/<story>/` (article, discussions, JPEG images) |

Budget, set by the user for the shared `/home` partition: Veille takes
200 MB at most in all (cache, stored articles and images, LLM cache, user
state). Stored documents get what the other files leave: those outside
the pool, the edition and À lire go first, oldest first, beyond 300
documents or the budget, and after 7 days. Nothing large is written while
`/home` has less than 1.5 GB free: the prefetch stops and État says
`Stockage refusé : moins de 1,5 Go libres sur la tablette.` Files are
written through a temporary file and a rename.

An HTTP proxy can be given in `/home/root/.local/share/veille/proxy`
(`http://ip:port`) to fetch through the computer when the tablet has no
Wi-Fi; only that proxy's address is allowed among local addresses.

## Development

```sh
mise run test      # Go tests (parsing, clustering, scoring, discovery, protocol) and QML tests
mise run build     # build/veille: manifest, icon, resources.rcc, backend/entry (armv7)
mise run deploy    # copy to the tablet; never restarts the UI or kills a backend
mise run probe     # one refresh on the tablet over SSH, prints La Une
```

QML tests save screenshots of every view in `build/shots/`. A newly
installed app appears after an AppLoad rescan or a UI restart
(`tools/rm-restart-ui`); QML updates are read at the next
open; a backend update needs a UI restart because the old backend keeps
running.
