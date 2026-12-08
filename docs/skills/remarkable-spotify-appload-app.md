---
title: "reMarkable 2: Spotify Connect remote + ListenBrainz discovery app"
category: skills
tags:
  - topic/remarkable
  - topic/qml
  - topic/go
  - topic/spotify
  - topic/workflow
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T10:00:00Z
updated: 2026-12-02T14:00:00Z
summary: >-
  Spotify Connect remote + artist discovery AppLoad app for the reMarkable 2 (apps/spotify). PKCE sign-in on the PC, push-token to tablet; ListenBrainz/MusicBrainz for discovery (Spotify removed recommendations Feb 2026).
provenance:
  extracted: 0.8
  inferred: 0.2
base_confidence: 0.68
lifecycle: draft
lifecycle_changed: 2026-12-02
relationships:
  - target: "[[skills/remarkable-appload-backend-app]]"
    type: extends
  - target: "[[entities/remarkable-2-tablet]]"
    type: related_to
  - target: "[[skills/remarkable-agenda-google-calendar]]"
    type: related_to
  - target: "[[skills/remarkable-app-ux-preferences]]"
    type: uses
---

# reMarkable 2: Spotify Connect remote + ListenBrainz discovery

Remote control for Spotify Connect (what plays on the phone) and artist
discovery, running as an AppLoad app. Local checkout: `apps/spotify/`.
AppLoad id `spotify`. Go backend + QML frontend, Agenda shape (rail +
screens).^[extracted]

> [!note] Device status (2026-12-02)
> Deployed, paired and verified on the tablet. PKCE sign-in succeeded; the real
> library (playlists, albums, liked tracks) loads. Discovery found
> similar artists in ~1 min 30.
> Band/banner update delay fixed. All screens confirmed working.^[extracted]

## UI: Spotify-mobile layout

The app uses a Spotify-mobile style layout adapted for e-ink:

- **Tab bar at bottom** — Home, Rechercher, Bibliothèque — with a mini-player
  strip pinned just above it on every screen.
- **Home** — "Bonjour" greeting, 8 quick-access tiles, then card rows:
  Écoutés récemment, Découvertes pour toi, Tes artistes préférés, Tes playlists.
- **Recherche** — text search + category tiles.
- **Bibliothèque** — saved playlists, albums, artists.^[extracted]

## Three companion screens

- **Lecture** — current track, playback controls, Connect device picker.
- **Découvrir** — artist discovery via MusicBrainz + ListenBrainz similar
  artists (see [Discovery](#discovery) below).
- **Bibliothèque** — user's saved artists, playlists, albums.

Design in `docs/design.md`; all tasks in README:
`mise run test|shots|build|deploy|probe|pair`.

## Sign-in: PKCE on the PC, then push-token

Spotify only accepts loopback (127.0.0.1) or HTTPS redirect URIs. The tablet
has neither a browser nor a trusted cert, so the sign-in flow runs on the PC:

```bash
mise run pair        # opens a browser → PKCE flow → stores token in
                     # ~/.config/spotify-rm/token.json
mise run push-token  # moves the token to /home/root/.config/spotify-rm/token.json
                     # and deletes the PC copy (refresh tokens rotate; keep one copy)
```

**OAuth app:** the client ID of your own Spotify developer app, redirect
`http://127.0.0.1:8399/callback`. Never create a second token file — the
refresh token becomes invalid when two clients use different copies.^[extracted]

Phone QR sign-in is not feasible without a public HTTPS relay (Spotify rejects
non-loopback non-HTTPS redirects for new OAuth Apps).^[extracted]

## Discovery

Spotify removed related-artists, recommendations, and top-tracks from
developer-mode apps in **February 2026** (confirmed in earlier
research). Discovery uses:^[extracted]

1. **ListenBrainz similar-artists** (`/1/cf/similarity/artist/<mbid>/recordings`)
   for seeded recommendations.
2. **MusicBrainz** to resolve artist names to MBIDs and back. No API key
   needed for either service.

## Cover art

Cover images are downloaded, contrast-raised (+30 %), and dithered to 16 gray
levels (Floyd–Steinberg). Cached at `/home/root/.cache/spotify-rm/img/`.

Two companion processes (token refresh and cover downloader) share one token
file with a file lock — prevents race conditions when the refresh token rotates.^[extracted]

## Band (mini-player) update delay

After a playback command the companion polls Spotify state up to 4× over 5 s
until the change is visible before returning, so the mini-player reflects the
new track/state immediately. Without this, Spotify often still shows the
previous state 0.4 s after a command.^[extracted]

## Testing policy

Never send playback or library writes to the real Spotify account while
testing — the phone would start playing. Use reads only during development
(search, state, device list).^[extracted]

## Deployment

```bash
RM_RESTART=1 mise run deploy   # calls rm-restart-ui; see [[skills/remarkable-appload-backend-app]]
mise run probe                 # read: current state, devices (no playback sent)
mise run pair                  # re-run PKCE flow on the PC
mise run push-token            # copy the new token to the tablet
```

## Related

- [[skills/remarkable-appload-backend-app]] — AppLoad socket protocol, UI
  restart safety (rm-restart-ui), companion never-exit rule
- [[skills/remarkable-app-ux-preferences]] — right-edge rail, one-hand
  controls, swipe conventions for tablet apps
- [[skills/remarkable-agenda-google-calendar]] — same Agenda/Ledger QML shape
  (screens + rail), pairing via phone QR
- [[skills/remarkable-screenshot-and-tap-over-ssh]] — checking the app on the
  real device after deploy
