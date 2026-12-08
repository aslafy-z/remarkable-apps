# reMarkable apps

Apps, tooling and notes for a reMarkable 2 running [xovi](https://github.com/asivery/xovi) and [AppLoad](https://github.com/asivery/rm-appload) (firmware 3.24, Qt 6.8). Each app is a QML frontend, most with a static armv7 Go backend that runs on the tablet. Nothing in this repository holds a key, a token or a personal setting: those are written on the tablet by hand (see [Keys and settings](#keys-and-settings)).

## Layout

| Path | What |
| --- | --- |
| `apps/<name>/` | One AppLoad app per folder, each with its README, `mise.toml` and tests |
| `tools/` | Device helpers used by every app: `rm-restart-ui`, `rm-screenshot`, `rm-tap`, `rm-lock`, `rm-ssh-wifi`, `rm-keepawake`, the qtfb shim patch |
| `tools/appload-sidebar/` | xovi QMD patches that put AppLoad apps on the home screen and in the sidebar, plus a Tailscale status badge |
| `skills/remarkable-dev/` | Agent skill for building AppLoad apps: scaffold, QML, backend, device and UX references |
| `docs/` | Knowledge pages: one per app, platform notes, UI and UX rules for e-ink and touch |

## Apps

Status notes come from each app's README and knowledge page. "Checked on device" means it was run on a real tablet.

| App | AppLoad id | What it does | Backend | Status notes |
| --- | --- | --- | --- | --- |
| [agenda](apps/agenda) | `agenda` | Google calendars, read-only, from their secret iCal addresses, with an offline copy | Go | Addresses entered from a phone page |
| [atelier](apps/atelier) | `atelier` | Drawing and painting app with pressure, tilt and eraser (qtfb + evdev) | Go | Real pen and two-finger gestures unverified |
| [bmc](apps/bmc) | `bmc` | Supermicro BMC client over Redfish, with console preview | Go | Not yet verified against a real BMC |
| [cassetetes](apps/cassetetes) | `cassetetes` | Sudoku, nonogram, hashi and slitherlink with unique solutions | QML only | |
| [croquis](apps/croquis) | `croquis` | Draw, then Claude describes the drawing in French | Go | |
| [esquisse](apps/esquisse) | `esquisse` | AI co-drawing: line art that completes your strokes | Go | |
| [flipper](apps/flipper) | `flipper` | Pinball played with the stylus | QML only | Pen feel and e-ink frame rate unconfirmed |
| [fost-paris](apps/fost-paris) | `fost-paris` | Conference session picker with room plan and QR hand-off | QML only | Checked on device; event over, kept as an example |
| [github](apps/github) | `github` | GitHub client with an offline pack, discovery, bookmarks; drafts are sent only by hand | Go | Checked on device |
| [hackernews](apps/hackernews) | `hackernews` | Hacker News with linked pages as paginated text, offline pack | Go | |
| [hublot](apps/hublot) | `hublot` | Offline flight companion, position estimated from the clock | QML only | Checked on device |
| [kube](apps/kube) | `kube` | Touch-driven Kubernetes browser in the spirit of k9s | Go | |
| [lab](apps/lab) | `lab` | Homelab ops: ntfy, GoAlert, Kener, ArgoCD, Forecastle | Go | Pairing not yet checked on device |
| [library](apps/library) | `library` | OPDS catalog client that files EPUB and PDF into the stock library | Go | Some parts unverified, see its README |
| [lookout](apps/lookout) | `lookout` | Kubernetes and Talos client; writes are off unless enabled on the tablet | Go | Confirm sheet and Logs unchecked on device |
| [meteo](apps/meteo) | `meteo` | Open-Meteo forecasts in French | QML only | Checked on device |
| [minesweeper](apps/minesweeper) | `minesweeper` | Minesweeper (Démineur) | QML only | |
| [monde](apps/monde) | `monde` | A world drawn by a small model, explored by touch | Go | |
| [patience](apps/patience) | `patience` | Klondike, FreeCell and Spider, two taps per move | QML only | |
| [photos](apps/photos) | `photos` | Read-only Immich client with offline albums | Go | Offline mode checked on device |
| [spotify](apps/spotify) | `spotify`, `spotify-app` | Spotify Connect remote and artist discovery (two variants) | Go | Needs your own Spotify app client ID |
| [streamline](apps/streamline) | `streamline` | Admin client for a Streamline server | Go | |
| [tactiques](apps/tactiques) | `tactiques` | Chess tactics trainer with 50,000 bundled Lichess puzzles | QML only | |
| [tailscale](apps/tailscale) | `tailscale` | UI for the `tailscaled` already on the tablet | Go | |
| [telltale](apps/telltale) | `telltale` | TelltaleDNS resolver client | Go | Writes tested on a local node only |
| [veille](apps/veille) | `veille` | Daily tech-watch edition from about 330 feeds, optional Claude notes | Go | Offline behaviour checked |
| [voie](apps/voie) | `voie` | Offline train companion on the SNCF timetable | QML only | Checked on device; needs its data built first |
| [wiki](apps/wiki) | `wiki` | Offline Kiwix ZIM reader (Wikipedia, Wikivoyage, DevDocs) | Go | ZIM files are downloaded, not bundled |
| [wordle](apps/wordle) | `mots` | Five-letter word game, French and English | QML only | Checked on device in free mode |

## Requirements

* [mise](https://mise.jdx.dev) for the tasks. Run `mise trust` once at the root and in each app you use.
* Go (version pinned per app in its `mise.toml`), Qt 6 with `qmllint`, `qmltestrunner` and `rcc`, `rsvg-convert`.
* SSH access to the tablet as root, over USB (`10.11.99.1`) or Wi-Fi, with xovi and AppLoad installed.

## Build, test, deploy

From `apps/<name>`:

```bash
mise tasks          # what the app offers
mise run test       # QML lint, logic and UI tests, Go tests
mise run build      # build/<name>: manifest, icon, resources.rcc, backend
mise run deploy     # copy to /home/root/xovi/exthome/appload/<name> (RM_HOST, default root@10.11.99.1)
```

The root `mise.toml` sets `RM_TOOLS` to `tools/`; deploy scripts restart the tablet UI only through `tools/rm-restart-ui`, which keeps xovi loaded. Never restart xochitl with `systemctl`.

## Data that is not in the repository

Downloaded or generated datasets are left out. Rebuild them with each app's tasks:

| App | What | How |
| --- | --- | --- |
| voie | `ui/data/` (timetable, map, stations) from SNCF GTFS, GeoNames and Natural Earth | `mise run fetch`, then `mise run data -- data-src/<timestamp>` |
| hublot | `data-src/` (airports, cities, Natural Earth); `ui/data/` is included | `mise run fetch`, then `mise run data -- data-src/<timestamp>` |
| wiki | Kiwix ZIM files (about 1.7 GB) | see `apps/wiki/README.md`; files go on the tablet, never in git |
| tactiques | `data/` is included; to rebuild it from the Lichess puzzle database (CC0) | set `PUZZLE_DB` and run `mise run puzzles` (see its `mise.toml`) |
| veille | the embedded discovery seed is included; to mine a new one | `mise run mine` (slow) |

## Keys and settings

Keys, tokens and personal settings live only on the tablet, written by hand over SSH or through the app's pairing page. They are never committed: `.gitignore` blocks the usual file names, and each app README says where its files go. The main ones:

| App | File on the tablet |
| --- | --- |
| croquis, veille, kube, lab, wiki (optional AI features) | `/home/root/.config/croquis/anthropic-key` |
| esquisse, monde | `/home/root/.config/<app>/openrouter-key` |
| github | `/home/root/.config/github-rm/clientID` (your OAuth app, or `GITHUB_CLIENT_ID` at build), token from the device flow |
| spotify | your Spotify app client ID at build (`SPOTIFY_CLIENT_ID` or a git-ignored `client-id` file); token from `mise run pair`, then `mise run push-token` |
| kube, lookout | `/home/root/.kube/config`; lookout also `/home/root/.config/lookout/talosconfig` (`scripts/push-talosconfig.sh` with `TALOS_SECRETS` and `TALOS_ENDPOINT`) |
| agenda, bmc, lab, library, photos, streamline, telltale | `credentials.json` or `config.json` under `/home/root/.config/<app>-rm/`, written by the pairing flow |

Hostnames in code and docs use placeholders (`home.example`, `192.0.2.x`, `203.0.113.10`). Set your own through the environment variables or config files each app documents.

## Licence of bundled data

* Tactiques puzzles: [Lichess puzzle database](https://database.lichess.org/#puzzles), CC0.
* Hublot map and place data: Natural Earth (public domain), OurAirports (public domain), GeoNames (CC BY 4.0).
