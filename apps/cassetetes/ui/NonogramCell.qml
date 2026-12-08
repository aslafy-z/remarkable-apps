pragma ComponentBehavior: Bound

import QtQuick 2.15

// One logimage cell: blank (0), filled (1) or crossed (2). A cell flagged
// by Vérifier gets a corner square of the opposite colour.
Rectangle {
    id: cell

    property int code: 0
    property bool marked: false
    readonly property real f: width

    color: code === 1 ? "black" : "white"

    Repeater {
        model: cell.code === 2 ? 2 : 0
        Rectangle {
            required property int index
            anchors.centerIn: parent
            width: Math.round(cell.f * 0.62)
            height: Math.max(2, Math.round(cell.f * 0.08))
            rotation: index ? -45 : 45
            color: "black"
        }
    }

    Rectangle {
        visible: cell.marked
        x: Math.round(cell.f * 0.1)
        y: Math.round(cell.f * 0.1)
        width: Math.max(6, Math.round(cell.f * 0.26))
        height: width
        color: cell.code === 1 ? "white" : "black"
    }
}
