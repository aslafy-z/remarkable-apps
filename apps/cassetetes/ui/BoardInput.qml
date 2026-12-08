import QtQuick 2.15

// Pointer input of a board from the pen, a finger or the mouse, reduced to
// one stream: pressed, moved, released with positions in this item.
// - The first source to press owns the stroke until it lifts; the others
//   are ignored meanwhile (Qt may report the pen twice, once synthesized
//   as a mouse).
// - On the tablet the pen handler reports press and release at 0,0, so the
//   pen position comes from hovering.
// - Palm rejection: touch and mouse are ignored for a moment after any pen
//   activity, hover included.
Item {
    id: input

    signal pressed(real x, real y)
    signal moved(real x, real y)
    signal released(real x, real y)

    property int palmDelay: 1500
    property string owner: ""
    property bool started: false
    property real lastX: 0
    property real lastY: 0
    property point penPos: Qt.point(0, 0)
    property real penTime: 0
    property bool penDown: false
    property real lastPen: 0
    // Name of the device that drew the last stroke, for diagnostics.
    property string lastDevice: ""

    function nonZero(p) {
        return p.x !== 0 || p.y !== 0;
    }

    function begin(src, p) {
        if (owner !== "")
            return;
        if (src !== "pen" && Date.now() - lastPen < palmDelay)
            return;
        owner = src;
        started = false;
        step(src, p);
    }

    function step(src, p) {
        if (owner !== src || !nonZero(p))
            return;
        lastX = p.x;
        lastY = p.y;
        if (!started) {
            started = true;
            lastDevice = src;
            input.pressed(p.x, p.y);
        } else {
            input.moved(p.x, p.y);
        }
    }

    function end(src) {
        if (owner !== src)
            return;
        owner = "";
        if (started)
            input.released(lastX, lastY);
        started = false;
    }

    HoverHandler {
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onPointChanged: {
            if (!input.nonZero(point.position))
                return;
            input.penPos = point.position;
            input.penTime = Date.now();
            input.lastPen = input.penTime;
            if (input.penDown)
                input.step("pen", point.position);
        }
    }

    PointHandler {
        target: null
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onActiveChanged: {
            input.penDown = active;
            input.lastPen = Date.now();
            // A hover position older than a moment is stale; the stroke then
            // starts at the next hover report.
            if (active)
                input.begin("pen", input.nonZero(point.position) ? point.position
                    : (Date.now() - input.penTime < 300 ? input.penPos : Qt.point(0, 0)));
            else
                input.end("pen");
        }
        onPointChanged: if (active) input.step("pen", point.position)
    }

    PointHandler {
        target: null
        acceptedDevices: PointerDevice.TouchScreen
        onActiveChanged: active ? input.begin("touch", point.position) : input.end("touch")
        onPointChanged: if (active) input.step("touch", point.position)
    }

    MouseArea {
        anchors.fill: parent
        onPressed: mouse => input.begin("mouse", Qt.point(mouse.x, mouse.y))
        onPositionChanged: mouse => input.step("mouse", Qt.point(mouse.x, mouse.y))
        onReleased: mouse => {
            input.step("mouse", Qt.point(mouse.x, mouse.y));
            input.end("mouse");
        }
        onCanceled: input.end("mouse")
    }
}
