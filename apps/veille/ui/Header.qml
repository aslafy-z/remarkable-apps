import QtQuick 2.15

// View header, 96 px: title and sync state on the first line, a context
// line and the offline readiness on the second, then a rule.
Item {
    id: header

    property real s: 1
    property string title: ""
    property string context: ""
    property bool contextBold: false
    property string sync: ""
    property bool syncBold: false
    property string readiness: ""
    property bool readinessBold: false

    width: Math.round(1204 * s)
    height: Math.round(96 * s)

    Text {
        objectName: "headerTitle"
        x: Math.round(36 * header.s)
        y: Math.round(10 * header.s)
        width: Math.round(800 * header.s)
        text: header.title
        textFormat: Text.PlainText
        elide: Text.ElideRight
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(36 * header.s)
    }

    Text {
        objectName: "headerSync"
        anchors.right: parent.right
        anchors.rightMargin: Math.round(24 * header.s)
        y: Math.round(18 * header.s)
        text: header.sync
        textFormat: Text.PlainText
        font.family: "Noto Sans"
        font.bold: header.syncBold
        font.pixelSize: Math.round(24 * header.s)
    }

    Text {
        objectName: "headerContext"
        x: Math.round(36 * header.s)
        y: Math.round(58 * header.s)
        width: Math.round(820 * header.s)
        text: header.context
        textFormat: Text.PlainText
        elide: Text.ElideRight
        color: header.contextBold ? "black" : "#555555"
        font.bold: header.contextBold
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * header.s)
    }

    Text {
        objectName: "headerReadiness"
        anchors.right: parent.right
        anchors.rightMargin: Math.round(24 * header.s)
        y: Math.round(58 * header.s)
        text: header.readiness
        textFormat: Text.PlainText
        color: header.readinessBold ? "black" : "#555555"
        font.bold: header.readinessBold
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * header.s)
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: Math.max(2, Math.round(3 * header.s))
        color: "black"
    }
}
