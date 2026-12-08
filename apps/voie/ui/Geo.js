.pragma library

// Flight geometry, time zones and sun position. Pure functions: angles in
// degrees, distances in kilometres, instants in milliseconds since the
// epoch (UTC). Nothing here reads the tablet's local time zone.

var R = 6371.0088;
var D2R = Math.PI / 180;

function wrap180(a) {
    a = (a + 180) % 360;
    if (a < 0)
        a += 360;
    return a - 180;
}

function wrap360(a) {
    a = a % 360;
    return a < 0 ? a + 360 : a;
}

// Central angle between two points, in radians.
function arc(lat1, lon1, lat2, lon2) {
    var p1 = lat1 * D2R, p2 = lat2 * D2R;
    var dp = p2 - p1, dl = (lon2 - lon1) * D2R;
    var h = Math.sin(dp / 2) * Math.sin(dp / 2) + Math.cos(p1) * Math.cos(p2) * Math.sin(dl / 2) * Math.sin(dl / 2);
    return 2 * Math.atan2(Math.sqrt(h), Math.sqrt(Math.max(0, 1 - h)));
}

function distance(lat1, lon1, lat2, lon2) {
    return R * arc(lat1, lon1, lat2, lon2);
}

// Initial true course from point 1 to point 2, 0 to 360.
function bearing(lat1, lon1, lat2, lon2) {
    var p1 = lat1 * D2R, p2 = lat2 * D2R, dl = (lon2 - lon1) * D2R;
    var y = Math.sin(dl) * Math.cos(p2);
    var x = Math.cos(p1) * Math.sin(p2) - Math.sin(p1) * Math.cos(p2) * Math.cos(dl);
    return wrap360(Math.atan2(y, x) / D2R);
}

// Point at fraction f of the great circle from point 1 to point 2.
function interpolate(lat1, lon1, lat2, lon2, f) {
    var d = arc(lat1, lon1, lat2, lon2);
    if (d < 1e-12)
        return { lat: lat1, lon: lon1 };
    var a = Math.sin((1 - f) * d) / Math.sin(d), b = Math.sin(f * d) / Math.sin(d);
    var p1 = lat1 * D2R, l1 = lon1 * D2R, p2 = lat2 * D2R, l2 = lon2 * D2R;
    var x = a * Math.cos(p1) * Math.cos(l1) + b * Math.cos(p2) * Math.cos(l2);
    var y = a * Math.cos(p1) * Math.sin(l1) + b * Math.cos(p2) * Math.sin(l2);
    var z = a * Math.sin(p1) + b * Math.sin(p2);
    return { lat: Math.atan2(z, Math.sqrt(x * x + y * y)) / D2R, lon: Math.atan2(y, x) / D2R };
}

// Signed distance of a point from the great circle that leaves (lat, lon)
// on course `course`: positive on the right of the direction of flight.
function crossTrack(lat, lon, course, plat, plon) {
    var d13 = arc(lat, lon, plat, plon);
    var t13 = bearing(lat, lon, plat, plon) * D2R;
    return R * Math.asin(Math.sin(d13) * Math.sin(t13 - course * D2R));
}

var CARDINALS = ["N", "NNE", "NE", "ENE", "E", "ESE", "SE", "SSE", "S", "SSO", "SO", "OSO", "O", "ONO", "NO", "NNO"];

function cardinal(course) {
    return CARDINALS[Math.round(wrap360(course) / 22.5) % 16];
}

// ---------------------------------------------------------------------
// Route: great-circle legs through the departure, optional via points and
// the arrival. `points` is a list of {lat, lon}.

function makeRoute(points) {
    var cum = [0];
    for (var i = 1; i < points.length; i++)
        cum.push(cum[i - 1] + distance(points[i - 1].lat, points[i - 1].lon, points[i].lat, points[i].lon));
    return { points: points, cum: cum, length: cum[cum.length - 1] };
}

function legAt(route, d) {
    var n = route.points.length;
    for (var i = 1; i < n; i++)
        if (d <= route.cum[i] || i === n - 1)
            return i - 1;
    return 0;
}

