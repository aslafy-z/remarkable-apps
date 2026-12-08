.pragma library
.import "Geo.js" as Geo

// The bundled SNCF timetable (ui/data, built by scripts/prepare.py): train
// search, running days, journeys with their track, and where the train is
// at an instant. Times in the timetable are minutes in Europe/Paris after
// the running day's local noon minus 12 h (the GTFS convention); instants
// here are UTC milliseconds.

var index = null;        // stations.json, plus trips and services once
                         // trains.json is read (ensureTrains)
var trainsLoaded = false;
var trainsWaiting = null;
var rule = null;         // Europe/Paris offsets
var tzUntil = 0;
var byNumber = {};       // train number -> [trip rows]
var byPattern = null;    // pattern id -> [trip rows], built on first use
var serviceBits = [];    // decoded running-day bitmaps, filled lazily
var cache = { patterns: {}, calls: {}, paths: {} };
var pending = {};        // "kind/n" -> callbacks waiting for that chunk
var base = "";

function fetchJson(url, done) {
    var xhr = new XMLHttpRequest();
    xhr.onreadystatechange = function () {
        if (xhr.readyState !== XMLHttpRequest.DONE)
            return;
        var value = null;
        try {
            value = JSON.parse(xhr.responseText);
        } catch (e) {
            console.warn("voie: cannot read " + url + ": " + e);
        }
        done(value);
    };
    xhr.open("GET", url);
    xhr.send();
}

function loadIndex(json) {
    index = json;
    trainsLoaded = false;
    trainsWaiting = null;
    byNumber = {};
    byPattern = null;
    serviceBits = [];
    cities = null;
}

function loadTrains(json) {
    index.trips = json.trips;
    index.services = json.services;
    byNumber = {};
    for (var i = 0; i < index.trips.length; i++) {
        var t = index.trips[i];
        (byNumber[t[0]] = byNumber[t[0]] || []).push(i);
    }
    trainsLoaded = true;
}

// The trains and their running days (1.9 MB), read the first time a
// search needs them; showing a saved journey does not.
function ensureTrains(done) {
    if (trainsLoaded) {
        done();
        return;
    }
    if (trainsWaiting) {
        trainsWaiting.push(done);
        return;
    }
    trainsWaiting = [done];
    var t0 = Date.now();
    fetchJson(base + "trains.json", function (json) {
        if (json)
            loadTrains(json);
        console.log("voie: trains loaded in " + (Date.now() - t0) + " ms");
        var waiting = trainsWaiting;
        trainsWaiting = null;
        waiting.forEach(function (cb) { cb(); });
    });
}

function loadTz(json) {
    rule = json.rules[0];
    tzUntil = json.until || 0;
}

// Loads the stations and the time zone below `dataUrl` (ending with "/").
function load(dataUrl, done) {
    base = dataUrl;
    cache = { patterns: {}, calls: {}, paths: {} };
    var t0 = Date.now();
    fetchJson(base + "tz.json", function (tz) {
        if (tz)
            loadTz(tz);
        fetchJson(base + "stations.json", function (idx) {
            if (idx)
                loadIndex(idx);
            console.log("voie: stations loaded in " + (Date.now() - t0) + " ms");
            done(tz !== null && idx !== null);
        });
    });
}

function ready() {
    return index !== null && rule !== null;
}

// Chunk `n` of a kind ("patterns", "calls", "paths"), loaded once.
function chunk(kind, n, done) {
    if (cache[kind][n]) {
        done(cache[kind][n]);
        return;
    }
    var key = kind + "/" + n;
    if (pending[key]) {
        pending[key].push(done);
        return;
    }
    pending[key] = [done];
    fetchJson(base + kind + "/" + Geo.pad2(n) + ".json", function (value) {
        cache[kind][n] = value || {};
        var waiting = pending[key];
        delete pending[key];
        waiting.forEach(function (cb) { cb(cache[kind][n]); });
    });
}

