import QtQuick 2.15

// Asks before an action changes the cluster. For "scale" it also sets the
// replica count, with two buttons instead of a keyboard. The answer buttons
// sit in the control column, where the button that asked was.
Rectangle {
    id: confirm

    // Layout scale, see main.qml.
    property real s: 1
    // "delete", "restart" or "scale".
    property string action: ""
    property string question: ""
    property string consequence: ""
    property int replicas: 0
    property int maxReplicas: 100
    property bool busy: false
    property string error: ""

    readonly property var verbs: ({ "delete": "Delete", "restart": "Restart", "scale": "Scale" })

    signal confirmed
    signal cancelled
    signal replicasPicked(int count)

    color: "white"

    // Swallows taps aimed at the view underneath.
    MouseArea {
        anchors.fill: parent
    }

    Rectangle {
        anchors.left: parent.left
        anchors.leftMargin: Math.round(60 * confirm.s)
        anchors.right: rail.left
        anchors.rightMargin: Math.round(60 * confirm.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(60 * confirm.s)
        height: content.height + Math.round(120 * confirm.s)
        radius: Math.round(32 * confirm.s)
        border.color: "black"
        border.width: Math.max(2, Math.round(4 * confirm.s))

        Column {
            id: content
            anchors.centerIn: parent
            width: parent.width - Math.round(120 * confirm.s)
            spacing: Math.round(40 * confirm.s)

            Text {
                objectName: "confirmQuestion"
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: confirm.question
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(44 * confirm.s)
            }

            Text {
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                visible: text !== ""
                text: confirm.consequence
                font.family: "Noto Sans"
                font.pixelSize: Math.round(30 * confirm.s)
            }

            Text {
                objectName: "confirmError"
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                visible: text !== ""
                text: confirm.error
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(30 * confirm.s)
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: confirm.s

        Text {
            objectName: "scaleValue"
            width: Math.round(168 * confirm.s)
            horizontalAlignment: Text.AlignHCenter
            visible: confirm.action === "scale"
            text: confirm.replicas
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(72 * confirm.s)
        }

        RailButton {
            objectName: "scalePlus"
            s: confirm.s
            textSize: 44
            text: "+"
            visible: confirm.action === "scale"
            enabled: !confirm.busy && confirm.replicas < confirm.maxReplicas
            onClicked: confirm.replicasPicked(confirm.replicas + 1)
        }

        RailButton {
            objectName: "scaleMinus"
            s: confirm.s
            textSize: 44
            text: "–"
            visible: confirm.action === "scale"
            enabled: !confirm.busy && confirm.replicas > 0
            onClicked: confirm.replicasPicked(confirm.replicas - 1)
        }

        RailButton {
            objectName: "confirmOk"
            s: confirm.s
            selected: true
            text: confirm.busy ? "Working…" : (confirm.verbs[confirm.action] || "")
            enabled: !confirm.busy
            onClicked: confirm.confirmed()
        }

        RailButton {
            objectName: "confirmCancel"
            s: confirm.s
            text: "Cancel"
            onClicked: confirm.cancelled()
        }
    }
}
