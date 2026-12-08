import QtQuick 2.15

// Touch area that tells a tap from a swipe. A press that travels less than
// the threshold and ends inside the area is a tap; a longer one is a swipe
// in its dominant direction, wherever it ends.
MouseArea {
    id: area

    // Layout scale, see main.qml.
    property real s: 1
    // Travel, in pixels, from which a press is a swipe: about 8 mm.
    readonly property real threshold: 70 * s

    property real startX: 0
    property real startY: 0

    // Position of the tap inside the area.
    signal tapped(real x, real y)
    // direction is "left", "right", "up" or "down": where the finger went.
    signal swiped(string direction)

    onPressed: mouse => {
        startX = mouse.x;
        startY = mouse.y;
    }

    onReleased: mouse => {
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
