import QtQuick 2.15

// One surface that tells a tap from a swipe. A swipe never counts as a tap,
// and a press that wanders without going far counts as neither.
MouseArea {
    id: touch
    property real unit: 1
    signal tapped
    signal swiped(string direction)

    property real startX: 0
    property real startY: 0

    onPressed: (mouse) => { startX = mouse.x; startY = mouse.y; }
    onReleased: (mouse) => {
        var dx = mouse.x - startX, dy = mouse.y - startY;
        var far = 140 * unit, still = 40 * unit;
        if (Math.abs(dx) >= far && Math.abs(dx) > 1.5 * Math.abs(dy)) swiped(dx < 0 ? "left" : "right");
        else if (Math.abs(dy) >= far && Math.abs(dy) > 1.5 * Math.abs(dx)) swiped(dy < 0 ? "up" : "down");
        else if (Math.abs(dx) <= still && Math.abs(dy) <= still) tapped();
    }
}
