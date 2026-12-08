import QtQuick 2.15
import QtQuick.Window 2.15
import QtCore
import "../ui"
import "../ui/Logic.js" as Logic

// Renders the main views at the tablet resolution:
// qml tools/shots.qml -- <output dir>
Window {
    id: win
    width: 1404
    height: 1872
    visible: true

    readonly property string out: Qt.application.arguments[Qt.application.arguments.length - 1]
    property int step: 0

    Main {
        id: app
        settingsFile: String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "") + "/minesweeper-shots-" + Date.now() + ".ini"
        rand: (function () {
            var a = 11;
            return function () {
                a = (a + 0x6D2B79F5) >>> 0;
                var t = a;
                t = Math.imul(t ^ (t >>> 15), t | 1);
                t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
                return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
            };
        })()
    }

    function flagSome(n) {
        var g = app.game;
        for (var i = 0; i < g.mine.length && n > 0; i++)
            if (g.mine[i] && g.state[i] === Logic.HIDDEN) {
                var nb = Logic.neighbours(g, i), seen = false;
                for (var k = 0; k < nb.length; k++)
                    if (g.state[nb[k]] === Logic.OPEN)
                        seen = true;
                if (seen) {
                    app.act(i, true);
                    n--;
                }
            }
    }

    readonly property var steps: [
        ["new", function () { app.restart("easy"); }],
        ["easy-playing", function () { app.act(60, false); flagSome(4); app.elapsed = 37; }],
        ["expert-playing", function () { app.restart("expert"); app.act(200, false); flagSome(10); app.elapsed = 128; }],
        ["expert-lost", function () {
            var g = app.game;
            for (var i = 0; i < g.mine.length; i++)
                if (g.mine[i] && g.state[i] === Logic.HIDDEN) { app.act(i, false); break; }
        }],
        ["medium-won", function () {
            app.restart("medium");
            app.act(90, false);
            app.elapsed = 95;
            var g = app.game;
            for (var i = 0; i < g.mine.length && !g.over; i++)
                if (!g.mine[i] && g.state[i] === Logic.HIDDEN) app.act(i, false);
        }],
        ["levels", function () { app.picking = true; }]
    ]

    Timer {
        interval: 300
        repeat: true
        running: true
        onTriggered: {
            if (win.step >= win.steps.length) {
                Qt.quit();
                return;
            }
            var s = win.steps[win.step];
            win.step++;
            stop();
            s[1]();
            var timer = this;
            Qt.callLater(function () {
                app.grabToImage(function (r) {
                    r.saveToFile(win.out + "/" + s[0] + ".png");
                    console.log("saved", s[0]);
                    timer.start();
                });
            });
        }
    }
}
