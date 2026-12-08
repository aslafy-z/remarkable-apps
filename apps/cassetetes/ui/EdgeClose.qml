import QtQuick 2.15

// Swipe up from the bottom edge. Finger and mouse only: the pen plays on
// the boards and must not close the app. The handler holds a passive grab,
// so the controls underneath still receive the touch.
Item {
    id: edge
    property real unit: 1
    signal swipedUp

    // Band along the bottom edge where the swipe has to start.
    readonly property real band: 80 * unit
    // Minimum upward travel.
    readonly property real travel: 280 * unit

    property real pressY: -1
    property real lastX: -1
    property real lastY: -1
    property real pressX: -1

    PointHandler {
        target: null
        acceptedDevices: PointerDevice.TouchScreen | PointerDevice.Mouse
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
            if (fromEdge && up >= edge.travel && across < up)
                edge.swipedUp();
        }
        onPointChanged: {
            if (active) {
                edge.lastX = point.position.x;
                edge.lastY = point.position.y;
            }
        }
    }
}
