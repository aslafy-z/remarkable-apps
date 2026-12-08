.pragma library
.import "Geo.js" as Geo

// The bundled data (ui/data/*.json, built by scripts/prepare.py) and the
// lookups on it: airports, countries and seas below a point, cities near
// it, time zones, and the crossings along a route.

var world = null;      // {land, borders}: 1:110m, decoded rings
var region = null;     // {land, borders}: 1:50m
var countries = [];    // {n, c, r, box}
var seas = [];         // {n, k, r, box}
var names = {};        // ISO code -> country name
var places = [];       // [name, lat, lon, popK, iso, tz]
var airports = [];     // [icao, iata, name, city, iso, lat, lon, tz, large, key]
var tzIds = [];
var tzRules = [];
var byIcao = {};       // ICAO code -> airport row
var tzUntil = 0;       // end of the offset tables, ms
var grid = {};         // "cx,cy" (10 degree cells) -> {c: [...], s: [...]}

// Delta-encoded ring (see prepare.py) to {xs, ys, box} in degrees.
function decode(enc) {
    var n = enc.length / 2;
    var xs = new Array(n), ys = new Array(n);
    var x = 0, y = 0;
    var minX = 1e9, minY = 1e9, maxX = -1e9, maxY = -1e9;
    for (var i = 0; i < n; i++) {
        x += enc[2 * i];
        y += enc[2 * i + 1];
        xs[i] = x / 100;
        ys[i] = y / 100;
        if (xs[i] < minX) minX = xs[i];
        if (xs[i] > maxX) maxX = xs[i];
        if (ys[i] < minY) minY = ys[i];
        if (ys[i] > maxY) maxY = ys[i];
    }
    return { xs: xs, ys: ys, box: [minX, minY, maxX, maxY] };
}

function decodeAll(list) {
    var out = [];
    for (var i = 0; i < list.length; i++)
        out.push(decode(list[i]));
    return out;
}

function union(rings) {
    var b = [1e9, 1e9, -1e9, -1e9];
    for (var i = 0; i < rings.length; i++) {
        var r = rings[i].box;
        b = [Math.min(b[0], r[0]), Math.min(b[1], r[1]), Math.max(b[2], r[2]), Math.max(b[3], r[3])];
    }
    return b;
}

function addToGrid(kind, index, box) {
    for (var cx = Math.floor(box[0] / 10); cx <= Math.floor(box[2] / 10); cx++)
        for (var cy = Math.floor(box[1] / 10); cy <= Math.floor(box[3] / 10); cy++) {
            var key = cx + "," + cy;
            if (!grid[key])
                grid[key] = { c: [], s: [] };
            grid[key][kind].push(index);
        }
}

function loadWorld(json) {
    world = { land: decodeAll(json.land), borders: decodeAll(json.borders) };
}

function loadRegion(json) {
    region = { land: decodeAll(json.land), borders: decodeAll(json.borders) };
}

function loadLookup(json) {
    grid = {};
    countries = [];
    seas = [];
    var i;
    for (i = 0; i < json.countries.length; i++) {
        var c = json.countries[i];
        var rings = decodeAll(c.r);
        countries.push({ n: c.n, c: c.c, r: rings, box: union(rings) });
        addToGrid("c", i, countries[i].box);
    }
    for (i = 0; i < json.seas.length; i++) {
        var s = json.seas[i];
        var srings = decodeAll(s.r);
        seas.push({ n: s.n, k: s.k, r: srings, box: union(srings) });
        addToGrid("s", i, seas[i].box);
    }
    names = json.names;
}

function loadPlaces(json) {
    places = json;
}

function loadAirports(json) {
    airports = json;
    byIcao = {};
    for (var i = 0; i < airports.length; i++)
        byIcao[airports[i][0]] = airports[i];
}

function loadTz(json) {
    tzIds = json.ids;
    tzRules = json.rules;
    tzUntil = json.until || 0;
}

