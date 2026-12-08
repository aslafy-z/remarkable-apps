# Spotify for reMarkable: design

Approved in conversation on 2026-12-02 (the user sent the Client ID after
reading the proposal).

## Intent

The user listens to Spotify on the phone. The tablet becomes the remote
(Spotify Connect: control what the phone plays) and a place to discover
new artists close to the ones they follow, then play them on the phone in
one tap.

## Goals

- Lecture: current track, cover, artist, album, progress; play/pause,
  previous, next, volume, shuffle, repeat; the queue; the device list with
  transfer.
- Découvrir: artists similar to the user's own (followed plus top
  artists), not already followed, each with "proche de X, Y". Artist page:
  albums, then tracks; play, add to queue, follow.
- Bibliothèque: playlists, saved albums, liked tracks, drill-down to
  tracks. Tap plays in context.
- Sign-in once, nothing to type on the tablet.

## Non-goals (v1)

- Audio playback on the tablet (no speaker; Spotify Connect only).
- Text search (needs an on-screen keyboard; later).
- Sign-in from the phone by QR (needs a public HTTPS relay page; later).

## Anti-goals

- Typing a secret on the tablet. Storing the token anywhere but the tablet
  (and the PC during pairing, in memory only).
- A service hosted in the lab or elsewhere.

## Constraints (checked 2026-12-02)

- Spotify Development Mode (rules of February 2026): owner needs Premium,
  5 users max. Removed for new apps: related artists, recommendations,
  artist top tracks, new releases, batch `GET /artists` and `/albums`,
  `PUT/DELETE /me/following|tracks|albums` (replaced by
  `PUT/DELETE /me/library` with URIs), `GET /playlists/{id}/tracks`
  (replaced by `/items`, only for playlists the user owns or collaborates
  on). `GET /search` limit is 10. Artist `followers`/`popularity` removed.
- Still available: every `/me/player*` endpoint, `GET /me/following`,
  `/me/top/{type}`, `/me/tracks`, `/me/albums`, `/me/playlists`,
  `/artists/{id}`, `/artists/{id}/albums`, `/albums/{id}`,
  `/albums/{id}/tracks`.
- OAuth: Authorization Code with PKCE (no secret). Redirect URIs must be
  HTTPS or a loopback IP literal. Registered: `http://127.0.0.1:8399/callback`.
  Client ID of the user's own Spotify app (public, not a secret).
- Discovery: MusicBrainz search (artist name to MBID, 1 request/s, a
  User-Agent required) then ListenBrainz
  `labs.api.listenbrainz.org/similar-artists/json` (no key). Both answered
  on 2026-12-02.

## Approaches considered

1. **ListenBrainz similar artists (chosen).** No key, real similarity
   data; needs a name to MBID step and a Spotify search to get back to a
   playable artist.
2. Last.fm `artist.getSimilar`: better data, needs a user-created key.
3. Spotify only: no discovery left after the 2026 removals.

Sign-in: one-time PKCE login from the PC (`mise run pair`, loopback
redirect), token pushed to the tablet over SSH. Chosen over a phone QR
flow because the phone cannot reach a loopback redirect on the tablet and
Spotify refuses a LAN HTTP redirect.

## Shape

Same as `apps/agenda`: AppLoad app (id `spotify`), QML
frontend plus a static Go backend speaking the AppLoad socket protocol.

- `backend/`: `appload.go` (copied protocol), `spotify.go` (client,
  token refresh, rotating refresh token saved 0600 in
  `/home/root/.config/spotify-rm/token.json`), `discover.go` (seeds, MBID
  and similarity caches on disk, aggregation, Spotify resolution),
  `pair.go` (`entry pair` on the PC prints the token JSON; `entry
  import-token` on the tablet reads it from stdin), `app.go` (request
  dispatch, one request id echoed per answer, cancel superseded reads).
  CLI modes for testing over SSH: `state`, `discover`, `library`.
- `ui/`: right-edge rail (Agenda/Kube rule), views Lecture, Découvrir,
  Bibliothèque, detail pages (artist, album, playlist), row long-press
  menu (Ajouter à la file, Suivre/Liker, Voir l'artiste), swipe paging,
  swipe up from the bottom edge closes. Dense one-line rows.
- Lecture polls the player every 5 s while visible and redraws only on
  change.

## Left to the builder

Exact layouts, rail order, cover image handling (QML `Image` on the
`i.scdn.co` URL; drop if it does not load on the device), discovery seed
count and cache lifetimes.
