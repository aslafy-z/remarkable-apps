import QtQuick 2.15
import QtQuick.Window 2.15

// Renders every view at the tablet's resolution from backend answers saved
// as JSON files, and saves a PNG of each, to check layouts without the
// tablet. Usage:
//   QML_XHR_ALLOW_FILE_READ=1 qml -I tests/mock tests/screens.qml -- <fixtures> <out>
Window {
    id: win

    width: 1404
    height: 1872
    visible: true

    readonly property var args: Qt.application.arguments
    readonly property string fixtures: args[args.length - 2]
    readonly property string out: args[args.length - 1]
    readonly property var steps: [
        { name: "home", view: "Home", params: {}, file: "home.json" },
        { name: "search", view: "Search", params: {}, file: "search.json", query: "jel" },
        { name: "pen", view: "SearchPen", params: {}, file: "pen.json" },
        { name: "results", view: "Results", params: { query: "jelly" }, file: "results.json" },
        { name: "object", view: "ObjectView", params: { kind: "deployment", ns: "media", name: "jellyfin" }, file: "object.json" },
        { name: "logs", view: "Logs", params: { ns: "media", pod: "jellyfin", container: "jellyfin", previous: true }, file: "logs.json" },
        { name: "events", view: "Events", params: { warnings: true }, file: "events.json" },
        { name: "explain", view: "Explain", params: { kind: "deployment", ns: "media", name: "jellyfin" }, file: "explain.json" },
        { name: "confirm", view: "ObjectView", params: { kind: "deployment", ns: "media", name: "jellyfin" }, file: "object.json", confirm: true },
        { name: "machine", view: "Machine", params: { name: "orion" }, file: "machine.json" },
        { name: "upgrade", view: "Upgrade", params: {}, file: "upgrade.json" },
        { name: "etcd", view: "Etcd", params: {}, file: "etcd.json" },
        { name: "sites", view: "Sites", params: {}, file: "sites.json" }
    ]
    property int step: -1

    Loader {
        id: loader
        anchors.fill: parent
        source: "../ui/main.qml"
    }

    function read(file) {
        const xhr = new XMLHttpRequest();
        xhr.open("GET", "file://" + fixtures + "/" + file, false);
        xhr.send();
        if (xhr.status !== 200 && xhr.status !== 0)
            return null;
        try {
            return JSON.parse(xhr.responseText);
        } catch (e) {
            return null;
        }
    }

    function next() {
        step += 1;
        if (step >= steps.length) {
            Qt.quit();
            return;
        }
        const st = steps[step];
        const app = loader.item;
        app.backendSeen = true;
        app.confirm = null;
        app.stack = [{ view: "Home", params: {} }, { view: st.view, params: st.params }];
        app.put(app.key, read(st.file));
        app.put("busy:" + app.key, false);
        if (st.query !== undefined)
            app.query = st.query;
        if (st.confirm)
            app.confirm = { action: "restart", kind: "deployment", ns: "media", name: "jellyfin", title: "Restart de ce deployment ?" };
        shot.restart();
    }

    Timer {
        id: shot
        interval: 400
        onTriggered: {
            const name = win.steps[win.step].name;
            loader.item.grabToImage(result => {
                result.saveToFile(win.out + "/" + name + ".png");
                console.log("saved", name);
                win.next();
            });
        }
    }

    Timer {
        interval: 500
        running: loader.status === Loader.Ready
        onTriggered: win.next()
    }
}
