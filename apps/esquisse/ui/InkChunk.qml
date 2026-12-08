import QtQuick 2.15

// A few points of one line, drawn by a Canvas sized to their bounding box:
// a new chunk repaints only a few square centimetres, and the tablet's
// e-ink scene graph draws Canvas items but not Shape items.
Canvas {
    id: chunk

    // Flat list x0, y0, x1, y1, ... in page pixels.
    property var pts: []
    property real lw: 3
    property color ink: "black"

    function relayout() {
        if (pts.length < 2)
            return;
        var minX = 1e9, minY = 1e9, maxX = -1e9, maxY = -1e9;
        for (var i = 0; i + 1 < pts.length; i += 2) {
            minX = Math.min(minX, pts[i]);
            maxX = Math.max(maxX, pts[i]);
            minY = Math.min(minY, pts[i + 1]);
            maxY = Math.max(maxY, pts[i + 1]);
        }
        var pad = lw;
        x = Math.floor(minX - pad);
        y = Math.floor(minY - pad);
        width = Math.ceil(maxX - minX + 2 * pad) + 1;
        height = Math.ceil(maxY - minY + 2 * pad) + 1;
        requestPaint();
    }

    onPtsChanged: relayout()

    onPaint: {
        var ctx = getContext("2d");
        ctx.clearRect(0, 0, width, height);
        if (pts.length < 2)
            return;
        ctx.lineWidth = lw;
        ctx.lineCap = "round";
        ctx.lineJoin = "round";
        ctx.strokeStyle = ink;
        ctx.beginPath();
        ctx.moveTo(pts[0] - x, pts[1] - y);
        if (pts.length === 2)
            ctx.lineTo(pts[0] - x + 0.5, pts[1] - y + 0.5);
        for (var i = 2; i + 1 < pts.length; i += 2)
            ctx.lineTo(pts[i] - x, pts[i + 1] - y);
        ctx.stroke();
    }
}
