import QtQuick 2.15
import QtQuick.Window 2.15

// Renders a UI variant from its staging directory at the tablet's resolution
// and saves one screenshot per screen. Arguments after "--": staging
// directory, output directory, companion port.
Window {
    id: win
    width: 1404
    height: 1872
    visible: true

    readonly property var args: Qt.application.arguments
    readonly property string stage: args[args.length - 3]
    readonly property string out: args[args.length - 2]
    readonly property string port: args[args.length - 1]
    readonly property var app: loader.item

    property int step: 0
    // Name, action and, for the steps that depend on the script around this
    // harness, the state to wait for. The script starts the companion after
    // the first screenshot and pairs it after the second.
    property var plan: [
        ["starting", function () {}, function () { return app.phase === "starting" }],
        ["pairing", function () {}, function () { return app.phase === "pairing" }],
        ["home", function () {}, function () { return app.phase === "ready" }],
        ["queue", function () { app.show("activity", "queue") }],
        ["queue-detail", function () { app.openSheet(app.pageRows[2].detail) }],
        ["queue-toast", function () { app.run(app.sheet.actions[0]) }],
        ["history", function () { app.toast = ""; app.show("activity", "history") }],
        ["history-detail", function () { app.openSheet(app.pageRows[15].detail) }],
        ["events", function () { app.show("activity", "events") }],
        ["pending", function () { app.show("activity", "pending") }],
        ["transcodes", function () { app.show("activity", "transcodes") }],
        ["torrents", function () { app.show("torrents", "all") }],
        ["torrent-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["torrent-armed", function () { app.run(app.sheet.actions[1]) }],
        ["movies", function () { app.show("library", "movies") }],
        ["movies-2", function () { app.turn(1) }],
        ["movie-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["movies-wanted", function () { app.pick("wanted") }],
        ["keyboard", function () { app.show("library", "movies"); app.typing = true }],
        ["search", function () { app.search("the") }],
        ["series", function () { app.show("library", "series") }],
        ["series-detail", function () { app.openSheet(app.pageRows[3].detail) }],
        ["episodes", function () { app.run(app.sheet.actions[0]) }],
        ["episode-detail", function () { app.openSheet(app.pageRows[2].detail) }],
        ["music", function () { app.show("library", "music") }],
        ["books", function () { app.show("library", "books") }],
        ["recent", function () { app.show("library", "recent") }],
        ["missing", function () { app.show("library", "missing") }],
        ["requests", function () { app.show("requests", "pending") }],
        ["request-armed", function () { app.openSheet(app.pageRows[0].detail); app.run(app.sheet.actions[1]) }],
        ["status", function () { app.show("system", "status") }],
        ["status-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["jobs", function () { app.show("system", "jobs") }],
        ["indexers", function () { app.show("system", "indexers") }],
        ["clients", function () { app.show("system", "clients") }],
        ["servers", function () { app.show("system", "servers") }],
        ["settings", function () { app.show("system", "settings") }],
        ["settings-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["users", function () { app.show("system", "users") }],
        ["stats", function () { app.show("system", "stats") }]
    ]

    function begin() {
        plan[step][1]();
        poll.start();
    }

    Loader {
        id: loader
        anchors.fill: parent
        Component.onCompleted: setSource("file://" + win.stage + "/ui/Main.qml", { base: "http://127.0.0.1:" + win.port })
        onLoaded: win.begin()
    }

    Timer {
        id: poll
        interval: 150
        repeat: true
        onTriggered: {
            var ready = win.plan[win.step][2];
            if ((ready && !ready()) || win.app.loading || win.app.busy) return;
            stop();
            settle.start();
        }
    }
    // Lets the answers that follow the first one arrive and be drawn.
    Timer {
        id: settle
        interval: 700
        onTriggered: {
            var name = (win.step < 9 ? "0" : "") + (win.step + 1) + "-" + win.plan[win.step][0] + ".png";
            loader.item.grabToImage(function (result) {
                result.saveToFile(win.out + "/" + name);
                win.step++;
                if (win.step >= win.plan.length) Qt.quit();
                else win.begin();
            });
        }
    }
    Timer {
        interval: 120000
        running: true
        onTriggered: {
            console.error("shots: stuck at step " + win.plan[win.step][0]);
            Qt.exit(1);
        }
    }
}
