import QtQuick 2.15

// The incident briefing at the top of the home page: up to three incidents
// that tie together what is wrong across the homelab, each with the chain
// of signals, the likely cause and the row a tap opens. Shown only when the
// briefing key is installed (brief.state is not "off"). It is text:
// nothing in it runs anything.
Column {
    id: brief
    property real u: 1
    property var model: null
    // For each incident, the row a tap opens here, or null when the Kube
    // app opens it.
    property var targets: []
    signal opened(var target)

    readonly property string state_: model ? model.state : "off"
    readonly property var incidents: model && model.incidents ? model.incidents : []

    visible: model !== null && state_ !== "off"
    spacing: 6 * u

    function headline() {
        if (!model) return "";
        var parts = ["Briefing"];
        if (model.time) parts.push(model.time);
        if (model.signals > 0) parts.push(model.signals + (model.signals > 1 ? " problèmes" : " problème"));
        return parts.join("  ·  ");
    }

    Item {
        width: parent.width
        height: head.implicitHeight
        Text {
            textFormat: Text.PlainText
            id: head
            objectName: "briefHead"
            text: brief.headline().toUpperCase()
            color: "#333"
            font.family: "Noto Mono"
            font.pixelSize: 17 * brief.u
            font.letterSpacing: 2 * brief.u
        }
        Text {
            textFormat: Text.PlainText
            anchors.left: head.right
            anchors.leftMargin: 16 * brief.u
            anchors.right: parent.right
            anchors.baseline: head.baseline
            horizontalAlignment: Text.AlignRight
            elide: Text.ElideLeft
            text: brief.model && brief.model.budget ? brief.model.budget : ""
            color: "#555"
            font.family: "Noto Mono"
            font.pixelSize: 15 * brief.u
        }
    }

    Text {
        textFormat: Text.PlainText
        objectName: "briefNote"
        width: parent.width
        visible: text !== ""
        text: brief.model && brief.model.note ? brief.model.note : (brief.incidents.length === 0 && brief.state_ === "pending" ? "Briefing en cours…" : "")
        wrapMode: Text.Wrap
        color: "black"
        font.family: "Noto Serif"
        font.italic: true
        font.pixelSize: 20 * brief.u
    }

    Repeater {
        model: brief.incidents
        Item {
            id: incident
            readonly property var inc: modelData
            readonly property var target: index < brief.targets.length ? brief.targets[index] : null
            readonly property bool here: target !== null && target !== undefined
            objectName: "incident" + index
            width: brief.width
            height: body.implicitHeight + 12 * brief.u

            Rectangle {
                y: 6 * brief.u
                width: 6 * brief.u
                height: parent.height - 12 * brief.u
                color: "black"
            }
            Column {
                id: body
                x: 22 * brief.u
                y: 6 * brief.u
                width: parent.width - x
                spacing: 2 * brief.u
                Item {
                    width: parent.width
                    height: title.implicitHeight
                    Text {
                        textFormat: Text.PlainText
                        id: title
                        objectName: "incidentTitle"
                        anchors.left: parent.left
                        anchors.right: goes.left
                        anchors.rightMargin: 12 * brief.u
                        elide: Text.ElideRight
                        text: incident.inc.title
                        color: "black"
                        font.family: "Noto Serif"
                        font.bold: true
                        font.pixelSize: 26 * brief.u
                    }
                    Tag {
                        id: goes
                        objectName: "incidentOpen"
                        unit: brief.u
                        anchors.right: parent.right
                        anchors.verticalCenter: title.verticalCenter
                        label: incident.inc.open ? (incident.here ? "ouvrir" : "dans Kube") : ""
                        loud: incident.here
                    }
                }
                Text {
                    textFormat: Text.PlainText
                    objectName: "incidentSteps"
                    width: parent.width
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                    text: (incident.inc.steps || []).join("  →  ")
                    color: "#222"
                    font.family: "Noto Sans"
                    font.pixelSize: 19 * brief.u
                }
                Text {
                    textFormat: Text.PlainText
                    objectName: "incidentCause"
                    width: parent.width
                    visible: text !== ""
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                    text: incident.inc.cause ? "Cause : " + incident.inc.cause : ""
                    color: "black"
                    font.family: "Noto Sans"
                    font.italic: true
                    font.pixelSize: 19 * brief.u
                }
            }
            Touch {
                anchors.fill: parent
                unit: brief.u
                enabled: incident.here
                onTapped: brief.opened(incident.target)
            }
        }
    }
}
