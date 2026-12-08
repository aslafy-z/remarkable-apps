import QtQuick 2.15

// Flat e-ink button: black when active, outlined otherwise, gray and inert
// when dim so that it keeps its place while it has nothing to do.
Rectangle {
    id: btn
    property string label: ""
    property bool active: false
    property bool dim: false
    property real unit: 1
    property real size: 28
    signal tapped

    height: 80 * unit
    width: text.implicitWidth + 48 * unit
    radius: 8 * unit
    color: active ? "black" : "white"
    border.width: 3 * unit
    border.color: dim ? "#aaa" : "black"

    Text {
        id: text
        anchors.centerIn: parent
        text: btn.label
        color: btn.dim ? "#aaa" : btn.active ? "white" : "black"
        font.family: "Noto Sans"
        font.pixelSize: btn.size * btn.unit
        font.bold: true
    }
    MouseArea {
        anchors.fill: parent
        onClicked: if (!btn.dim) btn.tapped()
    }
}
