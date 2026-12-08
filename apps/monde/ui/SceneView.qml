pragma ComponentBehavior: Bound
import QtQuick 2.15
import "scene.js" as S

// The drawn scene: layers of drawing items streamed from the backend, the
// labelled boxes for touch, pen strokes waiting to be added to the world,
// and the finger and pen input on the square.
//
// Each batch of items is its own Canvas covering only that batch's box:
// a new batch repaints a small area of the e-ink screen instead of the
// whole square. Canvas is used because QtQuick.Shapes renders blank on
// the tablet.
Rectangle {
    id: view

    // Scene units to pixels.
    readonly property real k: width / S.SCENE
    // Labelled groups of the scene: [{id, nom, desc, box}].
    property var groups: []
    // Object ids whose close-up is cached, for the Indices outlines.
    property var seen: ({})
    property bool showHints: false
    // Box of the selected group (outline), or null.
    property var selected: null
    // When false, finger and pen input on the square is ignored.
    property bool inputEnabled: true
    property bool penEnabled: true
    // Unsynthesized mouse events are the pen (on the tablet and on the PC).
    property bool mouseIsPen: true

    // Pending pen strokes in scene units: [[x0, y0, x1, y1, ...], ...].
    property var strokes: []
    readonly property bool hasStrokes: strokes.length > 0 || penStroke !== null
    property var penStroke: null

    // Full-scale screen pixels per item pixel, for gesture thresholds.
    property real screenScale: 1

    signal tapped(real sx, real sy)
    signal longPressed(real sx, real sy)
    signal swiped(string dir)
    signal pinchedIn
    signal pinchedOut
    signal strokeStarted
    // A finger touched while strokes are pending or input is off.
    signal refused

    color: "white"
    border.color: "black"
    border.width: 2

    property var layers: []
    property int layerCount: 0

    function clear() {
        batchModel.clear();
        layers = [];
        layerCount = 0;
        basePending = [];
        baseCount = 0;
        baseClear = true;
        base.requestPaint();
        groups = [];
        selected = null;
        showHints = false;
    }

    // A batch whose box covers more than a quarter of the square is drawn
    // on one shared full-size canvas instead of its own: a Canvas holds an
    // image of its size, and a few dozen page-wide batches would cost
    // xochitl a lot of memory.
    function addPrims(prims) {
        if (prims.length === 0)
            return;
        var box = S.primsBox(prims);
        if (box[2] * box[3] > S.SCENE * S.SCENE / 4) {
            basePending = basePending.concat(prims);
            baseCount += prims.length;
            base.requestPaint();
            return;
        }
        layers = layers.concat([{ prims: prims, box: box }]);
        layerCount = layers.length;
        // A ListModel adds one delegate per batch; an integer model would
        // rebuild and repaint every batch each time.
        batchModel.append({ i: layers.length - 1 });
    }

    property var basePending: []
    property int baseCount: 0
    property bool baseClear: false

    function itemCount() {
        var n = baseCount;
        for (var i = 0; i < layers.length; i++)
            n += layers[i].prims.length;
        return n;
    }

    function clearStrokes() {
        for (var i = 0; i < strokeItems.length; i++)
            strokeItems[i].destroy();
        strokeItems = [];
        strokes = [];
        penStroke = null;
    }

    // Shared canvas for page-wide batches; it keeps what it drew and
    // only paints the items added since its last paint.
    Canvas {
        id: base
        anchors.fill: parent
        onPaint: {
            var ctx = getContext("2d");
            if (view.baseClear) {
                ctx.reset();
                view.baseClear = false;
            }
            var todo = view.basePending;
            view.basePending = [];
            if (todo.length === 0)
                return;
            ctx.save();
            ctx.scale(view.k, view.k);
            S.drawPrims(ctx, todo, 0, 0, 1 / view.k);
            ctx.restore();
        }
    }

    ListModel {
        id: batchModel
    }

    Repeater {
        model: batchModel
        delegate: Canvas {
            required property int i
            readonly property var batch: view.layers[i]
            x: batch ? Math.floor(batch.box[0] * view.k) : 0
            y: batch ? Math.floor(batch.box[1] * view.k) : 0
            width: batch ? Math.ceil(batch.box[2] * view.k) + 2 : 1
            height: batch ? Math.ceil(batch.box[3] * view.k) + 2 : 1
            onPaint: {
                if (!batch)
                    return;
                var ctx = getContext("2d");
                ctx.reset();
                ctx.scale(view.k, view.k);
                S.drawPrims(ctx, batch.prims, batch.box[0], batch.box[1], 1 / view.k);
            }
            Component.onCompleted: requestPaint()
        }
    }

    // Outlines of the labelled objects (Indices).
    Canvas {
        id: hints
        anchors.fill: parent
        visible: view.showHints
        onVisibleChanged: if (visible) requestPaint()
        onPaint: {
            var ctx = getContext("2d");
            ctx.reset();
            ctx.strokeStyle = "black";
            for (var i = 0; i < view.groups.length; i++) {
                var g = view.groups[i];
                if (!S.isObject(g))
                    continue;
                var x = g.box[0] * view.k, y = g.box[1] * view.k, w = g.box[2] * view.k, h = g.box[3] * view.k;
                if (view.seen[g.id]) {
                    ctx.lineWidth = 3;
                    ctx.strokeRect(x, y, w, h);
                } else {
                    ctx.lineWidth = 2;
                    dashedRect(ctx, x, y, w, h, 12);
                }
            }
        }
        function dashedRect(ctx, x, y, w, h, d) {
            ctx.beginPath();
            var edges = [[x, y, x + w, y], [x + w, y, x + w, y + h], [x + w, y + h, x, y + h], [x, y + h, x, y]];
            for (var e = 0; e < 4; e++) {
                var a = edges[e];
                var len = Math.sqrt((a[2] - a[0]) * (a[2] - a[0]) + (a[3] - a[1]) * (a[3] - a[1]));
                var n = Math.max(1, Math.floor(len / d));
                for (var s = 0; s < n; s += 2) {
                    ctx.moveTo(a[0] + (a[2] - a[0]) * s / n, a[1] + (a[3] - a[1]) * s / n);
                    ctx.lineTo(a[0] + (a[2] - a[0]) * (s + 1) / n, a[1] + (a[3] - a[1]) * (s + 1) / n);
                }
            }
            ctx.stroke();
        }
    }
    Repeater {
        model: view.showHints ? view.groups : []
        delegate: Rectangle {
            required property var modelData
            visible: S.isObject(modelData)
            x: modelData.box[0] * view.k + 4
            y: modelData.box[1] * view.k + 4
            width: tag.implicitWidth + 12
            height: tag.implicitHeight + 4
            color: "white"
            border.color: "black"
            border.width: 1
            Text {
                id: tag
                anchors.centerIn: parent
                text: parent.modelData.nom || ""
                font.pixelSize: 22 * view.screenScale
                font.family: "Noto Sans"
            }
        }
    }

    // Selected group outline.
    Rectangle {
        visible: view.selected !== null
        x: view.selected ? view.selected.box[0] * view.k - 6 : 0
        y: view.selected ? view.selected.box[1] * view.k - 6 : 0
        width: view.selected ? view.selected.box[2] * view.k + 12 : 0
        height: view.selected ? view.selected.box[3] * view.k + 12 : 0
        color: "transparent"
        border.color: "black"
        border.width: 4
    }

    // ---- pen strokes ----

    property var strokeItems: []
    property double penLeftAt: 0

    function nonZero(p) {
        return p.x !== 0 || p.y !== 0;
    }

    function penBegin(p) {
        // A finger can also arrive as mouse moves while the touch handler
        // is active; only the pen may draw.
        if (!penEnabled || !inputEnabled || finger.active)
            return;
        if (!nonZero(p))
            return;
        penStroke = [p.x / k, p.y / k];
        strokeStarted();
    }

    function penExtend(p) {
        if (penStroke === null || !nonZero(p))
            return;
        var s = penStroke;
        var lx = s[s.length - 2] * k, ly = s[s.length - 1] * k;
        if (Math.abs(lx - p.x) < 2 && Math.abs(ly - p.y) < 2)
            return;
        s.push(p.x / k, p.y / k);
        penStroke = s;
        strokeItems = strokeItems.concat([segment.createObject(view, { x0: lx, y0: ly, x1: p.x, y1: p.y })]);
    }

    function penEnd() {
        if (penStroke === null)
            return;
        var s = penStroke;
        if (s.length === 2) {
            s.push(s[0] + 0.5, s[1] + 0.5);
            strokeItems = strokeItems.concat([segment.createObject(view, { x0: s[0] * k, y0: s[1] * k, x1: s[0] * k + 1, y1: s[1] * k + 1 })]);
        }
        penStroke = null;
        strokes = strokes.concat([s.map(function (v) { return Math.round(v); })]);
    }

    Component {
        id: segment
        // One pen segment, a Canvas the size of its own box: each new
        // point repaints a few millimetres of screen.
        Canvas {
            property real x0
            property real y0
            property real x1
            property real y1
            readonly property real pad: 4
            x: Math.min(x0, x1) - pad
            y: Math.min(y0, y1) - pad
            width: Math.abs(x1 - x0) + 2 * pad + 1
            height: Math.abs(y1 - y0) + 2 * pad + 1
            z: 10
            onPaint: {
                var ctx = getContext("2d");
                ctx.reset();
                ctx.lineWidth = 3;
                ctx.lineCap = "round";
                ctx.strokeStyle = "black";
                ctx.beginPath();
                ctx.moveTo(x0 - x, y0 - y);
                ctx.lineTo(x1 - x, y1 - y);
                ctx.stroke();
            }
            Component.onCompleted: requestPaint()
        }
    }

    // The pen reaches QML on the tablet as unsynthesized mouse events
    // (xochitl forwards it as a mouse), like the mouse on the PC. Mouse
    // events that Qt synthesizes from touch are refused: fingers never
    // draw. A finger's moves can also arrive unflagged while the touch
    // handler is active, hence the finger.active guard.
    MouseArea {
        id: penArea
        anchors.fill: parent
        hoverEnabled: true
        // The AppLoad window has its own gesture handlers; without this a
        // drag past the threshold can take the grab and end the stroke.
        preventStealing: true
        property point hoverAt: Qt.point(-1, -1)
        onPressed: mouse => {
            view.trace("press", mouse);
            if (mouse.source === Qt.MouseEventNotSynthesized && !finger.active && view.mouseIsPen) {
                view.penLeftAt = Date.now();
                view.penBegin(Qt.point(mouse.x, mouse.y));
            } else {
                mouse.accepted = false;
            }
        }
        onPositionChanged: mouse => {
            view.trace("move", mouse);
            if (mouse.source !== Qt.MouseEventNotSynthesized || finger.active)
                return;
            if (!pressed) {
                // Hover: only a real move counts as the pen being near.
                var moved = hoverAt.x >= 0 && (mouse.x !== hoverAt.x || mouse.y !== hoverAt.y);
                hoverAt = Qt.point(mouse.x, mouse.y);
                if (moved)
                    view.penLeftAt = Date.now();
                return;
            }
            view.penLeftAt = Date.now();
            view.penExtend(Qt.point(mouse.x, mouse.y));
        }
        onExited: hoverAt = Qt.point(-1, -1)
        onReleased: mouse => {
            view.trace("release", mouse);
            view.penEnd();
        }
        onCanceled: {
            view.trace("cancel", null);
            view.penEnd();
        }
    }

    // On the tablet a pen can also report its position only through
    // hovering while it is down: extend the open stroke from there too.
    HoverHandler {
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onPointChanged: {
            if (view.traced < 40)
                view.trace("stylus-hover", { x: point.position.x, y: point.position.y, source: -1, buttons: point.pressedButtons });
            if (view.penStroke !== null)
                view.penExtend(point.position);
        }
    }

    // The first pen events of each window go to the log, to see on the
    // device how the pen reaches QML.
    property int traced: 0
    function trace(what, m) {
        if (traced >= 40)
            return;
        traced += 1;
        console.log("[monde-pen]", what, m ? Math.round(m.x) + "," + Math.round(m.y) + " src " + m.source + " btn " + m.buttons : "", "finger", finger.active, "stroke", penStroke !== null ? penStroke.length : -1);
    }

    // ---- finger ----

    property point pressAt
    property double pressTime: 0
    property bool fingerCancelled: false
    property bool longFired: false

    // Palm rejection: no finger input while the pen draws or for 500 ms
    // after it was last seen.
    function palm() {
        return penArea.pressed || Date.now() - penLeftAt < 500;
    }

    Timer {
        id: longPress
        interval: S.LONG_PRESS_MS
        onTriggered: {
            view.longFired = true;
            view.longPressed(view.pressAt.x / view.k, view.pressAt.y / view.k);
        }
    }

    PointHandler {
        id: finger
        acceptedDevices: PointerDevice.TouchScreen
        target: null
        onActiveChanged: {
            if (active) {
                view.pressAt = point.position;
                view.pressTime = Date.now();
                view.fingerCancelled = view.palm();
                view.longFired = false;
                if (!view.fingerCancelled && view.inputEnabled)
                    longPress.start();
                return;
            }
            longPress.stop();
            if (view.fingerCancelled || view.longFired)
                return;
            var p = point.position;
            var dx = (p.x - view.pressAt.x) * view.screenScale, dy = (p.y - view.pressAt.y) * view.screenScale;
            var g = S.classify(dx, dy, Date.now() - view.pressTime);
            if (g === "")
                return;
            if (!view.inputEnabled) {
                view.refused();
                return;
            }
            if (g === "tap")
                view.tapped(view.pressAt.x / view.k, view.pressAt.y / view.k);
            else
                view.swiped(g);
        }
        onPointChanged: {
            if (!active)
                return;
            var dx = point.position.x - view.pressAt.x, dy = point.position.y - view.pressAt.y;
            if (Math.sqrt(dx * dx + dy * dy) * view.screenScale > S.TAP_SLOP)
                longPress.stop();
        }
    }

    PinchHandler {
        acceptedDevices: PointerDevice.TouchScreen
        target: null
        onActiveChanged: {
            if (active) {
                view.fingerCancelled = true;
                longPress.stop();
                return;
            }
            if (activeScale < 0.8)
                view.pinchedIn();
            else if (activeScale > 1.25)
                view.pinchedOut();
        }
    }
}
