import QtQuick 2.15

// Button of the control column. With a caption it shows a current choice
// under it (language, mode).
Rectangle {
    id: button

    // Layout scale, see Main.qml.
    property real s: 1
    property string text: ""
    property string caption: ""
    property string value: ""
    // Font size of a plain label at scale 1; larger for a single sign.
    property int textSize: 26
    // Font size of the value under a caption, at scale 1.
    property int valueSize: 24
    // Drawn inverted, to mark the active entry of a group.
    property bool selected: false

    readonly property bool inverted: selected || area.armed

    signal clicked

    width: Math.round(168 * s)
    height: Math.round(92 * s)
    radius: Math.round(24 * s)
    color: inverted ? "black" : "white"
    border.color: "black"
    border.width: Math.max(1, Math.round(2 * s))
    opacity: enabled ? 1 : 0.3

    Text {
        anchors.centerIn: parent
        width: parent.width - Math.round(16 * button.s)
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
        width: parent.width - Math.round(24 * button.s)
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
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(button.valueSize * button.s)
        }
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * button.s)
        onTapped: button.clicked()
    }
}
