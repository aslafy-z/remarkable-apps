import QtQuick 2.15
import "Guard.js" as Guard

// One surface for taps and swipes. A press released close to where it began
// is a tap; one that travelled far along one axis is a swipe; anything else
// is dropped, so a swipe never acts as a tap.
MouseArea {
    id: touch
    property real unit: 1
    signal tapped(real px, real py)
    signal swiped(string direction)

    property real startX: 0
    property real startY: 0

    onPressed: (mouse) => { startX = mouse.x; startY = mouse.y; }
    onReleased: (mouse) => {
        var dx = mouse.x - startX, dy = mouse.y - startY;
        var ax = Math.abs(dx), ay = Math.abs(dy);
        if (Math.max(ax, ay) >= 140 * unit) {
            if (ax >= 2 * ay) swiped(dx < 0 ? "left" : "right");
            else if (ay >= 2 * ax) swiped(dy < 0 ? "up" : "down");
        } else if (Math.max(ax, ay) <= 28 * unit) {
            if (Guard.accept()) tapped(startX, startY);
        }
    }
}
