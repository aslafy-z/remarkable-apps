import QtQuick 2.15

// Flat e-ink button: black when active, outlined otherwise.
Rectangle {
    id: btn
    property string label: ""
    property bool active: false
    property real unit: 1
    signal tapped

    height: 84 * unit
    width: text.implicitWidth + 44 * unit
    radius: 10 * unit
    color: active ? "black" : "white"
    border.width: 3 * unit
    border.color: "black"

    Text {
        id: text
        anchors.centerIn: parent
        text: btn.label
        color: btn.active ? "white" : "black"
        font.pixelSize: 30 * btn.unit
        font.bold: true
    }
    MouseArea {
        anchors.fill: parent
        onClicked: btn.tapped()
    }
}
