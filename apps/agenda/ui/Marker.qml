import QtQuick 2.15

// Tells calendars apart without colour: black, grey, outlined, and
// outlined with a dot, by calendar index.
Rectangle {
    id: marker

    property int index: 0
    property real size: 18

    readonly property int style: index % 4

    width: size
    height: size
    color: style === 0 ? "black" : (style === 1 ? "#808080" : "white")
    border.color: "black"
    border.width: style >= 2 ? Math.max(2, Math.round(size / 7)) : 0

    Rectangle {
        anchors.centerIn: parent
        visible: marker.style === 3
        width: Math.round(marker.size / 3)
        height: width
        color: "black"
    }
}
