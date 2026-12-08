.pragma library
.import "Geo.js" as Geo
.import "Timetable.js" as TT

// Map layers and lookups around the track: département and région below,
// country abroad, towns and stations nearby, and the notable points of a
// journey (borders, stations passed without stopping).

var map = null;          // {land, countries, departments, network}: decoded
var departments = [];    // {n, g, r, box}
var countries = [];      // {n, c, r, box}
var places = [];         // [name, lat*1e4, lon*1e4, popK]

function decode(enc, scale) {
    var n = enc.length / 2, xs = new Array(n), ys = new Array(n);
    var x = 0, y = 0, b = [1e9, 1e9, -1e9, -1e9];
    for (var i = 0; i < n; i++) {
        x += enc[2 * i];
        y += enc[2 * i + 1];
        xs[i] = x / scale;
        ys[i] = y / scale;
        if (xs[i] < b[0]) b[0] = xs[i];
        if (xs[i] > b[2]) b[2] = xs[i];
        if (ys[i] < b[1]) b[1] = ys[i];
        if (ys[i] > b[3]) b[3] = ys[i];
    }
    return { xs: xs, ys: ys, box: b };
}

function decodeAll(list, scale) {
    return list.map(function (e) { return decode(e, scale); });
}

function union(rings) {
    var b = [1e9, 1e9, -1e9, -1e9];
    rings.forEach(function (r) {
        b = [Math.min(b[0], r.box[0]), Math.min(b[1], r.box[1]), Math.max(b[2], r.box[2]), Math.max(b[3], r.box[3])];
    });
    return b;
}

function load(dataUrl, done) {
    TT.fetchJson(dataUrl + "map.json", function (m) {
        TT.fetchJson(dataUrl + "lookup.json", function (l) {
            TT.fetchJson(dataUrl + "places.json", function (p) {
                if (m)
                    map = {
                        land: decodeAll(m.land, 100), countries: decodeAll(m.countries, 100),
                        departments: [].concat.apply([], m.departments.map(function (d) { return decodeAll(d, 100); })),
                        network: decodeAll(m.network, 1e4)
                    };
                if (l) {
                    departments = l.departments.map(function (d) {
                        var r = decodeAll(d.r, 100);
                        return { n: d.n, g: d.g, r: r, box: union(r) };
                    });
                    countries = l.countries.map(function (c) {
                        var r = decodeAll(c.r, 100);
                        return { n: c.n, c: c.c, r: r, box: union(r) };
                    });
                }
                places = p || [];
                done(m !== null && l !== null && p !== null);
            });
        });
    });
}

function inBox(b, x, y) {
    return x >= b[0] && x <= b[2] && y >= b[1] && y <= b[3];
}

function inRings(rings, x, y) {
    var inside = false;
    for (var k = 0; k < rings.length; k++) {
        var r = rings[k];
        if (!inBox(r.box, x, y))
            continue;
        var xs = r.xs, ys = r.ys, n = xs.length;
        for (var i = 0, j = n - 1; i < n; j = i++)
            if ((ys[i] > y) !== (ys[j] > y) && x < (xs[j] - xs[i]) * (y - ys[i]) / (ys[j] - ys[i]) + xs[i])
                inside = !inside;
    }
    return inside;
}

// {department, region, country}: names, empty when unknown.
function below(lat, lon) {
    for (var i = 0; i < departments.length; i++) {
        var d = departments[i];
        if (inBox(d.box, lon, lat) && inRings(d.r, lon, lat))
            return { department: d.n, region: d.g, country: "France" };
    }
    for (var k = 0; k < countries.length; k++) {
        var c = countries[k];
        if (inBox(c.box, lon, lat) && inRings(c.r, lon, lat))
            return { department: "", region: "", country: c.n };
    }
    return { department: "", region: "", country: "" };
}

// One label for the area below: "Rhône (Auvergne-Rhône-Alpes)", or the
// country abroad.
function label(b) {
    if (b.department)
        return b.department + " (" + b.region + ")";
    return b.country || "";
}

// Towns (Natural Earth) and stations (timetable) within `radius` km,
// nearest first: [{name, lat, lon, distance, station, pop}].
function near(lat, lon, radius, limit) {
    var out = [];
    var dlat = radius / 111, dlon = radius / (111 * Math.cos(lat * Geo.D2R));
    places.forEach(function (p) {
        var plat = p[1] / 1e4, plon = p[2] / 1e4;
        if (Math.abs(plat - lat) > dlat || Math.abs(plon - lon) > dlon)
            return;
        var d = Geo.distance(lat, lon, plat, plon);
        if (d <= radius)
            out.push({ name: p[0], lat: plat, lon: plon, distance: d, station: false, pop: p[3] });
    });
    var st = TT.index.stations;
    for (var i = 0; i < st.length; i++) {
        var slat = st[i][1] / 1e5, slon = st[i][2] / 1e5;
        if (Math.abs(slat - lat) > dlat || Math.abs(slon - lon) > dlon)
            continue;
        var d = Geo.distance(lat, lon, slat, slon);
        if (d <= radius && !out.some(function (o) { return o.name === st[i][0]; }))
            out.push({ name: st[i][0], lat: slat, lon: slon, distance: d, station: true, pop: 0 });
    }
    out.sort(function (a, b) { return a.distance - b.distance; });
    return out.slice(0, limit);
}

