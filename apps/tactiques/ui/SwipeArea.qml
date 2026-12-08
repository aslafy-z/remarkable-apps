import QtQuick 2.15

// Detects horizontal and vertical swipes over a view without taking the
// touch from the controls underneath (passive grab).
Item {
    id: area
    property real unit: 1
    readonly property real distance: 150 * unit

    signal swipedLeft
    signal swipedRight
    signal swipedUp
    signal swipedDown

    property point start
    property point last

    PointHandler {
        target: null
        onActiveChanged: {
            if (active) {
                area.start = point.pressPosition;
                area.last = point.position;
                return;
            }
            var dx = area.last.x - area.start.x, dy = area.last.y - area.start.y;
            if (Math.abs(dx) >= area.distance && Math.abs(dx) > 2 * Math.abs(dy)) {
                if (dx < 0) area.swipedLeft(); else area.swipedRight();
            } else if (Math.abs(dy) >= area.distance && Math.abs(dy) > 2 * Math.abs(dx)) {
                if (dy < 0) area.swipedUp(); else area.swipedDown();
            }
        }
        onPointChanged: {
            if (active) area.last = point.position;
        }
    }
}
