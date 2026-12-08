import QtQuick 2.15
import net.asivery.AppLoad 1.0

// Croquis: draw with the pen or a finger and let Claude say what it is.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op";
// events carry "ev": ready, described or error.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        ticker.stop();
    }

    // Largest request body: an AppLoad message travels as one socket
    // record, which the rM2 caps at about 176 kB.
    readonly property int maxRequestBytes: 100000
    // No answer after this long: give the button back.
    readonly property int watchdogSeconds: 75

    property bool busy: false

    function show(kind, text) {
        result.kind = kind;
        result.text = text;
    }

    function describe() {
        if (busy)
            return;
        if (drawing.isEmpty()) {
            show("info", "Dessine quelque chose d'abord.");
            return;
        }
        busy = true;
        result.seconds = 0;
        show("busy", "");
        ticker.start();
        appload.sendMessage(1, describeRequest());
    }

    // The strokes as flat integer lists; the backend draws the PNG, since
    // grabbing the screen crashes xochitl. Points are thinned out until the
    // request fits in one message.
    function describeRequest() {
        var step = 1;
        for (;;) {
            var strokes = [];
            for (var i = 0; i < drawing.strokes.length; i++) {
                var s = drawing.strokes[i];
                var flat = [];
                for (var j = 0; j < s.length; j++) {
                    if (j % step === 0 || j === s.length - 1)
                        flat.push(Math.round(s[j].x), Math.round(s[j].y));
                }
                strokes.push(flat);
            }
            var body = JSON.stringify({
                op: "describe",
                width: Math.round(drawing.width),
                height: Math.round(drawing.height),
                lineWidth: drawing.lineWidth,
                strokes: strokes
            });
            if (body.length <= maxRequestBytes || step >= 64)
                return body;
            step *= 2;
        }
    }

    function finish(kind, text) {
        busy = false;
        ticker.stop();
        show(kind, text);
    }

    function onBackendMessage(contents) {
        // Answers to a request this screen did not send, or that the
        // watchdog gave up on, are dropped.
        if (!busy)
            return;
        var msg;
        try {
            msg = JSON.parse(contents);
        } catch (e) {
            console.log("croquis: bad message " + contents);
            return;
        }
        if (msg.ev === "described")
            finish("text", msg.text + "\n\n*" + Math.round(msg.ms / 1000) + " s*");
        else if (msg.ev === "error")
            finish("error", msg.message);
    }

    Timer {
        id: ticker
        interval: 1000
        repeat: true
        onTriggered: {
            result.seconds += 1;
            if (result.seconds >= root.watchdogSeconds)
                root.finish("error", "Pas de réponse du programme. Réessaie.");
        }
    }

    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    property alias endpoint: appload
    property alias canvas: drawing
    property alias panel: result

    color: "white"

    DrawingCanvas {
        id: drawing
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: bar.top
        lineWidth: 5 * root.s
        onStrokeStarted: if (!root.busy) result.kind = ""
    }

    ResultPanel {
        id: result
        s: root.s
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: bar.top
        anchors.margins: 24 * root.s
        onDismissed: kind = ""
    }

    Rectangle {
        id: bar
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: 120 * root.s
        color: "white"
        border.color: "black"
        border.width: 2 * root.s

        Text {
            anchors.left: parent.left
            anchors.leftMargin: 24 * root.s
            anchors.verticalCenter: parent.verticalCenter
            text: drawing.lastDevice === "" ? "Dessine au stylet ou au doigt" : "Entrée : " + drawing.lastDevice
            font.pixelSize: 26 * root.s
        }

        Row {
            anchors.right: parent.right
            anchors.rightMargin: 24 * root.s
            anchors.verticalCenter: parent.verticalCenter
            spacing: 16 * root.s

            BarButton {
                s: root.s
                text: "Effacer"
                enabled: !drawing.isEmptyNow
                onClicked: drawing.clear()
            }
            BarButton {
                s: root.s
                text: "Annuler"
                enabled: drawing.strokes.length > 0
                onClicked: drawing.undo()
            }
            BarButton {
                s: root.s
                text: "Décrire"
                enabled: !root.busy
                onClicked: root.describe()
            }
            BarButton {
                s: root.s
                text: "Fermer"
                onClicked: root.close()
            }
        }
    }

    // Swipe up from the very bottom edge closes the app. Fingers only: the
    // pen draws near that edge.
    Item {
        anchors.fill: parent
        property real pressY: -1
        property real lastY: -1
        PointHandler {
            acceptedDevices: PointerDevice.TouchScreen
            target: null
            onActiveChanged: {
                if (active) {
                    parent.pressY = point.pressPosition.y;
                    parent.lastY = point.position.y;
                    return;
                }
                if (parent.pressY >= root.height - 40 * root.s && parent.pressY - parent.lastY >= 300 * root.s)
                    root.close();
            }
            onPointChanged: if (active) parent.lastY = point.position.y
        }
    }

    AppLoad {
        id: appload
        applicationID: "croquis"
        onMessageReceived: (type, contents) => root.onBackendMessage(contents)
    }
}
