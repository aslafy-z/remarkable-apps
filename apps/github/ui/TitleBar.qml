import QtQuick 2.15

// Title in large type with a line of context under it. Information only:
// every control is in the rail.
Item {
    id: bar

    // Layout scale, see main.qml.
    property real s: 1
    property string title: ""
    property string subtitle: ""
    property int subtitleElide: Text.ElideMiddle
    // Right-aligned, such as "Page 2 / 5" or "Loading…".
    property string aside: ""
    // Freshness of the data shown, under the aside: "synchro 10:42" or
    // "hors ligne · 10:42".
    property string sync: ""

    height: Math.round(120 * s)

    Column {
        id: asideColumn
        anchors.right: parent.right
        anchors.rightMargin: Math.round(32 * bar.s)
        anchors.verticalCenter: parent.verticalCenter

        Text {
            anchors.right: parent.right
            visible: text !== ""
            text: bar.aside
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * bar.s)
        }

        Text {
            objectName: "syncText"
            anchors.right: parent.right
            visible: text !== ""
            text: bar.sync
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * bar.s)
        }
    }

    Column {
        x: Math.round(32 * bar.s)
        width: asideColumn.x - x - Math.round(24 * bar.s)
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
            objectName: "subtitleText"
            width: parent.width
            visible: text !== ""
            text: bar.subtitle
            textFormat: Text.PlainText
            elide: bar.subtitleElide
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
