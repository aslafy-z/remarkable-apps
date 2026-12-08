.pragma library
.import "Geo.js" as Geo
.import "World.js" as World
.import "Flight.js" as Flight

// The texts the views show, computed in one place from a resolved flight
// and the clock. Estimates carry "≈"; times are rounded to the minute and
// distances to 10 km.

function latLon(lat, lon) {
    var f = function (v, pos, neg) {
        return Math.abs(v).toFixed(1).replace(".", ",") + "° " + (v >= 0 ? pos : neg);
    };
    return f(lat, "N", "S") + " · " + f(lon, "E", "O");
}

function localTime(rule, ms) {
    return Geo.hhmm(Geo.wallOf(rule, ms));
}

function codeOf(a) {
    return a.iata || a.icao;
}

// Side of a point for a passenger, or "" when the model cannot tell:
// close to the airports (departure and arrival procedures turn any way),
// outside the cruise, or too close to the route for the route error.
function sideOf(r, st, lat, lon) {
    if (st.phase !== "croisière" || st.flown < 150 || st.remaining < 150)
        return "";
    var xt = Geo.crossTrack(st.lat, st.lon, st.course, lat, lon);
    if (Math.abs(xt) < 80)
        return "sous la route";
    var rel = Math.abs(Geo.wrap180(Geo.bearing(st.lat, st.lon, lat, lon) - st.course));
    var where = rel < 60 ? ", devant" : rel > 120 ? ", derrière" : "";
    return (xt > 0 ? "à droite" : "à gauche") + where;
}

// Remembered per flight for 5 minutes: it walks the rest of the flight.
function nextSunEvent(r, st, now) {
    if (st.phase === "arrivé")
        return "";
    if (r.sunMemo && now - r.sunMemo.at < 5 * 60000 && now >= r.sunMemo.at && r.sunMemo.takeoff === r.takeoff)
        return r.sunMemo.text;
    var text = walkSun(r, now);
    r.sunMemo = { at: now, takeoff: r.takeoff, text: text };
    return text;
}

function walkSun(r, now) {
    var h0 = -0.833, step = 5 * 60000;
    var end = r.landing;
    var t0 = Math.max(now, r.takeoff);
    var prev = null;
    for (var t = t0; t <= end + step; t += step) {
        var p = Geo.along(r.route, Geo.flownAt(r.profile, (t - r.takeoff) / 60000));
        var up = Geo.sunElevation(p.lat, p.lon, t) > h0;
        if (prev !== null && up !== prev)
            return (up ? "lever" : "coucher") + " du soleil dans ≈ " + Geo.duration((t - now) / 60000);
        prev = up;
    }
    return prev ? "jour jusqu'à l'arrivée" : "nuit jusqu'à l'arrivée";
}

function sunState(lat, lon, now) {
    var e = Geo.sunElevation(lat, lon, now);
    var word = e > 0 ? "jour" : e > -6 ? "crépuscule civil" : e > -12 ? "crépuscule nautique" : e > -18 ? "crépuscule astronomique" : "nuit";
    return word + " (soleil à " + (e < 0 ? "−" : "") + Math.abs(Math.round(e)) + "°)";
}

// "dans ≈ 0 h 40", or "maintenant" within the minute.
function inTime(min) {
    return min < 1 ? "maintenant" : "dans ≈ " + Geo.duration(min);
}

// Local time at the aircraft and how it was found.
function positionClock(st, now) {
    var z = World.zoneAt(st.lat, st.lon);
    if (z.tz >= 0) {
        var rule = World.rule(z.tz);
        var off = Geo.offsetAt(rule, now);
        return {
            time: Geo.hhmm(now + off * 60000), offset: Geo.offsetLabel(off),
            method: "fuseau de la ville la plus proche (" + World.tzIds[z.tz] + ")"
        };
    }
    var naut = Math.round(Geo.wrap180(st.lon) / 15) * 60;
    return {
        time: Geo.hhmm(now + naut * 60000), offset: Geo.offsetLabel(naut),
        method: "heure nautique, longitude ÷ 15 (" + (z.method === "mer" ? "en mer" : "aucune ville proche") + ")"
    };
}

