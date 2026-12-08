.pragma library
.import "Geo.js" as Geo
.import "Timetable.js" as TT
.import "Area.js" as Area

// The texts the views show, from a journey (Timetable.journey), the saved
// record ({fromPos, toPos, calib, seat, backwards}) and the clock.

function hm(ms) {
    return TT.parisTime(ms);
}

// "dans 23 min", "dans 2 h 08", "maintenant".
function inTime(min) {
    if (min < 1)
        return "maintenant";
    if (Math.round(min) < 60)
        return "dans " + Math.round(min) + " min";
    return "dans " + Geo.duration(min);
}

function delayText(min) {
    if (min === 0)
        return "à l'heure";
    return (min > 0 ? "+" : "−") + Math.abs(min) + " min";
}

// Stops a passenger sees (technical stops are passed through).
function isStop(s) {
    return s.flag !== 3;
}

function nextStopAfter(jn, i) {
    for (var k = i + 1; k < jn.stops.length; k++)
        if (isStop(jn.stops[k]))
            return k;
    return -1;
}

// Side of a point for a passenger facing `forward` or backwards.
function sideOf(st, lat, lon, backwards) {
    var rel = Geo.wrap180(Geo.bearing(st.lat, st.lon, lat, lon) - st.course);
    var right = rel > 0;
    if (backwards)
        right = !right;
    var where = Math.abs(rel) < 35 ? (backwards ? ", derrière" : ", devant") : Math.abs(rel) > 145 ? (backwards ? ", devant" : ", derrière") : "";
    return (right ? "à droite" : "à gauche") + where;
}

// Stops where the train turns back (the track leaves opposite to how it
// came in): sides swap for every passenger.
function reversals(jn) {
    var out = [];
    for (var i = 1; i + 1 < jn.stops.length; i++) {
        var s = jn.stops[i];
        var a = TT.along(jn, s.km - 0.5), b = TT.along(jn, s.km + 0.5);
        if (Math.abs(Geo.wrap180(b.course - a.course)) > 120)
            out.push({ km: s.km, text: "Rebroussement à " + s.name + " : les côtés s'inversent", kind: "reverse" });
    }
    return out;
}

// Instant the model puts the train at km (bisection over the run).
function timeAtKm(jn, km, calib) {
    var times = TT.expected(jn, calib);
    var lo = times[0].dep, hi = times[times.length - 1].arr;
    if (km <= 0)
        return lo;
    for (var i = 0; i < 40; i++) {
        var mid = (lo + hi) / 2;
        if (TT.state(jn, mid, calib).km < km)
            lo = mid;
        else
            hi = mid;
    }
    return hi;
}

// Calibration "the train is at km now": the delay against the schedule
// there, kept all along.
function calibAtKm(jn, km, now, label) {
    var t = timeAtKm(jn, km, null);
    return { delay: Math.round((now - t) / 60000), at: -1, label: label + " à " + hm(now) };
}

// Events along the whole train, once per journey: borders, stations
// passed without stopping, reversals.
function events(jn) {
    if (jn.events)
        return jn.events;
    var ev = Area.notable(jn).concat(reversals(jn)).sort(function (a, b) { return a.km - b.km; });
    // Without the map data the borders are missing: do not keep that list.
    if (Area.departments.length > 0)
        jn.events = ev;
    return ev;
}

