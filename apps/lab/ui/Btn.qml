import QtQuick 2.15

// Square outlined button: black when active, gray and inert when dim.
Rectangle {
    id: btn
    property string label: ""
    property bool active: false
    property bool dim: false
    property real unit: 1
    property real size: 22
    signal tapped

    height: 64 * unit
    width: text.implicitWidth + 36 * unit
    color: active ? "black" : "white"
    border.width: 2 * unit
    border.color: dim ? "#999" : "black"

    Text {
        textFormat: Text.PlainText
        id: text
        anchors.centerIn: parent
        text: btn.label
        color: btn.active ? "white" : btn.dim ? "#999" : "black"
        font.family: "Noto Sans"
        font.pixelSize: btn.size * btn.unit
        font.bold: true
    }
    Touch {
        anchors.fill: parent
        unit: btn.unit
        onTapped: if (!btn.dim) btn.tapped()
    }
}
