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
        settingsFile: String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "") + "/mots-shots-" + Date.now() + ".ini"
        now: function () { return new Date(2026, 11, 2, 10, 0); }
        rand: function () { return 0.37; }
    }

    function play(words) {
        for (var i = 0; i < words.length; i++) {
            app.typed = words[i];
            app.submit();
        }
    }

    readonly property var steps: [
        ["new", function () {}],
        ["playing", function () { play(["RADIO", "PLUIE"]); app.typed = "TAB"; }],
        ["invalid", function () { app.typed = "XQZWK"; app.submit(); }],
        ["won", function () { app.typed = ""; play([app.answer]); }],
        ["stats", function () { app.showStats = true; }],
        ["english-lost", function () {
            app.setLang("en");
            app.newGame();
            play(["HOUSE", "CRANE", "PIOUS", "MIGHT", "FLASK", "WORLD"].filter(function (w) { return w !== app.answer; }).slice(0, 6));
        }]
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
                    console.log("saved", s[0], app.answer);
                    timer.start();
                });
            });
        }
    }
}
