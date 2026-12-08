#!/usr/bin/env python3
"""Builds the compact data files of the app from the downloaded sources.

Usage: python3 -I scripts/prepare.py data-src/<timestamp> [ui/data]

Inputs (see scripts/fetch.sh): Natural Earth shapefiles, the OurAirports
airports.csv and the GeoNames cities15000.txt. Outputs, all JSON:

  world.json    land and borders at 1:110m, for the route view
  region.json   land and borders at 1:50m, simplified, for the region view
  lookup.json   countries and named seas, for "what is below"
  places.json   populated places (cities) with time zone index
  airports.json large and medium airports with time zone index
  tz.json       UTC offset transitions of every time zone used, 2026-2031

Coordinates are stored pre-projected on an equirectangular grid: integers
in hundredths of a degree (x = lon * 100, y = lat * 100), one ring or line
per array, delta-encoded after the first point. Point lookups run on this
grid directly; the map reprojects it (azimuthal equidistant) when drawing.
"""

import csv
import datetime as dt
import io
import json
import math
import os
import sys
import unicodedata
import zipfile
import zoneinfo

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import shp  # noqa: E402

TZ_FROM = dt.datetime(2026, 1, 1, tzinfo=dt.timezone.utc)
TZ_TO = dt.datetime(2031, 1, 1, tzinfo=dt.timezone.utc)


def simplify(points, tol):
    """Douglas-Peucker on a list of (x, y)."""
    if len(points) < 3:
        return list(points)
    keep = [False] * len(points)
    keep[0] = keep[-1] = True
    stack = [(0, len(points) - 1)]
    while stack:
        a, b = stack.pop()
        ax, ay = points[a]
        bx, by = points[b]
        dx, dy = bx - ax, by - ay
        norm = math.hypot(dx, dy)
        best, idx = -1.0, -1
        for i in range(a + 1, b):
            px, py = points[i]
            if norm == 0:
                d = math.hypot(px - ax, py - ay)
            else:
                d = abs(dy * px - dx * py + bx * ay - by * ax) / norm
            if d > best:
                best, idx = d, i
        if idx >= 0 and best > tol:
            keep[idx] = True
            stack.append((a, idx))
            stack.append((idx, b))
    return [p for p, k in zip(points, keep) if k]


def encode(points, closed):
    """Rounds to the 1/100 degree grid and delta-encodes."""
    grid = []
    for x, y in points:
        q = (round(x * 100), round(y * 100))
        if not grid or grid[-1] != q:
            grid.append(q)
    if closed and len(grid) > 1 and grid[0] == grid[-1]:
        grid.pop()
    if len(grid) < (3 if closed else 2):
        return None
    out = [grid[0][0], grid[0][1]]
    for (x0, y0), (x1, y1) in zip(grid, grid[1:]):
        out += [x1 - x0, y1 - y0]
    return out


def parts(path, tol, closed, min_extent=0.0):
    out = []
    for shape in shp.read_shapes(path):
        for part in shape:
            xs = [p[0] for p in part]
            ys = [p[1] for p in part]
            if max(xs) - min(xs) < min_extent and max(ys) - min(ys) < min_extent:
                continue
            enc = encode(simplify(part, tol), closed)
            if enc:
                out.append(enc)
    return out


# Airports whose nearest GeoNames city (15 000 inhabitants or more, same
# country) lies in another time zone: remote islands and thinly populated
# regions, checked by hand against the airports more than 150 km from such
# a city.
AIRPORT_TZ = {
    "SCIP": "Pacific/Easter", "PLCH": "Pacific/Kiritimati", "SEGS": "Pacific/Galapagos",
    "SBFN": "America/Noronha", "NZCI": "Pacific/Chatham", "NTMD": "Pacific/Marquesas",
    "NTMN": "Pacific/Marquesas", "NTGJ": "Pacific/Gambier", "PWAK": "Pacific/Wake",
    "PADK": "America/Adak", "PTYA": "Pacific/Chuuk", "PTKK": "Pacific/Chuuk",
    "KGGW": "America/Denver", "USDA": "Asia/Yekaterinburg", "USDB": "Asia/Yekaterinburg",
    "UEMT": "Asia/Ust-Nera", "UESS": "Asia/Srednekolymsk", "UEMA": "Asia/Srednekolymsk",
    "YQLP": "Australia/Brisbane", "YTGM": "Australia/Brisbane", "YCMU": "Australia/Brisbane",
    "BGCO": "America/Scoresbysund", "BGQQ": "America/Thule",
    "CYBK": "America/Rankin_Inlet", "CYRT": "America/Rankin_Inlet", "CYZS": "America/Atikokan",
    "CYRB": "America/Resolute", "CYUX": "America/Iqaluit", "CYYQ": "America/Winnipeg",
    "CYTH": "America/Winnipeg", "CYYL": "America/Winnipeg", "CYQD": "America/Winnipeg",
    "CYYR": "America/Goose_Bay", "CYWK": "America/Goose_Bay", "CYBX": "America/Blanc-Sablon",
    "CYIF": "America/Blanc-Sablon", "CYNL": "America/Regina", "CYSF": "America/Regina",
    "CYYE": "America/Fort_Nelson", "CYOJ": "America/Edmonton",
}