// Several chunks, then done(list of chunks in the same order).
function chunks(kind, list, done) {
    var out = new Array(list.length), left = list.length;
    if (left === 0) {
        done(out);
        return;
    }
    list.forEach(function (n, i) {
        chunk(kind, n, function (value) {
            out[i] = value;
            if (--left === 0)
                done(out);
        });
    });
}

function pathChunk(a, b) {
    return (a * 31 + b) % index.chunks.paths;
}

// ---------------------------------------------------------------------
// Dates and running days. A date is "YYYY-MM-DD".

function dayNumber(date) {
    var f = index.first;
    var first = Date.UTC(parseInt(f.slice(0, 4)), parseInt(f.slice(4, 6)) - 1, parseInt(f.slice(6, 8)));
    var p = date.split("-");
    return Math.round((Date.UTC(parseInt(p[0]), parseInt(p[1]) - 1, parseInt(p[2])) - first) / 86400000);
}

var B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

// Base64 to a byte array. Qt.atob's string form differs between Qt 6.8 on
// the tablet and later versions, so it is not used.
function decode64(text) {
    var out = [], acc = 0, n = 0;
    for (var i = 0; i < text.length; i++) {
        var v = B64.indexOf(text[i]);
        if (v < 0)
            continue;
        acc = (acc << 6) | v;
        n += 6;
        if (n >= 8) {
            n -= 8;
            out.push((acc >> n) & 0xff);
        }
    }
    return out;
}

function bits(service) {
    if (!serviceBits[service])
        serviceBits[service] = decode64(index.services[service]);
    return serviceBits[service];
}

function runsOn(tripRow, date) {
    var d = dayNumber(date);
    if (d < 0 || d >= index.days)
        return false;
    var b = bits(index.trips[tripRow][4]);
    return ((b[d >> 3] || 0) >> (d & 7) & 1) === 1;
}

// Whether a date is inside the timetable.
function covers(date) {
    var d = dayNumber(date);
    return d >= 0 && d < index.days;
}

// UTC instant of a timetable minute on a running day.
function instant(date, minute) {
    var p = date.split("-");
    var noon = Geo.localToUtc(rule, parseInt(p[0]), parseInt(p[1]), parseInt(p[2]), 12, 0);
    return noon - 12 * 3600000 + minute * 60000;
}

// Date at Paris of an instant, "YYYY-MM-DD".
function parisDate(ms) {
    return new Date(Geo.wallOf(rule, ms)).toISOString().slice(0, 10);
}

function addDays(date, n) {
    var p = date.split("-");
    return new Date(Date.UTC(parseInt(p[0]), parseInt(p[1]) - 1, parseInt(p[2]) + n)).toISOString().slice(0, 10);
}

function parisTime(ms) {
    return Geo.hhmm(Geo.wallOf(rule, ms));
}

// ---------------------------------------------------------------------
// Stations

function station(i) {
    var s = index.stations[i];
    return { id: i, name: s[0], lat: s[1] / 1e5, lon: s[2] / 1e5 };
}

var FOLD = {
    "à": "a", "â": "a", "ä": "a", "ç": "c", "é": "e", "è": "e", "ê": "e", "ë": "e", "î": "i", "ï": "i",
    "ô": "o", "ö": "o", "ù": "u", "û": "u", "ü": "u", "ÿ": "y", "œ": "oe", "æ": "ae", "ß": "ss"
};

function fold(text) {
    var out = "";
    text = text.toLowerCase();
    for (var i = 0; i < text.length; i++)
        out += FOLD[text[i]] !== undefined ? FOLD[text[i]] : text[i];
    return out;
}

// First word of a station name when it names a city with several
// stations ("Paris" for "Paris Gare de Lyon", "Paris Est"...).
var SKIP = { "saint": 1, "st": 1, "sainte": 1, "la": 1, "le": 1, "les": 1, "gare": 1, "aeroport": 1 };
var cities = null;

