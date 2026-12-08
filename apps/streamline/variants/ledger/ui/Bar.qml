import QtQuick 2.15

// Progress bar, `value` between 0 and 1.
Rectangle {
    id: bar
    property real value: 0
    property real unit: 1

    height: 10 * unit
    color: "white"
    border.width: 2 * unit
    border.color: "black"

    Rectangle {
        height: parent.height
        width: Math.max(0, Math.min(1, bar.value)) * parent.width
        color: "black"
    }
}
