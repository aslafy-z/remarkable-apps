import QtQuick 2.15
import QtTest 1.15
import "../ui"
import "../ui/Timetable.js" as TT

// Drives the real Main.qml at the tablet resolution and saves one picture
// per view in shots/ (ignored by git) to check the layout by eye.
Item {
    id: window
    width: 1404
    height: 1872

    // 2026-12-10 10:30 in Paris: TGV 6107 left Paris Gare de Lyon at 09:38.
    readonly property real testNow: Date.UTC(2026, 11, 10, 9, 30)

    Main {
        id: app
        width: window.width
        height: window.height
        settingsFile: "/tmp/voie-test-" + Date.now() + ".ini"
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

        function child(name, scope) {
            var c = findChild(scope || app, name);
            verify(c !== null, "no " + name);
            return c;
        }

        function tap(name, scope) {
            var c = findChild(scope || app, name);
            verify(c !== null, "no " + name);
            tryVerify(() => c.visible && c.enabled, 3000, name + " not usable");
            if (c.parent && isPolishScheduled(c.parent))
                tryVerify(() => !isPolishScheduled(c.parent));
            waitForRendering(app);
            mouseClick(c);
        }

        function initTestCase() {
            tryVerify(() => app.dataReady, 30000);
            tryVerify(() => app.areaReady, 30000);
        }

        function test_01_add_by_number() {
            compare(app.view, "trains");
            shot("01-empty");
            tap("byNumber");
            var pad = child("numberPad");
            tryVerify(() => pad.visible);
            for (var d of "6107")
                tap("digit-" + d, pad);
            tap("keypadOk", pad);
            var picker = child("picker");
            tryVerify(() => picker.step === "results" && !picker.searching);
            compare(picker.results.length, 1);
            shot("02-results");
            tap("train-0");
            tryVerify(() => picker.step === "stops" && picker.jn !== null);
            tap("setTo");
            tap("pick-1");
            compare(picker.record.toPos, 1);
            shot("03-stops");
            tap("pickerSave");
            tryVerify(() => app.view === "trajet" && app.info !== null, 5000);
            compare(app.active.num, "6107");
            compare(app.active.to, "Avignon TGV");
        }

        function test_02_trajet() {
            app.show("trajet");
            verify(app.info.st.moving);
            verify(app.info.mainCaption.indexOf("Arrivée Avignon") === 0, app.info.mainCaption);
            shot("04-trajet");
            app.zoom = "region";
            shot("05-region");
            app.zoom = "trajet";
        }

        function test_03_arrets_dessous() {
            tap("tabArrets");
            shot("06-arrets");
            tap("tabDessous");
            verify(app.info.timeline.length > 0);
            shot("07-dessous");
        }

        function test_04_delay() {
            tap("delayButton");
            var pad = child("delayPad");
            tap("digit-1", pad);
            tap("digit-5", pad);
            shot("08-delay");
            tap("keypadOk", pad);
            compare(app.active.calib.delay, 15);
            app.show("trajet");
            compare(app.info.delay, 15);
            shot("09-trajet-late");
            tap("delayButton");
            tap("keypadCancel", child("delayPad"));
        }

        function test_05_by_stations() {
            app.show("trains");
            tap("byStations");
            var kb = child("stationKeyboard");
            tryVerify(() => kb.visible);
            for (var c of "lyon")
                tap("key-" + c, kb);
            shot("10-search");
            tap("result-0", kb);
            for (var e of "paris")
                tap("key-" + e, kb);
            tap("result-0", kb);
            var picker = child("picker");
            tryVerify(() => picker.step === "results" && !picker.searching);
            verify(picker.results.length > 5);
            shot("11-between");
            tap("pickerCancel");
            verify(!picker.visible);
            shot("12-trains");
        }

        function test_06_swipes_and_close() {
            app.show("trajet");
            mouseDrag(app, 900, 900, -500, 0, Qt.LeftButton, Qt.NoModifier, 20);
            tryCompare(app, "view", "arrets");
            mouseDrag(app, 400, 900, 500, 0, Qt.LeftButton, Qt.NoModifier, 20);
            tryCompare(app, "view", "trajet");
            var closed = false;
            app.close.connect(() => closed = true);
            mouseDrag(app, 600, 1860, 0, -700, Qt.LeftButton, Qt.NoModifier, 20);
            verify(closed);
        }
    }
}
