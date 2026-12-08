# Hacker News for the reMarkable 2

An [AppLoad](https://github.com/asivery/rm-appload) application that browses
Hacker News on the tablet and shows the linked pages as plain, paginated text.

- Feeds: Top, Best, New, Ask, Show, and En cache (every story stored on the
  tablet, pinned ones first).
- Tap a story to read the page it links to, reduced to its main text and
  images.
- Tap the comment count of a story to read the discussion. Tap a comment to
  collapse it with its replies, tap its header to expand it again.
- Nothing scrolls: lists and texts are cut in pages, which suits e-ink.
  Swipe anywhere to turn a page, so the tablet can be used with one hand.

The tablet needs Wi-Fi to fetch anything new. Pages are fetched by the
tablet itself; no proxy or third-party extraction service is involved.
An offline pack stores the first stories of Top and Best, with their
articles, images and comments, for reading without network (see Offline).

The interface is in French; articles and comments stay in their language.

## How it works

| Part | Location | Role |
| --- | --- | --- |
| Frontend | `ui/` | QML loaded by AppLoad inside xochitl. Draws the list and the reader, holds the state. |
| Backend | `backend/` | Static Go binary started by AppLoad. Talks to the Hacker News APIs, downloads pages and extracts their text. |

The frontend and the backend exchange JSON messages over the AppLoad socket
(`AF_UNIX`, `SOCK_SEQPACKET`). The frontend sends `stories`, `article` and
`comments` requests, each with a request number. The backend answers with
`stories`, `doc` (a document, sent in slices), `image` or `error` events that
echo the number, so the frontend drops answers to a request it has moved on
from. A new request cancels the one in flight.

`pack`, `packCancel`, `packStatus` and `pin` requests run beside the one on
screen: they carry no request number and never cancel it. The backend
reports on them with `pack` (progress of the offline pack) and `story` (a
story pinned, or its documents stored) events, also without a number.

A message body travels as one socket record, and the kernel limits a record
to the socket send buffer (180224 bytes on the rM2). Documents are therefore
sent in slices of about 24 KB of text.

Data sources:

- Story lists and items: the official Firebase API
  (`hacker-news.firebaseio.com`).
- Comment trees: the Algolia API (`hn.algolia.com`), one request per story.
  Top-level comments are reordered to the Hacker News ranking. When Algolia
  does not know a story yet, the backend falls back to Firebase, one request
  per comment.
- Linked pages: fetched directly, then reduced with
  [go-readability](https://codeberg.org/readeck/go-readability). Pages it
  cannot make sense of fall back to the text of the whole body.

The reader lays text on a grid of fixed-height lines and shows a whole number
of lines per page, so a page turn never cuts a line. Received blocks are laid
out 30 at a time: the first page shows at once and the page count follows.

Images: the backend downloads the images of an article, scales them to the
text column, converts them to grayscale JPEG files in the story's directory
of the store (see Offline) and tells the frontend where each one is. The
document reserves a box of the final size for every image before it is
rendered, so text never moves when an image arrives. The text waits up to
2.5 seconds for image sizes; an image still unknown by then gets a default
box. Rendering takes 1 to 3 seconds per large image on the rM2 and runs after
the text is shown. An image that would straddle two pages moves to the next.

Collapsing: a comment header carries the number of replies below it. The
frontend hides the blocks of a collapsed thread; nothing is fetched again.
After a tap the reader shows the page of the comment's header, because a
comment that ran over two pages leaves the next one starting there.

Lifecycle: the backend never exits by itself. Like other AppLoad apps, it
keeps running after its window closes, until the next UI restart. It ignores
AppLoad's terminate message (-1); when the socket ends it stops reading but
the process stays up.

## Link cards

Each story whose link is known gets a small italic line under its title in
the list, and a boxed card at the top of its article. They come from public
APIs or from the linked page's own metadata, never from a model:

| Link | Source | List line | Card |
| --- | --- | --- | --- |
| GitHub repository | REST API, no token | stars, language, license, last push | description, open issues, archived |
| GitHub pull request, issue | REST API | number, state, repository, comments | title, author, date, +/- lines for a PR |
| GitHub release | REST API | tag, date, repository, stars | release name, notes (cut at 1500 characters) |
| arXiv | arXiv API | id, two categories, date, first author | title, authors, categories, abstract |
| Wikipedia | REST summary | language, short description | summary |
| YouTube, Vimeo | oEmbed, duration from the watch page (YouTube) | channel, duration | title |
| PDF (by suffix or `Content-Type`) | the file, up to 20 MB | page count, size | the same, and that Partager sends it to the phone |
| Any other page | OpenGraph, JSON-LD, the extracted text | site, author, date, reading time (230 words a minute) | the same |

The GitHub API allows 60 requests an hour without a token. The backend
stops calling it until the reset time GitHub announces once the remaining
count reaches zero or a call is refused; the GitHub app's token is never
used. Cards are kept in `cards/<id>.json` under the cache directory, at
most 3000 files and 5 MB (oldest removed first), and fetched again after
24 hours when online. A link that has no card (a 404, a text post) is
remembered as such; a failure on the way is not.

When a list arrives online, the frontend asks for the cards of the stories
on screen with a `meta` request beside the list; the backend fetches the
missing or stale ones, three at a time, and sends each as a `meta` event.
Opening a document cancels that batch. The list itself carries the cached
cards, so they show offline. An article opened online waits at most six
seconds for an API card; the card is added to the document when it is sent,
from the cache, so stored articles show it offline too. The offline pack
fetches the card of every story it stores.

## Offline

Everything is kept under `/home/root/.cache/hackernews-rm/`
(`HN_RM_CACHE_DIR` overrides it):

| Path | Content |
| --- | --- |
| `docs/<id>/story.json` | The story's list row (Firebase item) |
| `docs/<id>/article.json` | The readable article, image boxes included, and the names of its rendered images |
| `docs/<id>/article-failed.json` | Why the linked page could not be read (HTTP error, PDF, no text); only when no readable copy exists |
| `docs/<id>/comments.json` | The whole comment tree, up to 1000 comments |
| `docs/<id>/*.jpg` | Rendered images, grayscale JPEG at the reader's column size |
| `cards/<id>.json` | Link card of a story (see Link cards) |
| `pack.json` | State of the offline pack: story ids per feed, progress, summary |
| `pins.json` | Pinned stories |
| `stories-<feed>-<offset>.json` | Last page fetched of each feed |

Files are written through a temporary file and a rename. Every article or
discussion opened online is stored there too, images included.

**Offline pack.** The **Hors ligne** button of the list's rail starts it
while online: the first 60 stories of Top and the first 30 of Best (77
stories when the two overlap), each with its item, article, images and
comments. It runs in the backend, two stories at a time with one image
decoded and rendered at a time, while the reader keeps working; the image
renders wait while the reader has a request in flight. Each story has a
four minute limit. On the rM2 through a USB link, 75 stories took 12
minutes and 18 MB. The button shows the progress
(`12/90`) and a tap on it stops the pack. Documents stored less than six
hours ago are skipped, so a second run only fetches what changed.

- When the linked page cannot be read (HTTP error, paywall answering an
  error, PDF), the comments are stored anyway and the row says
  `commentaires seuls`; a tap on it opens the comments.
- A page that fails for a passing reason (time-out) is left for the next
  run. A failed fetch never replaces a stored readable article.
- Three Hacker News API failures in a row pause the pack (`téléchargement
  interrompu`). It resumes with the same stories on a later tap, or by
  itself on the next list fetched online at least two minutes later, also
  after a UI restart (the state is in `pack.json`).
- When the app is opened online and the last pack finished more than six
  hours ago, a new one starts by itself. This only happens once a pack has
  been run by hand, and not after the user stopped one.
- Nothing large is written when `/home` would keep less than 1.5 GB free,
  the floor every app on the tablet leaves: the pack stops (`téléchargement
  interrompu : Espace disque insuffisant…`), Garder is refused with the same
  message, and an article read online is shown but not stored, its images
  rendered to `/tmp/hackernews-images` (only the article on screen).

The list header sums up the last pack: `pack 14:02 · 212 Mo · 4 sans
article`.

**Reading offline.** When a request fails, the stored answer to it is sent
instead, with `offline: true` and `syncedAt` (Unix seconds of the fetch).
Lists of Top and Best come from the pack's story ids; other feeds from the
last page fetched. Once a list has come back offline, opening a story asks
for the stored copy first, without waiting for the network to time out.

- The list header shows `synchro HH:MM` for a fresh list and `hors ligne ·
  HH:MM` for a stored one; the reader's header says `hors ligne · HH:MM`.
- Rows with a stored article and comments have a thick bar on their left
  edge, rows with one of the two a thin one. Offline, rows with nothing
  stored are grey, say `pas en cache` and do not open.
- The **En cache** feed lists every stored story, pinned ones first.

**Garder.** The reader's **Garder** button pins the story: it is never
evicted, and its missing article or comments are fetched in the background.
Pinned stories count towards the bounds below; pinning is refused once they
take half of them.

**Bounds.** The app's share of the tablet is 300 MB: 295 MB for the story
store, 5 MB for the link cards. After every write, story directories beyond
300 stories or 295 MB in total are removed, least recently used first (mtime of the directory,
renewed when a story is opened or packed). Pinned stories, the story open in
the reader and those of a running pack are never removed.

## Requirements

On the tablet: xovi with the `appload` and `qt-resource-rebuilder`
extensions. Developed against AppLoad 0.4.2 and firmware 3.24 (Qt 6.8).

On the computer: [mise](https://mise.jdx.dev), Qt 6 (`qmake6`, `rcc`,
`qmllint`, `qmltestrunner`), `rsvg-convert`, and SSH access to the tablet.

## Tasks

```sh
mise run test     # Go tests, QML lint, QML tests against a mock of AppLoad
mise run build    # build/hackernews: manifest, icon, resources.rcc, backend/entry
mise run deploy   # build, then copy to the tablet (no restart)
mise run probe    # run one backend request on the tablet, without the UI
mise run logs     # follow the AppLoad and backend logs of the tablet
```

`deploy`, `probe` and `logs` reach the tablet at `root@10.11.99.1` (USB).
Set `RM_HOST` to use another address.

## Installing

Run `mise run deploy`. It copies the application to
`/home/root/xovi/exthome/appload/hackernews` (uploaded to a staging
directory, then moved in place) and does nothing else: it never stops a
running backend and never restarts the UI. A backend of the previous version
keeps running until the next UI restart (see Lifecycle above). A new
application appears in the launcher after a UI restart, done separately.

Do not use the **Reload** button of the AppLoad launcher instead. Reading
AppLoad's application list deletes the entries handed out before. When the
list has a second reader, such as a patch that lists the applications in the
sidebar, a Reload leaves one of the two with entries pointing at deleted
objects. Tapping such an entry opens an empty "AppLoad Window" that cannot be
closed until the UI restarts.

## Using

| Where | Gesture | Effect |
| --- | --- | --- |
| List | Tap a story | Opens the linked page as text (the post itself for Ask HN; the comments when only they are stored) |
| List | Tap the comment box | Opens the comments |
| List, reader | Swipe left or up, anywhere on the content | Next page |
| List, reader | Swipe right or down | Previous page |
| Reader | Swipe right on the first page | Back to the list |
| List, reader | Précédent / Suivant, in the rail | Same as the swipes |
| Reader | Retour | Back to the list |
| List | Fil | Opens the feed picker |
| List | Hors ligne | Starts the offline pack, or stops it while it runs |
| List | Actualiser | Reloads the feed, bypassing the 5 minute cache |
| Article | Tap the right two thirds of the text | Next page |
| Article | Tap the left third of the text | Previous page |
| Reader | Commentaires (n) / Article | Switches between the page and its discussion |
| Reader | Garder / Gardé | Pins the story, or unpins it |
| Reader | Partager | Shows a QR code of the article's address; **HN** switches it to the story's Hacker News page, the only choice for a post without a link |
| Comments | Tap a comment, on its header or its text | Collapses the comment and its replies; the header stays (`[+] user · 3h · 4 replies`) and a tap on it expands them |

Every button is in one rail along the right edge, for the thumb of a right
hand holding the tablet. The last four slots (Précédent, Suivant, Retour,
Fermer) are at the same place in every view; the list keeps a disabled
Retour so that they line up.

**Fermer** closes the window, and so does a swipe from the very bottom
upwards, over about 250 pixels. The backend stays running
until the next UI restart.

## Troubleshooting

- "Pas de réseau. Vérifiez le Wi-Fi.": the tablet has no route to
  the Internet. `mise run probe` checks the same path from a terminal.
- "Le programme de l'app ne répond pas.": the backend did not start or crashed.
  `mise run logs` shows its output, prefixed with `[hackernews]`.
- The backend can be run by hand on the tablet:
  `backend/entry cli stories|article <id>|comments <id>|page <url>`.
  `backend/entry cli images <url>` renders the images of a page and prints
  the time each one takes. `backend/entry cli pack` builds the offline pack
  into the real cache and prints its progress, duration and size;
  `cli store <id>...` stores given stories like Garder, and
  `cli card <url>` prints the card of a link.
- Without Wi-Fi, the command line can go through an HTTP proxy on the
  computer the tablet is plugged into:
  `HN_RM_PROXY=http://10.11.99.x:port backend/entry cli pack`. Only that
  proxy's local address is then allowed.

## Limits

- Images are grayscale, at most 24 per article. Vector drawings, videos and
  embedded widgets are dropped, as are images smaller than 80 pixels. A page
  that falls back to the text of its whole body has no images.
- Tables become one monospace line per row.
- Content a browser would not show is left out: hidden elements, and the
  inside of collapsed `<details>` blocks, of which only the summary is kept.
- PDF and other non-text links are reported as unsupported.
- Pages that need JavaScript, a login, or that block automated clients yield
  little or no text.
- A document is cut at 600 KB of text and a discussion at 1000 comments.
- Links to loopback, private and link-local addresses are refused, so that a
  submitted link cannot reach services on the tablet or the local network.

## Layout

```
manifest.json        AppLoad manifest
application.qrc      QML files packed into resources.rcc
icon.svg             source of icon.png
ui/                  frontend
backend/             backend (pack.go, store.go, meta.go, cache.go, ...) and its tests
tests/tst_app.qml    frontend tests
tests/mock/          QML mock of the net.asivery.AppLoad module
scripts/             build and deploy scripts
mise.toml            tasks
```
