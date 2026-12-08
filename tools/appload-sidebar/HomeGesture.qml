import QtQuick

// Touch gesture detector laid over a fullscreen AppLoad application.
// The handlers only hold passive grabs, so every touch still reaches the
// application underneath.
Item {
    id: gesture

    // All fingers lifted after exactly four were down at the same time.
    signal fourFingerTap
    // One finger pressed near the top edge and lifted further down.
    signal topSwipe

    // Height of the top band where a swipe has to start, in pixels.
    property real topSwipeStartZone: 100
    // Minimum downward travel of a top swipe, in pixels.
    property real topSwipeMinTravel: 120

    property int touchCount: (finger1.active ? 1 : 0) + (finger2.active ? 1 : 0) + (finger3.active ? 1 : 0) + (finger4.active ? 1 : 0) + (finger5.active ? 1 : 0)
    property int maxTouchCount: 0
    property real pressY: -1
    property real lastY: -1

    function track(handler) {
        if (!handler.active) {
            return;
        }
        if (pressY < 0) {
            pressY = handler.point.pressPosition.y;
        }
        lastY = handler.point.position.y;
    }

    // Evaluated once every finger is lifted, so that a five-finger refresh tap
    // is not mistaken for a four-finger tap on the way.
    onTouchCountChanged: {
        if (touchCount > maxTouchCount) {
            maxTouchCount = touchCount;
        }
        if (touchCount !== 0) {
            return;
        }
        const fingers = maxTouchCount;
        const startY = pressY;
        const travel = lastY - pressY;
        maxTouchCount = 0;
        pressY = -1;
        lastY = -1;
        if (fingers === 4) {
            fourFingerTap();
        } else if (fingers === 1 && startY >= 0 && startY < topSwipeStartZone && travel > topSwipeMinTravel) {
            topSwipe();
        }
    }

    PointHandler {
        id: finger1
        target: null
        acceptedPointerTypes: PointerDevice.Finger
        onActiveChanged: gesture.track(finger1)
        onPointChanged: gesture.track(finger1)
    }
    PointHandler {
        id: finger2
        target: null
        acceptedPointerTypes: PointerDevice.Finger
        onActiveChanged: gesture.track(finger2)
        onPointChanged: gesture.track(finger2)
    }
    PointHandler {
        id: finger3
        target: null
        acceptedPointerTypes: PointerDevice.Finger
        onActiveChanged: gesture.track(finger3)
        onPointChanged: gesture.track(finger3)
    }
    PointHandler {
        id: finger4
        target: null
        acceptedPointerTypes: PointerDevice.Finger
        onActiveChanged: gesture.track(finger4)
        onPointChanged: gesture.track(finger4)
    }
    PointHandler {
        id: finger5
        target: null
        acceptedPointerTypes: PointerDevice.Finger
        onActiveChanged: gesture.track(finger5)
        onPointChanged: gesture.track(finger5)
    }
}
