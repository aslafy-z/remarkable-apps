import QtQuick 2.15

// The control column along the right edge. Every view puts its buttons
// here, stacked from the bottom, so that a thumb resting on that edge
// reaches them by moving up and down only. The last buttons (pages, back,
// close) keep the same place in every view.
Item {
    id: rail

    // Layout scale, see main.qml.
    property real s: 1
    // Clock and battery, shown at the top where no button goes.
    property string status: ""
    default property alias buttons: column.data

    width: Math.round(200 * s)

    Rectangle {
        width: Math.max(2, Math.round(3 * rail.s))
        height: parent.height
        color: "black"
    }

    Text {
        objectName: "railStatus"
        anchors.top: parent.top
        anchors.topMargin: Math.round(24 * rail.s)
        anchors.horizontalCenter: parent.horizontalCenter
        horizontalAlignment: Text.AlignHCenter
        text: rail.status
        textFormat: Text.PlainText
        lineHeight: 1.1
        font.family: "Noto Sans"
        font.pixelSize: Math.round(26 * rail.s)
    }

    Column {
        id: column
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(40 * rail.s)
        anchors.horizontalCenter: parent.horizontalCenter
        spacing: Math.round(12 * rail.s)
    }
}
