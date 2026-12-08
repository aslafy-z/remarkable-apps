# Spotify for reMarkable 2

Two AppLoad apps that turn the tablet into a Spotify Connect remote and a place to discover artists close to the ones you follow. Nothing plays on the tablet: they control the phone (or any other Spotify device). Both share one Go backend, the token and the caches; install both and keep the one you prefer.

| AppLoad id | Name on the tablet | Frontend | Layout |
|---|---|---|---|
| `spotify-app` | Spotify | `variants/app/ui` | Spotify's phone app adapted to e-ink |
| `spotify` | Spotify v1 | `ui` | dense lists with the control rail on the right edge |

## Spotify (`spotify-app`)

- Tabs Accueil, Rechercher, Bibliothèque along the bottom, with the mini-player above them on every screen (cover, title, artist, devices, heart, play/pause); a tap on it opens Now Playing.
- **Accueil**: greeting by time of day, eight shortcuts (recently played contexts, then playlists), shelves "Écoutés récemment", "Découvertes pour toi" (ListenBrainz, "proche de X"), "Tes artistes préférés", "Tes playlists", "Tes albums". A shelf turns by page with a horizontal swipe or its arrows.
- **Rechercher**: on-screen AZERTY keyboard, results grouped Artistes, Titres, Albums, Playlists (ten each, Spotify's limit), "Parcourir" tiles of the top artists while the field is empty. A track found plays in its album.
- **Bibliothèque**: chips Playlists, Albums, Artistes, "Titres likés" first, list or grid.
- **Album, playlist, Titres likés**: big cover, title, artist or owner, details, heart, "…", shuffle and play, numbered tracks with the playing one marked.
- **Artist**: wide picture, name, Suivre or Abonné, shuffle and play, the newest release and its tracks (Spotify removed popular tracks), Discographie (Albums or Singles et EP), "Les fans aiment aussi".
- **Now Playing**: context, big cover, title, artist, heart, progress, shuffle, previous, play/pause, next, repeat, devices (with volume) and the queue.
- "…" or a long press opens a bottom sheet: Ajouter aux titres likés, Ajouter à la file d'attente, Aller à l'artiste, Aller à l'album (or Suivre, Lire, Ouvrir for other rows).
- Gestures: a swipe to the right goes back, a vertical drag turns the page (down closes Now Playing and sheets), a swipe up from the very bottom edge closes the app. Back is at the top left; Fermer is the cross in each tab's header, and in the gear's sheet on Accueil.
- Images: the backend downloads Spotify covers (only from `scdn.co` and `spotifycdn.com`), renders each at the size it is drawn (round for artists), stretches the contrast, dithers to the panel's 16 gray levels (Floyd-Steinberg) and writes a PNG under `/home/root/.cache/spotify-rm/img/` (80 MB, oldest first). QML only loads `file://` paths. On the tablet a 1000 px cover takes 0.7 s, a 300 px one 0.1 s.

## Spotify v1 (`spotify`)

- **Lecture**: cover, title, artist, album, progress; play/pause, previous, next, volume, shuffle, repeat; the queue; the device list with transfer. The player is read every 5 s while Lecture is in front, and the screen is redrawn only when the state changed. With no active device it says "Rien ne joue : ouvre Spotify sur le téléphone".
- **Découvrir**: artists similar to your top artists (medium term) and followed artists, not already followed, each with "proche de X, Y". Computed in the background with partial results shown as they come. An artist opens its page: albums and singles, then "Similaires".
- **Bibliothèque**: playlists, saved albums, liked tracks, down to the tracks.
- A tap on a track plays it in its context (album, playlist, liked tracks) on the active device. A long press opens the row menu: Lire, Ajouter à la file, Liker / Suivre / Enregistrer, Voir l'artiste, Voir l'album.

Every control is in the rail on the right edge. Swipe left or right to turn pages, right on a detail page to go back, and up from the very bottom edge to close the app.

## Pairing

Sign-in happens once, on the PC, with Authorization Code and PKCE (no secret, loopback redirect `http://127.0.0.1:8399/callback`). With the tablet plugged in over USB:

```sh
mise run pair         # opens the browser, keeps the token in ~/.config/spotify-rm
mise run push-token   # moves it to the tablet, then deletes the PC copy
```

The token lives in `/home/root/.config/spotify-rm/token.json` (mode 0600). Spotify rotates the refresh token on each refresh, so only one copy may exist; `push-token` deletes the PC one. Until a token is there, the app shows these two steps and a "Réessayer" button.

## Layout

```
backend/            static Go backend (armv7), started by AppLoad for either app
  main.go           modes: AppLoad socket, pair, state, discover, library, home, similar, dither
  appload.go        AppLoad SOCK_SEQPACKET protocol
  app.go            request dispatch, Spotify reads and commands
  home.go           requests of the Spotify-style frontend: home, search, artist page, like, images
  images.go         cover download, scaling, contrast, dithering, PNG cache
  spotify.go        Web API client: 401 refresh and retry, 429 Retry-After, error codes
  token.go          token store with rotating refresh token, shared by both apps under a lock
  pair.go           PKCE sign-in on the PC
  discover.go       seeds, MusicBrainz and ListenBrainz, disk caches, ranking
ui/                 v1 QML frontend (main.qml, NowPlaying, RowList, DetailPanel, rail, gestures)
tests/              v1 QML tests against an AppLoad mock, screenshot harness, fixtures
variants/app/       Spotify-style frontend: manifest, ui/, tests/ (TapArea and SwipeArea are copies of ui/, checked equal)
scripts/            build.sh and deploy.sh (RM_APP=spotify or spotify-app), shot-fixtures.sh
docs/design.md      approved design
```

Tasks: `mise run test` (Go and both QML frontends), `mise run shots` and `mise run shots:app` (every screen to `build/shots/` and `build/shots-app/`, the latter with made-up plasma covers rendered by the backend's pipeline), `mise run build` / `build:app`, `mise run deploy` / `deploy:app` (`RESTART=1` restarts the UI), `mise run probe`, `mise run logs`.

Both apps may run at once, each with its own backend and socket (`/tmp/spotify.sock`, `/tmp/spotify-app.sock`). They share `token.json`: a refresh holds an flock on `token.json.lock` and reads the file again first, so the rotating refresh token is spent once; a refused refresh (`invalid_grant`) reads the file once more in case an older backend rotated it.

The backend never exits in AppLoad mode, and the deploy script never kills a running backend: both crashed the tablet UI before (see the Agenda app). Deploying with `RESTART=1` goes through `tools/rm-restart-ui`.

### Terminal modes

All read-only. `SPOTIFY_HOME` overrides the data directory (default `/home/root/.config/spotify-rm`), `SPOTIFY_API` the Web API base, `SPOTIFY_CACHE` the image cache (default `/home/root/.cache/spotify-rm`).

```sh
entry state           # user, player, devices, queue
entry discover        # compute Découvrir and print it
entry library         # start of playlists, albums, liked tracks
entry home            # Accueil shortcuts and shelves
entry similar <name>  # MusicBrainz and ListenBrainz only, no Spotify account needed
entry dither <in> <out.png> <w> [h] [round]   # render an image as covers are drawn
```

On the PC: `cd backend && SPOTIFY_HOME=$HOME/.config/spotify-rm go run . state`.

## Discovery

1. Seeds: `/me/top/artists?time_range=medium_term` (weighted by rank) then `/me/following`, 40 at most.
2. Each seed name goes to MusicBrainz for its MBID (one request per second, `User-Agent: remarkable-spotify/0.1 ( https://github.com/ )`).
3. ListenBrainz `labs.api.listenbrainz.org/similar-artists/json` gives similar artists per MBID; scores are normalised per seed and summed across seeds.
4. Seeds and followed artists are left out; the best candidates are found on Spotify by exact name with `/search?type=artist` (limit 5), which also gives their picture.

Caches in `$SPOTIFY_HOME/cache/`: MBIDs 90 days (misses 30), similar lists 14 days, Spotify matches 30 days, the finished list 24 hours (then recomputed when Découvrir opens; "Actualiser" forces it). The first run takes about one second per seed.

## Limits (Spotify Development Mode, rules of February 2026)

- The app owner needs Premium to control playback; at most 5 users.
- Gone and not used: related artists, recommendations, artist top tracks, new releases, batch `GET /artists`, `GET /playlists/{id}/tracks`, `PUT /me/following|tracks|albums`. Hence discovery through ListenBrainz and saving through `PUT /me/library?uris=…`.
- `GET /playlists/{id}/items` only answers for playlists you own or collaborate on; other playlists show a note, and "Lire" still plays them.
- `GET /search` returns at most 10 results; `/artists/{id}/albums` at most 10 per request (the artist page reads up to 50).
- Artist `followers` and `popularity` are gone, and genres come back empty, so rows show neither.
- Following an artist goes through `PUT /me/library` with a `spotify:artist:` URI, which the endpoint's page does not list; whether Spotify accepts it is not confirmed. Hearts read `GET /me/library/contains`.
- No text search and no audio on the tablet (v1).
