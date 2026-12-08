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
        ["timeline", function () {}],
        ["timeline-2", function () { app.next() }],
        ["months", function () { app.openMonths() }],
        ["month-picked", function () { app.pickMonth(5) }],
        ["viewer", function () { app.openViewer(3) }],
        ["viewer-info", function () { app.toggleInfo() }],
        ["viewer-next", function () { app.toggleInfo(); app.next() }],
        ["viewer-zoom", function () { app.setZoom(2) }],
        ["viewer-pan", function () { app.next(); app.next() }],
        ["viewer-sleep", function () { app.setZoom(1); app.confirmSleep = true }],
        ["sleep-set", function () { app.setSleep() }],
        ["albums", function () { app.show("albums") }],
        ["albums-2", function () { app.next() }],
        ["album", function () { app.prev(); app.openCollection({ kind: "album", id: app.albums[0].id, title: app.albums[0].name }, true) }],
        ["back-to-albums", function () { app.back() }],
        ["people", function () { app.show("people") }],
        ["person", function () { app.openCollection({ kind: "person", id: app.people[1].id, title: app.people[1].name }, true) }],
        ["keyboard", function () { app.show("search") }],
        ["search", function () { app.runSearch("beach at sunset") }],
        ["search-2", function () { app.next(); app.next() }],
        ["account", function () { app.show("account") }],
        ["album-pin", function () { app.show("albums"); win.later(function () { app.openCollection(win.garden(), true); win.later(function () { app.togglePin() }) }) }],
        ["pinned-progress", function () { app.show("pinned") }],
        ["pinned-done", function () { app.refreshPins() }, function () { return app.pinList.length > 0 && !app.busyPins() }],
        ["unpin-confirm", function () { app.openCollection(win.garden(), true); win.later(function () { app.togglePin() }) }],
        // The harness creates the simulate-offline flag once this one is saved.
        ["albums-offline", function () { app.confirmUnpin = false; app.show("albums") }, function () { return app.offline }],
        ["album-offline", function () { app.openCollection(win.garden(), true) }],
        ["viewer-offline", function () { app.openViewer(2) }],
        ["viewer-offline-info", function () { app.toggleInfo() }],
        ["pinned-offline", function () { app.toggleInfo(); app.show("pinned") }]
    ]

    function garden() {
        for (var i = 0; i < app.albums.length; i++)
            if (app.albums[i].name === "Garden") return { kind: "album", id: app.albums[i].id, title: "Garden", cover: app.albums[i].thumb };
        return null;
    }

    // Runs f after the companion had time to answer.
    function later(f) { laterTimer.f = f; laterTimer.restart(); }
    Timer { id: laterTimer; property var f: null; interval: 700; onTriggered: f() }

    function next() {
        if (step >= plan.length) { Qt.quit(); return; }
        if (step === 1 && app.phase !== "ready") { wait.restart(); return; }
        try { plan[step][1](); } catch (e) { console.log("step " + plan[step][0] + ": " + e); }
        settle.restart();
    }

    App.Main {
        id: app
        base: "http://127.0.0.1:" + win.port
    }

    Timer { interval: 500; running: true; onTriggered: win.next() }
    Timer { id: wait; interval: 300; onTriggered: win.next() }
    // Waits for the companion's answers and the images to arrive.
    Timer {
        id: settle
        interval: 2500
        onTriggered: {
            // Some steps wait for a condition (a download to finish).
            var until = win.plan[win.step][2];
            if (until && !until()) { app.refreshPins(); if (app.view !== "pinned") app.reload(); restart(); return; }
            var name = (win.step < 9 ? "0" : "") + (win.step + 1) + "-" + win.plan[win.step][0] + ".png";
            app.grabToImage(function (result) {
                result.saveToFile(win.out + "/" + name);
                win.step++;
                win.next();
            });
        }
    }
}
