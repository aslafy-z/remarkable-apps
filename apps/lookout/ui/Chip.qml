import QtQuick 2.15

// A linked object: a small kind label and its name. Machines are hatched.
Rectangle {
    id: chip

    property real s: 1
    property string label: ""
    property string name: ""
    property string shape: ""
    property bool talos: false
    property bool strong: false

    signal clicked

    width: row.implicitWidth + Math.round(28 * s)
    height: Math.round(56 * s)
    radius: Math.round(14 * s)
    color: area.armed ? "black" : "white"
    border.color: "black"
    border.width: strong ? Math.round(5 * s) : Math.max(2, Math.round(2 * s))

    Hatch {
        anchors.fill: parent
        anchors.margins: chip.border.width
        radius: chip.radius - chip.border.width
        spacing: Math.round(10 * chip.s)
        line: Math.max(1, Math.round(2 * chip.s))
        visible: chip.talos && !area.armed
    }

    Row {
        id: row
        anchors.centerIn: parent
        spacing: Math.round(10 * chip.s)

        ShapeIcon {
            visible: chip.shape !== ""
            anchors.verticalCenter: parent.verticalCenter
            shape: chip.shape
            s: chip.s * 0.8
            ink: area.armed ? "white" : "black"
        }

        Text {
            visible: chip.label !== ""
            anchors.verticalCenter: parent.verticalCenter
            text: chip.label
            font.family: "Noto Sans"
            font.pixelSize: Math.round(20 * chip.s)
            color: area.armed ? "white" : "#444444"
            Rectangle { anchors.fill: parent; anchors.margins: -2; z: -1; visible: chip.talos && !area.armed; color: "white" }
        }

        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: chip.name
            textFormat: Text.PlainText
            font.family: "Noto Mono"
            font.pixelSize: Math.round(24 * chip.s)
            color: area.armed ? "white" : "black"
            Rectangle { anchors.fill: parent; anchors.margins: -2; z: -1; visible: chip.talos && !area.armed; color: "white" }
        }
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * chip.s)
        onTapped: chip.clicked()
    }
}
