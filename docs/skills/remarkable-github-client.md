---
title: >-
  reMarkable 2: GitHub client as an AppLoad app, UX copied from GitHub Mobile
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/ux
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T04:25:00Z
updated: 2026-12-04T02:00:00Z
summary: >-
  GitHub client for the rM2 (apps/github): rail UX after GitHub Mobile, device-flow sign-in, offline pack, drafts sent by hand, Réseau switch, and list-based discovery with bookmarks and history.
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.75
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[skills/remarkable-eink-touch-app-ux-rules]]"
    type: applies
  - target: "[[skills/remarkable-app-ux-preferences]]"
    type: applies
---

# reMarkable 2: GitHub client as an AppLoad app

Sources in `apps/github/` (AppLoad id `github`): Go backend plus
QML frontend, the same shape as [[skills/remarkable-appload-backend-app]],
on the tablet described in [[entities/remarkable-2-tablet]].

> [!note] Status on 2026-12-02
> 18 QML tests and the Go tests pass; every view was checked on rendered
> screenshots. The backend ran on the tablet (DNS, TLS and the public API
> answer in 1.8 s over Wi-Fi). Not yet opened on the tablet: AppLoad lists
> the app only after a UI restart, and sign-in waits for an OAuth App
> client ID.

## No existing client

Searched on 2026-12-02: GitHub repository search (`remarkable github
client`, `topic:appload`), awesome-reMarkable and the AppLoad app list.
There are AppLoad readers (news, Kavita, Anki, CalDAV tasks) but no GitHub
client for any reMarkable model. ^[inferred] The gap is real, not a search
miss, as of that date.

## UX: copy a client that already solved the layout

alex asked to copy "a client that already exists and already thought it
through", adapted to the tablet. GitHub Mobile (phone and iPad) provides the
information architecture; the UX rules of
[[skills/remarkable-eink-touch-app-ux-rules]],
[[skills/remarkable-app-ux-preferences]] and
[[concepts/remarkable-app-ux-guidelines]] provide the physical layout.

| GitHub Mobile | On the tablet |
|---|---|
| Home: My work, Recent | Count tiles (Inbox, Review requests, My pull requests, Assigned issues, Repositories, Starred), latest unread, Recent (kept in `Qt.labs.settings`) |
| Inbox filters | Rail button "Show": Unread, Participating, All (the notifications API filters server-side) |
| Inbox swipe to Done / Read | Long press on a row, because a horizontal swipe turns the page |
| PR and issue filters | Created by me, Review requests, Assigned, Mentioning me, plus Open/Closed, via the search API |
| Conversation with Files changed, Checks | Timeline page; Files as a rail button with the count; failing checks listed by name in a foldable section |
| "Review changes" sheet | Composer whose send buttons are Approve, Changes, Comment |
| Merge button with methods | Sheet offering only the methods the repository allows |

Adaptations that were not in either source:

- Opening a notification marks it read, as the web does; Done is offered
  in the conversation's rail when it was opened from the inbox.
- Comments, review threads and changed files fold on a tap anywhere on
  them; "Fold all" turns a long diff into a file list.
- Quick replies (LGTM, Thanks!, rebase request) above the AZERTY keys, so
  typing is the exception.
- Merge is dimmed, not hidden, when not possible, so the rail keeps its
  shape inside a view.

## Sign-in: OAuth device flow

The device flow matches the "validated from the phone" rule exactly: the
tablet shows a code and a QR code of `github.com/login/device`; two-factor
authentication happens on the phone. Facts that shaped it:

- It needs an OAuth App client ID with "Enable Device Flow" ticked; no
  client secret. The user registers the app once; the ID is baked in at
  build time (`-X main.builtinClientID`) or written to
  `/home/root/.config/github-rm/clientID`.
- Reusing another product's public client ID (the gh CLI's) would work but
  would show that product on the consent page. ^[inferred] It was not done.
- Poll errors: `authorization_pending` (continue), `slow_down` (add 5 s),
  `access_denied`, `expired_token`. A network error during polling keeps
  the code valid, so the loop continues.
- Scopes `repo notifications read:org`: `repo` is the only scope that
  covers private repositories and writing comments.

## bodyHTML instead of Markdown

GraphQL `bodyHTML` gives rendered comments: mentions resolved, task lists
as `<input type=checkbox>`, emoji as `<img class=emoji>` with the character
in `alt`, and attachments of private repositories as
`private-user-images.githubusercontent.com` URLs signed for the viewer. The
HTML flattener and the image renderer of the Hacker News backend apply
unchanged, and images download without credentials. The README comes as
HTML too, with `Accept: application/vnd.github.html+json`.

