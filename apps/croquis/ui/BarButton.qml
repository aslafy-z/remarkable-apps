import QtQuick 2.15

// Button of the bottom bar. Disabled buttons stay in place, dimmed, so the
// positions never move.
Rectangle {
    id: button

    property string text: ""
    property real s: 1
    signal clicked

    width: 220 * s
    height: 80 * s
    radius: 10 * s
    color: tap.pressed ? "black" : "white"
    border.color: "black"
    border.width: 3 * s
    opacity: enabled ? 1 : 0.35

    Text {
        anchors.centerIn: parent
        text: button.text
        font.pixelSize: 34 * button.s
        font.bold: true
        color: tap.pressed ? "white" : "black"
    }

    TapHandler {
        id: tap
        acceptedDevices: PointerDevice.AllDevices
        onTapped: button.clicked()
    }
}
