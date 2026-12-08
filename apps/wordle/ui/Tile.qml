import QtQuick 2.15

// One letter square, of the grid or of the keyboard. The marks are drawn
// without colour for e-ink: correct is black, present is circled, absent is
// grey with a faint letter.
Rectangle {
    id: tile

    property string letter: ""
    // Logic.NONE, ABSENT, PRESENT or CORRECT.
    property int mark: 0
    // Grid square that holds the letter being typed.
    property bool typing: false
    // Grid squares are bordered when empty; keys always are.
    property bool key: false
    property bool pressed: false
    property real fontSize: height * 0.55

    readonly property real line: Math.max(2, Math.round(width / 40))

    radius: key ? Math.round(width / 8) : 0
    color: pressed || mark === 3 ? "black" : (mark === 1 ? "#c8c8c8" : "white")
    border.color: mark === 1 ? "#a0a0a0" : (typing || key || mark >= 2 ? "black" : "#a8a8a8")
    border.width: typing ? line * 2 : line

    // Ring of a present letter.
    Rectangle {
        anchors.centerIn: parent
        visible: tile.mark === 2 && !tile.pressed
        width: Math.min(parent.width, parent.height) * 0.8
        height: width
        radius: width / 2
        color: "transparent"
        border.color: "black"
        border.width: tile.line * 1.6
    }

    Text {
        anchors.centerIn: parent
        text: tile.letter
        color: tile.pressed || tile.mark === 3 ? "white" : (tile.mark === 1 ? "#6e6e6e" : "black")
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(tile.fontSize)
    }
}
