#!/usr/bin/env python3
"""Stand-in for an Immich 3.4 server: the routes the companion calls, with
generated pictures, enough to render every screen on a PC.

    mock_immich.py [port]        the API key is "test-key"
"""
import io
import json
import math
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

from PIL import Image, ImageDraw

KEY = "test-key"


def uid(prefix, n):
    return f"{prefix}{n:04x}-0000-4000-8000-000000000000"


MONTHS = [("2026-11-01", 61), ("2026-10-01", 14), ("2026-08-01", 120), ("2026-07-01", 8)] + [
    (f"{y}-{m:02d}-01", 5 + (y * m) % 40) for y in (2025, 2024) for m in range(12, 0, -1)]
ALBUMS = [("Summer in Brittany", 120, "2026-07-02", "2026-07-21"), ("Garden", 34, "2025-04-01", "2026-10-12"),
          ("Wedding of Léa and Tom", 412, "2025-06-14", "2025-06-14"), ("Hiking the GR20", 230, "2024-08-03", "2024-08-17"),
          ("Cats", 77, "2019-01-01", "2026-11-20"), ("Paris by night", 45, "2024-12-20", "2025-01-02")] + [
    (f"Album {n}", n * 3, "2023-01-01", "2023-02-01") for n in range(1, 30)]
PEOPLE = ["Ada", "Louis", "Margaux", "Inès", "Hugo", "Chloé", "Jules", "Camille", "Noah", "Manon", "Léo", "Zoé"] + [""] * 40


