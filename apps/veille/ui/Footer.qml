import QtQuick 2.15

// View footer, 40 px: a transient message on the left, the page on the
// right. It holds no target: the closing swipe starts here.
Item {
    id: footer

    property real s: 1
    property string message: ""
    property string page: ""

    width: Math.round(1204 * s)
    height: Math.round(40 * s)

    Text {
        objectName: "footerMessage"
        x: Math.round(36 * footer.s)
        width: Math.round(980 * footer.s)
        anchors.verticalCenter: parent.verticalCenter
        text: footer.message
        textFormat: Text.PlainText
        elide: Text.ElideRight
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * footer.s)
    }

    Text {
        objectName: "footerPage"
        anchors.right: parent.right
        anchors.rightMargin: Math.round(24 * footer.s)
        anchors.verticalCenter: parent.verticalCenter
        text: footer.page
        font.family: "Noto Sans"
        font.pixelSize: Math.round(22 * footer.s)
    }
}
