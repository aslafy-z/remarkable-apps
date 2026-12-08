import QtQuick 2.15

// Touch area that tells a tap from a swipe and a long press. A press that
// travels less than the threshold and ends inside the area is a tap; a
// longer one is a swipe in its dominant direction, wherever it ends. A
// press held still for half a second is a long press and never a tap.
MouseArea {
    id: area

    // Layout scale, see main.qml.
    property real s: 1
    // Travel, in pixels, from which a press is a swipe: about 8 mm.
    readonly property real threshold: 70 * s

    property real startX: 0
    property real startY: 0
    property bool held: false

    // Position of the tap inside the area.
    signal tapped(real x, real y)
    // direction is "left", "right", "up" or "down": where the finger went.
    signal swiped(string direction)
    signal longPressed(real x, real y)

    pressAndHoldInterval: 500

    onPressed: mouse => {
        startX = mouse.x;
        startY = mouse.y;
        held = false;
    }

    onPressAndHold: mouse => {
        if (Math.abs(mouse.x - startX) < 16 * s && Math.abs(mouse.y - startY) < 16 * s) {
            held = true;
            longPressed(mouse.x, mouse.y);
        }
    }

    onReleased: mouse => {
        if (held)
            return;
        const dx = mouse.x - startX;
        const dy = mouse.y - startY;
        if (Math.abs(dx) < threshold && Math.abs(dy) < threshold) {
            if (mouse.x >= 0 && mouse.x <= width && mouse.y >= 0 && mouse.y <= height)
                tapped(mouse.x, mouse.y);
            return;
        }
        if (Math.abs(dx) > Math.abs(dy))
            swiped(dx < 0 ? "left" : "right");
        else
            swiped(dy < 0 ? "up" : "down");
    }
}
