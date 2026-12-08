import QtQuick 2.15

// Button of the control column. With a caption it shows a current choice
// under it. Disabled buttons stay in place, dimmed, so positions never move.
Rectangle {
    id: button

    // Layout scale, see Main.qml.
    property real s: 1
    property string text: ""
    property string caption: ""
    property string value: ""
    property int textSize: 26
    // Drawn inverted, to mark the active entry of a group.
    property bool selected: false
    property bool half: false

    readonly property bool inverted: selected || tap.pressed

    signal clicked

    width: Math.round((half ? 96 : 200) * s)
    height: Math.round(88 * s)
    radius: Math.round(20 * s)
    color: inverted ? "black" : "white"
    border.color: "black"
    border.width: Math.max(1, Math.round(2 * s))
    opacity: enabled ? 1 : 0.3

    Text {
        anchors.centerIn: parent
        width: parent.width - Math.round(12 * button.s)
        horizontalAlignment: Text.AlignHCenter
        visible: button.caption === ""
        text: button.text
        color: button.inverted ? "white" : "black"
        elide: Text.ElideRight
        font.family: "Noto Sans"
        font.pixelSize: Math.round(button.textSize * button.s)
    }

    Column {
        anchors.centerIn: parent
        width: parent.width - Math.round(20 * button.s)
        visible: button.caption !== ""

        Text {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: button.caption
            color: button.inverted ? "white" : "black"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(18 * button.s)
        }

        Text {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: button.value
            color: button.inverted ? "white" : "black"
            elide: Text.ElideMiddle
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(24 * button.s)
        }
    }

    // Every device: finger, pen and the mouse events Qt synthesizes. A drag
    // past the threshold cancels the tap, so a swipe never fires a button.
    TapHandler {
        id: tap
        acceptedDevices: PointerDevice.AllDevices
        onTapped: button.clicked()
    }
}
