import QtQuick 2.15
import QtTest 1.15
import "../ui/Geo.js" as Geo
import "../ui/Timetable.js" as TT
import "../ui/Area.js" as Area
import "../ui/Info.js" as Info

TestCase {
    id: test
    name: "Timetable"

    property bool loaded: false
    property bool ok: false
    readonly property string day: "2026-12-10"

    function initTestCase() {
        TT.load(Qt.resolvedUrl("../ui/data/").toString(), function (result) {
            test.ok = result;
            test.loaded = true;
        });
        tryVerify(() => test.loaded, 20000);
        verify(ok && TT.ready());
        test.loaded = false;
        Area.load(Qt.resolvedUrl("../ui/data/").toString(), function (result) {
            test.ok = result;
            test.loaded = true;
        });
        tryVerify(() => test.loaded, 20000);
        verify(ok);
    }

    function near(actual, expected, tolerance, what) {
        verify(Math.abs(actual - expected) <= tolerance, what + ": " + actual + " not within " + tolerance + " of " + expected);
    }

    function got(fn) {
        var result = null, done = false;
        fn(function (value) {
            result = value;
            done = true;
        });
        tryVerify(() => done, 10000);
        return result;
    }

    function test_instants() {
        // 10:00 in Paris in winter is 09:00 UTC; the day after the change to
        // summer time it is 08:00 UTC.
        compare(TT.instant("2026-12-10", 600), Date.UTC(2026, 11, 10, 9, 0));
        compare(TT.instant("2027-03-28", 600), Date.UTC(2027, 2, 28, 8, 0));
        // Minutes past 24 h belong to the next morning.
        compare(TT.instant("2026-12-10", 1440 + 30), Date.UTC(2026, 11, 10, 23, 30));
        compare(TT.parisDate(Date.UTC(2026, 11, 10, 23, 30)), "2026-12-11");
        compare(TT.addDays("2026-12-31", 1), "2027-01-01");
        verify(TT.covers("2026-12-10"));
        verify(!TT.covers("2030-01-01"));
    }

    function test_find_by_number() {
        var r = got(done => TT.findByNumber("6107", test.day, done));
        compare(r.length, 1);
        compare(r[0].type, "TGV INOUI");
        compare(r[0].from, "Paris Gare de Lyon");
        compare(r[0].to, "Marseille Saint-Charles");
        var hours = (r[0].arr - r[0].dep) / 3600000;
        verify(hours > 2.8 && hours < 3.8, hours);
        compare(got(done => TT.findByNumber("6107", "2030-01-01", done)).length, 0);
        compare(got(done => TT.findByNumber("nope", test.day, done)).length, 0);
    }

    function test_find_between() {
        var paris = TT.searchStations("paris gare de lyon", 5)[0];
        var lyon = TT.searchStations("lyon part", 5)[0];
        compare(lyon.name, "Lyon Part Dieu");
        var r = got(done => TT.findBetween([paris.id], [lyon.id], test.day, done));
        var nums = r.map(x => x.num);
        verify(nums.indexOf("6603") >= 0 && nums.indexOf("6607") >= 0, nums);
        for (var i = 1; i < r.length; i++)
            verify(r[i].dep >= r[i - 1].dep);
        // The other direction lists other trains.
        var back = got(done => TT.findBetween([lyon.id], [paris.id], test.day, done));
        verify(back.every(x => x.fromId === lyon.id && x.toPos > x.fromPos));
        verify(back.map(x => x.num).indexOf("6603") < 0);
    }

    function test_station_search() {
        var m = TT.searchStations("marseille", 5);
        compare(m[0].name, "Marseille (toutes gares)");
        verify(m.some(x => x.name === "Marseille Saint-Charles"));
        // Accents and case do not matter.
        verify(TT.searchStations("nimes", 5).some(s => s.name.indexOf("Nîmes") === 0));
        compare(TT.searchStations("   ", 5).length, 0);
    }

    function test_journey_follows_the_track() {
        var r = got(done => TT.findByNumber("6107", test.day, done))[0];
        var jn = got(done => TT.journey({ row: r.row, day: r.day, fromPos: 0, toPos: 3 }, done));
        compare(jn.stops.length, 4);
        // Paris to Marseille by the high-speed line is about 750 km of
        // track, far more than the 660 km straight line.
        verify(jn.length > 700 && jn.length < 820, jn.length);
        near(jn.stops[0].km, 0, 1e-9, "start");
        near(jn.stops[3].km, jn.length, 1e-6, "end");
        for (var i = 1; i < jn.stops.length; i++)
            verify(jn.stops[i].km > jn.stops[i - 1].km);
        var a = TT.along(jn, 0);
        near(a.lat, jn.stops[0].lat, 0.02, "starts at Paris");
    }

    function test_state() {
        var r = got(done => TT.findByNumber("6107", test.day, done))[0];
        var jn = got(done => TT.journey({ row: r.row, day: r.day, fromPos: 0, toPos: 3 }, done));
        var s0 = jn.stops[0], s1 = jn.stops[1];
        var before = TT.state(jn, s0.dep - 600000, null);
        verify(before.before);
        compare(before.atStop, 0);
        var mid = TT.state(jn, (s0.dep + s1.arr) / 2, null);
        verify(mid.moving);
        verify(!mid.approx);
        compare(mid.next, 1);
        // Mid-way on the high-speed line: fast, the line's limit scaled down
        // to the slower schedule.
        verify(mid.speed > 200 && mid.speed <= 320, mid.speed);
        // Leaving Paris it is still slow: Paris to the high-speed line is
        // limited well below 300 km/h.
        var early = TT.state(jn, s0.dep + 6 * 60000, null);
        verify(early.speed < 200, early.speed);
        // Ten minutes late all along: where it was due ten minutes ago.
        var late = TT.state(jn, (s0.dep + s1.arr) / 2 + 600000, { delay: 10, at: -1 });
        near(late.km, mid.km, 1e-6, "delay shifts time");
        var after = TT.state(jn, jn.stops[3].arr + 60000, null);
        verify(after.after);
        near(after.km, jn.length, 1e-6, "arrived");
        var prev = -1;
        for (var t = s0.dep; t <= jn.stops[3].arr; t += 60000) {
            var k = TT.state(jn, t, null).km;
            verify(k >= prev - 1e-9);
            prev = k;
        }
    }

    function test_delay_recovery() {
        var r = got(done => TT.findByNumber("6107", test.day, done))[0];
        var jn = got(done => TT.journey({ row: r.row, day: r.day, fromPos: 0, toPos: 3 }, done));
        var s1 = jn.stops[1];
        var dwell = (s1.dep - s1.arr) / 60000;
        // Arrived at Avignon 7 min late: it leaves after the minimum stop,
        // and is less late from there.
        var c = TT.arrivedAt(jn, 1, s1.arr + 7 * 60000);
        compare(c.delay, 7);
        var times = TT.expected(jn, c);
        compare(times[1].arr, s1.arr + 7 * 60000);
        compare(times[1].dep, Math.max(s1.dep, s1.arr + (7 + Math.min(2, dwell)) * 60000));
        verify(times[2].arr - jn.stops[2].arr <= 7 * 60000);
        // Early arrival: it still waits for its departure time.
        var e = TT.expected(jn, TT.arrivedAt(jn, 1, s1.arr - 3 * 60000));
        compare(e[1].dep, s1.dep);
        compare(e[2].arr, jn.stops[2].arr);
        // Leaving 12 min late is exactly that, and never early.
        compare(TT.expected(jn, TT.leftAt(jn, 1, s1.dep + 12 * 60000))[1].dep, s1.dep + 12 * 60000);
        compare(TT.leftAt(jn, 1, s1.dep - 5 * 60000).delay, 0);
    }

    function test_boarding_rules() {
        var r = got(done => TT.findByNumber("6107", test.day, done))[0];
        // The terminus allows no boarding, the origin no alighting.
        compare(r.fromPos, 0);
        compare(r.toPos, 3);
        var paris = TT.searchStations("paris", 8);
        verify(paris[0].city && paris[0].name === "Paris (toutes gares)" && paris[0].ids.length > 3, JSON.stringify(paris[0]));
        var lyon = TT.searchStations("lyon", 8)[0];
        verify(lyon.city);
        var r2 = got(done => TT.findBetween(paris[0].ids, lyon.ids, test.day, done));
        verify(r2.length > 10, r2.length);
        verify(r2.some(x => x.num === "6603"));
    }

    function test_neighbour_number() {
        // 6106 does not run on that day; its companion 6107 does.
        var r = got(done => TT.findByNumber("6106", test.day, done));
        if (r.length > 0 && !r[0].neighbour)
            return;
        verify(r.length > 0 && r[0].neighbour);
        compare(r[0].num, "6107");
    }

    function test_city_groups_stay_local() {
        // "Aix" must not join Aix-en-Provence and Aix-les-Bains.
        var aix = TT.searchStations("aix", 8).filter(x => x.city);
        aix.forEach(function (g) {
            var names = g.ids.map(i => TT.station(i).name);
            verify(!(names.some(n => n.indexOf("Provence") >= 0) && names.some(n => n.indexOf("Bains") >= 0)), names);
        });
        var lyon = TT.searchStations("lyon", 8)[0];
        verify(lyon.ids.every(i => !/routi/i.test(TT.station(i).name)));
    }

    function test_between_lists_each_train_once() {
        var lyon = TT.searchStations("lyon", 8)[0], paris = TT.searchStations("paris", 8)[0];
        var r = got(done => TT.findBetween(lyon.ids, paris.ids, test.day, done));
        var keys = r.map(x => x.row + "|" + x.day);
        compare(keys.length, keys.filter((k, i) => keys.indexOf(k) === i).length);
        // No coach in the timetable.
        verify(r.every(x => x.type !== "Car"));
    }

    function test_here_now_never_goes_back() {
        var r = got(done => TT.findByNumber("6107", test.day, done))[0];
        var jn = got(done => TT.journey({ row: r.row, day: r.day, fromPos: 0, toPos: 3 }, done));
        var s1 = jn.stops[1];
        // Arrived 10 min late at Avignon, then recovered at the stop.
        var calib = TT.arrivedAt(jn, 1, s1.arr + 10 * 60000);
        var t = (TT.expected(jn, calib)[1].dep + TT.expected(jn, calib)[2].arr) / 2;
        var here = TT.state(jn, t, calib);
        // Saying "it is where the model already puts it" keeps it there.
        var again = Info.calibAtKm(jn, here.km, t, "test");
        near(TT.state(jn, t, again).km, here.km, 0.5, "same place");
    }

    function test_decode64() {
        compare(TT.decode64("AQL/"), [1, 2, 255]);
        compare(TT.decode64("AA=="), [0]);
    }

    function test_run_profile() {
        near(TT.runFraction(0.5, 0.2), 0.5, 1e-9, "symmetric");
        near(TT.runFraction(0.2 - 1e-9, 0.2), TT.runFraction(0.2 + 1e-9, 0.2), 1e-6, "continuous");
        compare(TT.runFraction(1, 0.3), 1);
        compare(TT.runFraction(-1, 0.3), 0);
    }

    function test_night_train() {
        var r = got(done => TT.findByNumber("3731", test.day, done));
        var own = r.filter(x => x.day === test.day);
        compare(own.length, 1);
        // It arrives the next morning.
        compare(TT.parisDate(own[0].arr), "2026-12-11");
        // Found on the arrival date too, with its running day.
        var next = got(done => TT.findByNumber("3731", "2026-12-11", done));
        verify(next.some(x => x.day === test.day), JSON.stringify(next.map(x => x.day)));
    }

    function test_area_below() {
        var lyon = Area.below(45.76, 4.86);
        compare(lyon.department, "Rhône");
        compare(lyon.region, "Auvergne-Rhône-Alpes");
        compare(Area.label(lyon), "Rhône (Auvergne-Rhône-Alpes)");
        compare(Area.below(48.86, 2.35).department, "Paris");
        compare(Area.below(46.2, 6.14).country, "Suisse");
        var n = Area.near(45.76, 4.86, 20, 10);
        verify(n.length > 0 && n[0].distance < 5, JSON.stringify(n[0]));
        for (var i = 1; i < n.length; i++)
            verify(n[i].distance >= n[i - 1].distance);
    }

    function test_notable_points() {
        var r = got(done => TT.findByNumber("6107", test.day, done))[0];
        var jn = got(done => TT.journey({ row: r.row, day: r.day, fromPos: 0, toPos: 3 }, done));
        var t0 = Date.now();
        var ev = Area.notable(jn);
        console.log("notable: " + ev.length + " events in " + (Date.now() - t0) + " ms");
        verify(ev.some(e => e.text.indexOf("Région Provence-Alpes-Côte d'Azur") === 0), ev.map(e => e.text));
        verify(ev.some(e => e.kind === "station"));
        // The high-speed line bypasses Lyon: no Lyon station on the way, and
        // nothing called "routière".
        verify(!ev.some(e => e.text.indexOf("Lyon Part Dieu") >= 0), ev.map(e => e.text));
        verify(!ev.some(e => /routi/i.test(e.text)));
        for (var i = 1; i < ev.length; i++)
            verify(ev[i].km >= ev[i - 1].km);
    }
}