def picture(seed, w, h, face=False):
    """A deterministic scene: sky gradient, hills, a sun and a few shapes."""
    img = Image.new("RGB", (w, h))
    d = ImageDraw.Draw(img)
    for y in range(h):
        t = y / h
        d.line([(0, y), (w, y)], fill=(int(90 + 120 * t), int(140 + 80 * t), int(220 - 60 * t)))
    r = (seed * 37) % 100 / 100
    d.ellipse([w * (0.15 + 0.6 * r), h * 0.12, w * (0.3 + 0.6 * r), h * 0.12 + w * 0.15], fill=(255, 230, 120))
    pts = [(x, h * (0.6 + 0.12 * math.sin(x / w * 6 + seed))) for x in range(0, w + 8, 8)]
    d.polygon(pts + [(w, h), (0, h)], fill=(40 + seed % 60, 110, 50))
    if face:
        d.ellipse([w * .2, h * .15, w * .8, h * .85], fill=(225, 180, 150))
        d.ellipse([w * .35, h * .38, w * .43, h * .46], fill=(30, 30, 30))
        d.ellipse([w * .57, h * .38, w * .65, h * .46], fill=(30, 30, 30))
        d.arc([w * .38, h * .5, w * .62, h * .7], 20, 160, fill=(120, 40, 40), width=max(2, w // 40))
    else:
        d.rectangle([w * .62, h * .5, w * .8, h * .75], fill=(160, 60, 50))
        d.polygon([(w * .6, h * .5), (w * .71, h * .38), (w * .82, h * .5)], fill=(90, 40, 30))
    out = io.BytesIO()
    img.save(out, "JPEG", quality=85)
    return out.getvalue()


def month_items(key, count):
    seed = sum(map(ord, key))
    ids = [uid(f"a{seed % 4096:03x}", i) for i in range(count)]
    return {
        "id": ids,
        "isImage": [i % 9 != 4 for i in range(count)],
        "isFavorite": [i % 7 == 0 for i in range(count)],
        "fileCreatedAt": [f"{key[:8]}{1 + i % 28:02d}T{8 + i % 12:02d}:15:00.000Z" for i in range(count)],
        "localOffsetHours": [1] * count,
        "duration": [None if i % 9 != 4 else 12000 + i * 1000 for i in range(count)],
    }


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, status, body, ctype="application/json"):
        raw = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_POST(self):
        self.do_GET()

    def do_GET(self):
        if self.headers.get("x-api-key") != KEY:
            return self.send(401, {"message": "Invalid API key"})
        url = urlparse(self.path)
        q = {k: v[0] for k, v in parse_qs(url.query).items()}
        p = url.path
        if p == "/api/api-keys/me":
            return self.send(200, {"name": "reMarkable", "permissions": ["all"]})
        if p == "/api/users/me":
            return self.send(200, {"name": "Ada Lovelace", "email": "ada@example.org"})
        if p == "/api/timeline/buckets":
            months = MONTHS[:3] if q.get("albumId") or q.get("personId") else MONTHS
            if q.get("albumId") == uid("b", 1):
                # A small album, quick to keep offline in the screenshots.
                months = [("2026-10-01", 14)]
            return self.send(200, [{"timeBucket": k, "count": c} for k, c in months])
        if p == "/api/timeline/bucket":
            key = q.get("timeBucket", "")
            count = dict(MONTHS).get(key, 0)
            return self.send(200, month_items(key, count))
        if p == "/api/albums":
            if q.get("shared") == "true":
                return self.send(200, [])
            return self.send(200, [{"id": uid("b", i), "albumName": n, "assetCount": c, "startDate": s + "T00:00:00Z",
                                    "endDate": e + "T00:00:00Z", "albumThumbnailAssetId": uid("c", i), "shared": i == 2,
                                    "lastModifiedAssetTimestamp": e + "T00:00:00Z"} for i, (n, c, s, e) in enumerate(ALBUMS)])
        if p == "/api/people":
            return self.send(200, {"people": [{"id": uid("d", i), "name": n, "isHidden": False} for i, n in enumerate(PEOPLE)],
                                   "total": len(PEOPLE), "hidden": 0, "hasNextPage": False})
        if p == "/api/search/smart":
            body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
            page = int(body.get("page", 1))
            n = 108 if page == 1 else 30
            return self.send(200, {"assets": {"items": [{"id": uid("e", page * 1000 + i), "type": "IMAGE",
                                                         "localDateTime": "2025-06-14T15:00:00.000Z"} for i in range(n)],
                                              "nextPage": "2" if page == 1 else None}, "albums": {}})
        if p.startswith("/api/people/") and p.endswith("/thumbnail"):
            return self.send(200, picture(len(p), 250, 250, face=True), "image/jpeg")
        if p.startswith("/api/assets/") and p.endswith("/thumbnail"):
            size = q.get("size", "thumbnail")
            seed = sum(map(ord, p))
            portrait = seed % 3 == 0
            if size == "thumbnail":
                w, h = (190, 250) if portrait else (250, 190)
            elif size == "fullsize":
                w, h = (2400, 3200) if portrait else (3200, 2400)
            else:
                w, h = (1080, 1440) if portrait else (1440, 1080)
            return self.send(200, picture(seed, w, h), "image/jpeg")
        if p.startswith("/api/assets/"):
            return self.send(200, {
                "originalFileName": "IMG_2047.HEIC", "localDateTime": "2026-07-12T18:42:10.000Z", "type": "IMAGE",
                "width": 4032, "height": 3024, "isFavorite": True, "owner": {"name": "Ada Lovelace"},
                "people": [{"name": "Louis"}, {"name": "Margaux"}, {"name": ""}], "tags": [{"value": "holidays"}],
                "exifInfo": {"make": "Apple", "model": "iPhone 15 Pro", "lensModel": "iPhone 15 Pro back camera 6.86mm f/1.78",
                             "fNumber": 1.8, "focalLength": 6.9, "iso": 64, "exposureTime": "1/1200", "fileSizeInByte": 2483117,
                             "city": "Crozon", "state": "Brittany", "country": "France", "timeZone": "Europe/Paris",
                             "description": "Pointe de Dinan at the end of the afternoon", "rating": 4}})
        return self.send(404, {"message": "not found"})


if __name__ == "__main__":
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 18283
    ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
