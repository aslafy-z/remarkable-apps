.pragma library
.import "Geo.js" as Geo
.import "World.js" as World

// A saved flight is a plain object, stored as JSON:
//   id      unique string
//   num     flight number label, may be empty
//   dep     departure airport ICAO code
//   arr     arrival airport ICAO code
//   via     list of ICAO codes the route passes through, may be empty
//   date    departure date at the departure airport, "YYYY-MM-DD"
//   time    off-block time at the departure airport, "HHMM"
//   mode    "block" (block time given) or "arrival" (arrival time given)
//   block   block time in minutes (mode "block")
//   arrTime in-block time at the arrival airport, "HHMM" (mode "arrival")
//   shift   minutes added to the planned takeoff by a recalibration
//   calib   what the last recalibration was, shown to the user
//   calD    distance along the route at the last recalibration, km

// Today's date in the tablet's own time zone. Only a default for a new
// flight: every computation uses the airports' zones.
function today(ms) {
    var d = new Date(ms);
    return d.getFullYear() + "-" + Geo.pad2(d.getMonth() + 1) + "-" + Geo.pad2(d.getDate());
}

// Date at an instant in a time zone, "YYYY-MM-DD".
function localDate(rule, ms) {
    return new Date(Geo.wallOf(rule, ms)).toISOString().slice(0, 10);
}

function blank() {
    var now = new Date();
    return {
        id: "f" + now.getTime(), num: "", dep: "", arr: "", via: [],
        date: today(now.getTime()), time: "", mode: "block", block: 0, arrTime: "",
        shift: 0, calib: "", calD: 0
    };
}

function clone(f) {
    return JSON.parse(JSON.stringify(f));
}

function parseTime(text) {
    if (!text || text.length !== 4)
        return null;
    var h = parseInt(text.slice(0, 2), 10), m = parseInt(text.slice(2), 10);
    if (isNaN(h) || isNaN(m) || h > 23 || m > 59)
        return null;
    return { h: h, m: m };
}

function parseDate(text) {
    var p = (text || "").split("-");
    return { y: parseInt(p[0], 10), m: parseInt(p[1], 10), d: parseInt(p[2], 10) };
}

function addDays(text, n) {
    var p = parseDate(text);
    return new Date(Date.UTC(p.y, p.m - 1, p.d + n)).toISOString().slice(0, 10);
}

function timeLabel(text) {
    var t = parseTime(text);
    return t ? Geo.pad2(t.h) + ":" + Geo.pad2(t.m) : "--:--";
}

// Departure instant (UTC) of a flight, or null while incomplete.
function departureUtc(f, depAirport) {
    var t = parseTime(f.time);
    if (!t || !depAirport)
        return null;
    var d = parseDate(f.date);
    return Geo.localToUtc(World.rule(depAirport.tz), d.y, d.m, d.d, t.h, t.m);
}

// Block time in minutes: given, or from the arrival time, taken as the
// first one after the departure (overnight and date-line flights land
// "J+1" or "J+2").
function blockMinutes(f, depUtc, arrAirport) {
    if (f.mode !== "arrival")
        return f.block > 0 ? f.block : null;
    var t = parseTime(f.arrTime);
    if (!t || depUtc === null || !arrAirport)
        return null;
    var d = parseDate(f.date);
    var rule = World.rule(arrAirport.tz);
    for (var k = -1; k <= 3; k++) {
        var utc = Geo.localToUtc(rule, d.y, d.m, d.d + k, t.h, t.m);
        if (utc > depUtc + 20 * 60000)
            return Math.round((utc - depUtc) / 60000);
    }
    return null;
}

// Longest block time accepted: beyond it a typed arrival time is surely a
// mistake (an arrival "J+1" ten minutes after the departure time).
var MAX_BLOCK = 20 * 60;

// Crossings depend on the route only; keyed by its airports so that a
// recalibration or an edit of the times does not recompute them.
var crossingsCache = {};

// Everything that does not change with the clock. Null while the flight
// is incomplete or implausible.
function resolve(f) {
    if (!f)
        return null;
    var dep = World.airport(f.dep), arr = World.airport(f.arr);
    if (!dep || !arr)
        return null;
    var via = [];
    for (var i = 0; i < (f.via || []).length; i++) {
        var v = World.airport(f.via[i]);
        if (v)
            via.push(v);
    }
    // A time zone is needed to read the typed local times.
    if (dep.tz < 0 || arr.tz < 0)
        return null;
    var depUtc = departureUtc(f, dep);
    if (depUtc === null)
        return null;
    var block = blockMinutes(f, depUtc, arr);
    if (!block || block > MAX_BLOCK)
        return null;
    var route = Geo.makeRoute([dep].concat(via, [arr]));
    var p = Geo.profile(route.length, block);
    var takeoff = depUtc + (p.taxiOut + (f.shift || 0)) * 60000;
    var landing = takeoff + p.air * 60000;
    var inBlock = landing + p.taxiIn * 60000;
    var depRule = World.rule(dep.tz), arrRule = World.rule(arr.tz);
    var depDay = Math.floor(Geo.wallOf(depRule, depUtc) / 86400000);
    var arrDay = Math.floor(Geo.wallOf(arrRule, inBlock) / 86400000);
    return {
        flight: f, dep: dep, arr: arr, via: via, route: route, profile: p,
        depUtc: depUtc, takeoff: takeoff, landing: landing, inBlock: inBlock,
        plannedInBlock: depUtc + block * 60000,
        tod: takeoff + (p.air - p.descent) * 60000,
        depRule: depRule, arrRule: arrRule, dayShift: arrDay - depDay,
        crossings: null
    };
}