// `detail` adds what only "Dessous" and "Heures" show: cities, the
// timeline, the clocks. The map view does without, which keeps the
// per-minute work small on the tablet.
function compute(r, now, detail) {
    var st = Flight.state(r, now);
    var p = r.profile;
    var f = r.flight;
    // From the profile, so that a recalibration moves the gate time too.
    var atGate = st.minute < -p.taxiOut;
    var arrived = now >= r.inBlock;
    var onGround = atGate || st.phase === "porte" || st.phase === "roulage" || arrived;
    var out = { st: st, atGate: atGate, arrived: arrived };

    out.title = Flight.title(f);
    out.status = "estimé · " + Geo.hhmm(now) + " UTC";

    if (atGate) {
        out.leftCaption = "Départ dans";
        out.leftValue = Geo.duration(-st.minute - p.taxiOut);
    } else if (arrived) {
        out.leftCaption = "Arrivé depuis";
        out.leftValue = Geo.duration((now - r.inBlock) / 60000);
    } else {
        out.leftCaption = "Temps restant";
        out.leftValue = "≈ " + Geo.duration(st.toGo);
    }
    var arrOff = Geo.offsetAt(r.arrRule, r.inBlock), depOff = Geo.offsetAt(r.depRule, r.depUtc);
    var gap = arrOff - depOff;
    out.arrCaption = "Arrivée " + codeOf(r.arr) + " · heure locale";
    out.arrValue = (arrived ? "" : "≈ ") + localTime(r.arrRule, r.inBlock);
    out.arrDetail = (r.dayShift ? "J" + (r.dayShift > 0 ? "+" : "−") + Math.abs(r.dayShift) + " · " : "") + r.arr.city + " " + Geo.offsetLabel(arrOff) + (gap ? " · décalage " + (gap > 0 ? "+" : "−") + Geo.duration(Math.abs(gap)).replace(" 00", "") : "");

    var b = World.below(st.lat, st.lon);
    if (onGround && st.flown <= 0)
        out.above = "Au sol · " + r.dep.name;
    else if (arrived || st.remaining <= 0)
        out.above = "Au sol · " + r.arr.name;
    else
        out.above = "Au-dessus de : " + b.name;

    var x = Flight.crossingsOf(r);
    out.events = x.events;
    out.next = "";
    if (!onGround || st.flown <= 0) {
        for (var i = 0; i < x.events.length; i++) {
            var e = x.events[i];
            if (e.d > st.flown) {
                var eta = Flight.timeAtDistance(r, e.d);
                out.next = "Prochain : " + e.text + " " + inTime((eta - now) / 60000) + (e.d - st.flown >= 10 ? " · " + Geo.km(e.d - st.flown) : "");
                break;
            }
        }
    }
    if (out.next === "" && !arrived)
        out.next = "Prochain : arrivée à " + r.arr.city + " dans ≈ " + Geo.duration(st.toGo);

    out.progress = st.progress;
    out.flownText = "≈ " + Geo.km(st.flown) + " parcourus";
    out.remainingText = "≈ " + Geo.km(st.remaining) + " restants";
    out.percent = Math.round(st.progress * 100) + " %";

    var total = (r.inBlock - r.depUtc) / 60000;
    out.elapsed = Geo.duration(Math.max(0, st.sinceOffBlock)) + " / " + Geo.duration(total);
    out.course = onGround ? "—" : ("00" + Math.round(st.course) % 360).slice(-3) + "° " + Geo.cardinal(st.course);
    out.speed = st.speed > 0 ? "≈ " + Geo.grouped(Math.round(st.speed / 10) * 10) + " km/h · " + Geo.knots(st.speed) + " kt" : "—";
    out.cruise = "≈ " + Geo.grouped(Math.round(p.speed * 60 / 10) * 10) + " km/h · " + Geo.knots(p.speed * 60) + " kt";
    out.phase = atGate ? "à la porte" : st.phase;
    out.tod = "≈ " + localTime(r.arrRule, r.tod) + " " + codeOf(r.arr);
    out.calib = f.calib ? "recalé : " + f.calib : "horaire prévu";
    out.spread = st.spread > 0 && !onGround ? "± " + Geo.km(st.spread) : "";
    out.distance = Geo.km(r.route.length) + " · " + Geo.grouped(Math.round(r.route.length / 1.852 / 10) * 10) + " NM";

    out.below = b;
    out.position = latLon(st.lat, st.lon);
    if (!detail)
        return out;

    // "En dessous"
    var near = World.nearestAirport(st.lat, st.lon);
    out.nearestAirport = near ? codeOf(near) + " " + near.city + " · " + Geo.km(near.distance) + (near.distance > 20 ? " au " + Geo.cardinal(Geo.bearing(st.lat, st.lon, near.lat, near.lon)) : "") : "";
    var side = onGround ? "" : Geo.sunSide(st.lat, st.lon, st.course, now);
    out.sun = (side ? "soleil " + side : sunState(st.lat, st.lon, now)) + (onGround ? "" : " · " + nextSunEvent(r, st, now));
    var cities = World.citiesNear(st.lat, st.lon, 300, 8);
    out.cities = [];
    for (var c = 0; c < cities.length; c++) {
        var ci = cities[c];
        out.cities.push({
            name: ci.name, country: ci.country,
            pop: ci.pop >= 1000 ? (ci.pop / 1000).toFixed(1).replace(".", ",") + " M hab." : Geo.grouped(ci.pop * 1000) + " hab.",
            distance: Geo.km(ci.distance), side: sideOf(r, st, ci.lat, ci.lon)
        });
    }
    out.timeline = [];
    for (var k = 0; k < x.events.length; k++) {
        var ev = x.events[k];
        var t = Flight.timeAtDistance(r, ev.d);
        out.timeline.push({
            d: ev.d, text: ev.text, kind: ev.kind, past: ev.d <= st.flown,
            when: ev.d <= st.flown ? "il y a ≈ " + Geo.duration((now - t) / 60000) : inTime((t - now) / 60000),
            at: "≈ " + localTime(r.arrRule, t) + " " + codeOf(r.arr),
            ahead: Geo.km(Math.abs(ev.d - st.flown))
        });
    }

    // Clocks
    var depNowOff = Geo.offsetAt(r.depRule, now), arrNowOff = Geo.offsetAt(r.arrRule, now);
    out.clockDep = { time: localTime(r.depRule, now), day: Geo.dayLabel(Geo.wallOf(r.depRule, now)), offset: Geo.offsetLabel(depNowOff), place: r.dep.city + " (" + codeOf(r.dep) + ")" };
    out.clockArr = { time: localTime(r.arrRule, now), day: Geo.dayLabel(Geo.wallOf(r.arrRule, now)), offset: Geo.offsetLabel(arrNowOff), place: r.arr.city + " (" + codeOf(r.arr) + ")" };
    out.clockPos = onGround ? { time: localTime(atGate ? r.depRule : r.arrRule, now), offset: Geo.offsetLabel(atGate ? depNowOff : arrNowOff), method: "à l'aéroport" } : positionClock(st, now);
    out.clockUtc = Geo.hhmm(now) + " · " + Geo.dayLabel(now);
    var arrMidnight = Math.floor(Geo.wallOf(r.arrRule, r.inBlock) / 86400000) * 86400000 - arrOff * 60000;
    if (!r.arrSunMemo || r.arrSunMemo.from !== arrMidnight)
        r.arrSunMemo = { from: arrMidnight, times: Geo.sunTimes(r.arr.lat, r.arr.lon, arrMidnight) };
    var sun = r.arrSunMemo.times;
    out.arrSun = (sun.rise ? "lever " + localTime(r.arrRule, sun.rise) : "pas de lever") + " · " + (sun.set ? "coucher " + localTime(r.arrRule, sun.set) : "pas de coucher") + " (" + Geo.dayLabel(Geo.wallOf(r.arrRule, r.inBlock)) + ")";
    out.posSun = sunState(st.lat, st.lon, now);
    out.tzWarning = World.tzUntil > 0 && now >= World.tzUntil ? "Tables de fuseaux horaires périmées (fin 2030) : heures locales à vérifier." : "";
    out.schedule = [
        ["Départ (bloc)", localTime(r.depRule, r.depUtc) + " " + codeOf(r.dep)],
        ["Décollage", "≈ " + localTime(r.depRule, r.takeoff) + " " + codeOf(r.dep)],
        ["Début de descente", "≈ " + localTime(r.arrRule, r.tod) + " " + codeOf(r.arr)],
        ["Atterrissage", "≈ " + localTime(r.arrRule, r.landing) + " " + codeOf(r.arr)],
        ["Arrivée (bloc)", "≈ " + localTime(r.arrRule, r.inBlock) + " " + codeOf(r.arr)]
    ];
    return out;
}
