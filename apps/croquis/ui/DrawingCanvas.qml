import QtQuick 2.15

// White drawing surface fed by the pen, a finger or a mouse.
//
// Strokes are drawn as small chunks of a few points each, every one
// sized to its own bounding box: a new point only repaints a few square
// centimetres, which the e-ink refreshes much faster than a full-screen
// canvas. One stroke is drawn at a time: while a stroke is open, the other
// input sources are ignored, so a pen event that Qt also synthesizes as a
// mouse event does not draw twice.
Rectangle {
    id: canvas

    // Finished strokes, each an array of {x, y} in item pixels.
    property var strokes: []
    // "stylet", "doigt" or "souris": the source of the last input.
    property string lastDevice: ""
    property real lineWidth: 5
    // Points per chunk; small keeps each repaint small.
    property int chunkPoints: 8

    // Emitted when a stroke starts, so the owner can hide overlays.
    signal strokeStarted

    // Open stroke and its source, null when none.
    property var current: null
    property string owner: ""
    property string ownerLabel: ""
    // Chunk items of each finished stroke, parallel to strokes, and of the
    // open stroke.
    property var chunks: []
    property var currentChunks: []

    // Pen state: on the tablet the pen PointHandler reports press and
    // release at 0,0, so its position comes from hovering.
    property point penPos: Qt.point(-1, -1)
    property bool penDown: false

    // True when nothing is drawn; bindable, unlike isEmpty().
    readonly property bool isEmptyNow: strokes.length === 0 && current === null

    color: "white"

    function isEmpty() {
        return strokes.length === 0 && current === null;
    }

    function chunkCount() {
        var n = currentChunks.length;
        for (var i = 0; i < chunks.length; i++)
            n += chunks[i].length;
        return n;
    }

    function destroyAll(items) {
        for (var i = 0; i < items.length; i++)
            items[i].destroy();
    }

    function clear() {
        for (var i = 0; i < chunks.length; i++)
            destroyAll(chunks[i]);
        destroyAll(currentChunks);
        chunks = [];
        currentChunks = [];
        current = null;
        owner = "";
        strokes = [];
    }

    function undo() {
        if (strokes.length === 0)
            return;
        destroyAll(chunks[chunks.length - 1]);
        chunks = chunks.slice(0, chunks.length - 1);
        strokes = strokes.slice(0, strokes.length - 1);
    }

    function nonZero(p) {
        return p.x !== 0 || p.y !== 0;
    }

    // A press claims the canvas for its source. Handlers may report 0,0
    // at press time, so the stroke opens at the first real position.
    function begin(src, p, label) {
        if (owner !== "")
            return;
        owner = src;
        ownerLabel = label;
        extend(src, p);
    }

    function extend(src, p) {
        if (owner !== src || !nonZero(p))
            return;
        if (current === null) {
            lastDevice = ownerLabel;
            current = [{ x: p.x, y: p.y }];
            currentChunks = [];
            strokeStarted();
            return;
        }
        var last = current[current.length - 1];
        if (Math.abs(last.x - p.x) < 1 && Math.abs(last.y - p.y) < 1)
            return;
        current.push({ x: p.x, y: p.y });
        addSegment(last, p);
    }

    // Adds the segment from last to p to the open chunk. A full chunk is
    // left as is and a new one starts at last, so chunks join.
    function addSegment(last, p) {
        var open = currentChunks.length > 0 ? currentChunks[currentChunks.length - 1] : null;
        if (open === null || open.points.length >= chunkPoints) {
            open = chunkComponent.createObject(canvas, { points: [{ x: last.x, y: last.y }] });
            currentChunks.push(open);
        }
        var pts = open.points;
        pts.push({ x: p.x, y: p.y });
        open.points = pts;
    }

    function end(src) {
        if (owner !== src)
            return;
        var stroke = current;
        current = null;
        owner = "";
        if (stroke === null)
            return;
        if (stroke.length === 1) {
            // A dot: draw it as a tiny segment so it shows.
            var dot = { x: stroke[0].x + 0.5, y: stroke[0].y + 0.5 };
            stroke.push(dot);
            addSegment(stroke[0], dot);
        }
        chunks = chunks.concat([currentChunks]);
        currentChunks = [];
        strokes = strokes.concat([stroke]);
    }

    Component {
        id: chunkComponent

        // A small Canvas per chunk: the tablet's e-ink scene graph draws
        // Canvas items but not Shape items.
        Canvas {
            // Points in canvas coordinates; the item covers their bounding
            // box plus the line width.
            property var points: []
            readonly property real pad: canvas.lineWidth

            function relayout() {
                var minX = 1e9, minY = 1e9, maxX = -1e9, maxY = -1e9;
                for (var i = 0; i < points.length; i++) {
                    minX = Math.min(minX, points[i].x);
                    minY = Math.min(minY, points[i].y);
                    maxX = Math.max(maxX, points[i].x);
                    maxY = Math.max(maxY, points[i].y);
                }
                x = Math.floor(minX - pad);
                y = Math.floor(minY - pad);
                width = Math.ceil(maxX - minX + 2 * pad) + 1;
                height = Math.ceil(maxY - minY + 2 * pad) + 1;
                requestPaint();
            }

            onPointsChanged: relayout()

            onPaint: {
                var ctx = getContext("2d");
                ctx.clearRect(0, 0, width, height);
                ctx.lineWidth = canvas.lineWidth;
                ctx.lineCap = "round";
                ctx.lineJoin = "round";
                ctx.strokeStyle = "black";
                ctx.beginPath();
                ctx.moveTo(points[0].x - x, points[0].y - y);
                for (var i = 1; i < points.length; i++)
                    ctx.lineTo(points[i].x - x, points[i].y - y);
                ctx.stroke();
            }
        }
    }

    HoverHandler {
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onPointChanged: {
            if (!canvas.nonZero(point.position))
                return;
            canvas.penPos = point.position;
            if (canvas.penDown)
                canvas.extend("pen", point.position);
        }
    }
    PointHandler {
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onActiveChanged: {
            canvas.penDown = active;
            if (active)
                canvas.begin("pen", canvas.nonZero(point.position) ? point.position : canvas.penPos, "stylet");
            else
                canvas.end("pen");
        }
        onPointChanged: if (active) canvas.extend("pen", point.position)
    }
    PointHandler {
        acceptedDevices: PointerDevice.TouchScreen
        onActiveChanged: active ? canvas.begin("touch", point.position, "doigt") : canvas.end("touch")
        onPointChanged: if (active) canvas.extend("touch", point.position)
    }
    // Mouse, and pen or touch events that Qt synthesizes as mouse events
    // (ignored while the real source owns the stroke).
    MouseArea {
        anchors.fill: parent
        onPressed: mouse => canvas.begin("mouse", Qt.point(mouse.x, mouse.y), "souris")
        onPositionChanged: mouse => canvas.extend("mouse", Qt.point(mouse.x, mouse.y))
        onReleased: canvas.end("mouse")
        onCanceled: canvas.end("mouse")
    }
}
