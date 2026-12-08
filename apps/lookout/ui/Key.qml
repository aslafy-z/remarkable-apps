import QtQuick 2.15

// One key of the on-screen keyboard.
Rectangle {
    id: key

    property real s: 1
    property string label: ""
    property bool mono: true

    signal clicked

    height: Math.round(92 * s)
    radius: Math.round(18 * s)
    color: area.armed ? "black" : "white"
    border.color: "black"
    border.width: Math.max(2, Math.round(2 * s))

    Text {
        anchors.centerIn: parent
        text: key.label
        color: area.armed ? "white" : "black"
        font.family: key.mono ? "Noto Mono" : "Noto Sans"
        font.pixelSize: Math.round((key.mono ? 38 : 26) * key.s)
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(30 * key.s)
        onTapped: key.clicked()
    }
}