One GraphQL query per conversation gets body, comments (last 100), reviews,
review threads with path, line, resolution and replies, labels, merge
methods, `viewerPermission`, `mergeable`, `reviewDecision` and the check
rollup of the last commit. Reviews with an empty body and only inline
comments are noise on their own; the threads carry the content.

## Deploying among other agents

- Several sessions deploy AppLoad apps to the same tablet. A UI restart by
  another session picks up copied files only if the copy finished first;
  here it did not, by seconds.
- `scripts/deploy.sh` copies, then restarts only with `RESTART=1` and only
  when the UI has been up for 200 s, the guard from
  [[skills/remarkable-app-ux-preferences]] (4 starts per 10 minutes, then
  a reboot that drops xovi).
- A `systemctl restart xochitl` with two AppLoad backends connected made
  xochitl exit 1 on stop; `remarkable-fail` rebooted the tablet and xovi
  was gone until a triple press on the power button. ^[inferred] Cause not
  proven. Every UI restart now goes through
  `tools/rm-restart-ui` (lock, xovi check, 200 s spacing,
  backends stopped first); its first run with the GitHub backend connected
  stopped cleanly.
- BusyBox `head` on the tablet needs `head -n 4`, not `head -4`.

## Explore

GitHub has no API for its trending page. "Trending" is a repository
search `created:>DATE` sorted by stars (7 or 30 days). "Activity" is
`/users/<login>/received_events`: recent payloads have `title: null` for
pull requests, so titles come from one GraphQL query per page with one
aliased `repository { issueOrPullRequest }` per item, and a review leaves
one event per code comment (consecutive duplicates are merged).

## Related

- [[skills/remarkable-appload-backend-app]]
- [[skills/remarkable-eink-touch-app-ux-rules]]
- [[skills/remarkable-app-ux-preferences]]
- [[concepts/remarkable-app-ux-guidelines]]
- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-ui-restart-rule]]
- [[skills/remarkable-screenshot-and-tap-over-ssh]]
- [[synthesis/remarkable-app-storage-audit]]
- [[skills/remarkable-kube-appload-app]] — rail, sheets and gesture code reused
- [[synthesis/remarkable-hardware-constraints-x-appload-ux]]

## 2026-12-02: offline copy and lifecycle

**Offline.** Cache in `/home/root/.cache/github-rm/` (`GITHUB_RM_CACHE`), one file per request (hash of op, list, filter, page, query, repo, number), mode 0600, deleted at sign-out, never holding a token. Only a network error falls back to it; an HTTP error from GitHub (403, 5xx) is shown as an error. Writes are never cached. Headers of home, lists and documents show `synchro HH:MM` or `hors ligne · HH:MM`.

Lifecycle after the 06:51 crash (see [[skills/remarkable-appload-backend-app]],
section "06:51 crash"): Close and the bottom-edge swipe call plain
`close()`; nothing calls `terminate()`. The backend ignores `-1`, never
exits on its own and parks with `for { time.Sleep(time.Hour) }` once the
socket ends; `log.Fatal` remains only in `cli` modes.
`TestBinarySurvivesClosedSocket` and `TestBinarySurvivesMissingSocket`
build the real binary and fail if it exits within 5 s (8 s for a missing
socket). The deploy script only copies files (staging + `mv`), never
kills a backend and never restarts the UI.

**On the device (07:10 to 07:15, one locked route per app, after the 07:05 UI restart).** GitHub opened from the home strip: home with live counts and `synchro 07:11`; swipe up closed it; backend alive, xochitl up.
Not checked on the device: the offline header (needs the network cut), the Close button itself (the swipe was used), the builds installed at 07:09 (they load at the next UI restart).

## 2026-12-04: offline pack, drafts and the Réseau switch (for a flight)

**Offline pack.** A "prep" run fills `<cache>/pack/` in the background: home, inbox (Unread, 8 pages), review requests, own PRs and assigned issues (4 pages each), the repositories list, then every conversation of those lists, the files and diffs of every PR, the issues each PR closes (`closingIssuesReferences`), and the README of the 20 most recently pushed repositories. On the real account it took 3 min 18 s and gave 307 answers, 7.0 MB, 0 failures.

