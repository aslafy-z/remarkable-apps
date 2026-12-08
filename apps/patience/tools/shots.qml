import QtQuick 2.15
import QtQuick.Window 2.15
import QtCore
import "../ui"
import "../ui/Engine.js" as Engine
import "../ui/Solver.js" as Solver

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
        settingsFile: String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "") + "/patience-shots-" + Date.now() + ".ini"
        rand: (function () {
            var r = Engine.rng(7);
            return r;
        })()
    }

    // Plays the first k steps the solver finds from the current position.
    function solverSteps(k) {
        var res = Solver.solveBest(app.game, 20000, 0, app.autoMove);
        var path = res.path || [];
        for (var i = 0; i < Math.min(k, path.length); i++) {
            var st = path[i];
            if (st[0] < 0)
                app.stock();
            else
                app.move(st[0], st[1], st[2]);
        }
    }

    // A Spider position after a few useful moves and one deal.
    function spiderMoves(k) {
        for (var i = 0; i < k; i++) {
            var st = Solver.heuristicHint(app.game, app.lastStep());
            if (!st)
                break;
            if (st[0] < 0)
                app.stock();
            else
                app.move(st[0], st[1], st[2]);
        }
    }

    readonly property var steps: [
        ["klondike-new", function () { app.load("klondike1"); app.deal(1); }],
        ["klondike-play", function () { solverSteps(25); app.select(app.game.tabs[6], app.game.piles[app.game.tabs[6]].length - 1); }],
        ["klondike3-hint", function () { app.load("klondike3"); app.deal(5); solverSteps(12); app.showHint(Solver.hint(app.game, null, 4000, 0, true)); }],
        ["freecell-new", function () { app.load("freecell"); app.deal(1); }],
        ["freecell-play", function () { solverSteps(30); app.message = "Pas plus de 4 cartes à la fois ici"; }],
        ["spider1-play", function () { app.load("spider1"); app.deal(3); spiderMoves(40); }],
        ["spider4-new", function () { app.load("spider4"); app.deal(9); spiderMoves(12); }],
        ["freecell-won", function () { app.load("freecell"); app.deal(3); solverSteps(500); }],
        ["jeu", function () { app.page = "jeu"; }],
        ["confirm", function () { app.page = ""; app.load("klondike1"); app.page = "confirm"; }]
    ]

    // One step per tick, its picture on the next tick, so that every
    // capture shows a settled frame of its own step.
    property string pending: ""

    Timer {
        interval: 500
        running: true
        repeat: true
        onTriggered: {
            if (win.pending !== "") {
                var name = win.pending;
                win.pending = "";
                app.grabToImage(function (result) {
                    result.saveToFile(win.out + "/" + name + ".png");
                });
                return;
            }
            if (win.step >= win.steps.length) {
                Qt.quit();
                return;
            }
            var s = win.steps[win.step];
            s[1]();
            app.flashing = false;
            win.step++;
            win.pending = s[0];
        }
    }
}
