import QtQuick 2.15
import QtQuick.Window 2.15

// Renders each screen at the tablet's resolution and saves a PNG of it.
// Usage: qml tests/shots.qml -- <live 0|1> <output directory>
Window {
    id: win

    width: 1404
    height: 1872
    visible: true

    readonly property var args: Qt.application.arguments
    readonly property string out: args[args.length - 1]
    readonly property bool live: args[args.length - 2] === "1"
    readonly property string fixtures: Qt.resolvedUrl("fixtures/")
    property bool offline: false

    // Serves the recorded answers instead of the network.
    function fake(url, done) {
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
        xhr.open("GET", win.fixtures + file);
        xhr.send();
    }

    Loader {
        id: loader
        anchors.fill: parent
    }

    readonly property var app: loader.item

    property int step: 0
    readonly property var steps: [
        ["01-now", () => app.go("now")],
        ["02-hours", () => app.go("hours")],
        ["03-days", () => app.go("days")],
        ["04-day", () => app.openDay(1)],
        ["05-search", () => {
            app.go("places");
            app.go("search");
            app.edit("lyon");
        }],
        ["06-places", () => {
            app.addPlace(app.results[0]);
            app.go("places");
        }],
        ["07-lyon-now", () => app.go("now")],
        ["08-offline", () => {
            win.offline = true;
            app.choosePlace(0);
            app.refresh(true);
        }]
    ]

    // Runs one step, waits for the answers to arrive, saves the screen,
    // then goes on with the next step.
    Timer {
        id: tick
        interval: win.live ? 4000 : 1200
        onTriggered: {
            if (!win.app) {
                console.log("Main.qml did not load");
                Qt.exit(1);
                return;
            }
            const name = win.steps[win.step][0];
            win.app.grabToImage(r => {
                r.saveToFile(win.out + "/" + name + ".png");
                win.step++;
                if (win.step === win.steps.length) {
                    Qt.quit();
                    return;
                }
                win.steps[win.step][1]();
                tick.start();
            });
        }
    }

    Component.onCompleted: {
        const props = { settingsFile: out + "/meteo-test.ini" };
        if (!live) {
            props.http = fake;
            // Fixed clock: the time the recorded forecast was made.
            props.fixedNow = 1796184000 * 1000 + 7 * 60 * 1000;
        }
        loader.setSource("../ui/Main.qml", props);
        Qt.callLater(() => {
            win.steps[0][1]();
            tick.start();
        });
    }
}
