import QtQuick 2.15

// Diagonal hatching, the mark of the Talos layer where Kubernetes uses a
// plain gray fill. Drawn inside a rounded rectangle (a circle when the
// radius is half the width) so that it never spills past a border.
Canvas {
    id: hatch

    property real radius: 0
    // Round only the left corners, for a strip along a card's left edge.
    property bool leftOnly: false
    property real spacing: 10
    property real line: 2

    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()
    onRadiusChanged: requestPaint()

    onPaint: {
        const ctx = getContext("2d");
        ctx.reset();
        const w = width, h = height;
        const r = Math.min(radius, w / 2, h / 2);
        ctx.beginPath();
        ctx.moveTo(r, 0);
        if (leftOnly) {
            ctx.lineTo(w, 0);
            ctx.lineTo(w, h);
        } else {
            ctx.lineTo(w - r, 0);
            ctx.arcTo(w, 0, w, r, r);
            ctx.lineTo(w, h - r);
            ctx.arcTo(w, h, w - r, h, r);
        }
        ctx.lineTo(r, h);
        ctx.arcTo(0, h, 0, h - r, r);
        ctx.lineTo(0, r);
        ctx.arcTo(0, 0, r, 0, r);
        ctx.closePath();
        ctx.clip();
        ctx.strokeStyle = "#969696";
        ctx.lineWidth = line;
        ctx.beginPath();
        for (let x = -h; x < w + h; x += spacing) {
            ctx.moveTo(x, h);
            ctx.lineTo(x + h, 0);
        }
        ctx.stroke();
    }
}