- **Reuse the browsing cache's keys instead of a second format.** The prefetch runs the same view functions with a "quiet" recorder (record, never emit), so a prefetched view replays exactly like a visited one. The cost is key parity: the prefetch must send exactly what the QML sends (`state: "open"` even for the inbox, `query: ""`, `repo: ""`, `page`, `per` = rows that fit, 15 on the rM2; documents carry no page or per). A shared `tests/keys.json` is asserted by the QML test (what the UI sends) and by a Go test (what the pack holds), so a new keyed field on one side breaks a test.
- **A subdirectory escapes the browsing prune for free.** `pruneDir` only looks at regular files, so `<cache>/pack/` is never evicted by browsing; it has its own bound (150 MB, 4000 answers), checked *before* each write, because pruning by age would remove the first and most wanted answers (home, lists, review requests).
- **A complete run replaces the pack by planned keys, not by age.** Files whose key the run did not plan are removed; a planned item that failed keeps its older copy. A list page that fails makes the run "failed" and keeps the whole previous pack: its rows are unknown, so nothing reached through it may be removed.
- **Search is 30 requests a minute.** `repo` views also search (open PR count), so pacing goes inside `search()` through a context value, active only for the prefetch (2.5 s); a second rate-limit refusal ends the run.
- **Auto run gating by last attempt**, not by last success: 6 h after a complete or cancelled run, 15 min after a failed one, asked once per window open, only after a fresh (online) home page.
- **E-ink progress budget.** Progress events at most every 15 s or each tenth of the run, only while a frontend is attached (AppLoad `-2`/`-3`), and the total grows by a whole batch at once so the screen shows a real "34 / 120".
- The run lives outside the request slots: closing the window does not cancel it; sign-out cancels it and waits before removing the cache.

**Drafts, never sent on their own.** A comment or review whose request failed before reaching GitHub (DNS or dial error only; a timeout may have arrived) becomes a draft, and while the app believes it is offline the composer saves drafts directly even if the network came back unnoticed. Drafts live in `~/.config/github-rm/drafts.json` and survive sign-out. Sending is one op (`sendDraft {id}`) called from a confirmation that names repo, number, title, text and, for reviews, the commit read (`commit_id`, so an offline approval never covers commits pushed later). The target comes from the stored draft, never from the document on screen. The send runs outside the request slots (closing the window cannot abort a POST in flight), one at a time; a failure after the request may have arrived marks the draft "peut-être déjà envoyé" and the button reads "Renvoyer". Selection in the list is by draft id, because the list re-sorts on every save.

**Réseau switch.** Plane Wi-Fi often associates without internet; every request then waits for the 40 s timeout. A persisted switch (a file in the config directory, checked per request because the backend cannot be restarted) makes every request fail as a dial error at once. It replaced a debug "API root override" file: redirecting the API root would have sent the bearer token to whatever host the file named. Captive portals (TLS interception, HTML answer) also count as offline.

**Offline marks.** Home and list events carry `avail: {rowKey: bool}`, computed at emit time (not recorded, since the pack fills after the lists); offline, rows whose document is not stored get a gray title and "pas en cache" in their details, kept black for e-ink legibility. Opening an unread notification offline does not send mark-read.

**Two Fable reviews earned their cost.** The design review caught the token-leaking redirect, the wrong-target draft editor, duplicate sends on cancel and the self-evicting pack; the code review caught a transient list error wiping the pack, the composer posting live under an "offline" banner, index-based draft selection, and pruning that dropped the home page first.

**Tablet facts on 2026-12-04.** The tablet had no Wi-Fi (`wpa_state=SCANNING`, no address), and GitHub answered 401 to the stored token (it worked on 2026-12-03 16:16): sign-in again from the phone before relying on the pack. A CLI run of the backend on the tablet can still reach GitHub through the PC: a CONNECT-only proxy on `127.0.0.1` of the PC, `ssh -R` to the tablet, and `HTTPS_PROXY=http://127.0.0.1:<port>` for the run (Go honours it; TLS stays end to end, so the proxy never sees the token). With the tablet's token refused, the pack was built on the PC with `entry cli prep` (`HOME` and `GITHUB_RM_CACHE` pointing at a scratch directory, the user's own `gh` login, read-only) and copied to the tablet; it holds no token (checked against the exact token string).

**Checked on the device (2026-12-04 01:24, tablet without Wi-Fi, so genuinely offline).** Home with `hors ligne · 00:22` and the pack line, inbox, my pull requests (9 pages), a pull request conversation, its diff (`Files changed`, 30 pages), a comment written offline saved as a draft, the draft listed in `Brouillons`, the send confirmation naming `example-user/example-repo #9` (cancelled, nothing sent), the draft deleted, `Réseau: Coupé` toggled and restored, Close. Not checked on the device: a real send of a draft (forbidden in tests; covered by Go tests against a fake server), the automatic run on open (needs network and a valid token).

**Packaging trap.** A new QML file must be listed in `application.qrc`: the PC tests load `ui/` from disk and passed, while on the tablet `main.qml` failed with `DraftList is not a type` and AppLoad left a blank full-screen window that blocked every other session until a reboot. `mise run test` now fails when a `ui/` file is missing from the qrc.

## 2026-12-04: discovery and saving

alex found Explore "too basic" next to GitHub and to clients that "save things properly". Research across GitHub's surfaces and other clients (GitHub Mobile, OpenHub, GitNex, Trendy, SwiftHub) gave the design:

