import QtQuick 2.15
import QtQuick.Window 2.15
import QtCore
import "../ui"
import "../ui/logic/game.mjs" as Game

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
        settingsFile: String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "") + "/cassetetes-shots-" + Date.now() + ".ini"
        batteryFile: ""
        generating: false
    }

    // Plays part of the solution of the open game.
    function partly(share) {
        var g = app.game, info = app.info, move = [];
        var n = g.cells.length;
        for (var k = 0; k < n; k++) {
            if ((k * 7919) % 100 >= share * 100)
                continue;
            if (g.genre === "sudoku" && !info.given[k])
                move.push(k, g.cells[k], info.solution[k]);
            else if (g.genre === "nonogram")
                move.push(k, 0, info.solution[k] ? 1 : 2);
            else if (g.genre === "hashi" && info.solution[k])
                move.push(k, 0, info.solution[k]);
            else if (g.genre === "loop")
                move.push(k, 0, info.solution[k] ? 1 : (k % 3 ? 0 : 2));
        }
        app.play(move);
    }

    readonly property var steps: [
        ["sudoku", function () {
            app.startWith("sudoku", 2, Game.generate("sudoku", 2, 7));
            partly(0.35);
            var g = app.game, info = app.info, move = [];
            for (var k = 0, n = 0; k < 81 && n < 8; k++)
                if (!info.given[k] && !g.cells[k]) {
                    move.push(k, 0, 16 * (1 | 4 | 64 | (1 << (n % 9))));
                    n++;
                }
            app.play(move);
            app.elapsed = 754;
            var view = findView();
            view.selected = info.given.indexOf(0) >= 0 ? app.game.cells.findIndex(function (c, i) { return !info.given[i] && (c & 15); }) : -1;
            app.message = "";
        }],
        ["sudoku-verify", function () {
            var g = app.game, info = app.info;
            var i = info.given.indexOf(0, 40);
            var j = Game.digitOf(g.cells[i]) ? i : i;
            var peer = 0;
            for (var k = 0; k < 9; k++)
                if (info.given[Math.floor(i / 9) * 9 + k]) peer = info.given[Math.floor(i / 9) * 9 + k];
            app.play([i, g.cells[i], peer]);
            findView().selected = -1;
            findView().armed = 4;
            app.verify();
        }],
        ["nonogram-20", function () { app.startWith("nonogram", 2, Game.generate("nonogram", 2, 7)); partly(0.5); app.elapsed = 1500; }],
        ["nonogram-10", function () { app.startWith("nonogram", 0, Game.generate("nonogram", 0, 7)); partly(0.6); }],
        ["hashi-expert", function () { app.startWith("hashi", 3, Game.generate("hashi", 3, 7)); partly(0.6); app.message = ""; }],
        ["hashi-easy", function () { app.startWith("hashi", 0, Game.generate("hashi", 0, 7)); partly(0.5); }],
        ["loop-moyen", function () { app.startWith("loop", 1, Game.generate("loop", 1, 7)); partly(0.6); }],
        ["loop-expert", function () { app.startWith("loop", 3, Game.generate("loop", 3, 7)); partly(0.3); app.verify(); }],
        ["won", function () { app.startWith("sudoku", 0, Game.generate("sudoku", 0, 7)); app.elapsed = 400; partly(1.01); }],
        ["home", function () { app.home(); }],
        ["stats", function () { app.view = "stats"; }]
    ]

    function findView() {
        for (var c = app.children.length - 1; c >= 0; c--) {
            var l = app.children[c];
            if (l.item && l.item.notesMode !== undefined)
                return l.item;
        }
        return null;
    }

    // Even ticks run a step, odd ticks save it, so a capture never shows
    // the next step.
    property int tickCount: 0
    Timer {
        interval: 500
        running: true
        repeat: true
        onTriggered: {
            var k = Math.floor(win.tickCount / 2);
            if (win.tickCount % 2 === 0) {
                if (k >= win.steps.length) {
                    stop();
                    Qt.quit();
                    return;
                }
                win.steps[k][1]();
            } else {
                var name = win.steps[k][0];
                app.grabToImage(function (r) { r.saveToFile(win.out + "/" + name + ".png"); });
            }
            win.tickCount++;
        }
    }
}
