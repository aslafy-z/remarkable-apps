import QtQuick 2.15
import QtQuick.Window 2.15
import "../ui" as App

// Renders the app at the tablet's resolution against the companion and the
// mock catalog, and saves one screenshot per screen. Arguments after "--":
// output directory, companion port, directory standing for xochitl's
// documents.
Window {
    id: win
    width: 1404
    height: 1872
    visible: true

    readonly property var args: Qt.application.arguments
    readonly property string out: args[args.length - 3]
    readonly property string port: args[args.length - 2]
    readonly property string docs: args[args.length - 1]

    // Plays xochitl's document importer: writes the metadata xochitl would.
    QtObject {
        id: fakeImporter
        property var calls: []
        function importFromUrls(urls, parent) {
            calls = calls.concat(urls);
            var path = String(urls[0]).replace("file://", "");
            var name = path.slice(path.lastIndexOf("/") + 1).replace(/\.(epub|pdf)$/, "");
            var xhr = new XMLHttpRequest();
            xhr.open("PUT", "file://" + win.docs + "/fake-" + calls.length + ".metadata");
            xhr.send(JSON.stringify({ visibleName: name, parent: parent, type: "DocumentType" }));
        }
    }

    property int step: 0
    // The harness pairs the companion once the first screenshot exists.
    property var plan: [
        ["pairing", function () {}],
        ["books", function () {}],
        ["page-2", function () { app.turn(1) }],
        ["book", function () { app.openSheet(1) }],
        ["book-pdf", function () { app.stepSheet(1); app.stepSheet(1); app.stepSheet(1) }],
        ["downloading", function () { app.download(app.sheet, app.sheet.formats[0]) }],
        ["downloads", function () { app.show("downloads") }],
        ["in-library", function () { app.show("books"); app.turn(-1) }],
        ["saved-without-importer", function () { app.importer = null; app.openSheet(2); app.download(app.sheet, app.sheet.formats[0]) }],
        ["saved-downloads", function () { app.show("downloads") }],
        ["authors", function () { app.show("authors") }],
        ["author", function () { app.tapRow(1) }],
        ["more-by-author", function () { app.back(); app.openSheet(0); app.setAuthor(app.sheet.authors[0]) }],
        ["sort-author", function () { app.back(); app.cycleSort() }],
        ["sort-title", function () { app.cycleSort() }],
        ["keyboard", function () { app.cycleSort(); app.typing = true }],
        ["search-live", function () { app.setQuery("mis") }],
        ["search", function () { app.typing = false }],
        ["account", function () { app.show("pair") }]
    ]

    function next() {
        if (step >= plan.length) {
            console.log("importer calls: " + JSON.stringify(fakeImporter.calls));
            Qt.quit();
            return;
        }
        if (step === 1 && !app.paired) { wait.restart(); return; }
        try { plan[step][1](); } catch (e) { console.log("step " + plan[step][0] + ": " + e); }
        settle.restart();
    }

    App.Main {
        id: app
        base: "http://127.0.0.1:" + win.port
        importer: fakeImporter
    }

    Timer { interval: 1500; running: true; onTriggered: win.next() }
    Timer { id: wait; interval: 300; onTriggered: win.next() }
    Timer {
        id: settle
        interval: win.plan[win.step] && win.plan[win.step][0] === "downloading" ? 400 : 2000
        onTriggered: {
            var name = (win.step < 9 ? "0" : "") + (win.step + 1) + "-" + win.plan[win.step][0] + ".png";
            app.grabToImage(function (result) {
                result.saveToFile(win.out + "/" + name);
                win.step++;
                win.next();
            });
        }
    }
}
