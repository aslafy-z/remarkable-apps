pragma ComponentBehavior: Bound

import QtQuick 2.15

// One square of the board. code is a Logic.view() value: -1 hidden,
// -2 flag, 0 to 8 open, 9 mine, 10 mine that was hit, 11 wrong flag.
// Shapes are drawn with rectangles: the tablet fonts have no symbols.
Rectangle {
    id: cell

    property int code: -1

    readonly property bool closed: code < 0 || code === 9 || code === 11
    readonly property real f: width

    color: code === 10 ? "black" : (closed ? "#b4b4b4" : "white")
    border.color: closed ? "#5a5a5a" : "#c8c8c8"
    border.width: Math.max(1, Math.round(f / 40))

    Text {
        anchors.centerIn: parent
        visible: cell.code >= 1 && cell.code <= 8
        text: cell.code
        color: "black"
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(cell.f * 0.62)
    }

    Loader {
        anchors.fill: parent
        active: cell.code === -2 || cell.code === 11
        sourceComponent: flag
    }

    Loader {
        anchors.fill: parent
        active: cell.code === 9 || cell.code === 10
        sourceComponent: mine
    }

    Loader {
        anchors.fill: parent
        active: cell.code === 11
        sourceComponent: cross
    }

    Component {
        id: flag
        Item {
            // Pole, pennant and base.
            Rectangle {
                x: Math.round(cell.f * 0.52)
                y: Math.round(cell.f * 0.18)
                width: Math.max(2, Math.round(cell.f * 0.07))
                height: Math.round(cell.f * 0.6)
                color: "black"
            }
            // Triangle pointing left: the left half of a square turned by
            // 45 degrees, flattened vertically.
            Item {
                id: pennant
                readonly property real w: Math.round(cell.f * 0.34)
                x: Math.round(cell.f * 0.52) - w
                y: Math.round(cell.f * 0.18)
                width: w
                height: 2 * w
                clip: true
                transform: Scale { yScale: 0.6 }
                Rectangle {
                    width: pennant.w * Math.SQRT2
                    height: width
                    x: pennant.w - width / 2
                    y: pennant.w - width / 2
                    rotation: 45
                    color: "black"
                }
            }
            Rectangle {
                x: Math.round(cell.f * 0.28)
                y: Math.round(cell.f * 0.74)
                width: Math.round(cell.f * 0.5)
                height: Math.max(2, Math.round(cell.f * 0.08))
                color: "black"
            }
        }
    }

    Component {
        id: mine
        Item {
            id: shape
            readonly property color ink: cell.code === 10 ? "white" : "black"
            Repeater {
                model: 4
                Rectangle {
                    required property int index
                    anchors.centerIn: parent
                    width: Math.round(cell.f * 0.72)
                    height: Math.max(2, Math.round(cell.f * 0.08))
                    rotation: index * 45
                    color: shape.ink
                }
            }
            Rectangle {
                anchors.centerIn: parent
                width: Math.round(cell.f * 0.46)
                height: width
                radius: width / 2
                color: shape.ink
            }
        }
    }

    Component {
        id: cross
        Item {
            Repeater {
                model: 2
                Rectangle {
                    required property int index
                    anchors.centerIn: parent
                    width: Math.round(cell.f * 0.9)
                    height: Math.max(2, Math.round(cell.f * 0.08))
                    rotation: index ? -45 : 45
                    color: "black"
                }
            }
        }
    }
}