function fetchJson(url, done) {
    var xhr = new XMLHttpRequest();
    xhr.onreadystatechange = function () {
        if (xhr.readyState !== XMLHttpRequest.DONE)
            return;
        var value = null;
        try {
            value = JSON.parse(xhr.responseText);
        } catch (e) {
            console.warn("hublot: cannot read " + url + ": " + e);
        }
        done(value);
    };
    xhr.open("GET", url);
    xhr.send();
}

// Loads every data file below `base` (a URL ending with "/"), then calls
// done(ok). The 1:50m map is loaded last: only the region view needs it.
function loadAll(base, done) {
    var steps = [["tz.json", loadTz], ["airports.json", loadAirports], ["world.json", loadWorld],
                 ["lookup.json", loadLookup], ["places.json", loadPlaces], ["region.json", loadRegion]];
    var ok = true;
    function next(i) {
        if (i >= steps.length) {
            done(ok);
            return;
        }
        fetchJson(base + steps[i][0], function (value) {
            if (value === null)
                ok = false;
            else
                steps[i][1](value);
            next(i + 1);
        });
    }
    next(0);
}

function ready() {
    return world !== null && countries.length > 0 && places.length > 0 && airports.length > 0 && tzRules.length > 0;
}

// ---------------------------------------------------------------------
// Airports

function airportRecord(a) {
    if (!a)
        return null;
    return {
        icao: a[0], iata: a[1], name: a[2], city: a[3].split(" (")[0], iso: a[4],
        country: names[a[4]] || a[4], lat: a[5] / 10000, lon: a[6] / 10000, tz: a[7], large: a[8] === 1
    };
}

function airport(icao) {
    return airportRecord(byIcao[icao]);
}

// Same folding as prepare.py's search keys.
var FOLD = {
    "à": "a", "â": "a", "ä": "a", "á": "a", "ã": "a", "å": "a", "ç": "c", "é": "e", "è": "e", "ê": "e",
    "ë": "e", "í": "i", "ì": "i", "î": "i", "ï": "i", "ñ": "n", "ó": "o", "ò": "o", "ô": "o", "ö": "o",
    "õ": "o", "ú": "u", "ù": "u", "û": "u", "ü": "u", "ý": "y", "ÿ": "y", "ø": "o", "ł": "l", "ı": "i",
    "đ": "d", "ð": "d", "æ": "ae", "œ": "oe", "ß": "ss", "þ": "th"
};

function fold(text) {
    var out = "";
    text = text.toLowerCase();
    for (var i = 0; i < text.length; i++)
        out += FOLD[text[i]] !== undefined ? FOLD[text[i]] : text[i];
    return out;
}

// Airports matching typed text: exact IATA, then exact ICAO, then words
// starting with the text (city, name, country), large airports first.
function searchAirports(text, limit) {
    var q = fold(text.trim());
    if (q === "")
        return [];
    var exact = [], icao = [], prefix = [], inside = [];
    var upper = q.toUpperCase();
    // Code matches are looked for in the whole list, before any cut-off.
    for (var i = 0; i < airports.length; i++) {
        if (airports[i][1] === upper)
            exact.push(airports[i]);
        else if (airports[i][0] === upper)
            icao.push(airports[i]);
    }
    for (var j = 0; j < airports.length && prefix.length < limit; j++) {
        var a = airports[j];
        if (a[1] === upper || a[0] === upper)
            continue;
        var key = a[9];
        if (key.indexOf(q) === 0 || key.indexOf(" " + q) >= 0 || key.indexOf("(" + q) >= 0)
            prefix.push(a);
        else if (q.length >= 3 && inside.length < limit && key.indexOf(q) > 0)
            inside.push(a);
    }
    var all = exact.concat(icao, prefix, inside).slice(0, limit);
    var out = [];
    for (var k = 0; k < all.length; k++)
        out.push(airportRecord(all[k]));
    return out;
}

