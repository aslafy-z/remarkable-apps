---
title: >-
  reMarkable 2: Wiki, an offline Kiwix ZIM reader (Go backend + QML)
category: skills
tags:
  - topic/remarkable
  - topic/go
  - topic/qml
  - topic/offline
sources:
  - "conversation:2026-12-04"
created: 2026-12-04T01:50:00Z
updated: 2026-12-04T02:05:00Z
summary: >-
  Wiki in apps/wiki reads Kiwix ZIM files on the rM2: own Go ZIM reader, folded title index, StyledText links, on-demand images, 2 GB budget, Haiku summaries, review-found bugs.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-04
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-eink-touch-app-ux-rules]]"
    type: related_to
---

# reMarkable 2: Wiki, an offline Kiwix ZIM reader

AppLoad app `wiki` ("Wiki") in `apps/wiki`, built for reading
French Wikipedia, Wikivoyage and DevDocs offline on
[[entities/remarkable-2-tablet]]. Go backend plus QML frontend, same shape as
the Hacker News reader in [[skills/remarkable-appload-backend-app]]; UX
follows [[skills/remarkable-eink-touch-app-ux-rules]] (one rail on the right,
fixed bottom four buttons `Page préc.`, `Page suiv.`, `Retour`, `Fermer`).

Views: Bibliothèque (ZIM files, resume row), Rechercher (keyboard at the
bottom, field above it, results above the field), Lecteur (paged, links
tappable), Sommaire, Index A-Z, Historique, Favoris, Au hasard.

## ZIM reading in Go

- No maintained pure-Go ZIM reader exists (December 2026): `akhenakh/gozim`
  last pushed 2021, `Bornholm/go-zim` 2024 with 3 stars. A reader written
  from https://wiki.openzim.org/wiki/ZIM_file_format is about 800 lines with
  `klauspost/compress/zstd` and `ulikunitz/xz`.
- Opening reads only the 80-byte header and MIME list. Lookups
  binary-search the path pointer list with `ReadAt`; the page cache is the
  index cache. On the rM2: library scan of 7 files 93 ms, title search
  12-20 ms, article extraction 100-700 ms.
- Kiwix files from 2026 are ZIM 6.3 with `titlePtrPos` set to all ones:
  there is no title pointer list. Titles come from the front-article
  listing `X/listing/titleOrdered/v1` (uint32 entry numbers); without it,
  fall back to path order, never read the header field.
- Decompress a cluster only up to the size its blob offset table declares
  (last offset). The last cluster's end bound (`checksumPos`) can include
  other structures, and reading the zstd stream to EOF then fails with
  "magic number mismatch".
- Linktarget and deleted dirents (`0xfffe`, `0xfffd`) have no
  cluster/blob fields: the path follows the 8-byte fixed part.
- A ZIM title list is byte-ordered, so "etat" never finds "État". A side
  index `<name>.idx` (titles folded: NFD minus marks, lower case, ligatures
  expanded, `_` to space; sorted; offset table plus records) gives accent-
  and case-insensitive prefix search and a sensible A-Z order. It is built
  on the PC by `mise run push-content` (seconds) and on the tablet only for
  files that arrive without one.

## Reader specifics

- Text blocks are Qt StyledText with `<a href>` for internal links. Qt
  StyledText ignores `sup`, `sub`, `code`, `font face`; emit only b, i, a,
  br and entities. Links never nest.
- Links are written escaped (`C%2FParis#Histoire`) and resolved by the
  backend; `#anchor` links jump to the block carrying that id.
- Taps: `Text.linkAt` around the point (a few offsets) follows a link,
  otherwise left third previous page, rest next page.
- MediaWiki details that matter: infobox cells contain `<div>`s, which must
  become line breaks inside the row, not new rows; figure captions repeat
  as a legend (drop a block equal to the previous one); math images carry
  TeX in `alt` (`{\displaystyle ...}`); flags are 20x13 and skipped.
- Images are rendered when the frontend asks, for pages within one of the
  one on screen, latest request first, two workers; about 150 ms each on
  the rM2 (webp/jpeg/png, scaled at most 2x, grayscale JPEG). SVG goes to
  QML as is (`libqsvg` is on the tablet).

## Bugs a code review found that tests had missed

- A `Column` positions appended children on the next polish, so reading
  `item.y` right after `append` gives 0: restore-to-block and cross-article
  `#fragment` jumps landed on page 1 and then overwrote the saved position.
  Call `column.forceLayout()` before reading positions, only when needed.
- A delegate binding reading `model.count` (to look at the next block)
  re-evaluates in every delegate at each append: quadratic, 16 s for 2000
  blocks on the PC. Compute "glued to the next block" once while appending
  and `setProperty` the previous row.
- `cfg.Width*cfg.Height` overflows the 32-bit `int` of armv7: compare in
  int64 and keep a pixel cap (6 MP). Run `GOARCH=386 go test` to catch
  32-bit issues.
- Budget socket slices on estimated JSON size (2x text plus field
  overhead), not text length; strip control characters, which JSON turns
  into 6 bytes.
- Wrap every goroutine (request, image worker, index build) in `recover()`:
  a panic is an exit, and a backend exit crashes the UI.

## Device check (2026-12-04)

Checked with `rm-screenshot`/`rm-tap`: library with ZIM icons, search,
Wikipedia article with images and Sommaire, link followed and Retour back
to the same page, Wikivoyage, DevDocs, Index A-Z letter jump, history,
resume row, close by swipe. First page on screen 470-950 ms after the
request; long articles finish laying out in the background (5.8 s for 548
blocks). Frontend timings go to the journal as `console.warn`
(`wiki timing:`): xochitl drops `console.info`.

