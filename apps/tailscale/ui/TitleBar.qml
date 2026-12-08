import QtQuick 2.15

// Title in large type with a line of context under it. Information only:
// every control is in the rail.
Item {
    id: bar

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property string subtitle: ""
    // Right-aligned, such as "Page 2 / 5" or "Loading…".
    property string aside: ""

    height: Math.round(120 * s)

    Text {
        id: asideText
        anchors.right: parent.right
        anchors.rightMargin: Math.round(32 * bar.s)
        anchors.verticalCenter: parent.verticalCenter
        text: bar.aside
        textFormat: Text.PlainText
        font.family: "Noto Sans"
        font.pixelSize: Math.round(24 * bar.s)
    }

    Column {
        x: Math.round(32 * bar.s)
        width: asideText.x - x - Math.round(24 * bar.s)
        anchors.verticalCenter: parent.verticalCenter

        Text {
            objectName: "titleText"
            width: parent.width
            text: bar.title
            textFormat: Text.PlainText
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(40 * bar.s)
        }

        Text {
            width: parent.width
            visible: text !== ""
            text: bar.subtitle
            textFormat: Text.PlainText
            elide: Text.ElideMiddle
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * bar.s)
        }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: Math.max(2, Math.round(3 * bar.s))
        color: "black"
    }
}
