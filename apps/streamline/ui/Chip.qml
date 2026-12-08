import QtQuick 2.15

// Status label. Filled black for the states that need attention.
Rectangle {
    id: chip
    property string label: ""
    property bool loud: false
    property real unit: 1

    visible: label !== ""
    height: 40 * unit
    width: text.implicitWidth + 24 * unit
    radius: 6 * unit
    color: loud ? "black" : "white"
    border.width: 2 * unit
    border.color: "black"

    Text {
        id: text
        anchors.centerIn: parent
        text: chip.label.toUpperCase()
        color: chip.loud ? "white" : "black"
        font.family: "Noto Sans"
        font.pixelSize: 19 * chip.unit
        font.bold: true
        font.letterSpacing: 1.2 * chip.unit
    }
}
