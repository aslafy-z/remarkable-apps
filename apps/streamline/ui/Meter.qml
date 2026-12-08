import QtQuick 2.15

// Progress bar, `value` between 0 and 1.
Rectangle {
    id: meter
    property real value: 0
    property real unit: 1

    height: 12 * unit
    color: "white"
    border.width: 2 * unit
    border.color: "black"

    Rectangle {
        x: 0
        y: 0
        height: parent.height
        width: Math.max(0, Math.min(1, meter.value)) * parent.width
        color: "black"
    }
}
