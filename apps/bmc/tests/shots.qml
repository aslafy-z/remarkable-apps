import QtQuick 2.15
import QtQuick.Window 2.15

// Renders the app at the tablet's resolution and saves one screenshot per
// screen. Arguments after "--": output directory, companion port. The
// script around this harness starts the companion after the first
// screenshot and pairs it (against the fake BMC) after the second.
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
    function homeReady() {
        var h = app.homeData;
        return app.phase === "ready" && h.system && h.chassis && h.thermal && h.power && h.manager && h.events;
    }

    property int step: 0
    // Name, action and, optionally, the state to wait for.
    property var plan: [
        ["starting", function () {}, function () { return app.phase === "starting" }],
        ["pairing", function () {}, function () { return app.phase === "pairing" && app.link.pair_url }],
        ["home-first", function () {}, homeReady],
        ["console", function () { app.show("console", "") }, function () { return app.link.screen_at > 0 }],
        ["home", function () { app.show("home", "") }, function () { return homeReady() && app.link.screen_at > 0 }],
        ["home-armed", function () { app.run(app.dashButtons()[1]) }],
        ["home-off", function () { app.run(app.dashButtons()[1]) }, function () { return app.homeData.system && app.homeData.system.PowerState === "Off" }],
        ["power", function () { app.toast = ""; app.show("power", "actions") }],
        ["power-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["power-on", function () { app.run(app.sheet.actions[0]) }],
        ["boot", function () { app.toast = ""; app.show("power", "boot") }],
        ["boot-detail", function () { app.openSheet(app.pageRows[rowOf(function (r) { return r.title === "Pxe" })].detail) }],
        ["boot-set", function () { app.run(app.sheet.actions[0]) }],
        ["uid", function () { app.toast = ""; app.show("power", "uid") }],
        ["temps", function () { app.show("sensors", "temps") }],
        ["temp-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["fans", function () { app.show("sensors", "fans") }],
        ["fans-problems", function () { app.pick("problems") }],
        ["psu", function () { app.show("sensors", "power") }],
        ["volts", function () { app.show("sensors", "volts") }],
        ["sel", function () { app.show("events", "sel") }],
        ["sel-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["sel-page2", function () { app.closeSheet(); app.turn(1) }],
        ["bmc-log", function () { app.show("events", "bmc") }],
        ["cpu", function () { app.show("hardware", "cpu") }],
        ["memory", function () { app.show("hardware", "memory") }],
        ["drives", function () { app.show("hardware", "drives") }],
        ["drive-detail", function () { app.openSheet(app.pageRows[2].detail) }],
        ["nics", function () { app.show("hardware", "nics") }],
        ["pcie", function () { app.show("hardware", "pcie") }],
        ["firmware", function () { app.show("hardware", "firmware") }],
        ["manager", function () { app.show("bmc", "manager") }],
        ["manager-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["bmc-network", function () { app.show("bmc", "network") }],
        ["bmc-network-detail", function () { app.openSheet(app.pageRows[0].detail) }],
        ["services", function () { app.show("bmc", "services") }],
        ["accounts", function () { app.show("bmc", "accounts") }],
        ["tablet", function () { app.show("bmc", "tablet") }],
        // The script stops the fake BMC after the previous shot.
        ["offline-home", function () { app.show("home", "") }, function () { return app.homeData.system && app.homeData.thermal && app.offlineAt > 0 }]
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
    Timer {
        id: settle
        interval: 1200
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
        interval: 180000
        running: true
        onTriggered: {
            console.error("shots: stuck at step " + win.plan[win.step][0]);
            Qt.exit(1);
        }
    }
}