function crossingsOf(r) {
    if (!r.crossings) {
        var key = [r.dep.icao].concat(r.via.map(function (a) { return a.icao; }), [r.arr.icao]).join("|");
        if (!crossingsCache[key])
            crossingsCache[key] = World.crossings(r.route);
        r.crossings = crossingsCache[key];
    }
    return r.crossings;
}

// Where the model puts the aircraft at `now`.
function state(r, now) {
    var p = r.profile;
    var m = (now - r.takeoff) / 60000;
    var d = Geo.flownAt(p, m);
    var pos = Geo.along(r.route, d);
    var f = r.flight;
    var spread = f.calib ? Math.max(30, 0.04 * Math.abs(d - (f.calD || 0))) : Math.max(50, 0.05 * d);
    return {
        minute: m, flown: d, remaining: r.route.length - d, lat: pos.lat, lon: pos.lon, course: pos.course,
        speed: Geo.speedAt(p, m) * 60, phase: Geo.phaseAt(p, m),
        progress: r.route.length > 0 ? d / r.route.length : 0,
        toGo: (r.inBlock - now) / 60000, sinceOffBlock: (now - r.depUtc) / 60000,
        spread: Math.min(spread, d, r.route.length - d + 50)
    };
}

// Arrival of the model at distance d, as an instant.
function timeAtDistance(r, d) {
    return r.takeoff + Geo.minuteAt(r.profile, d) * 60000;
}

// Recalibrations move the whole airborne profile in time.

function withTakeoff(f, r, utc) {
    var g = clone(f);
    g.shift = (f.shift || 0) + Math.round((utc - r.takeoff) / 60000);
    g.calib = "décollage " + Geo.hhmm(Geo.wallOf(r.depRule, utc)) + " (heure de " + r.dep.city + ")";
    g.calD = 0;
    return g;
}

function withPositionAt(f, r, d, label, now) {
    var g = clone(f);
    var takeoff = now - Geo.minuteAt(r.profile, d) * 60000;
    // Not rounded: a minute is 15 km at cruise speed.
    g.shift = (f.shift || 0) + (takeoff - r.takeoff) / 60000;
    g.calib = label + " à " + Geo.hhmm(now) + " UTC";
    g.calD = d;
    return g;
}

function withoutCalibration(f) {
    var g = clone(f);
    g.shift = 0;
    g.calib = "";
    g.calD = 0;
    return g;
}

function returnOf(f, r) {
    var g = blank();
    g.dep = f.arr;
    g.arr = f.dep;
    g.via = (f.via || []).slice().reverse();
    g.block = r ? Math.round((r.plannedInBlock - r.depUtc) / 60000) : f.block;
    g.date = f.date;
    g.mode = "block";
    return g;
}

function title(f) {
    var codes = function (icao) {
        var a = World.airport(icao);
        return a ? (a.iata || a.icao) : "…";
    };
    return (f.num ? f.num + "  " : "") + codes(f.dep) + " → " + codes(f.arr);
}

// One line describing the schedule, for lists and the editor.
function summary(f) {
    var r = resolve(f);
    if (!r)
        return "incomplet";
    var depWall = Geo.wallOf(r.depRule, r.depUtc);
    var arrWall = Geo.wallOf(r.arrRule, r.plannedInBlock);
    var shift = Math.floor(arrWall / 86400000) - Math.floor(depWall / 86400000);
    var s = Geo.dayLabel(depWall) + " · " + Geo.hhmm(depWall) + " → " + Geo.hhmm(arrWall) + (shift ? " J" + (shift > 0 ? "+" : "−") + Math.abs(shift) : "") + " · " + Geo.duration((r.plannedInBlock - r.depUtc) / 60000);
    if (r.via.length)
        s += " · via " + r.via.map(function (a) { return a.iata || a.icao; }).join(", ");
    return s;
}

// Active flight to open on launch: the one in the air, or about to leave
// within 3 h, or landed less than 2 h ago.
function current(flights, now) {
    for (var i = 0; i < flights.length; i++) {
        var r = resolve(flights[i]);
        if (r && now >= r.depUtc - 3 * 3600000 && now <= r.inBlock + 2 * 3600000)
            return flights[i].id;
    }
    return "";
}
