import QtQuick 2.15
import QtTest 1.2

// The whole app against recorded answers: cache, offline start, places,
// views and gestures.
Item {
    id: scene
    width: 1404
    height: 1872

    property bool offline: false
    property var requests: []
    property string settingsFile: ""

    function fake(url, done) {
        requests.push(url);
        if (offline) {
            done(0, "");
            return;
        }
        const file = url.indexOf("geocoding") >= 0 ? "geocode.json" : "forecast.json";
        const xhr = new XMLHttpRequest();
        xhr.onreadystatechange = () => {
            if (xhr.readyState === XMLHttpRequest.DONE)
                done(200, xhr.responseText);
        };
        xhr.open("GET", Qt.resolvedUrl("fixtures/" + file));
        xhr.send();
    }

    Component {
        id: appComponent
        Loader {
            anchors.fill: parent
        }
    }

    property var loader: null
    readonly property var app: loader ? loader.item : null

    function start() {
        if (loader)
            loader.destroy();
        loader = appComponent.createObject(scene);
        loader.setSource(Qt.resolvedUrl("../ui/Main.qml"), {
            settingsFile: settingsFile,
            http: fake,
            fixedNow: 1796184000 * 1000 + 7 * 60 * 1000
        });
        return loader.item;
    }

    TestCase {
        name: "App"
        when: windowShown

        property int run: 0

        function init() {
            run++;
            scene.settingsFile = Qt.resolvedUrl("../build/test-settings/" + Date.now() + "-" + run + ".ini").toString().replace("file://", "");
            scene.offline = false;
            scene.requests = [];
        }

        // Settings are written when their object goes away, as when AppLoad
        // unloads the app: the old instance is gone before the next starts.
        function restart() {
            scene.loader.destroy();
            scene.loader = null;
            wait(50);
            return scene.start();
        }

        function cleanup() {
            if (scene.loader)
                scene.loader.destroy();
            scene.loader = null;
        }

        function test_first_start_shows_paris_and_fetches() {
            const app = scene.start();
            compare(app.place.name, "Paris");
            tryVerify(() => app.forecast !== null, 3000);
            compare(app.error, "");
            compare(scene.requests.length, 1);
            verify(scene.requests[0].indexOf("latitude=48.8534") > 0);
        }

        function test_cache_is_used_offline() {
            let app = scene.start();
            tryVerify(() => app.forecast !== null, 3000);
            scene.offline = true;
            app = restart();
            // Fresh cache: shown, and no new request.
            verify(app.forecast !== null);
            compare(scene.requests.length, 1);
            app.refresh(true);
            tryCompare(app, "error", "pas de réseau");
            verify(app.forecast !== null);
            verify(findChild(app, "status").text.indexOf("hors ligne · ") > 0, findChild(app, "status").text);
        }

        function test_offline_without_cache() {
            scene.offline = true;
            const app = scene.start();
            tryCompare(app, "error", "pas de réseau");
            compare(app.forecast, null);
        }

        function test_add_move_remove_place_persists() {
            let app = scene.start();
            tryVerify(() => app.forecast !== null, 3000);
            app.go("places");
            mouseClick(findChild(app, "addPlace"));
            compare(app.view, "search");
            for (const k of ["l", "y", "o", "n"])
                mouseClick(findChild(app, "key-" + k));
            compare(app.draft, "lyon");
            tryCompare(app, "searchState", "done", 3000);
            mouseClick(findChild(app, "result-0"));
            compare(app.view, "now");
            compare(app.place.name, "Lyon");
            compare(app.places.length, 2);
            tryVerify(() => app.forecast !== null, 3000);

            // Restart: both places and the choice survive.
            app = restart();
            compare(app.places.length, 2);
            compare(app.place.name, "Lyon");

            app.movePlaceUp(1);
            compare(app.places[0].name, "Lyon");
            compare(app.place.name, "Lyon");
            app.removePlace(1);
            compare(app.places.length, 1);
            compare(app.place.name, "Lyon");
            app.removePlace(0);
            compare(app.places.length, 1);
        }

        function test_rail_and_drill_down() {
            const app = scene.start();
            tryVerify(() => app.forecast !== null, 3000);
            mouseClick(findChild(app, "railHours"));
            compare(app.view, "hours");
            mouseClick(findChild(app, "railDays"));
            compare(app.view, "days");
            app.openDay(3);
            compare(app.view, "day");
            mouseClick(findChild(app, "railBack"));
            compare(app.view, "days");
        }

        function swipe(app, x, y, dx, dy) {
            mousePress(app, x, y);
            for (let i = 1; i <= 6; i++)
                mouseMove(app, x + dx * i / 6, y + dy * i / 6);
            mouseRelease(app, x + dx, y + dy);
        }

        function test_swipes_turn_views_and_close() {
            const app = scene.start();
            tryVerify(() => app.forecast !== null, 3000);
            swipe(app, 900, 900, -500, 0);
            compare(app.view, "hours");
            swipe(app, 900, 900, -500, 0);
            compare(app.view, "days");
            swipe(app, 400, 900, 500, 0);
            compare(app.view, "hours");
            swipe(app, 600, 900, 0, 400);
            compare(app.view, "now");
            app.openDay(2);
            swipe(app, 900, 900, -500, 0);
            compare(app.dayIndex, 3);
            swipe(app, 400, 900, 500, 0);
            compare(app.view, "days");
            const closed = signalSpy.createObject(scene, { target: app, signalName: "close" });
            swipe(app, 600, 1860, 0, -700);
            compare(closed.count, 1);
        }

        property Component signalSpy: SignalSpy {}
    }
}