# Short forms for names that would not fit a line on the tablet.
SHORT_NAMES = {"CN": "Chine", "CD": "RD Congo", "CG": "Congo"}


def ne(src, name):
    return os.path.join(src, name, name)


# Letters NFKD does not decompose, folded to what the on-screen keyboard
# has. Mirrored in World.fold.
FOLD = {"ø": "o", "ł": "l", "ı": "i", "đ": "d", "ð": "d", "æ": "ae", "œ": "oe", "ß": "ss", "þ": "th"}


def fold(text):
    """Lower case without accents, for searching."""
    text = unicodedata.normalize("NFKD", text.lower())
    text = "".join(c for c in text if not unicodedata.combining(c))
    return "".join(FOLD.get(c, c) for c in text)


def sea_name(rec):
    name = rec["name_fr"] or rec["name"]
    name = name[:1].upper() + name[1:]
    en = rec["name"].lower()
    if rec["featurecla"] == "ocean":
        if en.startswith("north "):
            name += " Nord"
        elif en.startswith("south "):
            name += " Sud"
    return name


def read_geonames(src):
    with zipfile.ZipFile(os.path.join(src, "cities15000.zip")) as z:
        text = z.read("cities15000.txt").decode("utf-8")
    cities = []
    for line in text.splitlines():
        f = line.split("\t")
        cities.append((float(f[4]), float(f[5]), f[8], f[17]))
    return cities


def distance(lat1, lon1, lat2, lon2):
    p1, p2 = math.radians(lat1), math.radians(lat2)
    dl = math.radians(lon2 - lon1)
    h = math.sin((p2 - p1) / 2) ** 2 + math.cos(p1) * math.cos(p2) * math.sin(dl / 2) ** 2
    return 2 * 6371.0 * math.asin(min(1.0, math.sqrt(h)))


class NearestTz:
    """Time zone of the nearest GeoNames city of the same country."""

    def __init__(self, cities):
        self.by_country = {}
        for lat, lon, cc, tz in cities:
            if tz:
                self.by_country.setdefault(cc, []).append((lat, lon, tz))

    def zones(self, cc):
        return {c[2] for c in self.by_country.get(cc, ())}

    def __call__(self, lat, lon, cc):
        """(time zone, distance in km), or (None, inf)."""
        best, tz = float("inf"), None
        for clat, clon, ctz in self.by_country.get(cc, ()):
            if abs(clat - lat) * 111 > best:
                continue
            d = distance(lat, lon, clat, clon)
            if d < best:
                best, tz = d, ctz
        return tz, best


