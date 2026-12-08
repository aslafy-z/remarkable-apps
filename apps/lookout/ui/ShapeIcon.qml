import QtQuick 2.15

// Health drawn as a shape, never as a color: filled circle (healthy),
// triangle (degraded), diamond (failing), open circle (waiting).
Item {
    id: icon

    property string shape: "healthy"
    property color ink: "black"
    property real s: 1

    width: Math.round(24 * s)
    height: width

    Rectangle {
        visible: icon.shape === "healthy" || icon.shape === "waiting" || icon.shape === ""
        anchors.centerIn: parent
        width: parent.width * 0.72
        height: width
        radius: width / 2
        color: icon.shape === "waiting" ? "transparent" : icon.ink
        border.color: icon.ink
        border.width: Math.max(2, Math.round(3 * icon.s))
    }

    Rectangle {
        visible: icon.shape === "failing"
        anchors.centerIn: parent
        width: parent.width * 0.62
        height: width
        rotation: 45
        color: icon.ink
        antialiasing: true
    }

    Canvas {
        id: triangle
        visible: icon.shape === "degraded"
        anchors.fill: parent
        onPaint: {
            const ctx = getContext("2d");
            ctx.reset();
            ctx.fillStyle = icon.ink;
            ctx.beginPath();
            ctx.moveTo(width / 2, height * 0.08);
            ctx.lineTo(width * 0.96, height * 0.9);
            ctx.lineTo(width * 0.04, height * 0.9);
            ctx.closePath();
            ctx.fill();
        }
    }

    onInkChanged: triangle.requestPaint()
    onShapeChanged: triangle.requestPaint()
}
