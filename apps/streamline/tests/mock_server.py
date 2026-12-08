#!/usr/bin/env python3
"""Stand-in for a Streamline server: canned answers shaped like the OpenAPI
spec, enough to render every screen of the client on a PC.

    mock_server.py [port]        the API key is "test-key"

GET /__offline?on=1 makes every API call end without an answer, like a
server that cannot be reached; /__offline?on=0 brings it back.
"""
import json
import sys
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

NOW = datetime.now(timezone.utc)
OFFLINE = False


def t(hours=0.0):
    return (NOW + timedelta(hours=hours)).strftime("%Y-%m-%dT%H:%M:%SZ")


def usage(pct, total, kind="ok"):
    return {"used": f"{total * pct / 100:.0f} GB", "total": f"{total} GB", "free": f"{total * (100 - pct) / 100:.0f} GB",
            "free_bytes": int(total * (100 - pct) / 100 * 2**30), "pct": pct, "kind": kind}


MOVIES = [
    ("The Long Goodbye", 1973, "available"), ("Stalker", 1979, "available"), ("Paris, Texas", 1984, "available"),
    ("Perfect Days", 2023, "available"), ("Anatomy of a Fall", 2023, "downloading"), ("The Zone of Interest", 2023, "wanted"),
    ("Past Lives", 2023, "available"), ("Drive My Car", 2021, "available"), ("Memoria", 2021, "wanted"),
    ("First Cow", 2019, "available"), ("Portrait of a Lady on Fire", 2019, "available"), ("Burning", 2018, "available"),
    ("Phantom Thread", 2017, "available"), ("Toni Erdmann", 2016, "failed"), ("The Lobster", 2015, "available"),
    ("Ida", 2013, "available"), ("Holy Motors", 2012, "available"), ("A Separation", 2011, "available"),
    ("Uncle Boonmee Who Can Recall His Past Lives", 2010, "wanted"), ("The White Ribbon", 2009, "available"),
    ("Synecdoche, New York", 2008, "available"), ("There Will Be Blood", 2007, "available"), ("Caché", 2005, "available"),
]
SERIES = [("Severance", 2022, 19, 19, 0, "Apple TV+", "continuing"), ("The Bear", 2022, 28, 38, 10, "FX", "continuing"),
          ("Slow Horses", 2022, 24, 24, 0, "Apple TV+", "continuing"), ("Twin Peaks", 1990, 48, 48, 0, "ABC", "ended"),
          ("The Leftovers", 2014, 20, 28, 8, "HBO", "ended"), ("Dark", 2017, 26, 26, 0, "Netflix", "ended"),
          ("Station Eleven", 2021, 10, 10, 0, "HBO Max", "ended"), ("Andor", 2022, 12, 24, 12, "Disney+", "ended")]


def movie(i, m):
    return {"id": i + 1, "title": m[0], "year": m[1], "status": m[2], "monitored": True, "quality_profile": "HD-1080p",
            "runtime": 97 + i * 3, "rating": 6.9 + (i % 20) / 10, "genres": ["Drama", "Mystery"][: 1 + i % 2],
            "overview": "A quiet, patient film about people waiting for something that may never arrive, and what they do in the meantime.",
            "tmdb_id": 1000 + i, "added_at": t(-24 * i), "file_summary": {"resolution": "1080p", "video_codec": "hevc", "size": "8.4 GB"}}