function compute(jn, rec, now, detail) {
    var calib = rec.calib || null;
    var st = TT.state(jn, now, calib);
    var times = st.times;
    var from = rec.fromPos, to = rec.toPos;
    var stops = jn.stops;
    var dest = stops[to], origin = stops[from];
    var out = { st: st, times: times };
    var delayNow = Math.round((times[st.next].arr - stops[st.next].arr) / 60000);
    if (st.atStop >= 0)
        delayNow = Math.round((times[st.atStop].dep - stops[st.atStop].dep) / 60000);

    out.title = jn.type + " " + jn.num + " · " + origin.name + " → " + dest.name;
    out.status = "estimé · " + hm(now);
    out.delay = delayNow;
    out.calib = calib && calib.label ? delayText(calib.delay) + " · " + calib.label : (calib && calib.delay ? delayText(calib.delay) + " (saisi)" : "horaire");

    var boarded = now >= times[from].dep;
    var arrived = now >= times[to].arr;
    out.boarded = boarded;
    out.arrived = arrived;

    // Line 1: what the passenger waits for.
    if (!boarded) {
        out.mainCaption = "Départ de " + origin.name;
        out.mainValue = (delayNow ? "≈ " : "") + hm(times[from].dep);
        out.mainDetail = inTime((times[from].dep - now) / 60000) + (delayNow ? " · prévu " + hm(origin.dep) : "");
    } else if (!arrived) {
        out.mainCaption = "Arrivée " + dest.name;
        out.mainValue = "≈ " + hm(times[to].arr);
        out.mainDetail = inTime((times[to].arr - now) / 60000) + (times[to].arr !== dest.arr ? " · prévu " + hm(dest.arr) : "");
    } else {
        out.mainCaption = "Arrivé à " + dest.name;
        out.mainValue = hm(times[to].arr);
        out.mainDetail = "il y a " + Geo.duration((now - times[to].arr) / 60000);
    }

    // Line 2: the next stop, or the stop the train stands at.
    if (st.before) {
        out.next = "En gare de " + stops[0].name + " · départ " + hm(times[0].dep);
    } else if (st.after) {
        out.next = "Terminus " + stops[stops.length - 1].name;
    } else if (st.atStop >= 0 && isStop(stops[st.atStop])) {
        out.next = "À l'arrêt : " + stops[st.atStop].name + " · départ ≈ " + hm(times[st.atStop].dep);
    } else {
        var n = isStop(stops[st.next]) ? st.next : nextStopAfter(jn, st.next);
        if (n >= 0)
            out.next = (n === to ? "Prochain arrêt, votre descente : " : "Prochain arrêt : ") + stops[n].name + " · ≈ " + hm(times[n].arr) + " · " + inTime((times[n].arr - now) / 60000);
        else
            out.next = "";
        var then = [];
        for (var k = nextStopAfter(jn, n); k > 0 && k <= Math.max(to, n) && then.length < 2; k = nextStopAfter(jn, k))
            then.push(stops[k].name + " " + hm(times[k].arr));
        out.then = then.length && n !== to ? "puis " + then.join(", ") : "";
    }
    out.then = out.then || "";

    // Inverted banner shortly before the passenger's stop.
    var toGo = (times[to].arr - now) / 60000;
    out.banner = boarded && !arrived && toGo <= 5 ? "Descente " + inTime(toGo) + " : " + dest.name : "";

    // Progress of the passenger's own segment.
    var k0 = origin.km, k1 = dest.km;
    var done = Math.max(0, Math.min(k1 - k0, st.km - k0));
    out.progress = k1 > k0 ? done / (k1 - k0) : 0;
    out.flown = "≈ " + Geo.km(done) + " parcourus";
    out.remaining = "≈ " + Geo.km(k1 - k0 - done) + " restants";
    out.percent = Math.round(out.progress * 100) + " %";
    out.speed = st.moving && !st.approx ? "≈ " + Math.round(st.speed / 10) * 10 + " km/h" : (st.moving ? "≈ ? km/h (tracé approché)" : "à l'arrêt");
    var b = Area.below(st.lat, st.lon);
    out.below = b;
    out.area = Area.label(b) || "—";
    out.clock = hm(now) + " (horloge tablette)";
    out.seat = rec.seat || "—";
    out.approx = st.approx;
    if (!detail)
        return out;

    // "Dessous"
    out.position = Math.abs(st.lat).toFixed(3).replace(".", ",") + "° N · " + Math.abs(st.lon).toFixed(3).replace(".", ",") + "° " + (st.lon >= 0 ? "E" : "O");
    out.facing = rec.backwards ? "dos à la marche" : "dans le sens de la marche";
    var near = Area.near(st.lat, st.lon, 30, 8);
    out.near = near.map(function (p) {
        return {
            name: p.name + (p.station ? " (gare)" : ""), distance: Geo.km(p.distance),
            side: st.approx || p.distance < 1.5 || !st.moving && st.atStop >= 0 ? "" : sideOf(st, p.lat, p.lon, rec.backwards)
        };
    });
    var sun = Geo.sunSide(st.lat, st.lon, st.course, now);
    if (sun && rec.backwards)
        sun = sun === "à droite" ? "à gauche" : sun === "à gauche" ? "à droite" : sun === "devant" ? "derrière" : "devant";
    out.sun = sun ? "soleil " + sun : "soleil couché";
    var ev = events(jn);
    out.timeline = [];
    for (var i = 0; i < ev.length; i++) {
        var e = ev[i];
        if (e.km < k0 - 0.5 || e.km > k1 + 0.5)
            continue;
        var t = timeAtKm(jn, e.km, calib);
        out.timeline.push({
            km: e.km, text: e.text, kind: e.kind, past: e.km <= st.km,
            when: e.km <= st.km ? "il y a " + Geo.duration((now - t) / 60000) : inTime((t - now) / 60000),
            at: "≈ " + hm(t)
        });
    }
    return out;
}
