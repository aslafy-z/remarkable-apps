import QtQuick 2.15

// Detects one-finger gestures anywhere over the application. It is laid
// above the views and only watches: its handler holds a passive grab, so
// every touch still reaches the controls underneath, and the gestures
// AppLoad detects the same way (four-finger tap, swipe from the top edge)
// keep working.
Item {
    id: swipe

    // Minimum travel of a horizontal swipe, in pixels.
    property real minTravel: 150
    // Minimum travel of a vertical drag, in pixels.
    property real minDrag: 40
    // Height of the bands along the top and bottom edges, in pixels. A
    // vertical gesture starting in the top band belongs to AppLoad; one
    // starting in the bottom band can only be the closing swipe.
    property real edge: 120
    // Minimum upward travel of the closing swipe, in pixels.
    property real closeTravel: 450

    // The finger moved to the left, as when turning to the next page.
    signal swipedLeft
    // The finger moved to the right.
    signal swipedRight
    // The finger moved up (distance > 0) or down (distance < 0), as when
    // pushing a sheet of paper.
    signal dragged(real distance)
    // The finger went from the bottom edge towards the top.
    signal swipedUpFromBottom

    property real startX: -1
    property real startY: -1
    property real lastX: -1
    property real lastY: -1
    // Where the last finished gesture started, for handlers that depend
    // on what lies under it.
    property real originX: -1
    property real originY: -1

    function track() {
        if (!finger.active)
            return;
        if (startX < 0) {
            startX = finger.point.pressPosition.x;
            startY = finger.point.pressPosition.y;
        }
        lastX = finger.point.position.x;
        lastY = finger.point.position.y;
    }

    // Evaluated when the finger lifts.
    function finish() {
        const dx = lastX - startX;
        const dy = lastY - startY;
        const from = startY;
        const started = startX >= 0;
        originX = startX;
        originY = startY;
        startX = -1;
        startY = -1;
        if (!started)
            return;
        if (Math.abs(dx) >= minTravel && Math.abs(dx) >= 2 * Math.abs(dy)) {
            if (dx < 0)
                swipedLeft();
            else
                swipedRight();
            return;
        }
        if (Math.abs(dy) < minDrag || Math.abs(dy) < 2 * Math.abs(dx) || from < edge)
            return;
        if (from > height - edge) {
            if (-dy >= closeTravel)
                swipedUpFromBottom();
            return;
        }
        dragged(-dy);
    }

    PointHandler {
        id: finger
        target: null
        onActiveChanged: {
            if (active)
                swipe.track();
            else
                swipe.finish();
        }
        onPointChanged: swipe.track()
    }
}