Not verified: CJK text in infoboxes shows as boxes (no font). The two
largest Wikipedia files were still downloading at the end of the session
(PC link ~190 KB/s shared with other sessions).

## Storage budget and the summary feature (2026-12-04)

- The user set a per-app budget: Wiki gets 2.0 GB for all ZIM files and
  indexes, and no app write may leave under 1.5 GB free on `/home` (6.5
  GB, about ten apps). The final set is history, geography and computing
  French Wikipedia selections with images, Wikivoyage FR and four DevDocs
  sets: 1766 MB. `wikipedia_fr_top_nopic` (1.4 GB) was dropped.
- The push script sums what `/home/root/zim` would hold and the free
  space left, and refuses; the backend checks free space before an index
  build or a summary write.
- "Résumé" asks `claude-haiku-5-5` (official Go SDK
  `anthropic-sdk-go/v2`, effort `low`) for five lines plus key facts, on
  tap only. Summaries are cached per article (10 MB cap) and readable
  offline; a 60,000-token daily budget is kept in a JSON file; the input
  is the plain article text cut at 12,000 characters. About 5,400 tokens
  and 4.3 s per long article from the tablet.
- The key is the Croquis one, `/home/root/.config/croquis/anthropic-key`,
  read at each request. The Go SDK v2.18 sends it as
  `Authorization: Bearer`, not `x-api-key`; a fake server in tests must
  accept that.
- A 5 s TCP dial to `api.anthropic.com:443` before the call makes "Hors
  ligne" appear in 0.2 s on a tablet without Wi-Fi, instead of after the
  request timeout.
- Testing the real API from a tablet without Wi-Fi, key never leaving
  it: a CONNECT proxy on the PC's USB address (10.11.99.8) allowing only
  `api.anthropic.com:443`, and the backend CLI run on the tablet with
  `HTTPS_PROXY` set (Go's default transport honours it). The summary it
  made stays cached for the app.

## Process notes

- Download from Kiwix with the `.sha256` fetched from download.kiwix.org
  itself; copy to the tablet only files whose hash matches. A killed and
  restarted aria2 left a stray `name.1.zim` that broke the first push.
- AppLoad registers `resources.rcc` at the first launch of a frontend and
  unregisters it on close, so a files-only deploy is picked up at the next
  launch without a UI restart; a running backend keeps its old binary until
  the next restart.
- AppLoad logs `window.qml:537: TypeError: Cannot read property
  'unloading'` when any app closes; it is not the app's error.

## Lessons learned

What surprised me on the device:

- Two shared reboots and one stray AppLoad Reload (another session's
  zombie `<AppLoad Window>`) landed in the middle of my tap batches. A
  batch whose screenshots show the wrong screen is void; rerun it, do not
  debug the app from it.
- The library gained a "Reprendre" row once something had been read, so
  every row below moved by one and my planned taps opened the wrong files.
  Rows that depend on state need a fresh screenshot before the route.
- `console.info` from QML never reaches the xochitl journal;
  `console.warn` does. Timing lines in the app use warnings.
- AppLoad registers `resources.rcc` at the first launch of the frontend
  and drops it on close: a files-only deploy shows its new QML at the next
  launch, while the backend binary stays the old one until a reboot.

What failed and why:

- `rm-tap "996 1560"` (coordinates quoted as one argument) prints its
  usage and taps nothing; the batch went on and screenshotted an empty
  search. Pass X and Y as two words and look at the tap output.
- `pkill -f <pattern>` from a shell whose own command line contains the
  pattern kills that shell (exit 144). Kill by PID.
- Restarting aria2 left a 23 kB `name.1.zim` next to the real download,
  and the first push tried to index it. Pushes now take only files whose
  sha256 matches the published one.
- A scripted edit that replaced "from this function to the end of the
  file" deleted the function appended after it. Anchor edits on both ends.
- The first content plan (3.1 GB) was cut to the 2.0 GB budget the user
  set later. Ask for the storage budget before choosing data.

What I would do differently:

- Run the code review before the first deploy, not after: it found the
  restore-position, quadratic-layout and 32-bit bugs that 19 passing QML
  tests missed.
- Download the smallest files first from the start, with retries: the
  shared link ran at ~190 KB/s and once failed name resolution.
- Assert positions in QML tests (the page actually shown), not only the
  state variables, and run `GOARCH=386 go test` for armv7 code.

Gotchas for the next tablet app:

- Lists or readers built from `Repeater` + `Column`: read `y` only after
  `forceLayout()`, and never bind delegates to `model.count`.
- Go on armv7: `int` is 32 bits; multiply sizes in `int64`.
- Qt StyledText knows b, i, u, a, br, p, font color/size, lists, pre and
  entities only.
- A backend must `recover()` in every goroutine: a panic is an exit, and
  an exit crashes the UI.

## Related

- [[entities/remarkable-2-tablet]] — the device
- [[skills/remarkable-appload-backend-app]] — protocol, Go backend, paged reader (Hacker News app: appload.go, lifecycle, survival tests and the Reader reused here)
- [[skills/remarkable-appload-qml-app]] — app format, rcc, QML on the device
- [[skills/remarkable-ui-restart-rule]] — rm-restart-ui, backends never exit
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — device checks used here
- [[skills/remarkable-eink-touch-app-ux-rules]] — rail, gestures (Rail, RailButton, KButton, TapArea, SwipeArea reused from [[skills/remarkable-kube-appload-app]])
- [[skills/remarkable-app-ux-preferences]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[synthesis/remarkable-app-storage-audit]] — budget and cache row
- [[skills/remarkable-croquis-sketch-recognition]] — owner of the shared Anthropic key file
