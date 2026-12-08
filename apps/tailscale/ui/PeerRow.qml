import QtQuick 2.15
import "Look.js" as Look

// One dense two-line row of a device: name on top, address and details
// under it. Offline devices are gray; the selected one (exit node in use)
// has a bar on its left edge.
Item {
    id: row

    // Layout scale, see main.qml.
    property real s: 1
    property var peer: ({})
    // Replaces the generated second line, as the "None" row of exit nodes does.
    property string meta: ""
    property bool marked: false

    signal tapped

    height: Math.round(112 * s)

    Rectangle {
        anchors.fill: parent
        color: area.armed ? "black" : "white"
    }

    Rectangle {
        visible: row.marked
        width: Math.round(10 * row.s)
        height: parent.height - Math.round(24 * row.s)
        anchors.verticalCenter: parent.verticalCenter
        color: area.armed ? "white" : "black"
    }

    Column {
        x: Math.round(32 * row.s)
        width: parent.width - x - Math.round(16 * row.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(8 * row.s)

        Text {
            width: parent.width
            text: (row.peer.name || "")
            textFormat: Text.PlainText
            elide: Text.ElideRight
            color: area.armed ? "white" : (row.peer.online === false ? "#666666" : "black")
            font.family: "Noto Sans"
            font.bold: row.peer.online !== false
            font.pixelSize: Math.round(29 * row.s)
        }

        Text {
            width: parent.width
            text: row.meta !== "" ? row.meta : Look.peerMeta(row.peer)
            textFormat: Text.PlainText
            elide: Text.ElideRight
            color: area.armed ? "white" : "#333333"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * row.s)
        }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: 1
        color: "#999999"
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * row.s)
        onTapped: row.tapped()
    }
}
