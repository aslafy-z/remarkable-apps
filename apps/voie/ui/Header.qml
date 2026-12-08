import QtQuick 2.15

// Title bar of a view: what is shown on the left, when it was computed on
// the right. Everything in this app is a model run on the tablet clock,
// so the right side says "estimé", not "synchro".
Item {
    id: header

    property real s: 1
    property string title: ""
    property string status: ""

    height: Math.round(84 * s)

    Text {
        anchors.left: parent.left
        anchors.leftMargin: Math.round(32 * header.s)
        anchors.right: statusText.left
        anchors.rightMargin: Math.round(16 * header.s)
        anchors.verticalCenter: parent.verticalCenter
        text: header.title
        elide: Text.ElideRight
        textFormat: Text.PlainText
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(36 * header.s)
    }

    Text {
        id: statusText
        anchors.right: parent.right
        anchors.rightMargin: Math.round(24 * header.s)
        anchors.verticalCenter: parent.verticalCenter
        text: header.status
        font.family: "Noto Sans"
        font.pixelSize: Math.round(26 * header.s)
    }

    Rectangle {
        anchors.bottom: parent.bottom
        width: parent.width
        height: Math.max(2, Math.round(3 * header.s))
        color: "black"
    }
}
