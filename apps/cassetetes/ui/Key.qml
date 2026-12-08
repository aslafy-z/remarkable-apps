import QtQuick 2.15

// Digit key of the sudoku keypad: the digit, and under it how many are
// still to place. In notes mode the digit is small, in the corner, as a
// note is drawn in a cell. A digit already placed nine times is dimmed.
Rectangle {
    id: key

    property real s: 1
    property int digit: 1
    property int remaining: 9
    property bool small: false
    property bool selected: false

    readonly property bool inverted: selected || tap.pressed
    signal clicked

    width: Math.round(62 * s)
    height: Math.round(88 * s)
    radius: Math.round(14 * s)
    color: inverted ? "black" : "white"
    border.color: "black"
    border.width: Math.max(1, Math.round(2 * s))
    opacity: remaining > 0 ? 1 : 0.35

    Text {
        x: key.small ? Math.round(10 * key.s) : (parent.width - width) / 2
        y: key.small ? Math.round(6 * key.s) : Math.round(6 * key.s)
        text: key.digit
        color: key.inverted ? "white" : "black"
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round((key.small ? 26 : 44) * key.s)
    }

    Text {
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(4 * key.s)
        text: key.remaining
        color: key.inverted ? "white" : "black"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(20 * key.s)
    }

    TapHandler {
        id: tap
        acceptedDevices: PointerDevice.AllDevices
        onTapped: key.clicked()
    }
}