// Cheap lower bound of the distance in km, to skip most points before the
// trigonometry.
function roughKm(lat, lon, plat, plon) {
    var dlat = Math.abs(plat - lat) * 111;
    var dlon = Math.abs(Geo.wrap180(plon - lon)) * 111 * Math.cos(Math.min(89, Math.max(Math.abs(lat), Math.abs(plat))) * Math.PI / 180);
    return Math.max(dlat, dlon);
}

function nearestAirport(lat, lon) {
    var best = null, bestD = 1e18;
    for (var i = 0; i < airports.length; i++) {
        var a = airports[i];
        var alat = a[5] / 10000;
        if (roughKm(lat, lon, alat, a[6] / 10000) > bestD)
            continue;
        var d = Geo.distance(lat, lon, alat, a[6] / 10000);
        if (d < bestD) {
            bestD = d;
            best = a;
        }
    }
    var r = airportRecord(best);
    if (r)
        r.distance = bestD;
    return r;
}

// ---------------------------------------------------------------------
// What is below

function inBox(box, x, y) {
    return x >= box[0] && x <= box[2] && y >= box[1] && y <= box[3];
}

// Even-odd rule over every ring: holes (enclaves, lakes) come for free.
function inRings(rings, x, y) {
    var inside = false;
    for (var k = 0; k < rings.length; k++) {
        var r = rings[k];
        if (!inBox(r.box, x, y))
            continue;
        var xs = r.xs, ys = r.ys, n = xs.length;
        for (var i = 0, j = n - 1; i < n; j = i++) {
            if ((ys[i] > y) !== (ys[j] > y) && x < (xs[j] - xs[i]) * (y - ys[i]) / (ys[j] - ys[i]) + xs[i])
                inside = !inside;
        }
    }
    return inside;
}

function cell(lat, lon) {
    return grid[Math.floor(Geo.wrap180(lon) / 10) + "," + Math.floor(lat / 10)] || { c: [], s: [] };
}

function countryAt(lat, lon) {
    lon = Geo.wrap180(lon);
    var g = cell(lat, lon);
    for (var i = 0; i < g.c.length; i++) {
        var c = countries[g.c[i]];
        if (inBox(c.box, lon, lat) && inRings(c.r, lon, lat))
            return c;
    }
    return null;
}

function seaAt(lat, lon) {
    lon = Geo.wrap180(lon);
    var g = cell(lat, lon);
    for (var i = 0; i < g.s.length; i++) {
        var s = seas[g.s[i]];
        if (inBox(s.box, lon, lat) && inRings(s.r, lon, lat))
            return s;
    }
    return null;
}

// {land, name, iso}: the country below, else the named sea, else an
// unnamed sea (waters the marine polygons leave out, such as some gulfs).
function below(lat, lon) {
    var c = countryAt(lat, lon);
    if (c)
        return { land: true, name: c.n, iso: c.c };
    var s = seaAt(lat, lon);
    // Straits and bay mouths fall between the simplified sea polygons: the
    // named sea within about 50 then 100 km stands in.
    for (var r = 0.5; !s && r <= 1; r += 0.5)
        for (var k = 0; k < 8 && !s; k++) {
            var a = k * Math.PI / 4;
            var dlon = r * Math.sin(a) / Math.max(0.2, Math.cos(lat * Geo.D2R));
            s = seaAt(lat + r * Math.cos(a), lon + dlon);
        }
    return { land: false, name: s ? s.n : "Mer (sans nom)", iso: "" };
}

// Cities within `radius` km, largest first, with their distance.
function citiesNear(lat, lon, radius, limit) {
    var out = [];
    for (var i = 0; i < places.length; i++) {
        var p = places[i];
        var plat = p[1] / 100;
        if (roughKm(lat, lon, plat, p[2] / 100) > radius)
            continue;
        var d = Geo.distance(lat, lon, plat, p[2] / 100);
        if (d <= radius) {
            out.push({ name: p[0], lat: plat, lon: p[2] / 100, pop: p[3], iso: p[4], country: names[p[4]] || p[4], distance: d });
            if (out.length >= limit)
                break;
        }
    }
    return out;
}