def series(i, s):
    return {"id": i + 1, "title": s[0], "year": s[1], "have_episodes": s[2], "total_episodes": s[3], "wanted_episodes": s[4],
            "downloading_episodes": 1 if i == 1 else 0, "network": s[5], "series_status": s[6], "total_seasons": 1 + i % 4,
            "monitored": True, "quality_profile": "HD-1080p", "overview": "An ensemble drama that rewards attention.", "type": "standard",
            "seasons": [{"number": n, "available": 8, "total": 10, "missing": 2, "unaired": 0, "monitored": True,
                         "episodes": [{"id": n * 100 + e, "number": e, "title": f"Chapter {e}", "air_date": t(-24 * (400 - 30 * n - e)),
                                       "status": "available" if e <= 8 else "wanted", "monitored": e != 10, "has_file": e <= 8,
                                       "quality": "WEBDL-1080p" if e <= 8 else "", "size": 2_100_000_000 if e <= 8 else 0,
                                       "release_group": "NTb" if e <= 8 else "", "overview": "Things get worse before they get better."}
                                      for e in range(1, 11)]} for n in range(1, 2 + i % 4)]}


QUEUE = [
    {"id": 1, "status": "downloading", "title": "Anatomy.of.a.Fall.2023.1080p.BluRay.x265-GROUP", "quality": "Bluray-1080p", "indexer": "torznab-a",
     "download_client": "builtin", "size": 9_400_000_000, "progress": 62.4, "download_speed": 4_300_000, "eta": 840,
     "movie": {"id": 5, "title": "Anatomy of a Fall"}, "created_at": t(-1)},
    {"id": 2, "status": "downloading", "title": "The.Bear.S03E04.1080p.WEB.h264-GRP", "quality": "WEBDL-1080p", "indexer": "torznab-b",
     "download_client": "builtin", "size": 1_900_000_000, "progress": 18.0, "download_speed": 1_100_000, "eta": 1500,
     "series": {"id": 2, "title": "The Bear"}, "episode": {"season_number": 3, "number": 4}, "created_at": t(-0.4)},
    {"id": 3, "status": "held", "title": "Memoria.2021.2160p.WEB-DL.DV.HEVC-XYZ", "quality": "WEBDL-2160p", "indexer": "torznab-a",
     "download_client": "builtin", "size": 17_000_000_000, "progress": 100, "hold_reasons": [{"code": "runtime", "message": "Runtime differs by 14 minutes"}],
     "movie": {"id": 9, "title": "Memoria"}, "created_at": t(-6)},
    {"id": 4, "status": "stalled", "title": "Low - Double Negative (2018) [FLAC]", "quality": "FLAC", "indexer": "torznab-b",
     "download_client": "builtin", "size": 310_000_000, "progress": 4.0, "download_speed": 0,
     "artist": {"id": 3, "name": "Low"}, "album": {"id": 30, "title": "Double Negative"}, "created_at": t(-30)},
]
TORRENTS = [{"hash": f"{i:040x}", "name": n, "status": s, "progress": p, "size": sz, "download_speed": d, "upload_speed": up,
             "uploaded": int(sz * r), "ratio": r, "eta": 900, "seeds": 12 + i, "peer_count": 3 + i, "known_peers": 40 + i,
             "save_path": "/data/downloads", "added_at": t(-5 * i - 1), "tracked": True, "indexer": "torznab-a"}
            for i, (n, s, p, sz, d, up, r) in enumerate([
                ("Anatomy.of.a.Fall.2023.1080p.BluRay.x265-GROUP", "downloading", 0.62, 9_400_000_000, 4_300_000, 120_000, 0.08),
                ("The.Bear.S03E04.1080p.WEB.h264-GRP", "downloading", 0.18, 1_900_000_000, 1_100_000, 0, 0.0),
                ("Perfect.Days.2023.1080p.BluRay.x264-ABC", "seeding", 1.0, 11_200_000_000, 0, 840_000, 1.42),
                ("Severance.S02.1080p.WEB-DL.DDP5.1.H.264-NTb", "seeding", 1.0, 31_000_000_000, 0, 2_100_000, 2.91),
                ("Stalker.1979.Criterion.1080p.BluRay.x265", "seeding", 1.0, 14_800_000_000, 0, 0, 3.4),
                ("Low - Double Negative (2018) [FLAC]", "stalled", 0.04, 310_000_000, 0, 0, 0.0),
                ("Twin.Peaks.S01.1080p.BluRay.x265-RARBG", "paused", 1.0, 22_000_000_000, 0, 0, 1.01),
            ])]
