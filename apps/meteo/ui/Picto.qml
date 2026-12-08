import QtQuick 2.15

// Weather pictogram drawn with strokes, black and grays only, so that it
// needs no symbol font and stays sharp on e-ink. kind comes from
// codeKind() in meteo.js.
Canvas {
    id: picto

    property string kind: "clear"
    property bool night: false

    implicitWidth: 100
    implicitHeight: 100
    onKindChanged: requestPaint()
    onNightChanged: requestPaint()
    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()

    function cloud(ctx, x, y, w, fill) {
        ctx.beginPath();
        ctx.moveTo(x + 0.2 * w, y);
        ctx.arc(x + 0.2 * w, y - 0.18 * w, 0.18 * w, Math.PI / 2, 1.55 * Math.PI);
        ctx.arc(x + 0.48 * w, y - 0.3 * w, 0.26 * w, 1.1 * Math.PI, 1.92 * Math.PI);
        ctx.arc(x + 0.8 * w, y - 0.17 * w, 0.17 * w, 1.35 * Math.PI, 2.5 * Math.PI);
        ctx.closePath();
        ctx.fillStyle = fill;
        ctx.fill();
        ctx.stroke();
    }

    function sun(ctx, cx, cy, r) {
        ctx.beginPath();
        ctx.arc(cx, cy, r, 0, 2 * Math.PI);
        ctx.fillStyle = "white";
        ctx.fill();
        ctx.stroke();
        for (let i = 0; i < 8; i++) {
            const a = i * Math.PI / 4;
            ctx.beginPath();
            ctx.moveTo(cx + Math.cos(a) * r * 1.35, cy + Math.sin(a) * r * 1.35);
            ctx.lineTo(cx + Math.cos(a) * r * 1.75, cy + Math.sin(a) * r * 1.75);
            ctx.stroke();
        }
    }

    function moon(ctx, cx, cy, r) {
        ctx.beginPath();
        ctx.arc(cx, cy, r, 0.3 * Math.PI, 1.7 * Math.PI);
        ctx.arc(cx + 0.45 * r, cy - 0.15 * r, 0.8 * r, 1.45 * Math.PI, 0.55 * Math.PI, true);
        ctx.closePath();
        ctx.fillStyle = "#b0b0b0";
        ctx.fill();
        ctx.stroke();
    }

    function sky(ctx, cx, cy, r) {
        if (picto.night)
            moon(ctx, cx, cy, r);
        else
            sun(ctx, cx, cy, r);
    }

    function drops(ctx, count, y, len) {
        for (let i = 0; i < count; i++) {
            const x = count === 1 ? 50 : 26 + i * (48 / (count - 1));
            ctx.beginPath();
            ctx.moveTo(x + 4, y);
            ctx.lineTo(x - 4, y + len);
            ctx.stroke();
        }
    }

    function dots(ctx, y) {
        for (let i = 0; i < 4; i++) {
            ctx.beginPath();
            ctx.arc(28 + i * 15 + (i % 2) * 2, y + (i % 2) * 9, 2.6, 0, 2 * Math.PI);
            ctx.fillStyle = "black";
            ctx.fill();
        }
    }

    function flakes(ctx, y) {
        for (let i = 0; i < 3; i++) {
            const cx = 32 + i * 18, cy = y + (i % 2) * 10;
            for (let k = 0; k < 3; k++) {
                const a = k * Math.PI / 3;
                ctx.beginPath();
                ctx.moveTo(cx - Math.cos(a) * 6, cy - Math.sin(a) * 6);
                ctx.lineTo(cx + Math.cos(a) * 6, cy + Math.sin(a) * 6);
                ctx.stroke();
            }
        }
    }

    function bolt(ctx) {
        ctx.beginPath();
        ctx.moveTo(54, 62);
        ctx.lineTo(40, 82);
        ctx.lineTo(50, 82);
        ctx.lineTo(43, 98);
        ctx.lineTo(64, 74);
        ctx.lineTo(53, 74);
        ctx.lineTo(60, 62);
        ctx.closePath();
        ctx.fillStyle = "black";
        ctx.fill();
    }

    onPaint: {
        const ctx = getContext("2d");
        ctx.reset();
        const side = Math.min(width, height);
        if (side <= 0)
            return;
        ctx.save();
        ctx.translate((width - side) / 2, (height - side) / 2);
        ctx.scale(side / 100, side / 100);
        ctx.strokeStyle = "black";
        ctx.lineWidth = side < 60 ? 6 : 4;
        ctx.lineCap = "round";
        ctx.lineJoin = "round";
        const k = picto.kind;
        if (k === "clear") {
            sky(ctx, 50, 50, picto.night ? 26 : 20);
        } else if (k === "fair") {
            sky(ctx, 42, 42, picto.night ? 24 : 18);
            cloud(ctx, 46, 86, 48, "white");
        } else if (k === "partly" || k === "showers") {
            sky(ctx, 34, 34, picto.night ? 20 : 15);
            cloud(ctx, 22, k === "showers" ? 68 : 80, 70, "white");
            if (k === "showers")
                drops(ctx, 3, 76, 16);
        } else if (k === "cloudy") {
            cloud(ctx, 30, 58, 60, "#b0b0b0");
            cloud(ctx, 8, 82, 76, "white");
        } else if (k === "fog") {
            cloud(ctx, 14, 56, 72, "white");
            for (let i = 0; i < 3; i++) {
                ctx.beginPath();
                ctx.moveTo(14 + (i % 2) * 8, 68 + i * 11);
                ctx.lineTo(86 - (i % 2) * 8, 68 + i * 11);
                ctx.stroke();
            }
        } else {
            const dark = k === "heavyrain" || k === "storm";
            cloud(ctx, 10, 62, 80, dark ? "#808080" : "white");
            if (k === "drizzle")
                dots(ctx, 76);
            else if (k === "rain")
                drops(ctx, 3, 72, 18);
            else if (k === "heavyrain")
                drops(ctx, 5, 70, 24);
            else if (k === "snow")
                flakes(ctx, 78);
            else if (k === "sleet") {
                drops(ctx, 2, 72, 16);
                flakes(ctx, 84);
            } else if (k === "storm") {
                bolt(ctx);
                ctx.lineWidth = 3;
                drops(ctx, 2, 70, 14);
            }
        }
        ctx.restore();
    }
}
