# GitHub for reMarkable

A GitHub client for the reMarkable 2, run as an
[AppLoad](https://github.com/asivery/rm-appload) application. The tablet
talks to GitHub directly over Wi-Fi; nothing runs on another machine.

## What it does

The screens follow GitHub Mobile, which already worked out how GitHub fits
on a phone and a tablet, adapted to e-ink and one-handed use:

- **Home**: "My work" tiles with counts (Inbox, Review requests, My pull
  requests, Assigned issues, Repositories, Starred), then Découvrir
  (Explorer), Suivis (Pour toi), Signets and Vus (Historique), the latest
  unread notifications and the 6 most recently opened items, kept marked
  `Gardé` when bookmarked.
- **Inbox**: Unread, Participating or All. Opening a notification marks it
  read; a long press offers Mark read and Done. Read all asks first.
- **Explorer** (discovery): a hub of sections, each a pageable list whose
  rows open what they name.
  - Tendances: github.com/trending (today, this week, this month;
    `Période` and `Langage` in the rail), with stars gained in the period.
    Développeurs: trending developers.
  - Pour toi: repositories starred by the people you follow, ranked by how
    many of them did. Sorties: releases seen in that feed, each opening
    its release notes. Activité: the feed itself.
  - Mes listes (your star lists), Sujets (featured topics, each listing
    its repositories by stars), Collections (GitHub's curated
    collections), Recherche (repository search).
  - A person (from a developer row or a repository's `Auteur`): pinned
    repositories and recent stars, their repositories, who they follow.
  - A repository adds `Auteur`, `Sujets` (its topics) and `Sorties` (its
    releases) to the rail.
  - Signets: anything kept with `Garder` (row menu, or the `Signet` button
    of a document), stored on the tablet, never as GitHub stars.
    Historique and Les plus vus: everything opened, newest or most visited
    first.
  Web pages (trending) are read without credentials; GitHub publishes no
  trending API. Emoji in titles and descriptions are dropped: the tablet
  has no font for them.
- **Pull requests and issues**: GitHub's filters (Created by me, Review
  requests, Assigned to me, Mentioning me) and Open or Closed. In a
  repository, its open pull requests and issues.
- **Conversation**: state, checks, review decision and conflicts as badges;
  description, comments, reviews and code review threads (with replies) in
  date order; failing checks by name. Comments and threads fold on a tap.
  Images in comments are shown in gray, in a box reserved before they load.
- **Files changed**: the diff, one block per file, foldable. Added lines are
  bold on gray, removed lines gray, with their `+` and `-` signs.
- **Repository**: description, facts and the README.
- **Actions**: comment; review (Approve, Request changes, Comment), as
  GitHub's "Review changes" sheet; merge with the methods the repository
  allows; close and reopen. Each change is confirmed first. Quick replies
  (LGTM, Thanks!...) save typing on the on-screen AZERTY keys.

Every control sits in one column along the right edge, stacked from the
bottom; Previous, Next, Back and Close keep their place in every view.
Gestures: swipe left or right turns the page (right on the first page goes
back), a vertical drag turns the page, a long press on a row opens its
actions, and a swipe from the very bottom edge upwards closes the app.

## Closing and the backend

Close and the swipe up from the bottom edge close the window. The backend
stays running until the next UI restart, like other AppLoad apps: it
ignores AppLoad's terminate message, keeps running when its socket closes
and never exits by itself, because AppLoad crashes xochitl when a backend
exits while its window is open. The next open reuses it.

A request still running, a sign-in waiting for the phone included, stops
when the window closes; the next open offers a new code.

## Offline

Three pieces keep the app useful on a plane: a browsing cache, an offline
pack filled ahead of time, and drafts.

**Browsing cache.** The backend keeps the last good answer of each read
view (home, inbox and other lists, conversations, files, repositories, one
file per request) in `/home/root/.cache/github-rm/` (`$GITHUB_RM_CACHE`
overrides it), written through a temporary file and a rename, readable by
root only. It keeps the 300 most recently fetched answers within 30 MB.

**Offline pack.** `Pack hors ligne: Préparer` in the home rail fills
`<cache>/pack/` in the background, read-only:

- the home page, the inbox (Unread, up to 8 pages), review requests, my
  pull requests and assigned issues (open, up to 4 pages each), and the
  list of repositories;
- for every pull request and issue of those lists: the conversation (with
  checks and review threads); for every pull request: its files and diffs
  and the issues it closes;
- the README of the 20 most recently pushed repositories, and of the
  repositories of inbox rows that are not issues or pull requests
  (releases, commits);
- discovery: Tendances (this week, pages 1 and 2) with the README of every
  repository of page 1, Pour toi and its READMEs, Sorties and their
  release notes, Mes listes and up to 10 lists with their repositories,
  Sujets, Collections, and every bookmark and the 30 most recent history
  entries.

Lists are fetched at the page size the screen shows (15 rows), so the pack
uses the same keys as browsing and a prefetched view looks exactly like a
visited one. Browsing never evicts it: the pack has its own bound (100 MB,
4000 answers) and a complete run replaces the previous pack, keeping the
older copy of an item that failed. Search requests are spaced 2.5 s apart
(GitHub allows 30 a minute); a rate-limited item waits 30 s and retries
once. The run survives the window closing; the home line shows its
progress (`Préparation hors ligne… 34 / 120 · 12,0 Mo`) or the last pack
(`Hors ligne prêt : pack du 10:41 · 307 vues · 6,7 Mo`), and the rail
button offers `Annuler` while it runs (asked first). It also starts on its
own when the app opens on a fresh home page and the last complete or
cancelled run is older than 6 h (15 min after a failed one).

Images are never stored: offline documents show their text.

**Space.** Before each pack or cache write the backend checks the free
space of `/home`: below 1.5 GB free a pack run does not start or stops
(`Espace insuffisant : moins de 1,5 Go libre sur la tablette.`) and the
browsing cache skips the write. /home (6.5 GB) is shared by about ten
apps.

**Signets and Historique.** `~/.config/github-rm/bookmarks.json` and
`history.json` (mode 0600, 300 history entries) hold row snapshots
without unread marks or relative times; they stay at sign-out and work
offline, dimmed like other lists when the document is not stored. The
prefetch never writes history.

**Reading offline.** When GitHub is unreachable, the newest stored answer
(cache or pack) is shown and the header says `hors ligne · HH:MM`, the
time it was fetched; fresh answers say `synchro HH:MM`. Offline, rows of
the home page and of lists whose document is not stored have a gray title
and start their details with `pas en cache`. Opening an unread
notification offline does not mark it read. A captive Wi-Fi portal (TLS
interception or an HTML answer) counts as offline.

**Réseau switch.** `Réseau: Auto / Coupé` in the home rail. Coupé makes
every request fail at once as if the network were down (the file
`/home/root/.config/github-rm/offline` exists while it is on), so plane
Wi-Fi that associates but never answers does not cost a 40 s timeout per
tap. No prefetch starts while it is on.

**Drafts.** A comment or review sent while GitHub cannot be reached (name
not resolved, connection refused, or the switch on) is kept as a draft;
the `Brouillon` button of the composer keeps one on purpose. Drafts live
in `/home/root/.config/github-rm/drafts.json` (mode 0600), stay at
sign-out and hold no token. `Brouillons` in the home rail lists them; a
tap selects one, and the rail offers `Envoyer`, `Modifier` (text, and on a
pull request someone else opened, the verdict: comment, approve or request
changes) and `Supprimer`. Nothing is sent on its own: `Envoyer` opens a
confirmation naming the repository, the number, the title and the text,
and only its button sends. A review applies to the commit that was read
(`commit_id`), named in the confirmation. A draft is sent once at a time,
outside the other requests, so closing the window does not cut it; when
the request may have reached GitHub without an answer, the draft stays,
marked `peut-être déjà envoyé`, and the button reads `Renvoyer`. A draft
written under another account is refused.

Merges, closes and other actions are never cached or drafted and fail
offline.

The token never reaches the cache, the pack, the drafts or the log.

## Sign-in

GitHub's device flow: the tablet shows a code and a QR code of
`github.com/login/device`; you confirm on the phone, two-factor included.
The token is stored in `/home/root/.config/github-rm/token.json` (mode
0600) and asks for the scopes `repo`, `notifications` and `read:org`.
Sign out removes it from the tablet; revoke it on github.com to end it.

The device flow needs an OAuth App, registered once:

1. On github.com: Settings, Developer settings, OAuth Apps, New OAuth App.
   Any name and homepage URL; the callback URL is not used (put the
   homepage). Tick **Enable Device Flow**. No client secret is needed.
2. `mise run client-id -- <client id>` stores it in `./client-id` (used by
   later builds) and on the tablet.

## Layout

- `backend/` is a Go program cross-compiled for the tablet. It holds the
  token, calls the REST and GraphQL APIs, turns `bodyHTML` into text blocks
  (`extract.go`), renders images (`images.go`), keeps the offline copies
  (`cache.go`), reads discovery sources (`explore.go`, `trending.go` for
  github.com/trending, `discover.go`), keeps bookmarks and history
  (`saved.go`), fills the offline pack (`pack.go`), keeps the drafts
  (`drafts.go`) and answers the frontend over the AppLoad socket
  (`appload.go`, `lifecycle.go` for the message loop). `app.go` documents the
  messages.
- `ui/` is the QML frontend. `main.qml` owns the state and the exchange
  with the backend; the other files draw.
- `tests/` holds the frontend tests, a stand-in for the AppLoad QML module,
  shared fixtures and `shots/`, which renders every view to PNG files.

## Tasks

```sh
mise run test                 # Go and QML tests
mise run shots                # build/shots/*.png
mise run deploy               # build, copy to the tablet
mise run client-id -- <id>    # set the OAuth App
mise run probe                # home counts, from the tablet
mise run prep                 # fill the offline pack, from the tablet
mise run logs                 # follow the tablet log
```

Deploy only copies files: the new tree goes to a staging directory, then
replaces the installed one with a rename. It never stops a running backend
and never restarts the UI; AppLoad serves the new files after its Reload
button or the next UI restart, which goes through
`tools/rm-restart-ui`.

`RM_HOST` selects the SSH destination; it defaults to `root@10.11.99.1`,
the USB address.

The backend also runs from a terminal, with the same credentials:
`entry cli home`, `entry cli list pulls review`, `entry cli thread
owner/repo 12`, `entry cli files owner/repo 12`, `entry cli repo
owner/repo`, `entry cli prep`, `entry cli login`. `entry cli prep` fills
the same pack as the app, honours `HTTPS_PROXY`, and with `HOME` and
`GITHUB_RM_CACHE` pointing elsewhere builds a pack on another machine.
