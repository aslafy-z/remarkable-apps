import QtQuick 2.15
import QtQuick.Window 2.15

// Renders the app at the tablet's resolution and saves one screenshot per
// screen. Arguments after "--": output directory, companion port. The
// script around this harness starts the companion after the first
// screenshot and pairs it after the second.
Window {
    id: win
    width: 1404
    height: 1872
    visible: true

    readonly property var args: Qt.application.arguments
    readonly property string out: args[args.length - 2]
    readonly property string port: args[args.length - 1]
    readonly property var app: loader.item

    function rowOf(pred) {
        for (var i = 0; i < app.pageRows.length; i++) if (pred(app.pageRows[i])) return i;
        return 0;
    }

    property int step: 0
    // Name, action and, optionally, the state to wait for.
    property var plan: [
        ["starting", function () {}, function () { return app.phase === "starting" }],
        ["pairing", function () {}, function () { return app.phase === "pairing" && app.link.pair_url }],
        ["home", function () {}, function () { var h = app.homeData; return app.phase === "ready" && h.groups && h.series && h.domains && h.blocked && h.clients && h.hour && h.week }],
        ["log", function () { app.show("log", "all") }],
        ["log-blocked", function () { app.show("log", "blocked") }],
        ["log-detail", function () { app.openSheet(app.pageRows[0].detail) }, function () { return app.sheetExtra.length > 0 }],
        ["log-armed", function () { app.run(app.sheet.actions[1]) }],
        ["log-allowed-toast", function () { app.run(app.sheet.actions[1]) }],
        ["log-site", function () { app.toast = ""; app.show("log", "all"); app.pick("north") }],
        ["keyboard", function () { app.typing = true }],
        ["log-search", function () { app.search("tv") }],
        ["devices", function () { app.show("devices", "active") }],
        ["device-detail", function () { app.openSheet(app.pageRows[rowOf(function (r) { return r.title === "Living room TV" })].detail) },
            function () { return app.sheetExtra.length > 2 }],
        ["device-queries", function () { app.run(app.sheet.actions[0]) }],
        ["device-from-log", function () { app.show("log", "blocked"); }],
        ["device-drill", function () { app.openSheet(app.pageRows[0].detail); app.run(app.sheet.actions[app.sheet.actions.length - 1]) },
            function () { return app.sheet !== null }],
        ["named", function () { app.show("devices", "named") }],
        ["sites", function () { app.show("devices", "sites") }],
        ["site-paused", function () { app.openSheet(app.pageRows[1].detail); app.run(app.sheet.actions[2]) }],
        ["home-paused", function () { app.toast = ""; app.show("home", "") }, function () { var h = app.homeData; return h.blocking && h.groups && h.domains && h.clients && h.series }],
        ["rules", function () { app.show("rules", "quick") }],
        ["rule-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["pauses", function () { app.show("rules", "pauses") }],
        ["nodes", function () { app.show("system", "nodes") }],
        ["lists", function () { app.show("system", "lists") }],
        ["upstreams", function () { app.show("system", "upstreams") }],
        ["account", function () { app.show("system", "account") }],
        // The script stops the TelltaleDNS node after the previous shot.
        ["offline-home", function () { app.show("home", "") },
            function () { var h = app.homeData; return h.groups && h.domains && app.offlineAt > 0 }]
    ]

    function begin() {
        plan[step][1]();
        poll.start();
    }

    Loader {
        id: loader
        anchors.fill: parent
        Component.onCompleted: setSource("../ui/Main.qml", { base: "http://127.0.0.1:" + win.port })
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
        interval: 900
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
