import QtQuick 2.15
import QtQuick.Window 2.15
import "ui"

// Local harness: renders the app at the tablet's resolution and saves a screenshot of each view.
// Usage: OUT=/some/dir qml test.qml
Window {
    id: win
    width: 1404
    height: 1872
    visible: true
    property int step: 0
    property string out: Qt.application.arguments[Qt.application.arguments.length - 1]
    property var names: ["list", "list-open", "plan", "room", "confs", "qr", "mine"]

    Main { id: app; settingsFile: win.out + "/settings.ini" }

    function shoot() {
        app.grabToImage(function(result) {
            result.saveToFile(win.out + "/" + names[step] + ".png");
            step++;
            if (step === 1) { app.toggle(app.shown[1].id); app.toggle(app.shown[4].id); app.openId = app.shown[3].id; }
            else if (step === 2) { app.view = "plan"; }
            else if (step === 3) { app.room = "Aubépine 6"; app.view = "list"; app.refresh(); }
            else if (step === 4) { app.room = ""; app.view = "confs"; }
            else if (step === 5) { app.refresh(); for (var i = 20; i < 44; i++) app.toggle(app.shown[i].id); app.view = "qr"; console.log("URL " + app.selectionUrl()); }
            else if (step === 6) { app.only = true; app.view = "list"; app.refresh(); }
            else { Qt.quit(); return; }
            timer.restart();
        });
    }
    Timer { id: timer; interval: 700; running: true; onTriggered: win.shoot() }
}
