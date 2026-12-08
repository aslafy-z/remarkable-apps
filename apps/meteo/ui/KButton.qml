import QtQuick 2.15

// Pill-shaped black-on-white button sized for a finger on the e-ink screen.
Rectangle {
    id: button

    // Layout scale, see main.qml.
    property real s: 1
    property alias text: label.text
    // Font size at scale 1; larger for a button that shows a single sign.
    property int textSize: 30
    // Drawn inverted, to mark the active entry of a group.
    property bool selected: false

    signal clicked

    implicitWidth: label.implicitWidth + Math.round(56 * s)
    implicitHeight: Math.round(76 * s)
    radius: height / 2
    color: selected || area.armed ? "black" : "white"
    border.color: "black"
    border.width: Math.max(1, Math.round(2 * s))
    opacity: enabled ? 1 : 0.3

    Text {
        id: label
        anchors.centerIn: parent
        color: button.selected || area.armed ? "white" : "black"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(button.textSize * button.s)
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * button.s)
        onTapped: button.clicked()
    }
}
