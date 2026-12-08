#!/usr/bin/env python3
"""Builds the compact data files of the app from the downloaded sources.

Usage: python3 -I scripts/prepare.py data-src/<timestamp> [ui/data]

Inputs (see scripts/fetch.sh): the SNCF GTFS export, the sections of the
national rail network (RFN) with their nominal maximum speed, GeoNames
towns of France, and Natural Earth shapefiles. Outputs, JSON:

  stations.json stations, product types, feed dates, chunk counts
  trains.json   trains and their running days (read for searches only)
  patterns/     [stops, times, flags], by pattern id % 32
  calls/        per station: [pattern, position, arrival, departure, flag]
  paths/        per stop pair: [geometry, speed runs], 16 chunks

A stop flag says what passengers may do there: 0 board and alight, 1 alight
only, 2 board only, 3 neither (a technical stop, shown as passed through).
  map.json      land, borders, departments and the rail network, for drawing
  lookup.json   departments (with their region) and countries, for lookups
  places.json   towns of 2000 inhabitants or more in France, cities abroad
  tz.json       UTC offset transitions of Europe/Paris, 2026-2030

GTFS times are local times of the agency zone (Europe/Paris) as minutes
after midnight of the running day, possibly over 24 h.

Coordinates are stored pre-projected on an equirectangular grid, delta-
encoded integers: hundredths of a degree for the background map, ten-
thousandths (about 10 m) for the track geometry.
"""

import base64
import csv
import datetime as dt
import heapq
import json
import math
import re
import os
import sys
import unicodedata
import zoneinfo

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import shp  # noqa: E402

# Area kept for the map and the lookups: France and the lines that leave it
# (Barcelona, Milan, Zurich, Frankfurt, Brussels, Luxembourg).
BBOX = (-6.0, 40.0, 13.5, 53.0)
TZ_FROM = dt.datetime(2026, 1, 1, tzinfo=dt.timezone.utc)
TZ_TO = dt.datetime(2031, 1, 1, tzinfo=dt.timezone.utc)

# GTFS stop point prefixes: what the traveller calls the train.
TYPES = {
    "TGV INOUI": "TGV INOUI", "OUIGO": "OUIGO", "INTERCITES": "Intercités",
    "INTERCITES de nuit": "Intercités de nuit", "Train TER": "TER", "ICE": "ICE",
    "Lyria": "TGV Lyria", "TramTrain": "Tram-train", "Navette": "Navette", "Train": "Train",
}


def distance(lat1, lon1, lat2, lon2):
    p1, p2 = math.radians(lat1), math.radians(lat2)
    dl = math.radians(lon2 - lon1)
    h = math.sin((p2 - p1) / 2) ** 2 + math.cos(p1) * math.cos(p2) * math.sin(dl / 2) ** 2
    return 2 * 6371.0 * math.asin(min(1.0, math.sqrt(h)))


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
            d = math.hypot(px - ax, py - ay) if norm == 0 else abs(dy * px - dx * py + bx * ay - by * ax) / norm
            if d > best:
                best, idx = d, i
        if idx >= 0 and best > tol:
            keep[idx] = True
            stack.append((a, idx))
            stack.append((idx, b))
    return [p for p, k in zip(points, keep) if k]


def encode(points, scale, closed=False):
    grid = []
    for x, y in points:
        q = (round(x * scale), round(y * scale))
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


def in_bbox(part, margin=0.0):
    xs = [p[0] for p in part]
    ys = [p[1] for p in part]
    return not (max(xs) < BBOX[0] - margin or min(xs) > BBOX[2] + margin
                or max(ys) < BBOX[1] - margin or min(ys) > BBOX[3] + margin)


def fold(text):
    text = unicodedata.normalize("NFKD", text.lower())
    return "".join(c for c in text if not unicodedata.combining(c))


def nice_name(name):
    """GTFS has some names in capitals ("FIGUERES-VILAFANT") and some with a
    hall suffix ("Paris Gare de Lyon Hall 1 - 2")."""
    name = re.sub(r" Hall \d.*$", "", name)
    if name.upper() != name:
        return name
    return "-".join(" ".join(w.capitalize() for w in part.split(" ")) for part in name.lower().split("-"))


