pragma ComponentBehavior: Bound
import QtQuick 2.15

// One button of the right rail. Slot 1 is the lowest; a slot never moves.
// A button with nothing to do is dimmed, never hidden.
Rectangle {
    id: btn

    property int slot: 1
    property string label: ""
    property bool lit: true
    property bool inverted: false
    property real u: 1

    signal clicked

    x: 18 * u
    y: (1872 - 16 - 92 - (slot - 1) * 104) * u
    width: 168 * u
    height: 92 * u
    radius: 10 * u
    color: inverted && lit ? "black" : "white"
    border.color: lit ? "black" : "#b0b0b0"
    border.width: (lit ? 3 : 2) * u
    visible: label !== ""

    Text {
        anchors.fill: parent
        anchors.margins: 6 * btn.u
        text: btn.label
        color: btn.inverted && btn.lit ? "white" : (btn.lit ? "black" : "#a0a0a0")
        font.pixelSize: 26 * btn.u
        font.family: "Noto Sans"
        font.bold: btn.lit
        wrapMode: Text.Wrap
        horizontalAlignment: Text.AlignHCenter
        verticalAlignment: Text.AlignVCenter
    }

    MouseArea {
        anchors.fill: parent
        onClicked: btn.clicked()
    }
}
