pragma ComponentBehavior: Bound
import QtQuick 2.15

// The drawing page. Layers, bottom to top: accepted AI images, accepted AI
// lines, the pending proposal (image and lines), the user's strokes.
//
// The pen draws; a mouse draws too (tests on the PC). Fingers never draw:
// the palm rests on the screen while drawing. A horizontal finger swipe
// emits fingerSwipe.
//
// Everything drawn is keyed: the backend adds and removes items by key, so
// undo, accept and a revised proposal only repaint what changed.
Item {
    id: page

    // Line styles, page pixels. Pending AI lines are grey, accepted ones
    // black, and both stay thinner than the user's own strokes.
    readonly property real userWidth: 5
    readonly property real lineWidth: 3
    readonly property real hatchWidth: 2
    readonly property int liveChunkPoints: 8
    readonly property int chunkPoints: 24
    // Longest side of one chunk's Canvas: AI lines may cross the page, and a
    // page-sized Canvas costs about 9 MB.
    readonly property real chunkSpan: 240
    // A stroke is cut into several past this many points, so it always fits
    // in one message to the backend.
    readonly property int maxStrokePoints: 2000
    // On the tablet a finger touching during a pen stroke can arrive in the
    // pen's own mouse stream. A point this far from the previous one, this
    // soon after it, is such a touch and is dropped.
    readonly property real maxJump: 120
    readonly property int jumpWindowMs: 60
    property real lastPointTime: 0

    property bool aiHidden: false
    // Fingers draw like the pen; when false, horizontal finger swipes
    // accept or reject the proposal instead.
    property bool fingerDraws: true
    // "stylet", "doigt" or "souris": the last device seen on the page.
    property string lastDevice: ""
    // The pen is within hover range of the screen. On the tablet xochitl
    // hands the pen to apps as a mouse, so hover shows as mouse moves with
    // no button down; the stylus HoverHandler covers a real tablet device.
    function penNear() {
        return penHover.hovered || Date.now() - lastHoverTime < 300;
    }
    property real lastHoverTime: 0

    signal strokeStarted
    // pts: flat page pixels; t: ms since the first point; at: unix ms.
    signal strokeFinished(var pts, var t, real at)
    // "left" or "right".
    signal fingerSwipe(string direction)

    // key -> array of items (chunks or one image).
    property var items: ({})

    // Open stroke.
    property var current: null
    property var currentT: []
    property real currentAt: 0
    property var currentChunks: []
    property string owner: ""
    property point penPos: Qt.point(0, 0)
    property bool penDown: false
    property real lastPenTime: 0

    function count() {
        return Object.keys(items).length;
    }

    function has(key) {
        return items[key] !== undefined;
    }

    function clearAll() {
        for (var k in items) {
            var list = items[k];
            for (var i = 0; i < list.length; i++)
                list[i].destroy();
        }
        items = ({});
    }

    function removeKeys(keys) {
        for (var i = 0; i < keys.length; i++) {
            var list = items[keys[i]];
            if (list === undefined)
                continue;
            for (var j = 0; j < list.length; j++)
                list[j].destroy();
            delete items[keys[i]];
        }
    }

    // Splits a flat point list into chunks that share their end points, of
    // at most n points and chunkSpan pixels on a side. Long segments are
    // cut first.
    function chunked(pts, n) {
        if (pts.length <= 2)
            return [pts];
        var dense = [pts[0], pts[1]];
        for (var i = 2; i + 1 < pts.length; i += 2) {
            var ax = pts[i - 2], ay = pts[i - 1], bx = pts[i], by = pts[i + 1];
            var steps = Math.ceil(Math.max(Math.abs(bx - ax), Math.abs(by - ay)) / (chunkSpan / 2));
            for (var k = 1; k <= steps; k++)
                dense.push(ax + (bx - ax) * k / steps, ay + (by - ay) * k / steps);
            if (steps === 0)
                dense.push(bx, by);
        }
        var out = [];
        var cur = [dense[0], dense[1]];
        var minX = dense[0], maxX = dense[0], minY = dense[1], maxY = dense[1];
        for (var j = 2; j + 1 < dense.length; j += 2) {
            var x = dense[j], y = dense[j + 1];
            var nMinX = Math.min(minX, x), nMaxX = Math.max(maxX, x);
            var nMinY = Math.min(minY, y), nMaxY = Math.max(maxY, y);
            if (cur.length / 2 >= n || nMaxX - nMinX > chunkSpan || nMaxY - nMinY > chunkSpan) {
                out.push(cur);
                var lx = cur[cur.length - 2], ly = cur[cur.length - 1];
                cur = [lx, ly];
                nMinX = Math.min(lx, x); nMaxX = Math.max(lx, x);
                nMinY = Math.min(ly, y); nMaxY = Math.max(ly, y);
            }
            cur.push(x, y);
            minX = nMinX; maxX = nMaxX; minY = nMinY; maxY = nMaxY;
        }
        out.push(cur);
        return out;
    }

    function inkChunks(parentItem, pts, lw, ink, n) {
        var made = [];
        var parts = chunked(pts, n);
        for (var i = 0; i < parts.length; i++)
            made.push(chunkComponent.createObject(parentItem, { lw: lw, ink: ink, pts: parts[i] }));
        return made;
    }

    // Adds items sent by the backend: {key, kind: s|e|i, acc, h, pts,
    // polys, closed, path}.
    function addItems(list) {
        for (var i = 0; i < list.length; i++) {
            var it = list[i];
            if (items[it.key] !== undefined)
                removeKeys([it.key]);
            var made = [];
            if (it.kind === "s") {
                made = inkChunks(strokeLayer, it.pts, userWidth, "black", chunkPoints);
            } else if (it.kind === "e") {
                var layer = it.acc ? acceptedLines : pendingLines;
                var lw = it.h ? hatchWidth : lineWidth;
                var ink = it.acc ? (it.h ? "#606060" : "#000000") : (it.h ? "#a0a0a0" : "#808080");
                for (var p = 0; p < it.polys.length; p++) {
                    var pts = it.polys[p];
                    if (it.closed && it.closed[p] && pts.length >= 6)
                        pts = pts.concat([pts[0], pts[1]]);
                    made = made.concat(inkChunks(layer, pts, lw, ink, chunkPoints));
                }
            } else if (it.kind === "i") {
                made = [imageComponent.createObject(it.acc ? acceptedImages : pendingImages, { source: "file://" + it.path })];
            }
            var copy = items;
            copy[it.key] = made;
            items = copy;
        }
    }

    // Pen and mouse input.

    function nonZero(p) {
        return p.x !== 0 || p.y !== 0;
    }

    function begin(src, p, label) {
        if (owner !== "")
            return;
        owner = src;
        lastDevice = label;
        current = null;
        extend(src, p);
    }

    function extend(src, p) {
        if (owner !== src || !nonZero(p))
            return;
        var now = Date.now();
        if (current === null) {
            current = [p.x, p.y];
            currentT = [0];
            currentAt = now;
            lastPointTime = now;
            currentChunks = [];
            strokeStarted();
            return;
        }
        var lx = current[current.length - 2], ly = current[current.length - 1];
        if (Math.abs(lx - p.x) < 1 && Math.abs(ly - p.y) < 1)
            return;
        if (Math.hypot(p.x - lx, p.y - ly) > maxJump && now - lastPointTime < jumpWindowMs) {
            console.log("esquisse: dropped a point " + Math.round(Math.hypot(p.x - lx, p.y - ly)) + " px away in a " + src + " stroke");
            return;
        }
        lastPointTime = now;
        current.push(p.x, p.y);
        currentT.push(now - currentAt);
        if (current.length / 2 >= maxStrokePoints) {
            // Close this stroke here and go on with a new one from the same
            // point.
            var label = lastDevice;
            addSegment(lx, ly, p);
            end(src);
            begin(src, p, label);
            return;
        }
        addSegment(lx, ly, p);
    }

    function addSegment(lx, ly, p) {
        var open = currentChunks.length > 0 ? currentChunks[currentChunks.length - 1] : null;
        if (open === null || open.pts.length >= 2 * liveChunkPoints) {
            open = chunkComponent.createObject(strokeLayer, { lw: userWidth, ink: "black", pts: [lx, ly] });
            currentChunks.push(open);
        }
        open.pts = open.pts.concat([p.x, p.y]);
    }

    function end(src) {
        if (owner !== src)
            return;
        owner = "";
        var pts = current;
        current = null;
        if (pts === null)
            return;
        if (pts.length === 2) {
            // A dot.
            currentChunks.push(chunkComponent.createObject(strokeLayer, { lw: userWidth, ink: "black", pts: pts }));
        }
        var rounded = [];
        for (var i = 0; i < pts.length; i++)
            rounded.push(Math.round(pts[i] * 2) / 2);
        // Keys must be unique; two strokes starting in the same millisecond
        // only happen in tests.
        while (items["s" + currentAt] !== undefined)
            currentAt += 1;
        var key = "s" + currentAt;
        var copy = items;
        copy[key] = currentChunks;
        items = copy;
        currentChunks = [];
        strokeFinished(rounded, currentT, currentAt);
    }

    Item { id: acceptedImages; anchors.fill: parent }
    Item { id: acceptedLines; anchors.fill: parent }
    Item { id: pendingImages; anchors.fill: parent; visible: !page.aiHidden }
    Item { id: pendingLines; anchors.fill: parent; visible: !page.aiHidden }
    Item { id: strokeLayer; anchors.fill: parent }

    Component {
        id: chunkComponent
        InkChunk {}
    }

    Component {
        id: imageComponent
        Image {
            anchors.fill: parent
            cache: false
            asynchronous: true
            smooth: false
        }
    }

    HoverHandler {
        id: penHover
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onPointChanged: {
            if (!page.nonZero(point.position))
                return;
            page.penPos = point.position;
            page.lastPenTime = Date.now();
            if (page.penDown)
                page.extend("pen", point.position);
        }
    }
    PointHandler {
        acceptedDevices: PointerDevice.Stylus | PointerDevice.Airbrush
        onActiveChanged: {
            page.penDown = active;
            page.lastPenTime = Date.now();
            if (active)
                page.begin("pen", page.nonZero(point.position) ? point.position : page.penPos, "stylet");
            else
                page.end("pen");
        }
        onPointChanged: if (active) page.extend("pen", point.position)
    }

    // Fingers draw (fingerDraws) or swipe. A touch while the pen is near,
    // or within 500 ms of it, is a palm and is ignored either way.
    PointHandler {
        id: finger
        acceptedDevices: PointerDevice.TouchScreen
        property point start
        property real startTime: 0
        property bool palm: false
        onActiveChanged: {
            if (active) {
                start = point.position;
                startTime = Date.now();
                palm = page.penNear() || Date.now() - page.lastPenTime < 500;
                if (palm)
                    return;
                page.lastDevice = "doigt";
                if (page.fingerDraws)
                    page.begin("touch", point.position, "doigt");
                return;
            }
            if (palm)
                return;
            if (page.fingerDraws) {
                page.end("touch");
                return;
            }
            var dx = point.position.x - start.x, dy = point.position.y - start.y;
            if (Math.abs(dx) >= 300 && Math.abs(dx) >= 2 * Math.abs(dy) && Date.now() - startTime < 600)
                page.fingerSwipe(dx > 0 ? "right" : "left");
        }
        onPointChanged: if (active && !palm && page.fingerDraws) page.extend("touch", point.position)
    }

    // Unsynthesized mouse events are the pen on the tablet (xochitl
    // forwards it as a mouse) and the mouse on the PC. Mouse events that Qt
    // synthesizes from touch are ignored: fingers do not draw.
    MouseArea {
        anchors.fill: parent
        hoverEnabled: true
        // finger.active: a finger is down, and Qt turns its moves into
        // mouse moves that do not always carry the synthesized flag.
        onPressed: mouse => {
            if (mouse.source === Qt.MouseEventNotSynthesized && !finger.active) {
                page.lastPenTime = Date.now();
                page.begin("mouse", Qt.point(mouse.x, mouse.y), "stylet");
            } else {
                mouse.accepted = false;
            }
        }
        property point hoverAt: Qt.point(-1, -1)
        onPositionChanged: mouse => {
            if (mouse.source !== Qt.MouseEventNotSynthesized || finger.active)
                return;
            if (!pressed) {
                // Qt also sends hover events at a still cursor when items
                // change under it; only a move counts as the pen hovering.
                // The first position after entering is only a reference.
                var moved = hoverAt.x >= 0 && (mouse.x !== hoverAt.x || mouse.y !== hoverAt.y);
                hoverAt = Qt.point(mouse.x, mouse.y);
                if (!moved)
                    return;
                page.lastHoverTime = Date.now();
            }
            page.lastPenTime = Date.now();
            page.extend("mouse", Qt.point(mouse.x, mouse.y));
        }
        onExited: hoverAt = Qt.point(-1, -1)
        onReleased: page.end("mouse")
        onCanceled: page.end("mouse")
    }
}
