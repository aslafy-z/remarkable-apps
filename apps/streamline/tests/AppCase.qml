import QtQuick 2.15
import QtTest 1.2

// Shared checks of tst_app.qml and tst_ledger.qml: the sync label of the
// header online and offline, the offline start, and the two ways to close.
// The tests run in name order and share the mock server's offline switch.
TestCase {
    id: tc
    when: windowShown

    // Set by the test file.
    property Item scene
    property Loader loader
    property Loader second
    property string mainUrl
    property string base
    property SignalSpy closed
    readonly property string mock: "http://127.0.0.1:18380"
    readonly property var app: loader.item

    function setOffline(on) {
        var done = false;
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () { if (xhr.readyState === XMLHttpRequest.DONE) done = true; };
        xhr.open("GET", mock + "/__offline?on=" + (on ? 1 : 0));
        xhr.send();
        tryVerify(function () { return done; }, 3000);
    }

    function headerText(item) { return findChild(item, "syncText").text; }

    function stamp(at) { return Qt.formatTime(new Date(at * 1000), "hh:mm"); }

    function swipe(x, y, dx, dy) {
        mousePress(scene, x, y);
        mouseMove(scene, x + dx / 3, y + dy / 3);
        mouseMove(scene, x + 2 * dx / 3, y + 2 * dy / 3);
        mouseMove(scene, x + dx, y + dy);
        mouseRelease(scene, x + dx, y + dy);
    }

    function cleanupTestCase() { setOffline(false); }

    function test_a_header_shows_synchro_online() {
        tryVerify(function () { return app.phase === "ready" && !app.loading && app.syncedAt > 0; }, 10000);
        verify(!app.offline);
        verify(/^synchro \d\d:\d\d$/.test(app.syncLabel), app.syncLabel);
        compare(app.syncLabel, "synchro " + stamp(app.syncedAt));
        verify(headerText(app).indexOf("synchro " + stamp(app.syncedAt)) >= 0, headerText(app));
    }

    function test_b_header_shows_offline_from_the_cache() {
        var first = app.syncedAt;
        setOffline(true);
        app.reload();
        tryVerify(function () { return app.offline && !app.loading; }, 10000);
        compare(app.syncLabel, "hors ligne · " + stamp(app.syncedAt));
        verify(app.syncedAt <= first + 60, "cached copy is older than the first fetch");
        verify(headerText(app).indexOf("hors ligne · " + stamp(app.syncedAt)) >= 0, headerText(app));
        verify(app.homeData.info !== null);
    }

    function test_c_start_offline_shows_the_cached_copy() {
        second.setSource(mainUrl, { base: base });
        var other = second.item;
        tryVerify(function () { return other.phase === "ready" && other.offline && !other.loading; }, 10000);
        verify(other.homeData.info !== null);
        verify(other.homeData.stats !== null);
        verify(headerText(other).indexOf("hors ligne · ") >= 0, headerText(other));
        second.source = "";
        setOffline(false);
        app.reload();
        tryVerify(function () { return !app.offline && !app.loading; }, 10000);
        verify(headerText(app).indexOf("synchro ") >= 0, headerText(app));
    }

    // Main.qml holds no AppLoad endpoint, so nothing can call terminate():
    // both ways to close only emit close(), at once.
    function test_d_close_button_closes() {
        verify(findChild(app, "appload") === null);
        closed.clear();
        mouseClick(findChild(app, "closeButton"));
        compare(closed.count, 1);
        wait(300);
        compare(closed.count, 1);
    }

    function test_e_edge_swipe_closes() {
        verify(findChild(app, "appload") === null);
        closed.clear();
        swipe(700, scene.height - 10, 0, -400);
        compare(closed.count, 1);
        wait(300);
        compare(closed.count, 1);
    }
}