// Position and true course at distance d along the route.
function along(route, d) {
    d = Math.max(0, Math.min(route.length, d));
    var i = legAt(route, d);
    var a = route.points[i], b = route.points[i + 1];
    var len = route.cum[i + 1] - route.cum[i];
    var f = len > 0 ? (d - route.cum[i]) / len : 0;
    var p = interpolate(a.lat, a.lon, b.lat, b.lon, f);
    // The course at the very end of a leg is taken just before it.
    var g = Math.min(f, 1 - 1e-4);
    var r = interpolate(a.lat, a.lon, b.lat, b.lon, g);
    var q = interpolate(a.lat, a.lon, b.lat, b.lon, g + 1e-4);
    return { lat: p.lat, lon: p.lon, course: bearing(r.lat, r.lon, q.lat, q.lon), leg: i };
}

// Points every `step` km along the route, for drawing.
function sample(route, step) {
    var out = [];
    var n = Math.max(2, Math.ceil(route.length / step) + 1);
    for (var i = 0; i < n; i++)
        out.push(along(route, route.length * i / (n - 1)));
    return out;
}

// ---------------------------------------------------------------------
// Flight profile. Times in minutes, speeds in km per minute.
//
// Block time = taxi-out + airborne + taxi-in. The climb ramps the ground
// speed linearly from 20 % to 100 % of the cruise speed (average 60 %),
// the descent from 100 % down to 30 % (average 65 %), and the cruise speed
// is whatever covers the route distance in the remaining airborne time.

var TAXI_OUT = 15, TAXI_IN = 5, CLIMB = 20, DESCENT = 25;
var V0 = 0.2, V1 = 0.3;

function profile(distanceKm, blockMin) {
    var taxiOut = TAXI_OUT, taxiIn = TAXI_IN;
    if (blockMin < 80) {
        taxiOut = blockMin * TAXI_OUT / 80;
        taxiIn = blockMin * TAXI_IN / 80;
    }
    var air = Math.max(1, blockMin - taxiOut - taxiIn);
    var tc = CLIMB, td = DESCENT;
    if (tc + td > 0.8 * air) {
        var k = 0.8 * air / (tc + td);
        tc *= k;
        td *= k;
    }
    var cruise = air - tc - td;
    var v = distanceKm / (tc * (1 + V0) / 2 + td * (1 + V1) / 2 + cruise);
    return { distance: distanceKm, block: blockMin, taxiOut: taxiOut, taxiIn: taxiIn, air: air, climb: tc, descent: td, speed: v };
}

// Distance flown m minutes after takeoff.
function flownAt(p, m) {
    var v = p.speed, tc = p.climb, td = p.descent, air = p.air;
    if (m <= 0)
        return 0;
    if (m >= air)
        return p.distance;
    var dc = tc * v * (1 + V0) / 2;
    if (m < tc)
        return V0 * v * m + (1 - V0) * v * m * m / (2 * tc);
    var tod = air - td;
    if (m < tod)
        return dc + v * (m - tc);
    var u = m - tod;
    return Math.min(p.distance, dc + v * (tod - tc) + v * u - (1 - V1) * v * u * u / (2 * td));
}

// Ground speed m minutes after takeoff, km per minute.
function speedAt(p, m) {
    var v = p.speed;
    if (m <= 0 || m >= p.air)
        return 0;
    if (m < p.climb)
        return v * (V0 + (1 - V0) * m / p.climb);
    var tod = p.air - p.descent;
    if (m < tod)
        return v;
    return v * (1 - (1 - V1) * (m - tod) / p.descent);
}

// Minutes after takeoff at which distance d is reached.
function minuteAt(p, d) {
    if (d <= 0)
        return 0;
    if (d >= p.distance)
        return p.air;
    var lo = 0, hi = p.air;
    for (var i = 0; i < 50; i++) {
        var mid = (lo + hi) / 2;
        if (flownAt(p, mid) < d)
            lo = mid;
        else
            hi = mid;
    }
    return (lo + hi) / 2;
}

