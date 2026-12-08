import QtQuick 2.15

// Message box in the content area with up to two buttons, used to confirm
// an abandon and to announce a win.
Rectangle {
    id: box

    property real s: 1
    property string text: ""
    property string detail: ""
    property string yes: ""
    property string no: ""

    signal accepted
    signal rejected

    width: Math.round(760 * s)
    height: content.height + Math.round(56 * s)
    color: "white"
    border.color: "black"
    border.width: Math.round(5 * s)
    radius: Math.round(18 * s)

    // Swallows taps so that the board underneath does not get them.
    MouseArea {
        anchors.fill: parent
    }

    Column {
        id: content
        anchors.centerIn: parent
        width: parent.width - Math.round(60 * box.s)
        spacing: Math.round(20 * box.s)

        Text {
            width: parent.width
            wrapMode: Text.WordWrap
            text: box.text
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(36 * box.s)
        }
        Text {
            width: parent.width
            visible: box.detail !== ""
            wrapMode: Text.WordWrap
            text: box.detail
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * box.s)
        }
        Row {
            anchors.right: parent.right
            spacing: Math.round(20 * box.s)
            RailButton {
                s: box.s
                visible: box.no !== ""
                text: box.no
                onClicked: box.rejected()
            }
            RailButton {
                s: box.s
                objectName: box.objectName + "Yes"
                visible: box.yes !== ""
                selected: true
                text: box.yes
                onClicked: box.accepted()
            }
        }
    }
}
