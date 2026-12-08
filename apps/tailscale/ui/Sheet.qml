pragma ComponentBehavior: Bound
import QtQuick 2.15

// A choice laid over the current view: the actions of a row, a list
// filter, a merge method, a confirmation. The question sits in a box at
// the bottom, next to the rail, and the answers are rail buttons where the
// thumb already is. Cancel takes the place of Close.
Rectangle {
    id: sheet

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property string detail: ""
    // [{ key, label, selected? }], drawn from the top of the rail down.
    property var options: []
    property bool busy: false
    property string error: ""

    signal chosen(string key)
    signal cancelled

    color: "white"

    // Swallows taps aimed at the view underneath.
    MouseArea {
        anchors.fill: parent
    }

    Rectangle {
        anchors.left: parent.left
        anchors.leftMargin: Math.round(48 * sheet.s)
        anchors.right: rail.left
        anchors.rightMargin: Math.round(48 * sheet.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(48 * sheet.s)
        height: content.height + Math.round(100 * sheet.s)
        radius: Math.round(32 * sheet.s)
        border.color: "black"
        border.width: Math.max(2, Math.round(4 * sheet.s))

        Column {
            id: content
            anchors.centerIn: parent
            width: parent.width - Math.round(100 * sheet.s)
            spacing: Math.round(28 * sheet.s)

            Text {
                objectName: "sheetTitle"
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: sheet.title
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(40 * sheet.s)
            }

            Text {
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                visible: text !== ""
                text: sheet.detail
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * sheet.s)
            }

            Text {
                objectName: "sheetError"
                width: parent.width
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                visible: text !== ""
                text: sheet.error
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(28 * sheet.s)
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: sheet.s

        Repeater {
            model: sheet.options

            RailButton {
                required property var modelData
                objectName: "option-" + modelData.key
                s: sheet.s
                text: sheet.busy ? "Working…" : modelData.label
                selected: modelData.selected === true
                enabled: !sheet.busy
                onClicked: sheet.chosen(modelData.key)
            }
        }

        RailButton {
            objectName: "sheetCancel"
            s: sheet.s
            text: "Cancel"
            onClicked: sheet.cancelled()
        }
    }
}