// Time zone index for a point over land: the nearest town of the country
// below within 600 km (overseas territories have their own towns), else the
// nearest town of any country within 300 km. {tz: -1} over the sea or far
// from any town; method says which case applied.
function zoneAt(lat, lon) {
    var c = countryAt(lat, lon);
    if (!c)
        return { tz: -1, method: "mer" };
    var same = -1, sameD = 600, any = -1, anyD = 300;
    for (var i = 0; i < places.length; i++) {
        var p = places[i];
        if (p[5] < 0)
            continue;
        var plat = p[1] / 100, plon = p[2] / 100;
        var limit = p[4] === c.c ? sameD : anyD;
        if (roughKm(lat, lon, plat, plon) > limit)
            continue;
        var d = Geo.distance(lat, lon, plat, plon);
        if (p[4] === c.c && d < sameD) {
            sameD = d;
            same = p[5];
        } else if (p[4] !== c.c && d < anyD) {
            anyD = d;
            any = p[5];
        }
    }
    if (same >= 0)
        return { tz: same, method: "ville" };
    if (any >= 0)
        return { tz: any, method: "ville" };
    return { tz: -1, method: "loin" };
}

function rule(tz) {
    return tz >= 0 ? tzRules[tz] : null;
}

// ---------------------------------------------------------------------
// Crossings along a route, as distances from the departure. Computed once
// per route; times are derived from the flight profile when shown.

function crossings(route) {
    // At most about 500 point lookups: a long-haul route costs seconds on
    // the tablet's CPU otherwise.
    var step = Math.max(10, route.length / 500);
    var n = Math.max(2, Math.ceil(route.length / step));
    var runs = [];
    var prev = null;
    var samples = [];
    for (var i = 0; i <= n; i++) {
        var d = route.length * i / n;
        var p = Geo.along(route, d);
        var b = below(p.lat, p.lon);
        samples.push({ d: d, lat: p.lat, lon: p.lon });
        var key = (b.land ? "c:" : "s:") + b.name;
        if (prev && prev.key === key) {
            prev.d1 = d;
        } else {
            prev = { key: key, name: b.name, land: b.land, d0: d, d1: d };
            runs.push(prev);
        }
    }
    // Islands, enclaves and coastline jitter shorter than 30 km are folded
    // into what surrounds them.
    var merged = [];
    for (var r = 0; r < runs.length; r++) {
        var run = runs[r];
        var short = run.d1 - run.d0 < 30 && r > 0 && r < runs.length - 1;
        var last = merged[merged.length - 1];
        if (short && last) {
            last.d1 = run.d1;
            continue;
        }
        if (last && last.key === run.key) {
            last.d1 = run.d1;
            continue;
        }
        merged.push({ key: run.key, name: run.name, land: run.land, d0: run.d0, d1: run.d1 });
    }
    var events = [];
    for (var m = 1; m < merged.length; m++) {
        var a = merged[m - 1], z = merged[m];
        var text;
        if (a.land && z.land)
            text = "Frontière " + a.name + " → " + z.name;
        else if (a.land || z.land)
            text = "Côte → " + z.name;
        else
            text = a.name + " → " + z.name;
        events.push({ d: z.d0, text: text, kind: a.land && z.land ? "border" : "coast" });
    }
    for (var s = 1; s < samples.length; s++) {
        var u = samples[s - 1], v = samples[s];
        if ((u.lat < 0) !== (v.lat < 0))
            events.push({ d: v.d, text: "Équateur", kind: "line" });
        var pc = 66.56;
        if ((Math.abs(u.lat) < pc) !== (Math.abs(v.lat) < pc))
            events.push({ d: v.d, text: Math.abs(v.lat) >= pc ? "Entrée dans le cercle polaire" : "Sortie du cercle polaire", kind: "line" });
        if (Math.abs(v.lon - u.lon) > 180)
            events.push({ d: v.d, text: "Antiméridien (180°)", kind: "line" });
    }
    events.sort(function (x, y) { return x.d - y.d; });
    return { runs: merged, events: events };
}
