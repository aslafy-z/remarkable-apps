import QtQuick 2.15
import Qt.labs.settings 1.0
import net.asivery.AppLoad 1.0

// Esquisse: draw with the pen; after each pen lift an AI proposes line art
// that completes the drawing, in grey under the user's strokes. The next
// strokes revise it; Accepter makes it part of the drawing.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op", events
// carry "ev". The backend owns the session; this side draws what it is told
// to add or remove, and the strokes the pen draws.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        trigger.stop();
        send({ op: "flush" });
    }

    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1
    readonly property real railWidth: 200 * s

    // Delay after a pen lift before asking, and the longest wait while the
    // pen still hovers (another stroke is probably coming).
    property int liftDelay: 700
    property int hoverCap: 1500
    property string settingsFile: "/home/root/.config/esquisse/ui.ini"

    // Backend state, from "state" events.
    property bool connected: false
    property bool canUndo: false
    property bool canRedo: false
    property bool hasPending: false
    property bool hasDrawing: false
    property bool busy: false
    property bool engineA: false
    property bool engineB: false
    property var budget: ({ spentA: 0, limitA: 0, spentB: 0, limitB: 0 })
    property real used: 0
    property real limit: 1
    property string sessionId: ""
    property real created: 0
    property string subject: ""

    // Request in flight.
    property int reqSeq: 0
    property int reqId: 0
    property real reqStart: 0
    property real firstShown: 0
    property bool dirty: false
    property string stateText: "prêt"
    property string latencyText: "-"
    property real liftTime: 0
    property bool pickerOpen: false
    // Set by Annuler and Rétablir: the next state decides whether to ask
    // again (not when the edit brought a proposal back).
    property bool rearmPending: false

    // Engines: s = Sonnet (default), a = Haiku (both need the Anthropic key),
    // b = image
    // (OpenRouter key).
    readonly property var engineNames: ({ a: "Haiku", s: "Sonnet", b: "Image" })

    function engineReady(e) {
        return e === "b" ? engineB : engineA;
    }
    function budgetLeft(e) {
        return e === "b" ? budget.limitB - budget.spentB : budget.limitA - budget.spentA;
    }
    function budgetOk(e) {
        var reserve = e === "b" ? 0.06 : (e === "s" ? 0.035 : 0.003);
        return budgetLeft(e) >= reserve;
    }
    readonly property bool canAsk: connected && engineReady(prefs.engine) && budgetOk(prefs.engine) && hasDrawing

    Settings {
        id: prefs
        fileName: root.settingsFile
        category: "esquisse"
        property string engine: "s"
        property bool auto: true
        property bool fingerDraws: true
    }

    function send(obj) {
        appload.sendMessage(1, JSON.stringify(obj));
    }

    function nextEngine() {
        var order = ["s", "a", "b"];
        var i = order.indexOf(prefs.engine);
        for (var k = 1; k <= 3; k++) {
            var e = order[(i + k) % 3];
            if (engineReady(e)) {
                prefs.engine = e;
                return;
            }
        }
    }

    function cents(v) {
        return (Math.round(v * 1000) / 10).toString().replace(".", ",");
    }
    function seconds(ms) {
        return (Math.round(ms / 100) / 10).toFixed(1).replace(".", ",") + " s";
    }

    // Asks for a proposal now.
    function ask() {
        trigger.stop();
        if (!canAsk)
            return;
        reqSeq += 1;
        reqId = reqSeq;
        reqStart = Date.now();
        firstShown = 0;
        busy = true;
        stateText = "IA réfléchit";
        send({ op: "suggest", id: reqId, engine: prefs.engine });
    }

    function stop() {
        trigger.stop();
        if (busy)
            send({ op: "cancel" });
    }

    // Arms the trigger after a pen lift or an undo.
    function arm(delay) {
        trigger.stop();
        if (!prefs.auto || !canAsk || !dirty)
            return;
        trigger.interval = delay;
        trigger.start();
    }

    // Edits that cancel a request first.
    function edit(op) {
        stop();
        send({ op: op });
        if (op === "undo" || op === "redo") {
            dirty = true;
            rearmPending = true;
        } else if (op === "reject" || op === "accept") {
            dirty = false;
        }
    }

    function onStrokeStarted() {
        trigger.stop();
        // Cancels a request in flight; also lets the backend warm its
        // connection to the API.
        send({ op: "cancel" });
    }

    function onStrokeFinished(pts, t, at) {
        send({ op: "stroke", pts: pts, t: t, at: at });
        dirty = true;
        liftTime = Date.now();
        hasDrawing = true;
        arm(liftDelay);
    }

    function onBackendMessage(contents) {
        var msg;
        try {
            msg = JSON.parse(contents);
        } catch (e) {
            console.log("esquisse: bad message " + contents);
            return;
        }
        watchdog.stop();
        switch (msg.ev) {
        case "ready":
            if (!connected) {
                connected = true;
                send({ op: "open", width: Math.round(page.width), height: Math.round(page.height) });
            }
            break;
        case "reset":
            // A lost "ready" must not leave the app waiting: any answer to
            // "open" proves the backend is there.
            connected = true;
            page.clearAll();
            break;
        case "add":
            page.addItems(msg.items);
            if (busy && firstShown === 0 && msg.items.some(it => it.kind !== "s" && !it.acc)) {
                firstShown = Date.now();
                stateText = "IA dessine";
            }
            break;
        case "rm":
            page.removeKeys(msg.keys);
            break;
        case "state":
            connected = true;
            canUndo = msg.canUndo;
            canRedo = msg.canRedo;
            hasPending = msg.pending;
            hasDrawing = msg.hasDrawing;
            engineA = msg.engineA;
            engineB = msg.engineB;
            budget = msg.budget;
            used = msg.used;
            limit = msg.limit;
            if (msg.session !== sessionId) {
                sessionId = msg.session;
                created = msg.created;
                dirty = msg.strokes > 0;
            }
            subject = msg.subject || "";
            if (!engineReady(prefs.engine))
                nextEngine();
            if (rearmPending) {
                rearmPending = false;
                if (!hasPending)
                    arm(1500);
            }
            break;
        case "req":
            break;
        case "done":
            if (msg.id !== reqId || reqId === 0)
                break;
            busy = false;
            dirty = false;
            var total = Date.now() - reqStart;
            if (msg.cancelled) {
                stateText = "annulé";
            } else if (msg.elements === 0) {
                stateText = "rien à ajouter";
                latencyText = seconds(total);
            } else {
                stateText = "prêt";
                latencyText = "1er trait " + seconds(firstShown > 0 ? firstShown - reqStart : total) + " / " + seconds(total);
            }
            console.log("esquisse latency engine " + msg.engine + " first_shown_ms " + (firstShown > 0 ? firstShown - reqStart : -1)
                        + " total_ms " + total + " backend_first_ms " + msg.firstMs + " backend_total_ms " + msg.totalMs
                        + " elements " + msg.elements + " cost " + msg.cost + " cancelled " + msg.cancelled);
            break;
        case "cancelled":
            if (msg.id === reqId) {
                busy = false;
                stateText = "annulé";
            }
            break;
        case "error":
            if (msg.id !== reqId && msg.id !== 0)
                break;
            busy = false;
            stateText = msg.code === "budget" ? "budget épuisé, retour à 0 h" : msg.message;
            if (msg.code !== "network" && msg.code !== "timeout" && msg.code !== "api")
                dirty = false;
            break;
        case "sessions":
            picker.show(msg.items, msg.current);
            break;
        case "exported":
            stateText = "exporté " + msg.path.split("/").pop();
            break;
        case "notice":
            stateText = msg.message;
            break;
        }
    }

    color: "white"

    property alias endpoint: appload
    property alias drawing: page
    property alias sessionPicker: picker
    property alias autoTrigger: trigger

    Page {
        id: page
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        width: parent.width - root.railWidth
        // The session picker covers the page; the pen must not draw under it.
        enabled: !root.pickerOpen
        fingerDraws: prefs.fingerDraws
        onStrokeStarted: root.onStrokeStarted()
        onStrokeFinished: (pts, t, at) => root.onStrokeFinished(pts, t, at)
        onFingerSwipe: direction => {
            if (!root.hasPending)
                return;
            root.edit(direction === "right" ? "accept" : "reject");
        }
    }

    // Pen lift -> wait -> ask; waits longer while the pen hovers, up to the
    // cap.
    Timer {
        id: trigger
        repeat: false
        onTriggered: {
            if (page.penNear() && Date.now() - root.liftTime < root.hoverCap) {
                interval = 100;
                start();
                return;
            }
            root.ask();
        }
    }

    // Without any message for this long after start, ask again for "ready".
    Timer {
        id: watchdog
        interval: 2000
        running: !root.connected
        repeat: true
        onTriggered: root.send({ op: "open", width: Math.round(page.width), height: Math.round(page.height) })
    }

    // Rail.
    Rectangle {
        id: rail
        anchors.right: parent.right
        width: root.railWidth
        height: parent.height
        color: "white"
        // The picker has its own rail at the same place; taps on it must not
        // reach these buttons underneath.
        enabled: !root.pickerOpen
        Rectangle { width: 2 * root.s; height: parent.height; color: "black" }

        // Status block: one line per fact, so a change repaints one line.
        Column {
            x: 14 * root.s
            y: 20 * root.s
            width: parent.width - 20 * root.s
            spacing: 10 * root.s
            Text {
                width: parent.width
                text: root.created > 0 ? Qt.formatDateTime(new Date(root.created), "dd/MM hh:mm") : "Esquisse"
                font.pixelSize: 24 * root.s
                font.bold: true
            }
            Text {
                width: parent.width
                elide: Text.ElideRight
                text: root.engineReady(prefs.engine) ? root.engineNames[prefs.engine] : (prefs.engine === "b" ? "Image" : "Claude") + " non configuré"
                font.pixelSize: 22 * root.s
            }
            Rectangle {
                width: parent.width
                height: stateLine.height + 8 * root.s
                color: root.busy ? "black" : "white"
                Text {
                    id: stateLine
                    x: 4 * root.s
                    y: 4 * root.s
                    width: parent.width - 8 * root.s
                    wrapMode: Text.WordWrap
                    maximumLineCount: 3
                    elide: Text.ElideRight
                    text: !root.connected ? "démarrage…" : root.stateText
                    color: root.busy ? "white" : "black"
                    font.pixelSize: 22 * root.s
                }
            }
            Text {
                width: parent.width
                wrapMode: Text.WordWrap
                maximumLineCount: 2
                elide: Text.ElideRight
                text: root.subject
                font.pixelSize: 22 * root.s
                font.italic: true
            }
            Text {
                width: parent.width
                wrapMode: Text.WordWrap
                text: root.latencyText
                font.pixelSize: 22 * root.s
            }
            Rectangle {
                readonly property bool low: root.budgetLeft(prefs.engine) < 0.2 * (prefs.engine === "b" ? root.budget.limitB : root.budget.limitA)
                width: parent.width
                height: budgetLine.height + 8 * root.s
                color: low ? "black" : "white"
                Text {
                    id: budgetLine
                    x: 4 * root.s
                    y: 4 * root.s
                    width: parent.width - 8 * root.s
                    wrapMode: Text.WordWrap
                    text: "A " + root.cents(root.budget.spentA) + "/" + root.cents(root.budget.limitA) + " c\nB " + root.cents(root.budget.spentB) + "/" + root.cents(root.budget.limitB) + " c"
                    color: parent.low ? "white" : "black"
                    font.pixelSize: 22 * root.s
                }
            }
            Text {
                width: parent.width
                wrapMode: Text.WordWrap
                text: (page.lastDevice || "stylet") + "\n" + Math.round(root.used / 1048576) + "/" + Math.round(root.limit / 1048576) + " Mo"
                font.pixelSize: 22 * root.s
            }
        }

        // Buttons, listed top to bottom; Fermer sits at the bottom, next to
        // the thumb, with Accepter and Rejeter right above it.
        Column {
            id: buttons
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 12 * root.s
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 12 * root.s
            RailButton {
                s: root.s
                text: "Doigt"
                value: prefs.fingerDraws ? "dessine" : "gestes"
                onClicked: prefs.fingerDraws = !prefs.fingerDraws
            }
            RailButton {
                id: sessionsButton
                s: root.s
                text: "Séances"
                onClicked: {
                    root.stop();
                    root.send({ op: "flush" });
                    root.send({ op: "sessions" });
                    root.pickerOpen = true;
                }
            }
            RailButton {
                s: root.s
                text: "Exporter"
                enabled: root.hasDrawing
                onClicked: root.send({ op: "export", pending: !page.aiHidden })
            }
            RailButton {
                s: root.s
                text: "Effacer"
                enabled: root.hasDrawing || root.hasPending
                onClicked: root.edit("clear")
            }
            RailButton {
                s: root.s
                text: "Moteur"
                value: root.engineNames[prefs.engine]
                enabled: (root.engineA ? 2 : 0) + (root.engineB ? 1 : 0) >= 2
                onClicked: {
                    root.stop();
                    root.nextEngine();
                    root.dirty = true;
                }
            }
            RailButton {
                s: root.s
                text: "Auto"
                value: prefs.auto && root.engineReady(prefs.engine) && root.budgetOk(prefs.engine) ? "oui" : "non"
                enabled: root.engineReady(prefs.engine) && root.budgetOk(prefs.engine)
                onClicked: {
                    prefs.auto = !prefs.auto;
                    if (!prefs.auto)
                        root.stop();
                }
            }
            RailButton {
                s: root.s
                text: "Rétablir"
                enabled: root.canRedo
                onClicked: root.edit("redo")
            }
            RailButton {
                s: root.s
                text: "Annuler"
                enabled: root.canUndo
                onClicked: root.edit("undo")
            }
            RailButton {
                s: root.s
                text: page.aiHidden ? "Afficher" : "Masquer"
                value: "IA"
                enabled: root.hasPending
                onClicked: page.aiHidden = !page.aiHidden
            }
            RailButton {
                id: askButton
                s: root.s
                text: root.busy ? "Arrêter" : "Proposer"
                active: root.busy
                enabled: root.busy || root.canAsk
                onClicked: {
                    if (root.busy) {
                        root.stop();
                    } else {
                        root.dirty = true;
                        root.ask();
                    }
                }
            }
            RailButton {
                s: root.s
                text: "Rejeter"
                enabled: root.hasPending
                onClicked: root.edit("reject")
            }
            RailButton {
                s: root.s
                text: "Accepter"
                enabled: root.hasPending
                onClicked: root.edit("accept")
            }
            RailButton {
                id: closeButton
                s: root.s
                text: "Fermer"
                onClicked: {
                    root.unloading();
                    root.close();
                }
            }
        }
    }

    SessionPicker {
        id: picker
        anchors.fill: parent
        visible: root.pickerOpen
        s: root.s
        railWidth: root.railWidth
        storageFull: root.used > 0.95 * root.limit
        onBack: root.pickerOpen = false
        onCloseApp: {
            root.unloading();
            root.close();
        }
        onOpenSession: id => {
            root.send({ op: "load", session: id });
            root.pickerOpen = false;
        }
        onNewSession: {
            root.send({ op: "new" });
            root.pickerOpen = false;
        }
        onExportSession: id => root.send({ op: "export", session: id, pending: false })
        onDeleteSession: id => root.send({ op: "delete", session: id })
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
                // Fingers that draw start the close gesture only from the
                // very edge, so a stroke near the bottom does not close.
                var edge = (prefs.fingerDraws ? 40 : 120) * root.s;
                if (parent.pressY >= root.height - edge && parent.pressY - parent.lastY >= root.height / 5) {
                    root.unloading();
                    root.close();
                }
            }
            onPointChanged: if (active) parent.lastY = point.position.y
        }
    }

    AppLoad {
        id: appload
        applicationID: "esquisse"
        onMessageReceived: (type, contents) => root.onBackendMessage(contents)
    }
}
