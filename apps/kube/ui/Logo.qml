import QtQuick 2.15

// The application mark: a ship's wheel in a heptagon, drawn rather than
// loaded so that it stays sharp at any scale.
Canvas {
    id: logo

    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()

    onPaint: {
        const ctx = getContext("2d");
        const size = Math.min(width, height);
        const c = size / 2;
        ctx.reset();
        ctx.fillStyle = "black";
        ctx.strokeStyle = "black";
        ctx.lineJoin = "round";
        ctx.lineCap = "round";

        ctx.lineWidth = size * 0.07;
        ctx.beginPath();
        for (let i = 0; i < 7; i++) {
            const a = -Math.PI / 2 + i * 2 * Math.PI / 7;
            const x = c + Math.cos(a) * size * 0.44;
            const y = c + Math.sin(a) * size * 0.44;
            if (i === 0)
                ctx.moveTo(x, y);
            else
                ctx.lineTo(x, y);
        }
        ctx.closePath();
        ctx.stroke();

        ctx.lineWidth = size * 0.055;
        for (let i = 0; i < 7; i++) {
            const a = -Math.PI / 2 + i * 2 * Math.PI / 7;
            ctx.beginPath();
            ctx.moveTo(c, c);
            ctx.lineTo(c + Math.cos(a) * size * 0.29, c + Math.sin(a) * size * 0.29);
            ctx.stroke();
        }

        ctx.beginPath();
        ctx.arc(c, c, size * 0.1, 0, 2 * Math.PI);
        ctx.fill();
    }
}