REQUESTS = [{"id": i + 1, "media_type": mt, "title": ti, "status": st, "requester": {"id": 2, "email": "sam@example.org", "display_name": who},
             "created_at": t(-3 * i - 2), "updated_at": t(-3 * i - 1), "quality_profile": "HD-1080p", "reason": ""}
            for i, (mt, ti, st, who) in enumerate([
                ("movie", "Aftersun", "pending", "Sam"), ("tvshow", "Shōgun", "pending", "Alex"), ("album", "Blue Rev", "pending", "Sam"),
                ("book", "The Dispossessed", "approved", "Robin"), ("movie", "Decision to Leave", "available", "Alex"),
                ("movie", "Morbius", "denied", "Robin")])]
JOBS = [{"name": n, "interval": iv, "paused": p, "system": False, "running": r, "status": st, "last_started_at": t(-1.1), "last_finished_at": t(-1),
         "next_run_at": t(2), "last_duration_ms": ms, "last_error": err, "progress": {"done": 40, "total": 120}}
        for n, iv, p, r, st, ms, err in [
            ("rss-sync", "15m", False, False, "success", 4200, ""), ("missing-movies", "6h", False, True, "success", 91000, ""),
            ("missing-episodes", "6h", False, False, "success", 132000, ""), ("drift-check", "1h", False, False, "success", 800, ""),
            ("metadata-refresh-movies", "24h", False, False, "error", 60000, "tmdb: rate limited"), ("database-backup", "24h", False, False, "success", 2300, ""),
            ("music-tag-sync", "30m", True, False, "skipped", 0, ""), ("cardigann-update", "24h", False, False, "success", 5100, "")]]


def stats():
    return {"range": "7d", "generated_at": t(),
            "library": {"media": [{"kind": "movie", "titles": 621, "files": 604, "bytes": 5_400_000_000_000, "wanted": 17},
                                  {"kind": "series", "titles": 84, "files": 3912, "bytes": 7_900_000_000_000, "wanted": 112},
                                  {"kind": "music", "titles": 238, "files": 18044, "bytes": 610_000_000_000, "wanted": 9},
                                  {"kind": "books", "titles": 412, "files": 455, "bytes": 38_000_000_000, "wanted": 0}],
                        "largest": [{"title": "Lawrence of Arabia", "bytes": 84_000_000_000, "quality": "Remux-2160p", "kind": "movie"}]},
            "pipeline": {"daily": [{"day": "2026-12-01", "grabbed": 9, "imported": 8, "failed": 1, "requests": 2}],
                         "funnel": {"searched": 310, "grabbed": 41, "downloaded": 39, "imported": 37}, "held": 1,
                         "grab_to_import_p50_s": 1260, "grab_to_import_p90_s": 9800,
                         "failures": [{"reason": "stalled", "count": 2, "last_at": t(-20)}],
                         "indexers": [{"name": "torznab-a", "grabs": 30, "imported": 28, "failed": 1}],
                         "transcode": {"succeeded": 12, "failed": 0, "rejected": 1, "saved_bytes": 41_000_000_000, "busy_s": 30000}},
            "users": {"total": 6, "active": 4, "requests": {"total": 14, "pending": 3}},
            "previous": {"grabbed": 33, "imported": 30, "failed": 3, "requests": 5}}


def info():
    return {"public_url": "https://streamline.example.org", "auth_mode": "session", "version": "1.42.0", "commit": "63768346abcdef", "built_at": "2026-11-28",
            "go_version": "go1.27.1", "go_os_arch": "linux/amd64", "read_only": True, "data_dir": "/data", "data_usage": usage(41, 200),
            "db_path": "/data/streamline.db", "db_size": "412 MB", "library_dir": "/media/movies", "library_usage": usage(78, 16000, "warn"),
            "series_dir": "/media/series", "series_usage": usage(64, 16000), "torrent_listen_port": 51413, "library_offline": [],
            "log_level": "info", "log_format": "json", "server_host": "0.0.0.0", "server_port": 8080}


