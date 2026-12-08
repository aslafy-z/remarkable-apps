pragma ComponentBehavior: Bound
import QtQuick 2.15
import "scene.js" as S

// Map of the discovered places, drawn locally from the world's graph.
// Visited places are cells with their names; exits that lead to a place
// not yet drawn are dashed cells with a question mark.
Rectangle {
    id: map

    // [{id, x, y, titre, sorties, ici, cache, visite}]
    property var cells: []
    property string here: ""
    property real u: 1
    readonly property var layout: S.mapLayout(cells, here, width / u, height / u)
    readonly property real cell: layout.cell * u

    signal cellTapped(var cell)
    signal cellLongPressed(var cell)
    signal swiped(string dir)
    signal pinchedOut

    color: "white"
    border.color: "black"
    border.width: 2

    function cellX(c) { return (layout.ox + c.x * layout.cell) * u; }
    function cellY(c) { return (layout.oy + c.y * layout.cell) * u; }

    onCellsChanged: links.requestPaint()
    onWidthChanged: links.requestPaint()

    // Connections between visited cells, and dashed outlines of unknown
    // cells.
    Canvas {
        id: links
        anchors.fill: parent
        onPaint: {
            var ctx = getContext("2d");
            ctx.reset();
            ctx.strokeStyle = "black";
            var half = map.cell / 2;
            var delta = { n: [0, -1], e: [1, 0], s: [0, 1], o: [-1, 0] };
            ctx.lineWidth = 3;
            ctx.beginPath();
            for (var i = 0; i < map.cells.length; i++) {
                var c = map.cells[i];
                if (!c.visite || !c.sorties)
                    continue;
                for (var k = 0; k < c.sorties.length; k++) {
                    var d = delta[c.sorties[k]];
                    var cx = map.cellX(c) + half, cy = map.cellY(c) + half;
                    ctx.moveTo(cx + d[0] * half * 0.8, cy + d[1] * half * 0.8);
                    ctx.lineTo(cx + d[0] * half * 1.2, cy + d[1] * half * 1.2);
                }
            }
            ctx.stroke();
            ctx.lineWidth = 2;
            ctx.beginPath();
            for (var j = 0; j < map.cells.length; j++) {
                var u = map.cells[j];
                if (u.visite)
                    continue;
                var x = map.cellX(u) + map.cell * 0.1, y = map.cellY(u) + map.cell * 0.1, w = map.cell * 0.8;
                var n = 8;
                for (var s = 0; s < n; s += 2) {
                    var a = w * s / n, b = w * (s + 1) / n;
                    ctx.moveTo(x + a, y); ctx.lineTo(x + b, y);
                    ctx.moveTo(x + a, y + w); ctx.lineTo(x + b, y + w);
                    ctx.moveTo(x, y + a); ctx.lineTo(x, y + b);
                    ctx.moveTo(x + w, y + a); ctx.lineTo(x + w, y + b);
                }
            }
            ctx.stroke();
        }
    }

    Repeater {
        model: map.cells
        delegate: Rectangle {
            required property var modelData
            x: map.cellX(modelData) + map.cell * 0.1
            y: map.cellY(modelData) + map.cell * 0.1
            width: map.cell * 0.8
            height: map.cell * 0.8
            visible: x > -width && y > -height && x < map.width && y < map.height
            color: modelData.ici ? "black" : "white"
            border.color: "black"
            border.width: modelData.visite ? 2 : 0
            Text {
                anchors.fill: parent
                anchors.margins: 4
                text: parent.modelData.visite ? parent.modelData.titre : "?"
                color: parent.modelData.ici ? "white" : "black"
                font.pixelSize: (parent.modelData.visite ? (map.layout.cell >= 160 ? 26 : 16) : map.layout.cell / 3) * map.u
                font.family: "Noto Sans"
                font.bold: !parent.modelData.visite
                wrapMode: Text.Wrap
                maximumLineCount: 3
                elide: Text.ElideRight
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
            }
        }
    }

    property point pressAt
    property double pressTime: 0
    property bool longFired: false
    property bool cancelled: false

    Timer {
        id: longPress
        interval: S.LONG_PRESS_MS
        onTriggered: {
            map.longFired = true;
            var c = S.mapHit(map.cells, map.layout, map.pressAt.x / map.u, map.pressAt.y / map.u);
            if (c)
                map.cellLongPressed(c);
        }
    }

    PointHandler {
        acceptedDevices: PointerDevice.TouchScreen | PointerDevice.Mouse
        target: null
        onActiveChanged: {
            if (active) {
                map.pressAt = point.position;
                map.pressTime = Date.now();
                map.longFired = false;
                map.cancelled = false;
                longPress.start();
                return;
            }
            longPress.stop();
            if (map.longFired || map.cancelled)
                return;
            var p = point.position.x === 0 && point.position.y === 0 ? map.pressAt : point.position;
            var g = S.classify((p.x - map.pressAt.x) / map.u, (p.y - map.pressAt.y) / map.u, Date.now() - map.pressTime);
            if (g === "tap") {
                var c = S.mapHit(map.cells, map.layout, map.pressAt.x / map.u, map.pressAt.y / map.u);
                if (c)
                    map.cellTapped(c);
            } else if (g !== "") {
                map.swiped(g);
            }
        }
        onPointChanged: {
            var dx = point.position.x - map.pressAt.x, dy = point.position.y - map.pressAt.y;
            if (active && Math.sqrt(dx * dx + dy * dy) / map.u > S.TAP_SLOP)
                longPress.stop();
        }
    }
    PinchHandler {
        acceptedDevices: PointerDevice.TouchScreen
        target: null
        onActiveChanged: {
            if (active) {
                map.cancelled = true;
                longPress.stop();
            } else if (activeScale > 1.25) {
                map.pinchedOut();
            }
        }
    }
}
