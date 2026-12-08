import QtQuick 2.15

// A count on the home page: hatched for Talos, black when it needs looking.
Rectangle {
    id: tile

    property real s: 1
    property string big: ""
    property string small: ""
    property bool talos: false
    property bool dark: false

    signal clicked

    height: Math.round(112 * s)
    radius: Math.round(20 * s)
    color: area.armed || dark ? "black" : (talos ? "white" : "#ebebeb")
    border.color: "black"
    border.width: Math.max(2, Math.round(2 * s))

    Hatch {
        anchors.fill: parent
        anchors.margins: tile.border.width
        radius: tile.radius - tile.border.width
        spacing: Math.round(10 * tile.s)
        line: Math.max(1, Math.round(2 * tile.s))
        visible: tile.talos && !area.armed
    }

    Column {
        x: Math.round(20 * tile.s)
        anchors.verticalCenter: parent.verticalCenter

        Text {
            text: tile.big
            color: area.armed || tile.dark ? "white" : "black"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(40 * tile.s)
            Rectangle { anchors.fill: parent; anchors.margins: -3; z: -1; visible: tile.talos && !area.armed; color: "white" }
        }
        Text {
            text: tile.small
            color: area.armed || tile.dark ? "white" : "black"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * tile.s)
            Rectangle { anchors.fill: parent; anchors.margins: -3; z: -1; visible: tile.talos && !area.armed; color: "white" }
        }
    }

    TapArea {
        id: area
        anchors.fill: parent
        onTapped: tile.clicked()
    }
}
