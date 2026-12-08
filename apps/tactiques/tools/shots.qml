import QtQuick 2.15
import QtQuick.Window 2.15
import QtCore
import "../ui"
import "../ui/Logic.js" as Logic

// Renders the main views at the tablet resolution:
// QML_XHR_ALLOW_FILE_READ=1 qml tools/shots.qml -- <output dir>
Window {
    id: win
    width: 1404
    height: 1872
    visible: true

    readonly property string out: Qt.application.arguments[Qt.application.arguments.length - 1]
    property int step: 0
    property real seed: 0.37

    Main {
        id: app
        settingsFile: String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "") + "/tactiques-shots-" + Date.now() + ".ini"
        now: function () { return new Date(2026, 11, 4, 10, 0); }
        rand: function () { win.seed = (win.seed * 9301 + 49297) % 233280 / 233280; return win.seed; }
        introDelay: 0
        replyDelay: 0
    }

    // Plays the expected move of the running puzzle.
    function good() {
        var m = Logic.expectedMove(app.attempt);
        app.tryMove(m.from, m.to);
        if (app.promotion) app.choosePromotion(m.promo);
    }
    // Plays any legal move that is not the expected one.
    function bad() {
        var exp = Logic.expectedMove(app.attempt);
        var all = app.legalFrom(exp.from).concat([]);
        var Chess = Logic;
        var pos = Logic.current(app.attempt);
        for (var sq = 0; sq < 128; sq++) {
            if (sq & 0x88) continue;
            var ms = app.legalFrom(sq);
            for (var i = 0; i < ms.length; i++) {
                if (ms[i].from === exp.from && ms[i].to === exp.to) continue;
                app.tryMove(ms[i].from, ms[i].to);
                if (app.promotion) app.choosePromotion("q");
                if (app.attempt.wrong) return;
            }
        }
    }
    function solve() { var n = 0; while (!app.over && n++ < 20) good(); }

    readonly property var steps: [
        ["01-start", function () {}],
        ["02-selected", function () { app.select(Logic.expectedMove(app.attempt).from); }],
        ["03-wrong", function () { app.select(-1); bad(); }],
        ["04-retry-hint", function () { app.retryMove(); app.useHint(); }],
        ["05-solved", function () { solve(); }],
        ["06-review", function () { app.reviewPly = 1; }],
        ["07-next-solved", function () { app.reviewPly = -1; app.next(); }],
        ["08-modes", function () { solve(); app.next(); app.view = "modes"; }],
        ["09-theme", function () { app.setMode("theme", "b"); }],
        ["10-history", function () { bad(); app.view = "history"; }],
        ["11-history-failed", function () { app.view = "history"; }],
        ["12-streak", function () { app.view = "board"; app.setMode("streak", ""); solve(); }],
        ["13-streak-over", function () { app.streakNextTimerStop(); app.nextPuzzle(); }],
        ["14-streak-end", function () { bad(); }]
    ]

    Timer {
        interval: 400
        repeat: true
        running: true
        onTriggered: {
            if (win.step >= win.steps.length) {
                Qt.quit();
                return;
            }
            if (app.phase === "loading") return;
            var s = win.steps[win.step];
            win.step++;
            stop();
            s[1]();
            var timer = this;
            Qt.callLater(function () {
                win.contentItem.grabToImage(function (r) {
                    r.saveToFile(win.out + "/" + s[0] + ".png");
                    console.log("saved", s[0], app.phase, app.message);
                    timer.start();
                });
            });
        }
    }
}