- **Every discovery view is a list**, selected by `filter` and `query`, so rows stay tappable and pageable, reuse the cache keys and enter the offline pack without protocol changes. A local hub (`Explorer`) lists the sections and marks which are stored offline.
- **Sources.** github.com/trending (repos and developers, day/week/month, language) is HTML parsed from `article.Box-row`; GitHub has no trending API, the page is public, fetched without the Authorization header and under the offline switch. "Pour toi" ranks repositories starred by followed people from up to 3 pages of `received_events` (page 4 answers 422). Featured topics (`search/topics is:featured`), topic repositories through GraphQL `search(type: REPOSITORY)` (1 point, outside the 30/min REST search bucket; `topic.repositories` errors server-side), collections from the `github/explore` repository (tree + raw `index.md` front matter), star lists through GraphQL `viewer.lists`, people and organizations through `repositoryOwner` (`user(login:)` answers NOT_FOUND for an organization). There is no recommendation field in the GraphQL schema and the dashboard "For you" feed needs a web session.
- **Saving.** Local bookmarks (`Garder`, never GitHub stars) and an automatic history of every document and person/topic/collection/list opened (300 entries, visit counts for "Les plus vus"); snapshots drop unread marks, thread ids and relative ages, and the served prefixes ("gardé le", "vu le") are stripped again when a served row is kept. Home "Recent" is fed from that history, so there is one history. A corrupt store is set aside as `.bad` instead of blocking writes.
- **Pack.** Adds trending pages 1-2 with the README of every row of page 1, Pour toi and its READMEs, releases with their notes, star lists, topics, collections, every bookmark and the 30 newest history entries: 407 answers, 8.7 MB on the real account. Storage budget from the coordinator: pack 100 MB, view cache 30 MB, refuse writes below 1.5 GB free on /home. A single network error on an item retries once after 5 s (Go's client already retries a GET whose kept-alive connection dropped, so a test must inject a dial error in a RoundTripper to exercise this).
- **Fonts.** Descriptions on trending pages contain emoji; rows are filtered of pictographs, variation selectors and joiners before sending, since the tablet has no emoji font.
- **Fan-out pattern that worked.** Three research agents (GitHub surfaces with live `gh api` checks, other clients, code audit), one spec written as a protocol contract, a Fable design review, then a backend and a frontend agent in parallel on disjoint files with a shared `tests/keys.json`, then a Fable code review whose fixes were split the same way. The contract file plus an amendments section kept both agents in step; the code review still found mismatches the agents could not see from one side (organization logins, Back during a loading child list, offline state reset by local lists, bookmark key of tagged releases).

**Discovery checked on the device (2026-12-04 02:30, `Réseau: Coupé` set over SSH, restored after).** Home with the Découvrir, Suivis, Signets and Vus tiles and `pack du 01:53 · 407 vues · 8,3 Mo`; the Explorer hub with Développeurs, Activité and Recherche marked `pas en cache` (not in the pack); Tendances page 1/2 offline; a trending repository's README with topics, Sujets/Sorties/Auteur counts; `Garder` turning into `Gardé`; Pour toi; Signets and Historique holding the kept repository. The test bookmark and history entry were removed afterwards. Not checked on the device: anything needing GitHub online (the token is refused until alex signs in again from the phone), people and topic lists offline (in the pack, not opened), the long-press menu.

## Lessons learned (2026-12-04)

- **Surprised on the device.** The tablet had no Wi-Fi and the stored token was refused (401) the day of the flight preparation: an offline feature cannot rely on the tablet fetching its own pack. Building the pack on the PC with the same binary (`entry cli prep`, `HOME`/`GITHUB_RM_CACHE` in a scratch directory) and copying only the pack worked, and the pack format being the browsing cache's made the copy enough.
- **What failed and why.** A new `DraftList.qml` missing from `application.qrc` passed every PC test (files loaded from disk) and blanked the app on the tablet, blocking other sessions until a reboot. A unit test that "covered" a network retry passed without the retry because Go's HTTP client retries a GET on a dropped kept-alive connection; only an injected dial error in a `RoundTripper` exercised it (checked by removing the fix and seeing it fail).
- **What to do differently.** Check the device build's resource list before the first deploy, and take one screenshot of the app right after opening it before running a long tap route (the first route here tapped a blank window for two minutes). Ask for the storage budget and the shared reboot slot before deploying, not after.
- **Gotchas for the next app.** Reuse the browsing cache's keys for any prefetch and assert key parity from both sides with one shared JSON file. Keep features that write to an account behind an explicit confirmation op that is the only sending path, and test that nothing else sends. Debug switches must not redirect requests carrying a token; make them fail requests instead. Web pages fetched for discovery go without the Authorization header. Strip emoji from text the tablet must draw.