def page(items, q):
    p, limit = int(q.get("page", ["1"])[0]), int(q.get("limit", ["20"])[0])
    status = q.get("status", [""])[0]
    if status:
        items = [i for i in items if i.get("status") == status]
    query = q.get("query", [""])[0].lower()
    if query:
        items = [i for i in items if query in (i.get("title") or i.get("name") or "").lower()]
    return {"items": items[(p - 1) * limit: p * limit], "total": len(items), "page": p, "limit": limit}


def route(path, q):
    movies = [movie(i, m) for i, m in enumerate(MOVIES)]
    shows = [series(i, s) for i, s in enumerate(SERIES)]
    table = {
        "/auth/me": lambda: {"id": 1, "email": "admin@example.org", "display_name": "Admin", "role": "admin", "auth_method": "oidc"},
        "/system/info": info, "/stats": stats,
        "/activity/queue": lambda: {"items": QUEUE, "refreshed_at": t()},
        "/activity/history": lambda: {"items": [{"id": i, "status": "failed" if i % 5 == 0 else "completed", "title": f"{m[0].replace(' ', '.')}.{m[1]}.1080p.BluRay.x265",
                                                 "quality": "Bluray-1080p", "indexer": "torznab-a", "size": 8_000_000_000 + i, "movie": {"title": m[0]},
                                                 "failure_reason": "stalled for 6h" if i % 5 == 0 else "", "imported_at": t(-7 * i - 2), "updated_at": t(-7 * i - 2)}
                                                for i, m in enumerate(MOVIES)], "total": len(MOVIES)},
        "/activity": lambda: {"events": [{"id": i, "type": ty, "created_at": t(-2 * i - 0.2), "movie": {"title": MOVIES[i][0]},
                                          "payload": {"release": "Some.Release.1080p", "indexer": "torznab-a", "score": 120}}
                                         for i, ty in enumerate(["imported", "grabbed", "searched", "download_failed", "metadata_refreshed", "added",
                                                                 "file_renamed", "import_held_for_review", "transcode_completed", "grabbed", "imported", "searched"])]},
        "/activity/pending": lambda: {"items": [{"id": 1, "title": "Some.Untracked.Movie.2019.1080p", "quality": "WEBDL-1080p", "reason": "no confident match", "has_file": False}], "total": 1},
        "/transcoding/queue": lambda: [{"id": 1, "status": "running", "media_title": "Stalker (1979)", "file_path": "/media/movies/Stalker (1979)/Stalker.mkv",
                                        "size_before": 14_800_000_000, "percent": 37.0, "eta_seconds": 5400, "created_at": t(-2)},
                                       {"id": 2, "status": "rejected", "media_title": "Ida (2013)", "size_before": 6_000_000_000, "size_after": 6_100_000_000,
                                        "error": "output larger than source", "finished_at": t(-20), "created_at": t(-22)}],
        "/torrents": lambda: {"items": TORRENTS, "pending_removals": [], "refreshed_at": t()},
        "/movies": lambda: page(movies, q), "/series": lambda: page(shows, q),
        **{f"/series/{n + 1}": (lambda n=n: shows[n]) for n in range(len(shows))},
        "/music/artists": lambda: page([{"id": i, "name": n, "status": "available", "album_count": 4 + i, "tracks_have": 40 + 9 * i, "size": 2_000_000_000 * (i + 1),
                                         "genre": g, "monitor": "all", "quality_profile": "Lossless"} for i, (n, g) in enumerate(
                                             [("Low", "slowcore"), ("Stereolab", "art pop"), ("Alice Coltrane", "spiritual jazz"), ("Broadcast", "dream pop")])], q),
        "/books": lambda: page([{"type": "book", "id": 1, "title": "The Dispossessed", "author": "Ursula K. Le Guin", "kind": "novel", "status": "available", "year": 1974},
                                {"type": "series", "id": 2, "title": "Blacksad", "author": "Juan Díaz Canales", "kind": "bd", "status": "wanted", "volumes_have": 5, "volumes_out": 7}], q),
        "/library/recent": lambda: {"items": [{"kind": "movie", "at": t(-3 * i - 1), "id": i, "title": m[0], "year": m[1], "resolution": "1080p"} for i, m in enumerate(MOVIES[:8])]},
        "/library/missing-files": lambda: {"items": [], "total": 0},
        "/requests": lambda: {"items": [r for r in REQUESTS if r["status"] == q.get("status", ["pending"])[0]],
                              "total": len([r for r in REQUESTS if r["status"] == q.get("status", ["pending"])[0]])},
        "/requests/counts": lambda: {"pending": 3, "approved": 1, "denied": 1, "available": 1},
        "/schedules": lambda: {"items": JOBS},
        "/calendar/upcoming": lambda: {"movies": [{"id": 6, "title": "The Zone of Interest", "digital_release_date": t(50), "release_type": "digital"}],
                                       "episodes": [{"series_id": 2, "series_title": "The Bear", "season": 3, "episode": e, "air_date": t(24 * e)} for e in (5, 6, 7)],
                                       "albums": [{"id": 9, "title": "Hey What (Deluxe)", "artist_name": "Low", "release_date": "2026-12-09", "type": "album"}], "books": []},
        "/indexers": lambda: [{"name": "torznab-a", "protocol": "torznab", "host": "indexer-a.example.org", "priority": 1, "enabled": True, "private": True, "api_key_set": True},
                              {"name": "cardigann-b", "protocol": "cardigann", "site": "https://tracker.example.org", "priority": 2, "enabled": True,
                               "session": {"last_error": "login refused", "logged_in": False}}],
        "/download-clients": lambda: [{"name": "builtin", "client_type": "builtin", "priority": 1, "enabled": True, "running": True, "port_bound": 51413}],
        "/media-servers": lambda: {"items": [{"name": "jellyfin", "server_type": "jellyfin", "host": "https://jellyfin.example.org", "enabled": True, "api_key_set": True}]},
        "/users": lambda: {"items": [{"id": 1, "email": "admin@example.org", "display_name": "Admin", "role": "admin", "auth_method": "oidc", "created_at": t(-9000)},
                                     {"id": 2, "email": "sam@example.org", "display_name": "Sam", "role": "request_only", "auth_method": "oidc", "created_at": t(-4000)}], "total": 2},
        "/config/library": lambda: {"import_mode": "hardlink", "movie_naming": "{title} ({year})", "movie_path": "/media/movies", "series_path": "/media/series",
                                    "keep_torrent_seeding": True, "music_tags": {"mode": "managed", "seeding": "defer"}},
    }
    fn = table.get(path)
    return fn() if fn else None


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def send(self, status, body):
        raw = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def handle_any(self):
        global OFFLINE
        url = urlparse(self.path)
        if url.path == "/__offline":
            OFFLINE = parse_qs(url.query).get("on", ["1"])[0] == "1"
            return self.send(200, {"offline": OFFLINE})
        if OFFLINE:
            self.close_connection = True
            return
        if url.path == "/health":
            return self.send(200, {"status": "ok"})
        if not url.path.startswith("/api/v1"):
            return self.send(404, {"message": "not found"})
        if self.headers.get("X-API-Key") != "test-key":
            return self.send(401, {"message": "unauthorized"})
        if self.command != "GET":
            print(self.command, self.path, flush=True)
            self.send_response(204)
            self.end_headers()
            return
        body = route(url.path[len("/api/v1"):], parse_qs(url.query))
        if body is None:
            return self.send(404, {"message": "not found"})
        self.send(200, body)

    do_GET = do_POST = do_DELETE = do_PATCH = handle_any


if __name__ == "__main__":
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 18080
    ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