def transitions(name):
    """[offset0, t1, offset1, ...]: minutes east of UTC, t in epoch minutes."""
    zone = zoneinfo.ZoneInfo(name)

    def off(t):
        return int(t.astimezone(zone).utcoffset().total_seconds() // 60)

    out = [off(TZ_FROM)]
    t = TZ_FROM
    step = dt.timedelta(days=1)
    while t < TZ_TO:
        n = t + step
        if off(n) != off(t):
            lo, hi = t, n
            while hi - lo > dt.timedelta(minutes=1):
                mid = lo + (hi - lo) / 2
                if off(mid) == off(lo):
                    lo = mid
                else:
                    hi = mid
            hi = hi.replace(second=0, microsecond=0)
            out += [int(hi.timestamp() // 60), off(hi)]
        t = n
    return out


def short_airport_name(name):
    for suffix in (" International Airport", " Airport", " Intl"):
        if name.endswith(suffix):
            return name[: -len(suffix)]
    return name


def main():
    src = sys.argv[1]
    out = sys.argv[2] if len(sys.argv) > 2 else "ui/data"
    os.makedirs(out, exist_ok=True)

    def write(name, value):
        path = os.path.join(out, name)
        with open(path, "w", encoding="utf-8") as f:
            json.dump(value, f, ensure_ascii=False, separators=(",", ":"))
            f.write("\n")
        print(f"{path}: {os.path.getsize(path) // 1024} kB", file=sys.stderr)

    write("world.json", {
        "land": parts(ne(src, "ne_110m_land") + ".shp", 0.05, True),
        "borders": parts(ne(src, "ne_110m_admin_0_boundary_lines_land") + ".shp", 0.05, False),
    })
    write("region.json", {
        "land": parts(ne(src, "ne_50m_land") + ".shp", 0.02, True, 0.05),
        "borders": parts(ne(src, "ne_50m_admin_0_boundary_lines_land") + ".shp", 0.02, False),
    })

    countries = []
    names = {}
    base = ne(src, "ne_50m_admin_0_countries")
    for rec, shape in zip(shp.read_records(base + ".dbf"), shp.read_shapes(base + ".shp")):
        iso = rec["ISO_A2_EH"] if rec["ISO_A2_EH"] != "-99" else rec["ADM0_A3"]
        name = SHORT_NAMES.get(iso) or rec["NAME_FR"] or rec["NAME"]
        name = name[:1].upper() + name[1:]
        names.setdefault(iso, name)
        rings = [e for e in (encode(simplify(p, 0.02), True) for p in shape) if e]
        countries.append({"n": name, "c": iso, "r": rings})
    seas = []
    base = ne(src, "ne_50m_geography_marine_polys")
    for rec, shape in zip(shp.read_records(base + ".dbf"), shp.read_shapes(base + ".shp")):
        rings = [e for e in (encode(simplify(p, 0.05), True) for p in shape) if e]
        # Small bays first, so that a point in a bay is not named after the
        # ocean that also contains it.
        seas.append({"n": sea_name(rec), "k": rec["featurecla"], "r": rings,
                     "s": int(float(rec["scalerank"] or 0))})
    seas.sort(key=lambda s: -s["s"])
    for s in seas:
        del s["s"]
    write("lookup.json", {"countries": countries, "seas": seas, "names": names})

    nearest_tz = NearestTz(read_geonames(src))
    tz_ids = []
    tz_index = {}

    def tz_of(name):
        if name not in tz_index:
            try:
                zoneinfo.ZoneInfo(name)
            except (zoneinfo.ZoneInfoNotFoundError, ValueError):
                return -1
            tz_index[name] = len(tz_ids)
            tz_ids.append(name)
        return tz_index[name]

    # Places: every town of 20 000 inhabitants or more and every capital,
    # plus, in empty regions (Arctic, deserts), the largest smaller place
    # that has no kept place within 250 km, so that the nearest city and the
    # local time are not taken from 1000 km away.
    records = shp.read_records(ne(src, "ne_10m_populated_places") + ".dbf")
    records.sort(key=lambda r: -float(r["POP_MAX"] or 0))
    kept = []
    for rec in records:
        pop = int(float(rec["POP_MAX"] or 0))
        lat, lon = float(rec["LATITUDE"]), float(rec["LONGITUDE"])
        if pop < 20000 and rec["ADM0CAP"] != "1":
            if any(abs(k[0] - lat) < 2.5 and distance(lat, lon, k[0], k[1]) < 250 for k in kept):
                continue
        kept.append((lat, lon, rec, pop))
    places = []
    for lat, lon, rec, pop in kept:
        iso = rec["ISO_A2"] if rec["ISO_A2"] != "-99" else rec["ADM0_A3"]
        # Natural Earth's TIMEZONE column is wrong for dozens of cities
        # (Prague in America/Chicago): GeoNames decides, Natural Earth only
        # helps far from any GeoNames city, and only with a zone GeoNames
        # knows for that country.
        tz, d = nearest_tz(lat, lon, iso)
        if d > 150 and rec["TIMEZONE"] in nearest_tz.zones(iso):
            tz = rec["TIMEZONE"]
        places.append([rec["NAME_FR"] or rec["NAME"], round(lat * 100), round(lon * 100),
                       max(1, round(pop / 1000)), iso, tz_of(tz) if tz else -1])
    places.sort(key=lambda p: -p[3])
    write("places.json", places)

    airports = []
    with open(os.path.join(src, "airports.csv"), encoding="utf-8") as f:
        for row in csv.DictReader(f):
            # Medium airports without scheduled service are mostly military or
            # general aviation fields that only clutter the search.
            if row["type"] != "large_airport" and not (
                    row["type"] == "medium_airport" and row["scheduled_service"] == "yes"):
                continue
            lat, lon = float(row["latitude_deg"]), float(row["longitude_deg"])
            tz, _ = nearest_tz(lat, lon, row["iso_country"])
            icao = row["icao_code"] or row["gps_code"] or row["ident"]
            tz = AIRPORT_TZ.get(icao, tz)
            name = short_airport_name(row["name"])
            city = row["municipality"]
            country = names.get(row["iso_country"], row["iso_country"])
            key = fold(" ".join([icao, row["iata_code"], city, name, country]))
            airports.append([icao, row["iata_code"], name, city, row["iso_country"],
                             round(lat * 10000), round(lon * 10000),
                             tz_of(tz) if tz else -1,
                             1 if row["type"] == "large_airport" else 0, key])
    airports.sort(key=lambda a: (-a[8], a[1] == "", a[0]))
    for a in airports:
        if a[7] < 0:
            print(f"warning: no time zone for {a[0]}", file=sys.stderr)
    write("airports.json", airports)

    write("tz.json", {
        "ids": tz_ids, "rules": [transitions(t) for t in tz_ids],
        "until": int(TZ_TO.timestamp() * 1000), "tzdata": tzdata_version(),
    })


def tzdata_version():
    """Version of the IANA database the offsets come from, if known."""
    for path in ("/usr/share/zoneinfo/tzdata.zi", "/usr/share/zoneinfo/+VERSION"):
        try:
            with open(path, encoding="ascii") as f:
                first = f.readline().strip()
        except OSError:
            continue
        return first.replace("# version ", "")
    return ""


if __name__ == "__main__":
    main()
