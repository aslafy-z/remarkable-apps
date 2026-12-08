import QtQuick 2.15

// Rounded text button: a filter chip (filled when selected) or an
// outlined action such as "Suivre".
Rectangle {
    id: pill

    property real s: 1
    property string text: ""
    property bool selected: false
    property int textSize: 26

    signal clicked

    width: label.implicitWidth + Math.round(56 * s)
    height: Math.round(64 * s)
    radius: height / 2
    color: selected || area.armed ? "black" : "white"
    border.color: selected ? "black" : "#707070"
    border.width: Math.max(1, Math.round(2 * s))

    Text {
        id: label
        anchors.centerIn: parent
        text: pill.text
        color: pill.selected || area.armed ? "white" : "black"
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(pill.textSize * pill.s)
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * pill.s)
        onTapped: pill.clicked()
    }
}
