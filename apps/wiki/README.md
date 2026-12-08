# Wiki

Offline encyclopedia and reference reader for the reMarkable 2: an
[AppLoad](https://github.com/asivery/rm-appload) application (QML frontend
plus a Go backend) that reads [Kiwix](https://kiwix.org) ZIM files stored on
the tablet. Built for reading French Wikipedia, Wikivoyage and DevDocs in a
plane, with no network at all.

French interface, controls in one rail along the right edge, pages instead
of scrolling.

## What it does

- **Bibliothèque**: the ZIM files in `/home/root/zim`, with title, language,
  article count, size, date and search index state. The first row resumes
  the last article read, with the whole chain of articles opened from it.
  A tap opens a file's main page; a long press searches in that file.
- **Rechercher**: title prefix search that ignores case and accents
  ("etats" finds "États-Unis"), in all files or one (`Dans` button), on an
  on-screen keyboard. Results update after each key; redirects show their
  target. `Ouvrir` opens the first result.
- **Lecteur**: the article reduced to headings, paragraphs, lists, tables
  (two-cell rows as "key : value"), code, captions and images in grayscale
  at the width of the text. Pages on a fixed line grid. Links are
  underlined: a tap follows them (`#anchor` links turn to the section),
  `Retour` or a swipe right on the first page comes back to the previous
  article at the page it was left on. A tap elsewhere turns the page (left
  third back, the rest forward).
- **Sommaire** of the article with the page of each section, **Index A-Z**
  of the file with a letter bar, **Historique** (last 200 articles),
  **Favoris** (toggled from the reader), **Au hasard**.
- **Résumé**: a short French summary of the article (five lines, then
  key facts), written by Claude Haiku (`claude-haiku-5-5`) on an explicit
  tap, see below.
- Clock and battery level at the top of the rail, refreshed on page turns.

Gestures: swipe left or up for the next page, right or down for the
previous one, right on the first page to go back; swipe up from the bottom
edge to close. Every view also has `Page préc.`, `Page suiv.`, `Retour` and
`Fermer` at the bottom of the rail, always in the same place.

## Content

`mise run fetch` downloads the starter set from `download.kiwix.org` into
`content/zim-download` (ignored by git) and checks each file against the
sha256 Kiwix publishes next to it:

| File | Size | Content |
|---|---|---|
| `wikipedia_fr_history_maxi_2026-10` | 905 MB | history articles, with images |
| `wikipedia_fr_geography_maxi_2026-10` | 358 MB | geography articles, with images |
| `wikipedia_fr_computer_maxi_2026-10` | 217 MB | computing articles, with images |
| `wikivoyage_fr_all_maxi_2026-10` | 249 MB | French Wikivoyage, with images |
| `devdocs_en_{kubernetes,kubectl,go,terraform}_2026-10` | 34 MB | DevDocs references |

1766 MB with the search indexes, on the tablet since 2026-12-04.

### Storage budget

`/home` (6.5 GB) is shared by about ten tablet apps. Wiki's budget is
**2.0 GB** for every ZIM file and index in `/home/root/zim` together, and
**no write may leave less than 1.5 GB free** on `/home`:

- `mise run push-content` adds up what `/home/root/zim` would hold and the
  free space left after the copy, and refuses with a message when either
  limit would be crossed.
- The backend checks free space before building a search index on the
  tablet (the library row then reads "sans index : espace insuffisant")
  and before saving a summary.
- Other bounded state: summaries 10 MB (oldest dropped first), history
  200 entries, rendered images in `/tmp` emptied at every article.

`wikipedia_fr_top_maxi` (top articles with images, 4.5 GB) and
`wikipedia_fr_top_nopic` (text only, 1.4 GB) do not fit this budget next
to the illustrated topic selections.

`mise run push-content` builds the search index of each downloaded file
(`<name>.idx`, seconds on the PC) and copies files and indexes to
`/home/root/zim` with `rsync`, which resumes an interrupted copy. Only
files whose sha256 matches Kiwix's are taken. Any ZIM file dropped in
that directory shows up at the next opening of the library; a file
without an `.idx` gets one built on the tablet in the background
(minutes for a large file), and is searched with the usual
capitalisations of the query until then.

## Résumé (optional, needs a network)

The `Résumé` button of the reader asks the backend for a summary of the
article on screen:

1. A summary made earlier is read from `~/.cache/wiki-rm/summaries`
   (one file per article, 10 MB in all, oldest dropped first), so it
   stays readable offline.
2. Otherwise the backend needs the Anthropic key in
   `/home/root/.config/croquis/anthropic-key` (shared with the Croquis
   app, read at each request, never logged or copied), a network (a 5 s
   connection test to `api.anthropic.com` answers "Hors ligne" at once
   instead of waiting), today's token budget and room on `/home`.
3. It sends the title and the plain text of the article cut at 12,000
   characters (the lead and first sections) with effort `low`, and keeps
   the answer.

The daily budget is 60,000 tokens (input plus output), counted in
`~/.config/wiki-rm/summary-tokens.json`; a summary of a long article
costs about 5,400 tokens, so about eleven a day. Every refusal (no key,
offline, budget reached, key rejected) is a sentence in the view; reading
never depends on any of it. The view says the summary is automatic and
when it was made.

## On the tablet

Checked on the rM2 (firmware 3.24, AppLoad 0.4.2) on 2026-12-04 with
`rm-screenshot` and `rm-tap`: library with icons and index state,
search with the keyboard, a Wikipedia article with images and its
table of contents, a link followed and Retour back to the same page,
Wikivoyage pages, DevDocs (Kubectl, Terraform), history, Index A-Z with
a letter jump, the resume row, page swipes, and closing with the swipe
up from the bottom edge. Résumé checked there too: a stored summary
(Linux) and one made live from the app (Lyon, 02:18, about 6,000
tokens); the "Hors ligne" answer was checked through the CLI on the
tablet without Wi-Fi (0.2 s).

Measured there (cold start, files on `/home`):

| Step | Time |
|---|---|
| Library scan in the backend (7 to 8 files) | 93 to 110 ms |
| Library on screen after the frontend starts | 625 to 635 ms |
| Summary from Claude Haiku, long article | about 4.3 s |
| Title search, all files | 12 to 20 ms |
| Article extraction in the backend | 100 to 700 ms (Android: 532 blocks, 689 ms) |
| First page on screen after the request | 470 to 950 ms |
| Whole article laid out, in the background | 1.6 s (179 blocks) to 5.8 s (548 blocks) |
| One image decoded, scaled and written | about 150 ms |

The frontend writes these timings to the UI log as `wiki timing:`
warnings (`mise run logs`).

Known limits: no full-text search; characters outside the Noto fonts
(Chinese, Japanese, some symbols) show as boxes; the Index A-Z of a file
without a search index follows byte order, so accented titles come
after Z until the index is built.

## Layout

```
backend/            Go backend (module wiki-backend)
  zim.go            ZIM reader: header, pointer lists, clusters (zstd, xz, none)
  fold.go           accent- and case-insensitive title index (.idx files)
  extract.go        article HTML to blocks (Qt StyledText with links)
  images.go         image boxes, on-demand grayscale rendering
  library.go        ZIM directory, metadata cache, background index builds
  store.go          history and bookmarks (JSON)
  summary.go        Résumé: Claude Haiku call, summary cache, token budget, free-space guard
  app.go            requests and events
  appload.go        AppLoad socket protocol
  main.go           entry point and CLI
  testdata/         a real DevDocs ZIM file from Kiwix, for the reader tests
ui/                 QML frontend (main.qml owns the state, one file per view)
tests/              qmltestrunner tests and the AppLoad mock
scripts/            build, deploy, fetch-content, push-content
```

## Backend

### ZIM reader

No maintained pure-Go ZIM reader was found in December 2026: the
candidates were `akhenakh/gozim` (last push 2021) and `Bornholm/go-zim`
(last push 2024, 3 stars). The backend has its own, about 800 lines
with the cluster cache, written from the
[format specification](https://wiki.openzim.org/wiki/ZIM_file_format):

- Opening reads the 80-byte header and the MIME list only. Entry lookups
  binary-search the path and title pointer lists with positioned reads;
  the kernel page cache is the only index cache, so startup does not
  depend on the size of the file.
- Clusters: uncompressed blobs are read in place; zstd
  (`klauspost/compress`) and xz (`ulikunitz/xz`) clusters are
  decompressed up to the size their offset table declares and kept in a
  small LRU (6 clusters, 24 MB).
- Both namespace schemes: ZIM 6.1 (content in `C`, front article list
  `X/listing/titleOrdered/v1`) and older files (`A`, `I`, `M`).
- Full-text search (Xapian index inside ZIM files) has no Go
  implementation and is not supported; search is by title.

### Search index

A ZIM file orders titles by their bytes, so "etat" cannot find "État" by
binary search. `<name>.idx` holds every article title folded (lower case,
no diacritics, ligatures expanded) with its entry number, sorted, and is
searched with positioned reads too. Format in `fold.go`.

### Protocol

JSON messages of AppLoad type 1. Requests carry `op` and a `req` number
that every answer echoes:

| op | fields | answer |
|---|---|---|
| `library` | | `library` (books, battery) |
| `search` | `q`, `zim` ("" for all), `limit` | `results` |
| `article` | `zim`, `path` (`ns/path`, "" for the main page) or `link` | `doc` slices |
| `random` | `zim` ("" for all) | `doc` slices |
| `images` | `req` of the doc, `ids` | one `image` per id |
| `browse` | `zim`, `pos` or `letter`, `limit` | `browse` |
| `history`, `bookmarks` | | `list` |
| `bookmark` | `zim`, `path`, `title`, `source`, `on` | `bookmark` |
| `summary` | `zim`, `path` | `summary` (text, or `error` with the reason) |

An article arrives in slices (`seq`, `last`): about 8 kB of text first so
the first page shows early, then 32 kB slices, each far under the 180 kB
cap of one socket record on the tablet. Opening an article cancels the one
being opened, and typing cancels the previous search. Images are rendered
when the frontend asks for them, for the pages around the one on screen,
most recent request first, two at a time; their boxes come from the HTML
`width`/`height` attributes so the text never moves. SVG drawings are
handed to QML as they are.

The backend never exits on its own (AppLoad crashes the UI when a backend
goes away); `survive_test.go` checks it.

State: history and bookmarks in `~/.config/wiki-rm/`, library metadata,
icons and indexes built on the tablet in `~/.cache/wiki-rm/`, rendered
images in `/tmp/wiki-images` (emptied at every article), the reading
position in `~/.config/wiki-rm/frontend.ini`.

## Development

```sh
mise run test      # Go tests (reader, index, extraction, protocol) + qmllint + QML tests
mise run build     # build/wiki: manifest, icon, resources.rcc, armv7 backend
mise run deploy    # copy to the tablet; never restarts the UI
mise run fetch     # download the starter ZIM files (sha256 checked)
mise run push-content
mise run logs
```

The backend runs on the PC too:

```sh
cd backend
WIKI_ZIM_DIR=../content/zim-download go run . cli library
WIKI_ZIM_DIR=../content/zim-download go run . cli search "etats unis"
WIKI_ZIM_DIR=../content/zim-download go run . cli article wikivoyage_fr_all_maxi_2026-10 C/Lyon
WIKI_ZIM_DIR=../content/zim-download go run . cli summary wikivoyage_fr_all_maxi_2026-10 C/Lyon
```

The QML tests save a screenshot of every view in `build/shots`.

A newly installed app appears in the launcher and on the home strip after
a UI restart, done with `tools/rm-restart-ui --wait`.