// Phase names shown to the user.
function phaseAt(p, m) {
    if (m < -p.taxiOut)
        return "porte";
    if (m < 0)
        return "roulage";
    if (m < p.climb)
        return "montée";
    if (m < p.air - p.descent)
        return "croisière";
    if (m < p.air)
        return "descente";
    if (m < p.air + p.taxiIn)
        return "roulage";
    return "arrivé";
}

// ---------------------------------------------------------------------
// Time zones. A rule list is [offset0, t1, offset1, t2, offset2, ...]:
// offsets in minutes east of UTC, t in minutes since the epoch, each
// offset valid from its t onwards (see scripts/prepare.py).

function offsetAt(rule, ms) {
    if (!rule)
        return 0;
    var m = ms / 60000, off = rule[0];
    for (var i = 1; i + 1 < rule.length; i += 2) {
        if (m < rule[i])
            break;
        off = rule[i + 1];
    }
    return off;
}

// UTC instant of a wall-clock time in a zone. Wall times that do not
// exist (spring forward) land after the gap; repeated ones take the first.
function localToUtc(rule, y, mo, d, h, mi) {
    var wall = Date.UTC(y, mo - 1, d, h, mi);
    var a = wall - offsetAt(rule, wall - 86400000) * 60000;
    var b = wall - offsetAt(rule, wall + 86400000) * 60000;
    var okA = wallOf(rule, a) === wall, okB = wallOf(rule, b) === wall;
    if (okA && okB)
        return Math.min(a, b);
    if (okB)
        return b;
    return a;
}

// Wall-clock time of an instant in a zone, as a fake UTC instant whose
// getUTC* fields read the local time.
function wallOf(rule, ms) {
    return ms + offsetAt(rule, ms) * 60000;
}

function pad2(n) {
    return (n < 10 ? "0" : "") + n;
}

function hhmm(wallMs) {
    var d = new Date(Math.round(wallMs / 60000) * 60000);
    return pad2(d.getUTCHours()) + ":" + pad2(d.getUTCMinutes());
}

var DAYS = ["dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."];
var MONTHS = ["janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."];

function dayLabel(wallMs) {
    var d = new Date(wallMs);
    return DAYS[d.getUTCDay()] + " " + d.getUTCDate() + " " + MONTHS[d.getUTCMonth()];
}

function offsetLabel(min) {
    var sign = min < 0 ? "−" : "+";
    var a = Math.abs(min);
    var h = Math.floor(a / 60), m = a % 60;
    return "UTC" + sign + h + (m ? ":" + pad2(m) : "");
}

// "2 h 05", "0 h 40"; negative durations are shown as 0 h 00.
function duration(min) {
    min = Math.max(0, Math.round(min));
    return Math.floor(min / 60) + " h " + pad2(min % 60);
}

// ---------------------------------------------------------------------
// Sun (NOAA low-precision formulas, about 0.01 degree).

function sun(ms) {
    var n = ms / 86400000 + 2440587.5 - 2451545.0;
    var L = wrap360(280.460 + 0.9856474 * n);
    var g = wrap360(357.528 + 0.9856003 * n) * D2R;
    var lambda = (L + 1.915 * Math.sin(g) + 0.020 * Math.sin(2 * g)) * D2R;
    var eps = (23.439 - 0.0000004 * n) * D2R;
    var decl = Math.asin(Math.sin(eps) * Math.sin(lambda)) / D2R;
    var ra = Math.atan2(Math.cos(eps) * Math.sin(lambda), Math.cos(lambda)) / D2R;
    var eot = wrap180(L - ra);
    var utcHours = ((ms % 86400000) + 86400000) % 86400000 / 3600000;
    return { decl: decl, lon: wrap180(180 - 15 * utcHours - eot) };
}

// Elevation of the sun's centre above the horizon, degrees.
function sunElevation(lat, lon, ms) {
    var s = sun(ms);
    var p = lat * D2R, d = s.decl * D2R, h = (lon - s.lon) * D2R;
    return Math.asin(Math.sin(p) * Math.sin(d) + Math.cos(p) * Math.cos(d) * Math.cos(h)) / D2R;
}

