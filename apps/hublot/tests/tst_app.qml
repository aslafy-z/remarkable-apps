import QtQuick 2.15
import QtTest 1.15
import "../ui"
import "../ui/Geo.js" as Geo

// Drives the real Main.qml at the tablet resolution and saves one picture
// per view in shots/ (ignored by git) to check the layout by eye.
Item {
    id: window
    width: 1404
    height: 1872

    // 2026-12-04 14:00 UTC: four and a half hours into a Paris-Tokyo flight
    // that left at 10:25 Paris time.
    readonly property real testNow: Date.UTC(2026, 11, 4, 14, 0)
    readonly property var paperFlight: ({
        id: "t1", num: "AF123", dep: "LFPG", arr: "RJAA", via: [], date: "2026-12-04", time: "1025",
        mode: "block", block: 725, arrTime: "", shift: 0, calib: "", calD: 0
    })

    Main {
        id: app
        width: window.width
        height: window.height
        settingsFile: "/tmp/hublot-test-" + Date.now() + ".ini"
        fixedNow: window.testNow
        dataUrl: Qt.resolvedUrl("../ui/data/")
    }

    TestCase {
        id: test
        name: "App"
        when: windowShown

        function shot(name) {
            waitForRendering(app);
            wait(50);
            var dir = Qt.resolvedUrl("../shots/").toString().replace("file://", "");
            grabImage(app).save(dir + name + ".png");
        }

        function child(name) {
            var c = findChild(app, name);
            verify(c !== null, "no " + name);
            return c;
        }

        function tap(name, scope) {
            var c = findChild(scope || app, name);
            verify(c !== null, "no " + name);
            tryVerify(() => c.visible && c.enabled, 2000, name + " not usable");
            // Rows and columns place a child that just appeared on the next
            // polish; a click before that hits whatever was there.
            if (c.parent && isPolishScheduled(c.parent))
                tryVerify(() => !isPolishScheduled(c.parent));
            waitForRendering(app);
            mouseClick(c);
        }

        function initTestCase() {
            tryVerify(() => app.dataReady, 20000);
        }

        function init() {
            app.flights = [window.paperFlight];
            app.activeId = "t1";
            app.zoom = "route";
            app.editing = false;
            app.takeoffEntry = false;
            app.fixedNow = window.testNow;
            app.now = window.testNow;
            app.refresh();
            app.show("map");
        }

        function test_01_map_route() {
            verify(app.resolved !== null);
            compare(app.view, "map");
            var info = app.info;
            compare(info.st.phase, "croisière");
            verify(info.leftValue.indexOf("≈ 7 h") === 0, info.leftValue);
            compare(info.arrValue, "≈ 06:30");
            verify(info.arrDetail.indexOf("J+1") === 0, info.arrDetail);
            verify(info.above.indexOf("Au-dessus de : ") === 0, info.above);
            shot("01-map-route");
        }

        function test_02_map_region() {
            tap("zoomButton");
            compare(app.zoom, "region");
            shot("02-map-region");
        }

        function test_03_below() {
            tap("tabBelow");
            compare(app.view, "below");
            verify(app.info.timeline.length > 3);
            shot("03-below");
        }

        function test_04_clocks() {
            tap("tabClocks");
            compare(app.view, "clocks");
            compare(app.info.clockDep.time, "15:00");
            compare(app.info.clockArr.time, "23:00");
            shot("04-clocks");
        }

        function test_05_flights() {
            tap("tabFlights");
            compare(app.view, "flights");
            shot("05-flights");
        }

        function test_06_swipes() {
            compare(app.view, "map");
            mouseDrag(app, 900, 900, -500, 0, Qt.LeftButton, Qt.NoModifier, 20);
            tryCompare(app, "view", "below");
            mouseDrag(app, 400, 900, 500, 0, Qt.LeftButton, Qt.NoModifier, 20);
            tryCompare(app, "view", "map");
            var closed = false;
            app.close.connect(() => closed = true);
            mouseDrag(app, 600, 1860, 0, -700, Qt.LeftButton, Qt.NoModifier, 20);
            verify(closed);
        }

        function test_07_guided_new_flight() {
            app.show("flights");
            tap("newButton");
            verify(app.editing);
            var kb = child("editorKeyboard");
            tryVerify(() => kb.visible);
            tap("key-c");
            tap("key-d");
            tap("key-g");
            shot("06-search");
            tap("result-0");
            tryVerify(() => kb.draft === "");
            tap("key-n");
            tap("key-r");
            tap("key-t");
            tap("result-0");
            var pad = child("editorKeypad");
            tryVerify(() => pad.visible);
            for (var d of "1025")
                tap("digit-" + d);
            tryVerify(() => pad.draft === "");
            for (var e of "120")
                tap("digit-" + e);
            shot("07-keypad");
            tap("digit-5");
            tryVerify(() => !pad.visible && !kb.visible);
            var ed = child("editor");
            compare(ed.flight.dep, "LFPG");
            compare(ed.flight.arr, "RJAA");
            compare(ed.flight.time, "1025");
            compare(ed.flight.block, 725);
            shot("08-editor");
            tap("editorSave");
            verify(!app.editing);
            compare(app.flights.length, 2);
            compare(app.view, "map");
        }

        function test_08_takeoff_recalibration() {
            tap("takeoffButton");
            var pad = child("takeoffPad");
            verify(pad.visible);
            compare(pad.draft, "1500");
            // Took off at 10:52 Paris time instead of the modelled 10:40.
            pad.draft = "1052";
            shot("09-takeoff");
            tap("keypadOk", pad);
            verify(!pad.visible);
            compare(app.activeFlight.shift, 12);
            verify(app.info.calib.indexOf("recalé : décollage 10:52") === 0, app.info.calib);
            compare(app.info.arrValue, "≈ 06:42");
        }

        function test_09_recalibrate_on_crossing() {
            tap("tabBelow");
            var below = child("belowView");
            var idx = below.nextIndex;
            var row = child("event-" + idx);
            mouseClick(row);
            compare(below.armed, idx);
            mouseClick(child("event-" + idx));
            // The aircraft is now exactly on that crossing.
            tryVerify(() => Math.abs(app.info.st.flown - app.info.timeline[idx].d) < 1);
            verify(app.activeFlight.calib !== "");
        }

        function test_10_before_departure_and_after_arrival() {
            app.fixedNow = Date.UTC(2026, 11, 4, 8, 0);
            app.now = app.fixedNow;
            compare(app.info.leftCaption, "Départ dans");
            compare(app.info.leftValue, "1 h 25");
            verify(app.info.above.indexOf("Au sol") === 0);
            app.fixedNow = Date.UTC(2026, 11, 4, 23, 0);
            app.now = app.fixedNow;
            compare(app.info.leftCaption, "Arrivé depuis");
            compare(app.info.st.phase, "arrivé");
            shot("10-arrived");
        }

        function test_12_cold_start_with_saved_flights() {
            // Flights saved by an earlier session are listed by name once the
            // data has loaded, not as "… → …".
            var file = "/tmp/hublot-cold-" + Date.now() + ".ini";
            var writer = Qt.createQmlObject('import Qt.labs.settings 1.0; Settings { fileName: "' + file + '"; category: "hublot"; property string flights; property string activeId }', test);
            writer.flights = JSON.stringify([window.paperFlight]);
            writer.activeId = "t1";
            writer.sync();
            // Settings writes from a timer: wait until the file holds the flight.
            tryVerify(() => {
                var xhr = new XMLHttpRequest();
                xhr.open("GET", "file://" + file, false);
                xhr.send();
                return xhr.responseText.indexOf("LFPG") >= 0;
            }, 5000);
            writer.destroy();
            var cold = Qt.createComponent("../ui/Main.qml").createObject(window, {
                width: window.width, height: window.height, settingsFile: file,
                fixedNow: window.testNow, dataUrl: Qt.resolvedUrl("../ui/data/")
            });
            tryVerify(() => cold.dataReady, 20000);
            compare(cold.flights.length, 1);
            compare(cold.view, "map");
            cold.show("flights");
            var row = findChild(cold, "flight-0");
            tryVerify(() => row !== null && row.visible);
            var title = row.children[2].children[0].text;
            verify(title.indexOf("CDG → NRT") >= 0, title);
            cold.destroy();
        }

        function test_13_cold_start_in_region_zoom() {
            app.zoom = "region";
            app.show("flights");
            app.resolved = null;
            app.info = null;
            app.refresh();
            app.show("map");
            var canvas = child("mapCanvas");
            verify(canvas.view !== null);
            verify(canvas.regionCentre !== null);
        }

        function test_11_via_and_pacific() {
            app.flights = [{
                id: "t2", num: "QF12", dep: "KLAX", arr: "YSSY", via: [], date: "2026-12-04", time: "2240",
                mode: "arrival", block: 0, arrTime: "0835", shift: 0, calib: "", calD: 0
            }];
            app.activeId = "t2";
            app.fixedNow = Date.UTC(2026, 11, 5, 13, 0);
            app.now = app.fixedNow;
            app.refresh();
            app.show("map");
            verify(app.resolved !== null);
            // Arrival two days later by the calendar: the date line.
            compare(app.resolved.dayShift, 2);
            shot("11-pacific");
            app.zoom = "region";
            shot("12-pacific-region");
        }
    }
}
