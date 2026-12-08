import QtQuick 2.15

// Touch target that tells a tap from a swipe and from a long press:
// tapped() needs the finger to lift soon, close to where it landed, so that
// a page swipe starting on a control does not trigger it.
MouseArea {
    id: area

    // Distance the finger may travel during a tap, in pixels.
    property real slop: 40
    // The finger is down and has not moved away; drives the pressed look.
    property bool armed: false
    property real downX: 0
    property real downY: 0

    signal tapped
    // The finger stayed down without moving.
    signal held

    function near(mouse) {
        return Math.abs(mouse.x - downX) <= slop && Math.abs(mouse.y - downY) <= slop;
    }

    onPressed: mouse => {
        downX = mouse.x;
        downY = mouse.y;
        armed = true;
    }
    onPositionChanged: mouse => {
        if (armed && !near(mouse))
            armed = false;
    }
    onReleased: armed = false
    onCanceled: armed = false
    onPressAndHold: {
        if (armed)
            area.held();
    }
    onClicked: mouse => {
        if (near(mouse) && !mouse.wasHeld)
            area.tapped();
    }
}