// Sunrise and sunset (upper limb with refraction, -0.833 degree) between
// `fromMs` and `fromMs + 24 h`. Either may be null (polar day or night).
function sunTimes(lat, lon, fromMs) {
    var h0 = -0.833, step = 10 * 60000;
    var rise = null, set = null;
    var prev = sunElevation(lat, lon, fromMs) - h0;
    for (var t = fromMs + step; t <= fromMs + 86400000; t += step) {
        var cur = sunElevation(lat, lon, t) - h0;
        if ((prev < 0) !== (cur < 0)) {
            var lo = t - step, hi = t, up = cur > 0;
            for (var i = 0; i < 20; i++) {
                var mid = (lo + hi) / 2;
                if ((sunElevation(lat, lon, mid) - h0 > 0) === up)
                    hi = mid;
                else
                    lo = mid;
            }
            if (up && rise === null)
                rise = hi;
            if (!up && set === null)
                set = hi;
        }
        prev = cur;
    }
    return { rise: rise, set: set };
}

// Latitude of the day/night line at a longitude.
function terminatorLat(lon, ms) {
    var s = sun(ms);
    var h = (lon - s.lon) * D2R;
    var d = s.decl * D2R;
    if (Math.abs(d) < 1e-6)
        d = 1e-6;
    return Math.atan(-Math.cos(h) / Math.tan(d)) / D2R;
}

// Where the sun stands for a passenger: "devant", "derrière", "à gauche",
// "à droite", or "" when it is below the horizon.
function sunSide(lat, lon, course, ms) {
    if (sunElevation(lat, lon, ms) < -0.833)
        return "";
    var s = sun(ms);
    var rel = wrap180(bearing(lat, lon, s.decl, s.lon) - course);
    if (Math.abs(rel) < 30)
        return "devant";
    if (Math.abs(rel) > 150)
        return "derrière";
    return rel > 0 ? "à droite" : "à gauche";
}

// ---------------------------------------------------------------------
// Azimuthal equidistant projection centred on (lat0, lon0), turned so that
// `up` (a true course) points to the top of the screen. Returns kilometres
// on the plane, x to the right and y upwards, plus the angular distance
// from the centre in radians (c) so that callers can drop points near the
// antipode.

function projector(lat0, lon0, up) {
    var p0 = lat0 * D2R, sp0 = Math.sin(p0), cp0 = Math.cos(p0);
    var rot = (up || 0) * D2R, cr = Math.cos(rot), sr = Math.sin(rot);
    return function (lat, lon) {
        var p = lat * D2R, dl = (lon - lon0) * D2R;
        var sp = Math.sin(p), cp = Math.cos(p), cdl = Math.cos(dl);
        var cc = sp0 * sp + cp0 * cp * cdl;
        if (cc > 1)
            cc = 1;
        if (cc < -1)
            cc = -1;
        var c = Math.acos(cc);
        var k = c < 1e-9 ? 1 : c / Math.sin(c);
        var x = k * cp * Math.sin(dl), y = k * (cp0 * sp - sp0 * cp * cdl);
        // Turn by -up: the course `up` becomes the screen's vertical.
        return { x: R * (x * cr - y * sr), y: R * (x * sr + y * cr), c: c };
    };
}

// ---------------------------------------------------------------------
// Number formatting

// 4120 -> "4 120", with a no-break space as in French.
function grouped(n) {
    var s = String(Math.round(Math.abs(n)));
    var out = "";
    while (s.length > 3) {
        out = "\u00a0" + s.slice(-3) + out;
        s = s.slice(0, -3);
    }
    return (n < 0 ? "−" : "") + s + out;
}

// Model distances are rounded to 10 km: more digits would claim a
// precision the estimate does not have.
function km(n) {
    return grouped(Math.round(n / 10) * 10) + " km";
}

function knots(kmh) {
    return Math.round(kmh / 1.852 / 5) * 5;
}