def transitions(name):
    zone = zoneinfo.ZoneInfo(name)

    def off(t):
        return int(t.astimezone(zone).utcoffset().total_seconds() // 60)

    out = [off(TZ_FROM)]
    t = TZ_FROM
    while t < TZ_TO:
        n = t + dt.timedelta(days=1)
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


def minutes(hms):
    h, m, _ = hms.split(":")
    return int(h) * 60 + int(m)


# ---------------------------------------------------------------------
# Timetable

def read_timetable(gtfs, today):
    rows = lambda name: csv.DictReader(open(os.path.join(gtfs, name), encoding="utf-8-sig"))
    routes = {r["route_id"]: r for r in rows("routes.txt")}
    stops_raw = {s["stop_id"]: s for s in rows("stops.txt")}

    # One station per StopArea (the parent of the stop points).
    station_ids, stations = {}, []

    def station_of(stop_id):
        s = stops_raw[stop_id]
        area = s["parent_station"] or stop_id
        if area not in station_ids:
            a = stops_raw.get(area, s)
            station_ids[area] = len(stations)
            stations.append({"name": nice_name(a["stop_name"]), "lat": float(a["stop_lat"]), "lon": float(a["stop_lon"])})
        return station_ids[area]

    def type_of(stop_id):
        prefix = stop_id.split(":", 1)[1].split("-", 1)[0]
        return TYPES.get(prefix[3:] if prefix.startswith("OCE") else prefix, "Train")

    trips = {}
    # Coaches run under rail routes too ("Car TER" stop points): left out,
    # since the app moves trains along the track.
    coach_trips = set()
    for st in rows("stop_times.txt"):
        if st["stop_id"].split(":", 1)[1].startswith("OCECar"):
            coach_trips.add(st["trip_id"])
    for t in rows("trips.txt"):
        if t["trip_id"] in coach_trips:
            continue
        if routes[t["route_id"]]["route_type"] in ("0", "2"):
            trips[t["trip_id"]] = {"num": t["trip_headsign"], "service": t["service_id"], "stops": []}

    for st in rows("stop_times.txt"):
        trip = trips.get(st["trip_id"])
        if trip is None:
            continue
        flag = (1 if st["pickup_type"] not in ("", "0") else 0) + (2 if st["drop_off_type"] not in ("", "0") else 0)
        trip["stops"].append((int(st["stop_sequence"]), st["stop_id"], minutes(st["arrival_time"]),
                              minutes(st["departure_time"]), flag))

    # Running days as a bitmap from `today`: calendar.txt weekly ranges when
    # the feed has them (the 2026 export has none), then calendar_dates
    # additions (1) and removals (2).
    first = dt.date(int(today[:4]), int(today[4:6]), int(today[6:]))
    parse = lambda d: dt.date(int(d[:4]), int(d[4:6]), int(d[6:]))
    services = {}
    if os.path.exists(os.path.join(gtfs, "calendar.txt")):
        names = ["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"]
        for r in rows("calendar.txt"):
            d, end = parse(r["start_date"]), parse(r["end_date"])
            while d <= end:
                if r[names[d.weekday()]] == "1" and d >= first:
                    services.setdefault(r["service_id"], set()).add((d - first).days)
                d += dt.timedelta(days=1)
    for r in rows("calendar_dates.txt"):
        day = (parse(r["date"]) - first).days
        if day < 0:
            continue
        if r["exception_type"] == "1":
            services.setdefault(r["service_id"], set()).add(day)
        elif r["exception_type"] == "2":
            services.get(r["service_id"], set()).discard(day)
    ndays = max((max(v) for v in services.values() if v), default=0) + 1

    service_index, bitmaps = {}, []
    pattern_index, patterns = {}, []
    type_index, types = {}, []
    out_trips = []
    for trip in trips.values():
        days = services.get(trip["service"])
        if not days or len(trip["stops"]) < 2:
            continue
        trip["stops"].sort()
        start = min(trip["stops"][0][2], trip["stops"][0][3])
        seq = [station_of(s[1]) for s in trip["stops"]]
        times = []
        for _, _, arr, dep, _ in trip["stops"]:
            times += [arr - start, dep - start]
        flags = "".join(str(s[4]) for s in trip["stops"])
        key = (tuple(seq), tuple(times), flags)
        if key not in pattern_index:
            pattern_index[key] = len(patterns)
            patterns.append([seq, times, flags])
        skey = frozenset(days)
        if skey not in service_index:
            bits = bytearray((ndays + 7) // 8)
            for d in days:
                bits[d // 8] |= 1 << (d % 8)
            service_index[skey] = len(bitmaps)
            bitmaps.append(base64.b64encode(bytes(bits)).decode("ascii"))
        tname = type_of(trip["stops"][0][1])
        if tname not in type_index:
            type_index[tname] = len(types)
            types.append(tname)
        out_trips.append([trip["num"], type_index[tname], pattern_index[key], start, service_index[skey]])
    # Coupled trains and duplicated exports give the same train twice.
    out_trips = sorted({(t[0], t[2], t[3], t[4]): t for t in out_trips}.values(), key=lambda t: (t[0], t[3]))
    return stations, {
        "first": today, "days": ndays, "types": types, "services": bitmaps,
        "patterns": patterns, "trips": out_trips,
    }


# ---------------------------------------------------------------------
# Track graph from the RFN line shapes

class Graph:
    """Vertices are rounded coordinates (about 10 m); edges carry km."""

    def __init__(self):
        self.ids = {}
        self.coords = []
        self.adj = []
        self.grid = {}

    def node(self, lon, lat):
        key = (round(lon * 1e4), round(lat * 1e4))
        if key not in self.ids:
            self.ids[key] = len(self.coords)
            self.coords.append((lon, lat))
            self.adj.append([])
            self.grid.setdefault((int(lon * 50), int(lat * 50)), []).append(self.ids[key])
        return self.ids[key]

    def edge(self, a, b, speed=0):
        if a == b:
            return
        (x1, y1), (x2, y2) = self.coords[a], self.coords[b]
        d = distance(y1, x1, y2, x2)
        self.adj[a].append((b, d, speed))
        self.adj[b].append((a, d, speed))

    def near(self, lon, lat, radius_km):
        """Vertices within radius, nearest first."""
        cx, cy = int(lon * 50), int(lat * 50)
        r = int(radius_km / 1.5) + 1
        found = []
        for gx in range(cx - r, cx + r + 1):
            for gy in range(cy - r, cy + r + 1):
                for v in self.grid.get((gx, gy), ()):
                    x, y = self.coords[v]
                    d = distance(lat, lon, y, x)
                    if d <= radius_km:
                        found.append((d, v))
        found.sort()
        return found


def build_graph(geojson):
    """Graph of the network sections, each edge with its maximum speed."""
    g = Graph()
    lines = []
    for f in json.load(open(geojson, encoding="utf-8"))["features"]:
        if not f.get("geometry"):
            continue
        speed = int(float(f["properties"].get("v_max") or 0))
        geom = f["geometry"]
        parts = geom["coordinates"] if geom["type"] == "MultiLineString" else [geom["coordinates"]]
        for part in parts:
            ids = [g.node(x, y) for x, y in part]
            for a, b in zip(ids, ids[1:]):
                g.edge(a, b, speed)
            lines.append(part)
    # Sections meet at junctions whose vertices may differ by a few metres:
    # join every line end to the nearest vertex of another line within 60 m.
    for part in lines:
        for x, y in (part[0], part[-1]):
            me = g.ids[(round(x * 1e4), round(y * 1e4))]
            for d, v in g.near(x, y, 0.06):
                if v != me and all(n != v for n, _, _ in g.adj[me]):
                    g.edge(me, v)
                    break
    return g, lines


def shortest(g, sources, targets, limit_h):
    """Fastest path (hours at each section's speed limit, capped at 320
    km/h) from several start vertices (with start costs) to the targets.
    Distance alone would send a TGV through Lyon on the old line instead of
    the high-speed bypass. Returns the vertex path or None."""
    dist, prev, heap = {}, {}, []
    for cost, v in sources:
        dist[v] = cost
        heapq.heappush(heap, (cost, v))
    goal = dict((v, c) for c, v in targets)
    best = None
    while heap:
        d, v = heapq.heappop(heap)
        if d > dist.get(v, 1e18) or d > limit_h:
            continue
        if best is not None and d >= best[0]:
            break
        if v in goal:
            total = d + goal[v]
            if best is None or total < best[0]:
                best = (total, v)
            continue
        for n, w, sp in g.adj[v]:
            nd = d + w / min(320, max(30, sp or 60))
            if nd < dist.get(n, 1e18):
                dist[n] = nd
                prev[n] = v
                heapq.heappush(heap, (nd, n))
    if best is None:
        return None
    path = [best[1]]
    while path[-1] in prev:
        path.append(prev[path[-1]])
    return path[::-1]


def track_paths(g, stations, patterns):
    """Track geometry for each consecutive station pair. Falls back to a
    straight line when a station is off the network (abroad) or no route
    shorter than 3 times the direct distance exists."""
    pairs = set()
    for seq, _, _ in patterns:
        pairs.update(zip(seq, seq[1:]))
    access = {}
    paths, straight = {}, 0
    for a, b in sorted(pairs):
        sa, sb = stations[a], stations[b]
        direct = distance(sa["lat"], sa["lon"], sb["lat"], sb["lon"])
        for s in (a, b):
            if s not in access:
                st = stations[s]
                # Walking onto the track counts as 30 km/h.
                access[s] = [(d / 30, v) for d, v in g.near(st["lon"], st["lat"], 1.5)[:6]]
        route = None
        if access[a] and access[b] and direct > 0.05:
            route = shortest(g, access[a], access[b], max(3 * direct, direct + 20) / 40)
        speeds = []
        if route:
            pts = [(sa["lon"], sa["lat"])] + [g.coords[v] for v in route] + [(sb["lon"], sb["lat"])]
            # Speed runs along the path: [tenths of km, km/h, ...].
            for u, v in zip(route, route[1:]):
                d, sp = next(((w, s) for n, w, s in g.adj[u] if n == v), (0, 0))
                if speeds and speeds[-1] == sp:
                    speeds[-2] += d
                else:
                    speeds += [d, sp]
            speeds = [round(x * 10) if i % 2 == 0 else x for i, x in enumerate(speeds)]
            length = sum(distance(y1, x1, y2, x2) for (x1, y1), (x2, y2) in zip(pts, pts[1:]))
            if direct > 5 and length > 1.5 * direct:
                speeds = None
        else:
            straight += 1
            pts = [(sa["lon"], sa["lat"]), (sb["lon"], sb["lat"])]
            speeds = None
        enc = encode(simplify(pts, 0.0008), 1e4) or encode(pts, 1e4)
        if enc:
            # No speed runs: a straight line or a doubtful route, drawn
            # dashed and without speed or sides in the app.
            paths[f"{a}-{b}"] = [enc, speeds]
    return paths, straight, len(pairs)


# ---------------------------------------------------------------------

PATTERN_CHUNKS = 32   # pattern i lives in chunk i % 32
CALL_CHUNKS = 32      # calls of station i live in chunk i % 32
PATH_CHUNKS = 16


def path_chunk(a, b):
    """Chunk of the track between stations a and b; mirrored in Timetable.js."""
    return (a * 31 + b) % PATH_CHUNKS


def ne(src, name):
    return os.path.join(src, name, name)


def main():
    src = sys.argv[1]
    out = sys.argv[2] if len(sys.argv) > 2 else "ui/data"
    os.makedirs(out, exist_ok=True)

    def write(name, value):
        path = os.path.join(out, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            json.dump(value, f, ensure_ascii=False, separators=(",", ":"))
            f.write("\n")
        if "/" not in name:
            print(f"{path}: {os.path.getsize(path) // 1024} kB", file=sys.stderr)

    feed = dict(next(csv.DictReader(open(os.path.join(src, "sncf-gtfs", "feed_info.txt"), encoding="utf-8-sig"))))
    stations, timetable = read_timetable(os.path.join(src, "sncf-gtfs"), feed["feed_start_date"])
    print(f"{len(stations)} stations, {len(timetable['patterns'])} patterns, {len(timetable['trips'])} trains, "
          f"{len(timetable['services'])} calendars over {timetable['days']} days", file=sys.stderr)

    g, lines = build_graph(os.path.join(src, "rfn-vitesses.geojson"))
    paths, straight, npairs = track_paths(g, stations, timetable["patterns"])
    print(f"{npairs} stop pairs, {straight} as straight lines", file=sys.stderr)

    # The index is read at start; patterns, station calls and track
    # geometry are split into chunks read when a train or a search needs
    # them, so the tablet never parses the whole 5 MB timetable.
    # stations.json is all the app reads at start; trains.json (trains and
    # running days, 1.9 MB) only when a train is searched.
    patterns = timetable.pop("patterns")
    write("trains.json", {"trips": timetable.pop("trips"), "services": timetable.pop("services")})
    timetable["stations"] = [[s["name"], round(s["lat"] * 1e5), round(s["lon"] * 1e5), fold(s["name"])] for s in stations]
    timetable["feed"] = {"version": feed.get("feed_version", ""), "start": feed["feed_start_date"], "end": feed["feed_end_date"]}
    timetable["chunks"] = {"patterns": PATTERN_CHUNKS, "calls": CALL_CHUNKS, "paths": PATH_CHUNKS}
    write("stations.json", timetable)
    for c in range(PATTERN_CHUNKS):
        write(f"patterns/{c:02d}.json", {str(i): patterns[i] for i in range(c, len(patterns), PATTERN_CHUNKS)})
    calls = [[] for _ in stations]
    for i, (seq, times, flags) in enumerate(patterns):
        for pos, st in enumerate(seq):
            calls[st].append([i, pos, times[2 * pos], times[2 * pos + 1], int(flags[pos])])
    for c in range(CALL_CHUNKS):
        write(f"calls/{c:02d}.json", {str(i): calls[i] for i in range(c, len(stations), CALL_CHUNKS)})
    chunks = [{} for _ in range(PATH_CHUNKS)]
    for key, enc in paths.items():
        a, b = map(int, key.split("-"))
        chunks[path_chunk(a, b)][key] = enc
    for c in range(PATH_CHUNKS):
        write(f"paths/{c:02d}.json", chunks[c])

    land = []
    for shape in shp.read_shapes(ne(src, "ne_10m_land") + ".shp"):
        for part in shape:
            if in_bbox(part, 2):
                e = encode(simplify(part, 0.01), 100, True)
                if e:
                    land.append(e)
    countries, borders = [], []
    base = ne(src, "ne_10m_admin_0_countries")
    for rec, shape in zip(shp.read_records(base + ".dbf"), shp.read_shapes(base + ".shp")):
        rings = [e for e in (encode(simplify(p, 0.01), 100, True) for p in shape if in_bbox(p, 1)) if e]
        if rings:
            countries.append({"n": rec["NAME_FR"] or rec["NAME"], "c": rec["ISO_A2_EH"], "r": rings})
            borders += rings
    departments = []
    base = ne(src, "ne_10m_admin_1_states_provinces")
    for rec, shape in zip(shp.read_records(base + ".dbf"), shp.read_shapes(base + ".shp")):
        if rec["adm0_a3"] != "FRA":
            continue
        rings = [e for e in (encode(simplify(p, 0.005), 100, True) for p in shape if in_bbox(p)) if e]
        if rings:
            # Natural Earth spells one département "Seien-et-Marne".
            name = rec["name"].replace("Seien-", "Seine-")
            departments.append({"n": name, "g": rec["region"].replace("Côte-d'Azur", "Côte d'Azur"), "r": rings})
    network = [e for e in (encode(simplify(p, 0.003), 1e4) for p in lines) if e]
    write("map.json", {"land": land, "countries": borders, "departments": [d["r"] for d in departments], "network": network})
    write("lookup.json", {"countries": countries, "departments": departments})

    # Towns: GeoNames for France (2000 inhabitants or more, French names),
    # Natural Earth abroad.
    places = []
    with open(os.path.join(src, "geonames-FR", "FR.txt"), encoding="utf-8") as f:
        for line in f:
            c = line.rstrip("\n").split("\t")
            if c[6] == "P" and c[7] not in ("PPLX", "PPLH", "PPLQ", "PPLW") and int(c[14] or 0) >= 2000:
                places.append([c[1], round(float(c[4]) * 1e4), round(float(c[5]) * 1e4), max(1, round(int(c[14]) / 1000))])
    for rec in shp.read_records(ne(src, "ne_10m_populated_places") + ".dbf"):
        lat, lon = float(rec["LATITUDE"]), float(rec["LONGITUDE"])
        if rec["ISO_A2"] != "FR" and BBOX[0] <= lon <= BBOX[2] and BBOX[1] <= lat <= BBOX[3]:
            places.append([rec["NAME_FR"] or rec["NAME"], round(lat * 1e4), round(lon * 1e4), max(1, round(float(rec["POP_MAX"] or 0) / 1000))])
    places.sort(key=lambda p: -p[3])
    write("places.json", places)

    write("tz.json", {"ids": ["Europe/Paris"], "rules": [transitions("Europe/Paris")], "until": int(TZ_TO.timestamp() * 1000)})


if __name__ == "__main__":
    main()
