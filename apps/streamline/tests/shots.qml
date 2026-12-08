import QtQuick 2.15
import QtQuick.Window 2.15
import "../ui" as App

// Renders the client at the tablet's resolution and saves one screenshot per
// screen. Arguments after "--": output directory, companion port.
Window {
    id: win
    width: 1404
    height: 1872
    visible: true

    readonly property var args: Qt.application.arguments
    readonly property string out: args[args.length - 2]
    readonly property string port: args[args.length - 1]

    property int step: 0
    // The harness pairs the companion once the first screenshot exists, so
    // the second step waits for the client to leave the pairing screen.
    property var plan: [
        ["pairing", function () {}],
        ["home", function () {}],
        ["queue", function () { app.show("activity", "queue") }],
        ["queue-detail", function () { app.openSheet(app.pageRows[2].detail) }],
        ["history", function () { app.show("activity", "history") }],
        ["events", function () { app.show("activity", "events") }],
        ["transcodes", function () { app.show("activity", "transcodes") }],
        ["torrents", function () { app.show("torrents", "all") }],
        ["torrent-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["movies", function () { app.show("library", "movies") }],
        ["movies-2", function () { app.turn(1) }],
        ["movie-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["keyboard", function () { app.show("library", "movies"); app.typing = true }],
        ["search", function () { app.typing = false; app.query = "the"; app.reload() }],
        ["series", function () { app.show("library", "series") }],
        ["series-detail", function () { app.openSheet(app.pageRows[3].detail) }],
        ["episodes", function () { app.run(app.sheet.actions[0]) }],
        ["episode-detail", function () { app.openSheet(app.pageRows[2].detail) }],
        ["music", function () { app.show("library", "music") }],
        ["books", function () { app.show("library", "books") }],
        ["requests", function () { app.show("requests", "pending") }],
        ["request-armed", function () { app.openSheet(app.pageRows[0].detail); app.run(app.sheet.actions[1]) }],
        ["status", function () { app.show("system", "status") }],
        ["jobs", function () { app.show("system", "jobs") }],
        ["indexers", function () { app.show("system", "indexers") }],
        ["settings", function () { app.show("system", "settings") }],
        ["settings-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["users", function () { app.show("system", "users") }],
        ["stats", function () { app.show("system", "stats") }]
    ]

    function next() {
        if (step >= plan.length) { Qt.quit(); return; }
        if (step === 1 && app.phase !== "ready") { wait.restart(); return; }
        // A step that opens a row fails on an empty list: the screenshot
        // then shows the empty state.
        try { plan[step][1](); } catch (e) { console.log("step " + plan[step][0] + ": " + e); }
        settle.restart();
    }

    App.Main {
        id: app
        base: "http://127.0.0.1:" + win.port
    }

    Timer { interval: 500; running: true; onTriggered: win.next() }
    Timer { id: wait; interval: 300; onTriggered: win.next() }
    Timer {
        id: settle
        interval: 1500
        onTriggered: {
            var name = (win.step < 9 ? "0" : "") + (win.step + 1) + "-" + win.plan[win.step][0] + ".png";
            app.grabToImage(function (result) {
                result.saveToFile(win.out + "/" + name);
                win.step++;
                win.next();
            });
        }
    }
}
