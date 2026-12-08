import QtQuick 2.15

// Title bar: title on the left, a message in the middle, then the play
// time (when shown), the clock and the battery on the right. Only the
// texts that change are redrawn; the clock moves once a minute.
Item {
    id: header

    property var app
    property string title: ""
    property string message: ""
    property string timer: ""

    height: Math.round(110 * app.s)

    Text {
        id: titleText
        anchors.left: parent.left
        anchors.leftMargin: Math.round(32 * header.app.s)
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(520 * header.app.s)
        elide: Text.ElideRight
        text: header.title
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(38 * header.app.s)
    }

    Text {
        anchors.left: titleText.right
        anchors.right: rightSide.left
        anchors.margins: Math.round(16 * header.app.s)
        anchors.verticalCenter: parent.verticalCenter
        horizontalAlignment: Text.AlignHCenter
        elide: Text.ElideRight
        text: header.message
        font.family: "Noto Sans"
        font.pixelSize: Math.round(30 * header.app.s)
    }

    Row {
        id: rightSide
        anchors.right: parent.right
        anchors.rightMargin: Math.round(28 * header.app.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(28 * header.app.s)

        Text {
            visible: header.timer !== ""
            text: header.timer
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(32 * header.app.s)
        }

        Text {
            text: header.app.clock + (header.app.battery >= 0 ? "   " + header.app.battery + " %" : "")
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * header.app.s)
        }
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: Math.max(1, Math.round(2 * header.app.s))
        color: "black"
    }
}
