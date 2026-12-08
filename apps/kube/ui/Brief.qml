pragma ComponentBehavior: Bound
import QtQuick 2.15

// The incident briefing at the top of the home page: up to three incidents
// that tie together what is wrong across the homelab, each with the chain
// of signals, the likely cause and the object a tap opens. Shown only when
// the briefing key is installed (brief.state is not "off"). It is text:
// nothing in it runs anything.
Column {
    id: brief

    property real s: 1
    // The briefing as the backend sends it, or null.
    property var model: null
    // For each incident, the object a tap opens here, or null when the Lab
    // app opens it.
    property var targets: []

    signal opened(var target)

    readonly property string state_: model ? model.state : "off"
    readonly property var incidents: model && model.incidents ? model.incidents : []

    visible: model !== null && state_ !== "off"
    spacing: Math.round(10 * s)

    function headline() {
        if (!model)
            return "";
        const parts = ["Briefing"];
        if (model.time)
            parts.push(model.time);
        if (model.signals > 0)
            parts.push(model.signals + (model.signals > 1 ? " problèmes" : " problème"));
        return parts.join(" · ");
    }

    Item {
        width: parent.width
        height: head.implicitHeight

        Text {
            id: head
            objectName: "briefHead"
            text: brief.headline()
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(30 * brief.s)
        }

        Text {
            anchors.left: head.right
            anchors.leftMargin: Math.round(16 * brief.s)
            anchors.right: parent.right
            anchors.baseline: head.baseline
            horizontalAlignment: Text.AlignRight
            text: brief.model && brief.model.budget ? brief.model.budget : ""
            elide: Text.ElideLeft
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.pixelSize: Math.round(20 * brief.s)
        }
    }

    Text {
        objectName: "briefNote"
        width: parent.width
        visible: text !== ""
        text: brief.model && brief.model.note ? brief.model.note : (brief.incidents.length === 0 && brief.state_ === "pending" ? "Briefing en cours…" : "")
        wrapMode: Text.Wrap
        textFormat: Text.PlainText
        font.family: "Noto Sans"
        font.italic: true
        font.pixelSize: Math.round(22 * brief.s)
    }

    Repeater {
        model: brief.incidents

        Item {
            id: incident
            required property var modelData
            required property int index
            readonly property var target: index < brief.targets.length ? brief.targets[index] : null
            readonly property bool here: target !== null && target !== undefined
            readonly property var open: modelData.open || null

            objectName: "incident" + index
            width: brief.width
            height: body.implicitHeight + Math.round(16 * brief.s)

            Rectangle {
                anchors.fill: parent
                color: "black"
                visible: incidentArea.armed
            }

            Rectangle {
                y: Math.round(8 * brief.s)
                width: Math.round(8 * brief.s)
                height: parent.height - Math.round(16 * brief.s)
                color: incidentArea.armed ? "white" : "black"
            }

            Column {
                id: body
                x: Math.round(24 * brief.s)
                y: Math.round(8 * brief.s)
                width: parent.width - x
                spacing: Math.round(2 * brief.s)

                Item {
                    width: parent.width
                    height: incidentTitle.implicitHeight

                    Text {
                        id: incidentTitle
                        objectName: "incidentTitle"
                        anchors.left: parent.left
                        anchors.right: goes.left
                        anchors.rightMargin: Math.round(12 * brief.s)
                        text: incident.modelData.title
                        color: incidentArea.armed ? "white" : "black"
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(28 * brief.s)
                    }

                    Text {
                        id: goes
                        objectName: "incidentOpen"
                        anchors.right: parent.right
                        anchors.baseline: incidentTitle.baseline
                        text: incident.open === null ? "" : (incident.here ? "Ouvrir ›" : "dans Lab")
                        color: incidentArea.armed ? "white" : "black"
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: incident.here
                        font.pixelSize: Math.round(22 * brief.s)
                    }
                }

                Text {
                    objectName: "incidentSteps"
                    width: parent.width
                    text: (incident.modelData.steps || []).join("  →  ")
                    color: incidentArea.armed ? "white" : "black"
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(22 * brief.s)
                }

                Text {
                    objectName: "incidentCause"
                    width: parent.width
                    visible: text !== ""
                    text: incident.modelData.cause ? "Cause : " + incident.modelData.cause : ""
                    color: incidentArea.armed ? "white" : "black"
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.italic: true
                    font.pixelSize: Math.round(22 * brief.s)
                }
            }

            TapArea {
                id: incidentArea
                anchors.fill: parent
                enabled: incident.here
                slop: Math.round(40 * brief.s)
                onTapped: brief.opened(incident.target)
            }
        }
    }

    Rectangle {
        width: parent.width
        height: Math.max(1, Math.round(2 * brief.s))
        color: "black"
    }
}