// Notable points along a journey, by km from the train's origin: borders
// of départements, régions and countries, and stations within 600 m of the
// track where the train does not stop. Computed once per journey.
function notable(jn) {
    var events = [];
    var step = Math.max(1, jn.length / 600);
    // Runs of the same area along the track; a run under 5 km (a track
    // hugging a border) folds into the one before it.
    var runs = [];
    for (var km = 0; km <= jn.length + 1e-6; km += step) {
        var p = TT.along(jn, Math.min(km, jn.length));
        var b = below(p.lat, p.lon);
        if (!b.department && !b.country)
            continue;
        var last = runs[runs.length - 1];
        if (last && last.b.department === b.department && last.b.country === b.country)
            last.k1 = km;
        else
            runs.push({ b: b, k0: km, k1: km });
    }
    var kept = [];
    runs.forEach(function (r, i) {
        var prev = kept[kept.length - 1];
        if (prev && (r.k1 - r.k0 < 5 && i < runs.length - 1)) {
            prev.k1 = r.k1;
            return;
        }
        if (prev && prev.b.department === r.b.department && prev.b.country === r.b.country) {
            prev.k1 = r.k1;
            return;
        }
        kept.push(r);
    });
    for (var j = 1; j < kept.length; j++) {
        var a = kept[j - 1].b, z = kept[j].b, text;
        if (z.country !== a.country)
            text = "Frontière " + (a.country || "?") + " → " + (z.country || "?");
        else if (z.region !== a.region)
            text = "Région " + z.region + " (" + z.department + ")";
        else
            text = "Département " + z.department;
        events.push({ km: kept[j].k0, text: text, kind: "border" });
    }
    var stops = {};
    jn.stops.forEach(function (s) { stops[s.id] = true; });
    var st = TT.index.stations, track = jn.track, cum = jn.cum;
    var box = [1e9, 1e9, -1e9, -1e9];
    track.forEach(function (t) {
        box = [Math.min(box[0], t.lon), Math.min(box[1], t.lat), Math.max(box[2], t.lon), Math.max(box[3], t.lat)];
    });
    // Track segments by 0.05 degree cell, each listed in every cell its
    // box (plus a margin) touches, so a station only checks nearby segments.
    var cells = {};
    for (var q = 0; q + 1 < track.length; q++) {
        var u = track[q], w = track[q + 1];
        for (var cy = Math.floor((Math.min(u.lat, w.lat) - 0.01) * 20); cy <= Math.floor((Math.max(u.lat, w.lat) + 0.01) * 20); cy++)
            for (var cx = Math.floor((Math.min(u.lon, w.lon) - 0.015) * 20); cx <= Math.floor((Math.max(u.lon, w.lon) + 0.015) * 20); cx++)
                (cells[cx + "," + cy] = cells[cx + "," + cy] || []).push(q);
    }
    for (var i = 0; i < st.length; i++) {
        // Coach stations ("gare routière") stand near the track too.
        if (stops[i] || /routi[eè]re/i.test(st[i][0]))
            continue;
        var slat = st[i][1] / 1e5, slon = st[i][2] / 1e5;
        if (slon < box[0] - 0.02 || slon > box[2] + 0.02 || slat < box[1] - 0.02 || slat > box[3] + 0.02)
            continue;
        var best = 1e9, at = 0;
        var cand = cells[cellKey(slat, slon)] || [];
        for (var m = 0; m < cand.length; m++) {
            var k = cand[m], a = track[k], c = track[k + 1];
            var proj = segment(a, c, slat, slon);
            if (proj.d < best) {
                best = proj.d;
                at = cum[k] + (cum[k + 1] - cum[k]) * proj.f;
            }
        }
        if (best < 0.6)
            events.push({ km: at, text: "Gare de " + st[i][0] + " (sans arrêt)", kind: "station" });
    }
    events.sort(function (x, y) { return x.km - y.km; });
    return events;
}

function cellKey(lat, lon) {
    return Math.floor(lon * 20) + "," + Math.floor(lat * 20);
}

// Distance (km) from a point to a short segment, and where along it.
function segment(a, b, lat, lon) {
    var k = Math.cos(lat * Geo.D2R);
    var ax = a.lon * k, ay = a.lat, bx = b.lon * k, by = b.lat, px = lon * k, py = lat;
    var dx = bx - ax, dy = by - ay, l2 = dx * dx + dy * dy;
    var f = l2 > 0 ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / l2)) : 0;
    var qx = ax + f * dx - px, qy = ay + f * dy - py;
    return { d: Math.sqrt(qx * qx + qy * qy) * 111.2, f: f };
}
