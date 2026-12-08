import QtQuick 2.15
import QtQuick.Window 2.15

// Renders the app at the tablet's resolution against the demo companion and
// saves one screenshot per screen. Arguments after "--": output directory,
// companion port.
Window {
    id: win
    width: 1404
    height: 1872
    visible: true

    readonly property var args: Qt.application.arguments
    readonly property string out: args[args.length - 2]
    readonly property string port: args[args.length - 1]
    readonly property var app: loader.item

    property int step: 0
    property var plan: [
        ["home", function () {}, function () { return app.phase === "ready" && app.cards.length === 6 && app.brief !== null && app.brief.state === "ready" }],
        ["brief-open", function () { app.showFocused(app.briefTargets[0]) }, function () { return app.sheet !== null }],
        ["alerts", function () { app.show("alerts", "open") }],
        ["alert-detail", function () { app.openRow(1) }, function () { return app.sheetExtra.length > 0 }],
        ["alert-armed", function () { app.run(app.sheet.actions[1]) }],
        ["alert-log", function () { app.run(app.sheet.actions[2]) }],
        ["oncall", function () { app.show("alerts", "oncall") }],
        ["oncall-detail", function () { app.openRow(0) }],
        ["shifts", function () { app.run(app.sheet.actions[0]) }],
        ["inbox", function () { app.show("ntfy", "all") }],
        ["inbox-detail", function () { app.openRow(3) }],
        ["topics", function () { app.show("ntfy", "topics") }],
        ["monitors", function () { app.show("status", "monitors") }],
        ["monitor-detail", function () { app.openRow(0) }],
        ["incidents", function () { app.show("status", "incidents") }],
        ["incident-detail", function () { app.openRow(0) }, function () { return app.sheetExtra.length > 0 }],
        ["argocd", function () { app.show("argocd", "problems") }],
        ["argocd-detail", function () { app.openRow(1) }],
        ["resources", function () { app.openRow(0); app.run(app.sheet.actions[0]) }],
        ["services", function () { app.show("services", "all") }],
        ["service-detail", function () { app.openRow(1) }],
        ["keyboard", function () { app.typing = true }],
        ["filtered", function () { app.search("obs") }],
        ["setup", function () { app.show("setup", "") }, function () { return app.sheet !== null }]
    ]

    function begin() {
        try {
            plan[step][1]();
        } catch (e) {
            console.error("shots: step " + plan[step][0] + ": " + e);
            Qt.exit(1);
        }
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
        interval: 600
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
        interval: 90000
        running: true
        onTriggered: {
            console.error("shots: stuck at step " + win.plan[win.step][0]);
            Qt.exit(1);
        }
    }
}
