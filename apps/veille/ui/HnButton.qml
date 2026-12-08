import QtQuick 2.15

// Flat black-on-white button sized for a finger on the e-ink screen. With
// a caption it shows two lines, a small caption above the value, and has
// the fixed width of the rail.
Rectangle {
    id: button

    // Layout scale, see main.qml.
    property real s: 1
    property alias text: label.text
    property string caption: ""
    // Drawn inverted, to mark the active entry of a group.
    property bool selected: false
    // Fixed width of the buttons in the rail; 0 sizes the button to its
    // text.
    property int fixedWidth: 0

    readonly property bool inverted: selected || area.pressed

    signal clicked

    implicitWidth: fixedWidth > 0 ? fixedWidth : label.implicitWidth + Math.round(56 * s)
    implicitHeight: Math.round((caption !== "" ? 100 : 80) * s)
    radius: Math.round(10 * s)
    color: inverted ? "black" : "white"
    border.color: "black"
    border.width: Math.max(1, Math.round(2 * s))
    opacity: enabled ? 1 : 0.3

    Column {
        anchors.centerIn: parent
        width: parent.width - Math.round(12 * button.s)

        Text {
            objectName: "caption"
            width: parent.width
            visible: button.caption !== ""
            horizontalAlignment: Text.AlignHCenter
            elide: Text.ElideRight
            text: button.caption
            color: button.inverted ? "white" : "black"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(20 * button.s)
        }

        Text {
            id: label
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            elide: Text.ElideRight
            color: button.inverted ? "white" : "black"
            font.family: "Noto Sans"
            font.bold: button.caption !== ""
            font.pixelSize: Math.round((button.caption !== "" ? 28 : 30) * button.s)
        }
    }

    MouseArea {
        id: area
        anchors.fill: parent
        onClicked: button.clicked()
    }
}
