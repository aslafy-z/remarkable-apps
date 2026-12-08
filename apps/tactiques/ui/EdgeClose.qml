import QtQuick 2.15

// Detects one finger pressed on the bottom edge and lifted well above it.
// The handler only holds a passive grab, so the controls underneath still
// receive the touch; a swipe leaves the button it started on before it is
// released, which is why that button does not fire.
Item {
    id: edge
    property real unit: 1
    signal swipedUp

    // Height of the band along the bottom edge where the swipe has to start.
    readonly property real band: 110 * unit
    // Minimum upward travel.
    readonly property real travel: 280 * unit

    property real pressX: -1
    property real pressY: -1
    property real lastX: -1
    property real lastY: -1

    PointHandler {
        id: finger
        target: null
        onActiveChanged: {
            if (active) {
                edge.pressX = point.pressPosition.x;
                edge.pressY = point.pressPosition.y;
                edge.lastX = point.position.x;
                edge.lastY = point.position.y;
                return;
            }
            var up = edge.pressY - edge.lastY, across = Math.abs(edge.lastX - edge.pressX);
            var fromEdge = edge.pressY >= edge.height - edge.band;
            edge.pressY = -1;
            if (fromEdge && up >= edge.travel && across < up) edge.swipedUp();
        }
        onPointChanged: {
            if (active) {
                edge.lastX = point.position.x;
                edge.lastY = point.position.y;
            }
        }
    }
}
