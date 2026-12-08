import QtQuick 2.15

// Title bar of a view: a small caption, the title in large type and, on
// the right, the time of the read. Talos views are hatched.
Rectangle {
    id: header

    property real s: 1
    property string caption: ""
    property string title: ""
    property bool mono: false
    property string meta: ""
    property bool talos: false

    height: Math.round(116 * s)
    color: "white"

    Hatch {
        anchors.fill: parent
        spacing: Math.round(10 * header.s)
        line: Math.max(1, Math.round(2 * header.s))
        visible: header.talos
    }

    Column {
        anchors.left: parent.left
        anchors.leftMargin: Math.round(32 * header.s)
        anchors.right: side.left
        anchors.rightMargin: Math.round(16 * header.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(2 * header.s)

        Text {
            visible: header.caption !== ""
            text: header.caption
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(22 * header.s)
            font.letterSpacing: Math.round(1 * header.s)
            elide: Text.ElideRight
            width: Math.min(implicitWidth, parent.width)
            Rectangle { anchors.fill: parent; z: -1; visible: header.talos; color: "white" }
        }

        Text {
            text: header.title
            font.family: header.mono ? "Noto Mono" : "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(40 * header.s)
            elide: Text.ElideMiddle
            width: Math.min(implicitWidth, parent.width)
            Rectangle { anchors.fill: parent; z: -1; visible: header.talos; color: "white" }
        }
    }

    Text {
        id: side
        anchors.right: parent.right
        anchors.rightMargin: Math.round(32 * header.s)
        anchors.verticalCenter: parent.verticalCenter
        text: header.meta
        horizontalAlignment: Text.AlignRight
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * header.s)
        color: "#333333"
        Rectangle { anchors.fill: parent; z: -1; visible: header.talos; color: "white" }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: Math.max(2, Math.round(3 * header.s))
        color: "black"
    }
}