// Stations sharing a first word and lying within 15 km of the member with
// the most such neighbours: "Aix" would otherwise join Aix-en-Provence and
// Aix-les-Bains. Coach stations are left out.
function cityGroups() {
    if (!cities) {
        var groups = {};
        index.stations.forEach(function (s, i) {
            var word = s[3].split(/[ \-(]/)[0];
            if (word.length >= 3 && !SKIP[word] && !/routi[eè]re/.test(s[3]))
                (groups[word] = groups[word] || []).push(i);
        });
        cities = {};
        var near = function (a, b) {
            var sa = index.stations[a], sb = index.stations[b];
            return Geo.distance(sa[1] / 1e5, sa[2] / 1e5, sb[1] / 1e5, sb[2] / 1e5) <= 15;
        };
        Object.keys(groups).forEach(function (w) {
            var g = groups[w];
            if (g.length < 2)
                return;
            var best = [];
            g.forEach(function (a) {
                var around = g.filter(function (b) { return near(a, b); });
                if (around.length > best.length)
                    best = around;
            });
            if (best.length >= 2)
                cities[w] = best;
        });
    }
    return cities;
}

// Stations whose name has a word starting with the text, names starting
// with it first. A city with several stations comes first as one entry
// {name: "Paris (toutes gares)", ids: [...]}.
function searchStations(text, limit) {
    var q = fold(text.trim());
    if (q === "")
        return [];
    var out = [];
    var groups = cityGroups();
    Object.keys(groups).forEach(function (w) {
        if (w.indexOf(q) === 0 && q.length >= 3) {
            var first = index.stations[groups[w][0]][0];
            out.push({ id: -1, ids: groups[w], name: first.split(/[ \-(]/)[0] + " (toutes gares)", city: true });
        }
    });
    var first = [], other = [];
    for (var i = 0; i < index.stations.length; i++) {
        var key = index.stations[i][3];
        if (key.indexOf(q) === 0)
            first.push(i);
        else if (key.indexOf(" " + q) >= 0 || key.indexOf("-" + q) >= 0 || key.indexOf("(" + q) >= 0)
            other.push(i);
    }
    return out.concat(first.concat(other).map(function (i) {
        var s = station(i);
        s.ids = [i];
        return s;
    })).slice(0, limit);
}

// ---------------------------------------------------------------------
// Trains

function tripInfo(row) {
    var t = index.trips[row];
    return { row: row, num: t[0], type: index.types[t[1]], pattern: t[2], start: t[3], service: t[4] };
}

function patternChunk(p) {
    return p % index.chunks.patterns;
}

function withPatterns(rows, done) {
    var needed = {};
    rows.forEach(function (r) { needed[patternChunk(index.trips[r][2])] = true; });
    var list = Object.keys(needed).map(Number);
    chunks("patterns", list, function () { done(); });
}

function pattern(p) {
    return cache.patterns[patternChunk(p)][String(p)];
}

// Boarding and alighting allowed at a stop of a pattern.
function canBoard(flags, pos) {
    return (parseInt(flags[pos]) & 1) === 0;
}

function canAlight(flags, pos) {
    return (parseInt(flags[pos]) & 2) === 0;
}

// Trains with this number that run on the Paris date `date`: those that
// leave their origin that day, and night trains that left the day before
// and still run after midnight. Each with its running day (`day`), first
// and last stations and times. A number the feed does not know that day
// is tried with its parity companion ("numéro voisin": some trains change
// number on the way). done([{row, num, type, day, from, to, dep, arr, neighbour}]).
function findByNumber(num, date, done) {
    ensureTrains(function () { findByNumberNow(num, date, done); });
}

function findByNumberNow(num, date, done) {
    num = String(num).trim();
    var found = candidates(num, date);
    var neighbour = false;
    if (found.length === 0 && /^[0-9]+$/.test(num)) {
        var n = parseInt(num, 10);
        // A train that changes number on the way pairs an even and an odd
        // number (6106/6107).
        found = candidates(String(n ^ 1), date);
        neighbour = found.length > 0;
    }
    withPatterns(found.map(function (c) { return c.row; }), function () {
        var seen = {};
        var out = [];
        found.forEach(function (c) {
            var t = tripInfo(c.row), p = pattern(t.pattern), seq = p[0], times = p[1];
            var dep = instant(c.day, t.start + times[1]), arr = instant(c.day, t.start + times[times.length - 2]);
            c.pattern = t.pattern;
            c.start = t.start;
            if (c.day !== date && parisDate(arr) !== date)
                return;
            var key = t.num + "|" + t.pattern + "|" + t.start + "|" + c.day;
            if (seen[key])
                return;
            seen[key] = true;
            out.push({
                row: c.row, num: t.num, type: t.type, pattern: t.pattern, start: t.start, day: c.day,
                from: station(seq[0]).name, to: station(seq[seq.length - 1]).name,
                fromId: seq[0], toId: seq[seq.length - 1], fromPos: firstBoarding(p), toPos: lastAlighting(p),
                dep: dep, arr: arr, neighbour: neighbour
            });
        });
        done(out.sort(function (a, b) { return a.dep - b.dep; }));
    });
}

function candidates(num, date) {
    var rows = byNumber[num] || [];
    var out = [];
    [date, addDays(date, -1)].forEach(function (day) {
        rows.forEach(function (r) {
            if (runsOn(r, day))
                out.push({ row: r, day: day });
        });
    });
    return out;
}

function firstBoarding(p) {
    for (var i = 0; i < p[0].length - 1; i++)
        if (canBoard(p[2], i))
            return i;
    return 0;
}

function lastAlighting(p) {
    for (var i = p[0].length - 1; i > 0; i--)
        if (canAlight(p[2], i))
            return i;
    return p[0].length - 1;
}

function patternsIndex() {
    if (!byPattern) {
        byPattern = {};
        for (var i = 0; i < index.trips.length; i++) {
            var p = index.trips[i][2];
            (byPattern[p] = byPattern[p] || []).push(i);
        }
    }
    return byPattern;
}

// Trains where one can board at a station of `as` and later alight at one
// of `bs` (station id lists: a city stands for all its stations), leaving
// the boarding station on the Paris date `date` (night trains that left
// their origin the day before included).
// done([{row, num, type, day, from, to, fromPos, toPos, dep, arr}]).
function findBetween(as, bs, date, done) {
    ensureTrains(function () { findBetweenNow(as, bs, date, done); });
}

function findBetweenNow(as, bs, date, done) {
    var need = {};
    as.concat(bs).forEach(function (s) { need[s % index.chunks.calls] = true; });
    chunks("calls", Object.keys(need).map(Number), function () {
        var callsOf = function (s) { return cache.calls[s % index.chunks.calls][String(s)] || []; };
        var atB = {};
        bs.forEach(function (b) {
            callsOf(b).forEach(function (c) {
                if ((c[4] & 2) === 0)
                    (atB[c[0]] = atB[c[0]] || []).push({ station: b, call: c });
            });
        });
        var pats = patternsIndex();
        var out = [], seen = {};
        as.forEach(function (a) {
            callsOf(a).forEach(function (c) {
                if ((c[4] & 1) !== 0)
                    return;
                (atB[c[0]] || []).forEach(function (d) {
                    if (d.call[1] <= c[1])
                        return;
                    (pats[c[0]] || []).forEach(function (r) {
                        [date, addDays(date, -1)].forEach(function (day) {
                            if (!runsOn(r, day))
                                return;
                            var t = tripInfo(r);
                            var dep = instant(day, t.start + c[3]);
                            if (parisDate(dep) !== date)
                                return;
                            // One row per train: board at the last station
                            // of the departure city, alight at the first of
                            // the arrival city.
                            var key = r + "|" + day;
                            var old = seen[key];
                            if (old && old.fromPos >= c[1] && old.toPos <= d.call[1])
                                return;
                            var item = old || { row: r, num: t.num, type: t.type, pattern: t.pattern, start: t.start, day: day };
                            if (!old || c[1] > old.fromPos) {
                                item.from = station(a).name;
                                item.fromId = a;
                                item.fromPos = c[1];
                                item.dep = dep;
                            }
                            if (!old || d.call[1] < old.toPos) {
                                item.to = station(d.station).name;
                                item.toId = d.station;
                                item.toPos = d.call[1];
                                item.arr = instant(day, t.start + d.call[2]);
                            }
                            if (!old) {
                                seen[key] = item;
                                out.push(item);
                            }
                        });
                    });
                });
            });
        });
        out.sort(function (x, y) { return x.dep - y.dep; });
        // A city search reads many station chunks: let them go.
        cache.calls = {};
        done(out);
    });
}

// ---------------------------------------------------------------------
// Journeys

function decodePath(enc) {
    var pts = [], x = 0, y = 0;
    for (var i = 0; i < enc.length; i += 2) {
        x += enc[i];
        y += enc[i + 1];
        pts.push({ lat: y / 1e4, lon: x / 1e4 });
    }
    return pts;
}

// Top speed the rolling stock reaches, km/h, whatever the line allows.
var CAPS = {
    "TGV INOUI": 320, "OUIGO": 320, "ICE": 320, "TGV Lyria": 320, "Intercités": 200,
    "Intercités de nuit": 160, "TER": 160, "Tram-train": 100, "Navette": 100, "Train": 160
};

// Everything about a journey that does not depend on the clock: the whole
// train with its stops (instants, km along the track, flags) and the track
// as a polyline with cumulative km, plus per leg the speed runs that time
// the train along it.
// j = {row, day, fromPos, toPos} (day: running day of the train);
// done(journey or null).
// j = {row, day, fromPos, toPos} and, when known, {num, type, pattern,
// start}: with those the trains file is not needed.
function journey(j, done) {
    if (!index) {
        done(null);
        return;
    }
    if (j.pattern === undefined) {
        ensureTrains(function () {
            if (j.row < 0 || j.row >= index.trips.length) {
                done(null);
                return;
            }
            var t = tripInfo(j.row);
            journey({ row: j.row, day: j.day, fromPos: j.fromPos, toPos: j.toPos, num: t.num, type: t.type, pattern: t.pattern, start: t.start }, done);
        });
        return;
    }
    var t = { num: j.num, type: j.type, pattern: j.pattern, start: j.start };
    var cap = CAPS[t.type] || 160;
    chunk("patterns", patternChunk(t.pattern), function () {
        var p = pattern(t.pattern), seq = p[0], times = p[1], flags = p[2];
        var need = {};
        for (var i = 0; i + 1 < seq.length; i++)
            need[pathChunk(seq[i], seq[i + 1])] = true;
        chunks("paths", Object.keys(need).map(Number), function () {
            var track = [], cum = [], km = 0, stops = [], legs = [];
            var push = function (pt) {
                if (track.length)
                    km += Geo.distance(track[track.length - 1].lat, track[track.length - 1].lon, pt.lat, pt.lon);
                track.push({ lat: pt.lat, lon: pt.lon });
                cum.push(km);
            };
            for (var s = 0; s < seq.length; s++) {
                var st = station(seq[s]);
                st.arr = instant(j.day, t.start + times[2 * s]);
                st.dep = instant(j.day, t.start + times[2 * s + 1]);
                st.pos = s;
                st.flag = parseInt(flags[s]);
                st.km = km;
                stops.push(st);
                if (track.length === 0)
                    push(st);
                if (s + 1 < seq.length) {
                    var entry = cache.paths[pathChunk(seq[s], seq[s + 1])][seq[s] + "-" + seq[s + 1]];
                    var next = station(seq[s + 1]);
                    var pts = entry ? decodePath(entry[0]) : [st, next];
                    var k0 = km;
                    for (var k = 1; k < pts.length; k++)
                        push(pts[k]);
                    legs.push(makeLeg(k0, km, entry ? entry[1] : null, cap));
                }
            }
            done({
                row: j.row, num: t.num, type: t.type, pattern: t.pattern, start: t.start, day: j.day, stops: stops, track: track, cum: cum,
                legs: legs, length: km, fromPos: j.fromPos, toPos: j.toPos
            });
        });
    });
}

// A leg between two stops: its km range, and the time it takes the train
// to cover each km at the line's speed limit (capped by the train's top
// speed). Without speed runs (straight line, doubtful route) the leg is
// "approx" and timed at an even speed.
function makeLeg(k0, k1, runs, cap) {
    var len = k1 - k0, parts = [];
    if (runs && runs.length) {
        var total = 0;
        for (var i = 0; i < runs.length; i += 2)
            total += runs[i] / 10;
        for (var j = 0; j < runs.length; j += 2) {
            var v = Math.min(cap, runs[j + 1] > 0 ? runs[j + 1] : 60);
            parts.push({ km: total > 0 ? runs[j] / 10 * len / total : 0, v: v });
        }
    } else {
        parts.push({ km: len, v: 100 });
    }
    var hours = 0;
    parts.forEach(function (q) { hours += q.km / q.v; });
    return { k0: k0, k1: k1, parts: parts, hours: hours, cap: cap, approx: !(runs && runs.length) };
}

// Km into a leg after a fraction u of its nominal time, and the speed
// limit there.
function legAt(leg, u) {
    var target = leg.hours * u, h = 0, km = leg.k0;
    for (var i = 0; i < leg.parts.length; i++) {
        var q = leg.parts[i], dh = q.km / q.v;
        if (h + dh >= target || i === leg.parts.length - 1) {
            var f = dh > 0 ? Math.min(1, (target - h) / dh) : 1;
            return { km: km + q.km * f, v: q.v };
        }
        h += dh;
        km += q.km;
    }
    return { km: leg.k1, v: 0 };
}

// Point and course at km along the track.
function along(jn, km) {
    var cum = jn.cum, track = jn.track;
    if (track.length === 1)
        return { lat: track[0].lat, lon: track[0].lon, course: 0 };
    km = Math.max(0, Math.min(jn.length, km));
    var lo = 0, hi = cum.length - 1;
    while (hi - lo > 1) {
        var mid = (lo + hi) >> 1;
        if (cum[mid] <= km)
            lo = mid;
        else
            hi = mid;
    }
    var a = track[lo], b = track[hi];
    var f = cum[hi] > cum[lo] ? (km - cum[lo]) / (cum[hi] - cum[lo]) : 0;
    return { lat: a.lat + (b.lat - a.lat) * f, lon: a.lon + (b.lon - a.lon) * f, course: Geo.bearing(a.lat, a.lon, b.lat, b.lon) };
}

// Fraction of a run covered after a fraction u of its time, with constant
// acceleration over the first and last `ramp` of the time and constant
// speed between: speed and position stay continuous.
function runFraction(u, ramp) {
    if (u <= 0)
        return 0;
    if (u >= 1)
        return 1;
    var r = ramp, vmax = 1 / (1 - r);
    if (u < r)
        return vmax * u * u / (2 * r);
    if (u <= 1 - r)
        return vmax * (r / 2 + (u - r));
    var w = 1 - u;
    return 1 - vmax * w * w / (2 * r);
}

// Share of a run's time spent accelerating, and the same for braking. The
// speed limits already slow the train near most stations, so the ramp is
// short.
function rampFor(minutes) {
    return Math.min(0.3, 1.5 / Math.max(minutes, 1));
}

// Shortest stop a late train makes, minutes: it leaves at the scheduled
// time or this long after it arrived, whichever is later.
var MIN_DWELL = 2;

// Expected times given a calibration {delay, at, leaving}:
// - at -1: the train runs `delay` minutes late all along (typed delay);
// - at a stop: it arrived there (or, with `leaving`, left there) `delay`
//   minutes late. Earlier stops are shifted by the same delay; later, a
//   late train catches up only at stops, by shortening its dwell to
//   MIN_DWELL. [{arr, dep}] per stop.
function expected(jn, calib) {
    var d0 = (calib && calib.delay) || 0, at = calib && calib.at >= 0 ? calib.at : -1;
    var d = d0;
    return jn.stops.map(function (s, i) {
        if (at < 0 || i < at)
            return { arr: s.arr + d0 * 60000, dep: s.dep + d0 * 60000 };
        var arr = s.arr + d * 60000, dep;
        if (i === 0 || (i === at && calib.leaving))
            dep = s.dep + d * 60000;
        else
            dep = Math.max(s.dep, arr + Math.min(MIN_DWELL * 60000, s.dep - s.arr));
        d = (dep - s.dep) / 60000;
        return { arr: arr, dep: dep };
    });
}

// Where the model puts the train at `now`.
// {km, speed (km/h), atStop, prev, next, moving, before, after, approx, lat, lon, course, times}
function state(jn, now, calib) {
    var times = expected(jn, calib);
    var stops = jn.stops, n = stops.length;
    var res = { km: 0, speed: 0, atStop: -1, prev: 0, next: 0, moving: false, approx: false, times: times };
    if (now < times[0].dep) {
        res.atStop = 0;
        res.next = 1;
        res.before = true;
    } else if (now >= times[n - 1].arr) {
        res.atStop = n - 1;
        res.prev = n - 1;
        res.next = n - 1;
        res.km = jn.length;
        res.after = true;
    } else {
        for (var i = 0; i < n; i++) {
            if (now >= times[i].arr && now < times[i].dep) {
                res.atStop = i;
                res.prev = i;
                res.next = Math.min(n - 1, i + 1);
                res.km = stops[i].km;
                break;
            }
            if (i + 1 < n && now >= times[i].dep && now < times[i + 1].arr) {
                var leg = jn.legs[i];
                var mins = (times[i + 1].arr - times[i].dep) / 60000;
                var u = (now - times[i].dep) / (times[i + 1].arr - times[i].dep);
                var r = rampFor(mins);
                var at = legAt(leg, runFraction(u, r));
                res.prev = i;
                res.next = i + 1;
                res.km = at.km;
                // The line's limit, scaled so that the leg fits the schedule,
                // times the ramp's share of full speed.
                var vmax = 1 / (1 - r), ramp = u < r ? vmax * u / r : u > 1 - r ? vmax * (1 - u) / r : vmax;
                res.speed = mins > 0 ? Math.min(leg.cap, at.v * leg.hours / (mins / 60) * ramp) : 0;
                res.moving = true;
                res.approx = leg.approx;
                break;
            }
        }
    }
    var p = along(jn, res.km);
    res.lat = p.lat;
    res.lon = p.lon;
    res.course = p.course;
    return res;
}

// Calibration "the train is arriving at stop `pos` now" (the origin: it
// leaves now).
function arrivedAt(jn, pos, now) {
    var s = jn.stops[pos];
    return { delay: Math.round((now - (pos === 0 ? s.dep : s.arr)) / 60000), at: pos };
}

// Calibration "the train leaves stop `pos` now": never early.
function leftAt(jn, pos, now) {
    return { delay: Math.max(0, Math.round((now - jn.stops[pos].dep) / 60000)), at: pos, leaving: true };
}
