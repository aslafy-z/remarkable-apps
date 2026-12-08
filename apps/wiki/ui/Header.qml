import QtQuick 2.15

// Title bar of a view: a bold title and a line of context under it.
Item {
    id: header

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property string subtitle: ""

    height: Math.round(110 * s)

    Column {
        anchors.left: parent.left
        anchors.leftMargin: Math.round(40 * header.s)
        anchors.right: parent.right
        anchors.rightMargin: Math.round(24 * header.s)
        anchors.verticalCenter: parent.verticalCenter

        Text {
            objectName: "headerTitle"
            width: parent.width
            text: header.title
            textFormat: Text.PlainText
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(34 * header.s)
        }

        Text {
            objectName: "headerSubtitle"
            width: parent.width
            text: header.subtitle
            textFormat: Text.PlainText
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * header.s)
        }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: Math.max(1, Math.round(2 * header.s))
        color: "black"
    }
}
