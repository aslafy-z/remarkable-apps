import QtQuick 2.15

// Line icons drawn on a 24-unit grid, so the app ships no image assets:
// home, search, library, heart, play, pause, next, previous, shuffle,
// repeat, devices, queue, back, down, more, close, gear, grid, list, note,
// plus, bars (now playing marker).
Canvas {
    id: icon

    property string name: ""
    property color color: "black"
    // Filled variant (selected tab, liked heart, active mode).
    property bool filled: false
    property real stroke: 2

    width: 48
    height: 48
    antialiasing: true

    onNameChanged: requestPaint()
    onFilledChanged: requestPaint()
    onColorChanged: requestPaint()
    onWidthChanged: requestPaint()

    onPaint: {
        const c = getContext("2d");
        c.reset();
        const k = Math.min(width, height) / 24;
        c.save();
        c.translate((width - 24 * k) / 2, (height - 24 * k) / 2);
        c.scale(k, k);
        c.strokeStyle = icon.color;
        c.fillStyle = icon.color;
        c.lineWidth = icon.stroke;
        c.lineCap = "round";
        c.lineJoin = "round";
        draw(c);
        c.restore();
    }

    function line(c, pts) {
        c.beginPath();
        c.moveTo(pts[0], pts[1]);
        for (let i = 2; i < pts.length; i += 2)
            c.lineTo(pts[i], pts[i + 1]);
        c.stroke();
    }

    function tri(c, pts) {
        c.beginPath();
        c.moveTo(pts[0], pts[1]);
        for (let i = 2; i < pts.length; i += 2)
            c.lineTo(pts[i], pts[i + 1]);
        c.closePath();
        c.fill();
    }

    function heart(c) {
        c.beginPath();
        c.moveTo(12, 20.5);
        c.bezierCurveTo(5, 15.5, 2.5, 12, 2.5, 8.5);
        c.bezierCurveTo(2.5, 5.5, 4.8, 3.5, 7.5, 3.5);
        c.bezierCurveTo(9.5, 3.5, 11, 4.6, 12, 6.3);
        c.bezierCurveTo(13, 4.6, 14.5, 3.5, 16.5, 3.5);
        c.bezierCurveTo(19.2, 3.5, 21.5, 5.5, 21.5, 8.5);
        c.bezierCurveTo(21.5, 12, 19, 15.5, 12, 20.5);
        c.closePath();
        if (filled)
            c.fill();
        else
            c.stroke();
    }

    function draw(c) {
        switch (name) {
        case "home":
            c.beginPath();
            c.moveTo(3.5, 10.5);
            c.lineTo(12, 3.5);
            c.lineTo(20.5, 10.5);
            c.lineTo(20.5, 20.5);
            c.lineTo(14.5, 20.5);
            c.lineTo(14.5, 14.5);
            c.lineTo(9.5, 14.5);
            c.lineTo(9.5, 20.5);
            c.lineTo(3.5, 20.5);
            c.closePath();
            if (filled)
                c.fill();
            else
                c.stroke();
            break;
        case "search":
            c.lineWidth = filled ? 3 : 2;
            c.beginPath();
            c.arc(10.5, 10.5, 6.5, 0, 2 * Math.PI);
            c.stroke();
            line(c, [15.5, 15.5, 21, 21]);
            break;
        case "library":
            c.lineWidth = filled ? 3 : 2;
            line(c, [4, 3.5, 4, 20.5]);
            line(c, [9.5, 3.5, 9.5, 20.5]);
            line(c, [14, 4.5, 20.5, 20]);
            break;
        case "heart":
            heart(c);
            break;
        case "play":
            tri(c, [7, 4, 20, 12, 7, 20]);
            break;
        case "pause":
            c.fillRect(6, 4, 4, 16);
            c.fillRect(14, 4, 4, 16);
            break;
        case "next":
            tri(c, [5, 4, 16, 12, 5, 20]);
            c.fillRect(17, 4, 2.5, 16);
            break;
        case "previous":
            tri(c, [19, 4, 8, 12, 19, 20]);
            c.fillRect(4.5, 4, 2.5, 16);
            break;
        case "shuffle":
            line(c, [3, 7, 7, 7, 15, 17, 20, 17]);
            line(c, [3, 17, 7, 17, 15, 7, 20, 7]);
            line(c, [17.5, 4.5, 20.5, 7, 17.5, 9.5]);
            line(c, [17.5, 14.5, 20.5, 17, 17.5, 19.5]);
            if (filled)
                c.fillRect(11, 21.5, 2, 2);
            break;
        case "repeat":
        case "repeat1":
            line(c, [4, 11, 4, 7, 19, 7]);
            line(c, [16.5, 4.5, 19, 7, 16.5, 9.5]);
            line(c, [20, 13, 20, 17, 5, 17]);
            line(c, [7.5, 14.5, 5, 17, 7.5, 19.5]);
            if (name === "repeat1") {
                c.font = "bold 7px sans-serif";
                c.textAlign = "center";
                c.fillText("1", 12, 14.5);
            }
            if (filled)
                c.fillRect(11, 21.5, 2, 2);
            break;
        case "devices":
            c.strokeRect(3, 4, 12, 16);
            c.beginPath();
            c.arc(9, 14, 3, 0, 2 * Math.PI);
            c.stroke();
            c.fillRect(8, 6.5, 2, 2);
            c.strokeRect(17, 9, 4, 11);
            break;
        case "queue":
            line(c, [3, 5, 15, 5]);
            line(c, [3, 10, 15, 10]);
            line(c, [3, 15, 10, 15]);
            line(c, [3, 20, 10, 20]);
            tri(c, [14, 13, 21, 17.5, 14, 22]);
            break;
        case "back":
            c.lineWidth = 2.5;
            line(c, [15, 4, 7, 12, 15, 20]);
            break;
        case "down":
            c.lineWidth = 2.5;
            line(c, [4, 8.5, 12, 16.5, 20, 8.5]);
            break;
        case "more":
            for (const x of [5, 12, 19]) {
                c.beginPath();
                c.arc(x, 12, 1.8, 0, 2 * Math.PI);
                c.fill();
            }
            break;
        case "close":
            c.lineWidth = 2.5;
            line(c, [5, 5, 19, 19]);
            line(c, [19, 5, 5, 19]);
            break;
        case "gear":
            c.beginPath();
            c.arc(12, 12, 3.2, 0, 2 * Math.PI);
            c.stroke();
            for (let i = 0; i < 8; i++) {
                const a = i * Math.PI / 4;
                line(c, [12 + 6 * Math.cos(a), 12 + 6 * Math.sin(a), 12 + 9 * Math.cos(a), 12 + 9 * Math.sin(a)]);
            }
            c.beginPath();
            c.arc(12, 12, 6.5, 0, 2 * Math.PI);
            c.stroke();
            break;
        case "grid":
            c.strokeRect(3.5, 3.5, 7, 7);
            c.strokeRect(13.5, 3.5, 7, 7);
            c.strokeRect(3.5, 13.5, 7, 7);
            c.strokeRect(13.5, 13.5, 7, 7);
            break;
        case "list":
            for (const y of [5, 12, 19]) {
                line(c, [8, y, 21, y]);
                c.fillRect(2.5, y - 1.2, 2.4, 2.4);
            }
            break;
        case "note":
            line(c, [9, 18, 9, 4, 19, 2.5, 19, 16]);
            c.beginPath();
            c.arc(6.5, 18, 2.8, 0, 2 * Math.PI);
            c.fill();
            c.beginPath();
            c.arc(16.5, 16, 2.8, 0, 2 * Math.PI);
            c.fill();
            break;
        case "plus":
            line(c, [12, 4, 12, 20]);
            line(c, [4, 12, 20, 12]);
            break;
        case "minus":
            line(c, [4, 12, 20, 12]);
            break;
        case "bars":
            c.fillRect(4, 9, 3.5, 11);
            c.fillRect(10.25, 4, 3.5, 16);
            c.fillRect(16.5, 12, 3.5, 8);
            break;
        case "artist":
            c.beginPath();
            c.arc(12, 8, 4.5, 0, 2 * Math.PI);
            c.stroke();
            c.beginPath();
            c.arc(12, 23, 9, Math.PI * 1.1, Math.PI * 1.9);
            c.stroke();
            break;
        case "album":
            c.beginPath();
            c.arc(12, 12, 9, 0, 2 * Math.PI);
            c.stroke();
            c.beginPath();
            c.arc(12, 12, 2, 0, 2 * Math.PI);
            c.fill();
            break;
        }
    }
}
