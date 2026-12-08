pragma ComponentBehavior: Bound
import QtQuick 2.15

// Search written with the stylus. Once the writing pauses, Claude reads it
// and proposes filters; they are shown, editable, and nothing runs before
// Valider.
Item {
    id: pen

    property var app
    readonly property real s: app ? app.s : 1
    readonly property var d: app ? (app.store[app.key] || null) : null
    readonly property bool busy: app ? !!app.store["busy:" + app.key] : false
    readonly property string failure: app ? (app.store["error:" + app.key] || "") : ""
    // Filters the reader took out of Claude's proposal.
    property var removed: []
    readonly property var filters: d ? d.filters.filter(f => removed.indexOf(f) < 0) : []
    readonly property string line: (filters.join(" ") + " " + (d && d.text ? d.text : "")).trim()

    function read() {
        if (drawing.strokes.length === 0)
            return;
        removed = [];
        const strokes = drawing.strokes.map(st => {
            const flat = [];
            for (const p of st)
                flat.push(Math.round(p.x), Math.round(p.y));
            return flat;
        });
        app.send({ op: "pen", strokes: strokes, width: Math.round(drawing.width), height: Math.round(drawing.height) }, app.key, false);
    }

    Header {
        id: header
        width: parent.width - rail.width
        s: pen.s
        title: "Recherche au stylet"
        meta: "écris en mots, Claude propose des filtres"
    }

    Rectangle {
        id: paper
        anchors.top: header.bottom
        anchors.topMargin: Math.round(24 * pen.s)
        x: Math.round(32 * pen.s)
        width: header.width - Math.round(64 * pen.s)
        height: Math.round(500 * pen.s)
        radius: Math.round(24 * pen.s)
        border.color: "black"
        border.width: Math.round(4 * pen.s)
        clip: true

        Repeater {
            model: 7
            Rectangle {
                required property int index
                y: Math.round((index + 1) * 124 * pen.s)
                x: Math.round(20 * pen.s)
                width: paper.width - Math.round(40 * pen.s)
                height: Math.max(1, Math.round(2 * pen.s))
                color: "#c8c8c8"
            }
        }

        DrawingCanvas {
            id: drawing
            anchors.fill: parent
            anchors.margins: paper.border.width
            color: "transparent"
            lineWidth: Math.max(3, Math.round(5 * pen.s))
            onStrokesChanged: {
                if (strokes.length > 0)
                    idle.restart();
            }
            onStrokeStarted: idle.stop()
        }

        Timer {
            id: idle
            interval: 1500
            onTriggered: pen.read()
        }
    }

    Column {
        anchors.top: paper.bottom
        anchors.topMargin: Math.round(28 * pen.s)
        x: Math.round(32 * pen.s)
        width: header.width - Math.round(64 * pen.s)
        spacing: Math.round(22 * pen.s)

        Status {
            s: pen.s
            busy: pen.busy
            failure: pen.failure
            hasData: false
            text: pen.failure !== "" ? pen.failure : "Claude lit l'écriture…"
        }

        Label {
            visible: pen.d === null && !pen.busy && pen.failure === ""
            width: parent.width
            s: pen.s
            size: 26
            color: "#333333"
            text: "Exemple : « pods qui redémarrent sur orion depuis ce matin ». La lecture part 1,5 s après le dernier trait."
        }

        Label {
            visible: pen.d !== null
            s: pen.s
            size: 26
            font.bold: true
            text: "Claude a lu"
        }
        Rectangle {
            visible: pen.d !== null
            width: parent.width
            height: readText.implicitHeight + Math.round(28 * pen.s)
            radius: Math.round(18 * pen.s)
            color: "#ebebeb"
            Label {
                id: readText
                x: Math.round(24 * pen.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(48 * pen.s)
                s: pen.s
                size: 28
                text: pen.d ? "« " + pen.d.read + " »" : ""
            }
        }

        Label {
            visible: pen.d !== null
            s: pen.s
            size: 26
            font.bold: true
            text: "Filtres proposés : rien n'est lancé avant Valider"
        }
        Flow {
            visible: pen.d !== null
            width: parent.width
            spacing: Math.round(12 * pen.s)
            Repeater {
                model: pen.filters
                Chip {
                    required property string modelData
                    s: pen.s
                    strong: true
                    talos: modelData.startsWith("on:")
                    name: modelData + "  ×"
                    onClicked: pen.removed = pen.removed.concat([modelData])
                }
            }
        }
        Label {
            visible: pen.d !== null
            s: pen.s
            size: 22
            color: "#444444"
            text: "La requête qui sera exécutée"
        }
        Rectangle {
            visible: pen.d !== null
            width: parent.width
            height: Math.round(80 * pen.s)
            radius: Math.round(18 * pen.s)
            border.color: "black"
            border.width: Math.max(2, Math.round(2 * pen.s))
            Label {
                x: Math.round(24 * pen.s)
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(48 * pen.s)
                s: pen.s
                mono: true
                size: 28
                elide: Text.ElideLeft
                wrapMode: Text.NoWrap
                text: pen.line
            }
        }
        Label {
            visible: pen.d !== null && pen.d.note !== ""
            width: parent.width
            s: pen.s
            size: 24
            text: pen.d ? pen.d.note : ""
        }

        Rectangle {
            visible: pen.d !== null
            width: parent.width
            height: Math.max(2, Math.round(2 * pen.s))
            color: "black"
        }
        Label {
            visible: pen.d !== null
            s: pen.s
            size: 24
            font.bold: true
            text: "Envoyé à Claude"
        }
        Repeater {
            model: pen.d ? pen.d.sent : []
            Label {
                required property var modelData
                width: header.width - Math.round(64 * pen.s)
                s: pen.s
                size: 22
                text: "• " + modelData.label
            }
        }
        Label {
            visible: pen.d !== null
            width: parent.width
            s: pen.s
            size: 22
            color: "#444444"
            text: pen.d ? "claude-opus-5-5 · effort low · clé partagée des apps · " + pen.d.cost : ""
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: pen.s
        onCloseRequested: pen.app.close()
        onBackRequested: pen.app.back()

        RailButton {
            s: pen.s
            text: "Clavier"
            onClicked: {
                pen.app.query = pen.line;
                pen.app.back();
            }
        }
        RailButton {
            s: pen.s
            text: "Effacer"
            enabled: drawing.strokes.length > 0
            onClicked: {
                drawing.clear();
                pen.app.put(pen.app.key, null);
                pen.removed = [];
            }
        }
        RailButton {
            s: pen.s
            text: "Relire"
            enabled: drawing.strokes.length > 0 && !pen.busy
            onClicked: pen.read()
        }
        RailButton {
            objectName: "penGo"
            s: pen.s
            text: "Valider"
            selected: true
            height: Math.round(120 * pen.s)
            enabled: pen.line.trim() !== ""
            onClicked: pen.app.search(pen.line)
        }
    }
}
