import QtQuick 2.15

// Square outlined button for sheets and the keyboard: black when active,
// grey and inert when dim.
Rectangle {
    id: btn
    property string label: ""
    property bool active: false
    property bool dim: false
    property real unit: 1
    property real size: 24
    signal tapped

    height: 72 * unit
    width: text.implicitWidth + 40 * unit
    color: active || area.armed ? "black" : "white"
    border.width: 2 * unit
    border.color: dim ? "#999" : "black"

    Text {
        id: text
        anchors.centerIn: parent
        text: btn.label
        color: btn.active || area.armed ? "white" : btn.dim ? "#999" : "black"
        font.family: "Noto Sans"
        font.pixelSize: btn.size * btn.unit
        font.bold: true
    }
    TapArea {
        id: area
        anchors.fill: parent
        slop: 40 * btn.unit
        onTapped: if (!btn.dim) btn.tapped()
    }
}
