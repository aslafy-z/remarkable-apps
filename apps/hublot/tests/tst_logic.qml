import QtQuick 2.15
import QtTest 1.15
import "../ui/Geo.js" as Geo
import "../ui/World.js" as World
import "../ui/Flight.js" as Flight
import "../ui/Info.js" as Info

TestCase {
    id: test
    name: "Logic"

    property bool loaded: false
    property bool loadOk: false

    function initTestCase() {
        World.loadAll(Qt.resolvedUrl("../ui/data/"), function (ok) {
            test.loadOk = ok;
            test.loaded = true;
        });
        tryVerify(() => test.loaded, 20000);
        verify(loadOk);
        verify(World.ready());
    }

    function near(actual, expected, tolerance, what) {
        verify(Math.abs(actual - expected) <= tolerance, what + ": " + actual + " not within " + tolerance + " of " + expected);
    }

    // ---- great circle

    function test_distance() {
        near(Geo.distance(49.009, 2.5541, 35.7686, 140.3887), 9709.85, 0.5, "CDG-NRT");
        near(Geo.distance(49.009, 2.5541, 40.6394, -73.7793), 5834.14, 0.5, "CDG-JFK");
        near(Geo.distance(0, 0, 0, 180), Math.PI * Geo.R, 0.01, "half circle");
    }

    function test_bearing() {
        near(Geo.bearing(0, 0, 0, 10), 90, 1e-9, "east");
        near(Geo.bearing(0, 0, 10, 0), 0, 1e-9, "north");
        // Paris to New York leaves towards the west-north-west.
        near(Geo.bearing(49.009, 2.5541, 40.6394, -73.7793), 292, 2, "CDG-JFK");
        compare(Geo.cardinal(292), "ONO");
    }

    function test_interpolate() {
        var m = Geo.interpolate(0, 0, 0, 90, 0.5);
        near(m.lat, 0, 1e-9, "lat");
        near(m.lon, 45, 1e-9, "lon");
        // The great circle from Paris to Tokyo passes far north of both.
        var p = Geo.interpolate(49.009, 2.5541, 35.7686, 140.3887, 0.5);
        verify(p.lat > 60, "mid-route latitude " + p.lat);
        // Ends are exact.
        var e = Geo.interpolate(49.009, 2.5541, 35.7686, 140.3887, 1);
        near(e.lat, 35.7686, 1e-9, "end lat");
    }

    function test_route_with_via() {
        var direct = Geo.makeRoute([{ lat: 49.009, lon: 2.5541 }, { lat: 35.7686, lon: 140.3887 }]);
        var via = Geo.makeRoute([{ lat: 49.009, lon: 2.5541 }, { lat: 43.35, lon: 77.04 }, { lat: 35.7686, lon: 140.3887 }]);
        verify(via.length > direct.length);
        var mid = Geo.along(via, via.cum[1]);
        near(mid.lat, 43.35, 0.01, "via point reached");
        var end = Geo.along(via, via.length + 100);
        near(end.lon, 140.3887, 1e-6, "clamped at arrival");
        // Course across the antimeridian stays continuous (LAX-SYD).
        var pac = Geo.makeRoute([{ lat: 33.94, lon: -118.41 }, { lat: -33.95, lon: 151.18 }]);
        var a = Geo.along(pac, pac.length / 2);
        verify(a.course > 200 && a.course < 260, "course " + a.course);
    }

    function test_cross_track() {
        // Heading east along the equator, the north is on the left.
        verify(Geo.crossTrack(0, 0, 90, 1, 5) < 0);
        verify(Geo.crossTrack(0, 0, 90, -1, 5) > 0);
        near(Math.abs(Geo.crossTrack(0, 0, 90, 1, 5)), 111.2, 0.5, "one degree");
    }

    // ---- flight profile

    function test_profile_covers_distance() {
        var p = Geo.profile(9710, 12 * 60 + 5);
        near(Geo.flownAt(p, p.air), 9710, 1e-6, "end");
        compare(Geo.flownAt(p, -5), 0);
        // Cruise speed of a long-haul jet over the ground.
        verify(p.speed * 60 > 780 && p.speed * 60 < 950, "cruise " + p.speed * 60);
        // Continuous: no jump at the phase boundaries.
        var tod = p.air - p.descent;
        near(Geo.flownAt(p, p.climb - 1e-6), Geo.flownAt(p, p.climb + 1e-6), 1e-3, "top of climb");
        near(Geo.flownAt(p, tod - 1e-6), Geo.flownAt(p, tod + 1e-6), 1e-3, "top of descent");
        // Monotonic.
        var prev = -1;
        for (var m = 0; m <= p.air; m += 1) {
            var d = Geo.flownAt(p, m);
            verify(d >= prev);
            prev = d;
        }
        near(Geo.speedAt(p, p.climb + 10), p.speed, 1e-9, "cruise speed");
    }

    function test_profile_short_flight() {
        var p = Geo.profile(340, 60);
        verify(p.climb + p.descent <= 0.8 * p.air + 1e-9);
        near(Geo.flownAt(p, p.air), 340, 1e-6, "end");
        compare(Geo.phaseAt(p, -p.taxiOut - 1), "porte");
        compare(Geo.phaseAt(p, -1), "roulage");
        compare(Geo.phaseAt(p, 1), "montée");
        compare(Geo.phaseAt(p, p.air - 1), "descente");
        compare(Geo.phaseAt(p, p.air + p.taxiIn + 1), "arrivé");
    }

    function flight(extra) {
        var f = { id: "x", num: "", dep: "LFPG", arr: "RJAA", via: [], date: "2026-12-04", time: "1025",
                  mode: "block", block: 725, arrTime: "", shift: 0, calib: "", calD: 0 };
        for (var k in extra)
            f[k] = extra[k];
        return f;
    }

    function test_flight_resolve() {
        var r = Flight.resolve(flight({}));
        compare(r.depUtc, Date.UTC(2026, 11, 4, 9, 25));
        compare(r.inBlock, Date.UTC(2026, 11, 4, 21, 30));
        compare(r.dayShift, 1);
        // Arrival typed: first matching time after the departure.
        var a = Flight.resolve(flight({ mode: "arrival", arrTime: "0630" }));
        compare(a.inBlock, Date.UTC(2026, 11, 4, 21, 30));
        // An arrival ten minutes "after" the departure would be a 24 h flight.
        compare(Flight.resolve(flight({ dep: "LFPG", arr: "LFML", time: "0800", mode: "arrival", arrTime: "0810" })), null);
        compare(Flight.resolve(flight({ block: 21 * 60 })), null);
        compare(Flight.resolve(flight({ time: "" })), null);
    }

    function test_recalibration_moves_gate_state() {
        // Took off 30 min earlier than planned: at 09:30 UTC it is airborne.
        var r = Flight.resolve(flight({ shift: -30 }));
        var info = Info.compute(r, Date.UTC(2026, 11, 4, 9, 30), true);
        verify(!info.atGate);
        verify(info.st.flown > 0);
        verify(info.above.indexOf("Au sol") !== 0, info.above);
        // 40 min late: at 09:40 UTC it is still at the gate.
        var late = Info.compute(Flight.resolve(flight({ shift: 40 })), Date.UTC(2026, 11, 4, 9, 40), true);
        verify(late.atGate);
        compare(late.leftValue, "0 h 25");
        compare(late.course, "—");
    }

    function test_position_recalibration() {
        var f = flight({});
        var r = Flight.resolve(f);
        var now = Date.UTC(2026, 11, 4, 14, 0, 37);
        var g = Flight.withPositionAt(f, r, 4000, "test", now);
        near(Flight.state(Flight.resolve(g), now).flown, 4000, 0.5, "position");
        verify(g.calib.indexOf("test") === 0);
        compare(Flight.withoutCalibration(g).shift, 0);
    }

    function test_minute_at_inverts_flown_at() {
        var p = Geo.profile(9710, 725);
        for (var m = 5; m < p.air; m += 37)
            near(Geo.minuteAt(p, Geo.flownAt(p, m)), m, 0.01, "minute " + m);
    }

    // ---- time zones

    function tz(name) {
        var i = World.tzIds.indexOf(name);
        verify(i >= 0, name);
        return World.tzRules[i];
    }

    function test_offsets() {
        var paris = tz("Europe/Paris");
        compare(Geo.offsetAt(paris, Date.UTC(2026, 11, 4, 12)), 60);
        compare(Geo.offsetAt(paris, Date.UTC(2027, 6, 1, 12)), 120);
        compare(Geo.offsetAt(tz("Asia/Tokyo"), Date.UTC(2027, 6, 1)), 540);
        compare(Geo.offsetAt(tz("Asia/Kolkata"), Date.UTC(2027, 6, 1)), 330);
        // US summer time starts on 2027-03-14 at 02:00 local (07:00 UTC).
        var ny = tz("America/New_York");
        compare(Geo.offsetAt(ny, Date.UTC(2027, 2, 14, 6, 59)), -300);
        compare(Geo.offsetAt(ny, Date.UTC(2027, 2, 14, 7, 0)), -240);
    }

    function test_local_to_utc() {
        var paris = tz("Europe/Paris");
        compare(Geo.localToUtc(paris, 2026, 12, 4, 10, 25), Date.UTC(2026, 11, 4, 9, 25));
        compare(Geo.hhmm(Geo.wallOf(tz("Asia/Tokyo"), Date.UTC(2026, 11, 4, 21, 30))), "06:30");
        // 02:30 does not exist in Paris on 2027-03-28: it lands after the gap.
        compare(Geo.localToUtc(paris, 2027, 3, 28, 2, 30), Date.UTC(2027, 2, 28, 1, 30));
        // 02:30 exists twice on 2027-10-31: the first one is taken.
        compare(Geo.localToUtc(paris, 2027, 10, 31, 2, 30), Date.UTC(2027, 9, 31, 0, 30));
        compare(Geo.offsetLabel(-210), "UTC−3:30");
        compare(Geo.duration(725), "12 h 05");
    }

    // ---- sun

    function test_sun_times() {
        // Paris, 2027-06-21: sunrise 05:47 and sunset 21:58 local (UTC+2).
        var paris = tz("Europe/Paris");
        var t = Geo.sunTimes(48.8566, 2.3522, Date.UTC(2027, 5, 20, 22));
        near(t.rise, Date.UTC(2027, 5, 21, 3, 47), 3 * 60000, "rise");
        near(t.set, Date.UTC(2027, 5, 21, 19, 58), 3 * 60000, "set");
        // Polar night in Tromsø in December: neither.
        var polar = Geo.sunTimes(69.65, 18.96, Date.UTC(2026, 11, 20));
        compare(polar.rise, null);
        compare(polar.set, null);
        // At noon UTC near the equinox the sun is overhead at 0 degrees.
        verify(Geo.sunElevation(0, 0, Date.UTC(2027, 2, 20, 12, 7)) > 88);
        // The terminator at the equinox runs along the poles: about 90 degrees
        // from the subsolar meridian it crosses the equator.
        var s = Geo.sun(Date.UTC(2026, 11, 21, 12));
        near(s.decl, -23.44, 0.05, "solstice declination");
    }

    function test_projection() {
        var proj = Geo.projector(0, 0, 0);
        var p = proj(0, 10);
        near(p.x, Geo.R * 10 * Math.PI / 180, 0.01, "x along the equator");
        near(p.y, 0, 1e-6, "y");
        // Track-up: a point straight ahead on course 90 is above the centre.
        var up = Geo.projector(0, 0, 90)(0, 10);
        near(up.x, 0, 1e-6, "ahead x");
        verify(up.y > 0);
        // Distances from the centre are true.
        var q = Geo.projector(49, 2.5, 0)(35.77, 140.39);
        near(Math.sqrt(q.x * q.x + q.y * q.y), Geo.distance(49, 2.5, 35.77, 140.39), 0.5, "equidistant");
    }

    // ---- data lookups

    function test_country_lookup() {
        compare(World.countryAt(48.8566, 2.3522).c, "FR");
        compare(World.countryAt(52.52, 13.405).c, "DE");
        compare(World.countryAt(55.75, 37.62).c, "RU");
        compare(World.countryAt(35.68, 139.69).c, "JP");
        compare(World.countryAt(39.74, -104.99).c, "US");
        // Enclave: Maseru is in Lesotho, not in South Africa.
        compare(World.countryAt(-29.31, 27.48).c, "LS");
        // Across the antimeridian (Chukotka).
        compare(World.countryAt(65.0, 178.0).c, "RU");
        compare(World.countryAt(45.0, -30.0), null);
    }

    function test_sea_lookup() {
        compare(World.below(45.0, -30.0).name, "Océan Atlantique Nord");
        verify(!World.below(45.0, -30.0).land);
        compare(World.below(43.2, 34.0).name, "Mer Noire");
        compare(World.below(48.86, 2.35).name, "France");
        // Mouth of the White Sea, between two simplified sea polygons: seen
        // on the tablet 3140 km into a Paris-Tokyo flight.
        var route = Geo.makeRoute([World.airport("LFPG"), World.airport("RJAA")]);
        for (var d = 2900; d <= 3400; d += 10) {
            var p = Geo.along(route, d);
            verify(World.below(p.lat, p.lon).name !== "Mer (sans nom)", "unnamed at " + d);
        }
    }

    function test_cities_near() {
        var c = World.citiesNear(48.8566, 2.3522, 300, 6);
        verify(c.length > 0);
        compare(c[0].name, "Paris");
        for (var i = 1; i < c.length; i++)
            verify(c[i].pop <= c[i - 1].pop);
        // Mid-Atlantic: nothing within 300 km.
        compare(World.citiesNear(45, -30, 300, 6).length, 0);
    }

    function test_zone_at() {
        var fr = World.zoneAt(48.85, 2.35);
        compare(World.tzIds[fr.tz], "Europe/Paris");
        compare(fr.method, "ville");
        // Natural Earth puts Prague in America/Chicago; GeoNames decides.
        compare(World.tzIds[World.zoneAt(50.08, 14.43).tz], "Europe/Prague");
        // Overseas territories inside the French polygon keep their zone.
        compare(World.tzIds[World.zoneAt(-21.1, 55.5).tz], "Indian/Reunion");
        compare(World.tzIds[World.zoneAt(4.9, -52.4).tz], "America/Cayenne");
        // Russia has many zones: the nearest city decides.
        var nsk = World.zoneAt(55.0, 82.9);
        compare(World.tzIds[nsk.tz], "Asia/Novosibirsk");
        compare(nsk.method, "ville");
        compare(World.zoneAt(45, -30).method, "mer");
    }

    function test_airport_search() {
        var r = World.searchAirports("CDG", 8);
        compare(r[0].icao, "LFPG");
        compare(r[0].city, "Paris");
        compare(World.searchAirports("lfpg", 8)[0].iata, "CDG");
        var tokyo = World.searchAirports("tokyo", 8).map(a => a.iata);
        verify(tokyo.indexOf("HND") >= 0, tokyo);
        var paris = World.searchAirports("paris", 8).map(a => a.iata);
        verify(paris.indexOf("CDG") >= 0 && paris.indexOf("ORY") >= 0, paris);
        // Accents do not matter.
        verify(World.searchAirports("zürich", 8).map(a => a.iata).indexOf("ZRH") >= 0);
        compare(World.searchAirports("  ", 8).length, 0);
        compare(World.airport("RJAA").iata, "NRT");
        compare(World.tzIds[World.airport("RJAA").tz], "Asia/Tokyo");
        compare(World.tzIds[World.airport("KLAX").tz], "America/Los_Angeles");
        // Islands far from any large city of their country.
        compare(World.tzIds[World.airport("SCIP").tz], "Pacific/Easter");
        compare(World.tzIds[World.airport("SEGS").tz], "Pacific/Galapagos");
        // Exact codes are found even when the code is also a common prefix.
        compare(World.searchAirports("CAN", 8)[0].icao, "ZGGG");
        compare(World.searchAirports("MAR", 8)[0].iata, "MAR");
        // Letters the keyboard lacks (ø, ł) are folded.
        verify(World.searchAirports("tromso", 8).map(a => a.iata).indexOf("TOS") >= 0);
        verify(World.searchAirports("lodz", 8).map(a => a.iata).indexOf("LCJ") >= 0);
    }

    function test_nearest_airport() {
        compare(World.nearestAirport(49.0, 2.55).icao, "LFPG");
    }

    function test_crossings() {
        var cdg = World.airport("LFPG"), nrt = World.airport("RJAA");
        var route = Geo.makeRoute([cdg, nrt]);
        var x = World.crossings(route);
        compare(x.runs[0].name, "France");
        compare(x.runs[x.runs.length - 1].name, "Japon");
        var names = x.runs.map(r => r.name);
        verify(names.indexOf("Russie") >= 0, names);
        for (var i = 1; i < x.events.length; i++)
            verify(x.events[i].d >= x.events[i - 1].d);
        // No run shorter than 30 km survives except at the ends.
        for (var j = 1; j < x.runs.length - 1; j++)
            verify(x.runs[j].d1 - x.runs[j].d0 >= 30, x.runs[j].name);
        // A transatlantic route has coast events and no border at sea.
        var jfk = World.airport("KJFK");
        var atl = World.crossings(Geo.makeRoute([cdg, jfk]));
        verify(atl.events.some(e => e.kind === "coast"));
        // Equator and antimeridian on LAX-SYD.
        var pac = World.crossings(Geo.makeRoute([World.airport("KLAX"), World.airport("YSSY")]));
        verify(pac.events.some(e => e.text === "Équateur"));
        verify(pac.events.some(e => e.text.indexOf("Antiméridien") === 0));
    }
}
