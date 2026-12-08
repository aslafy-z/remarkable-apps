import QtQuick 2.15

// Fan-shaped schematic of the three CNIT Forest levels used by FOST.
// Geometry is in a 1300-wide logical space; angles are degrees, 90 = up, 180 = left.
Item {
    id: plan
    property string selected: ""
    property var countFor: function(room) { return 0 }
    property int rev: 0
    signal roomPicked(string room)

    readonly property real logicalHeight: 1700
    readonly property real k: Math.min(width / 1300, height / logicalHeight)
    readonly property var shapes: build()

    onSelectedChanged: canvas.requestPaint()
    onRevChanged: canvas.requestPaint()

    function build() {
        var s = [];
        function sector(room, label, c, r0, r1, a0, a1, kind) {
            s.push({ t: "s", room: room, label: label, cx: c[0], cy: c[1], r0: r0, r1: r1, a0: a0, a1: a1, kind: kind || "room" });
        }
        function rect(room, label, x, y, w, h, kind) {
            s.push({ t: "r", room: room, label: label, x: x, y: y, w: w, h: h, kind: kind || "room" });
        }
        var i;

        // Level A: a straight row either side of the entrance hall, wings curving up at both ends.
        var a = [650, 370];
        for (i = 0; i < 4; i++) rect("Acacia " + (4 - i), "" + (4 - i), 130 + i * 110, a[1] - 120, 110, 120);
        for (i = 0; i < 4; i++) rect("Aubépine " + (i + 1), "" + (i + 1), 730 + i * 110, a[1] - 120, 110, 120);
        rect("", "hall\nAmazonie", 570, a[1] - 170, 160, 170, "hall");
        sector("Acacia 5", "5", a, 530, 640, 180, 167);
        sector("Acacia 6", "6", a, 530, 640, 167, 154);
        sector("Aubépine 5", "5", a, 530, 640, 27, 18);
        sector("Aubépine 6", "6", a, 530, 640, 18, 9);
        sector("Aubépine 7", "7", a, 530, 640, 9, 0);

        // Level B: Baobab between the two amphitheatres.
        var b = [650, 930];
        sector("Baobab 1", "1", b, 120, 400, 123, 101);
        sector("Baobab 2", "2", b, 120, 400, 101, 79);
        sector("Baobab 3", "3", b, 120, 400, 79, 57);
        sector("Amphitheater", "amphi\nEpicéa", b, 120, 400, 172, 127, "amphi");
        sector("Amphitheater", "amphi\nSéquoia", b, 120, 400, 53, 8, "amphi");

        // Level D: Dragonnier fan in the middle, Dattier and Davidia on the outer ring.
        var d = [650, 1640];
        for (i = 0; i < 4; i++) sector("Dragonnier " + (i + 3), "" + (i + 3), d, 330, 540, 120 - i * 15, 105 - i * 15);
        sector("Dragonnier 1", "1", d, 130, 320, 120, 90);
        sector("Dragonnier 2", "2", d, 130, 320, 90, 60);
        sector("Amphitheater", "amphi\nEpicéa", d, 130, 430, 172, 124, "amphi");
        sector("Amphitheater", "amphi\nSéquoia", d, 130, 430, 56, 8, "amphi");
        for (i = 0; i < 3; i++) sector("Dattier " + (i + 1), "" + (i + 1), d, 442, 540, 124 + i * 16, 140 + i * 16);
        for (i = 0; i < 4; i++) sector("Davidia " + (i + 1), "" + (i + 1), d, 442, 540, 56 - i * 12, 44 - i * 12);
        return s;
    }

    function hit(x, y) {
        for (var i = 0; i < shapes.length; i++) {
            var p = shapes[i];
            if (!p.room) continue;
            if (p.t === "r") {
                if (x >= p.x && x <= p.x + p.w && y >= p.y && y <= p.y + p.h) return p.room;
            } else {
                var dx = x - p.cx, dy = p.cy - y;
                var r = Math.sqrt(dx * dx + dy * dy);
                var ang = Math.atan2(dy, dx) * 180 / Math.PI;
                if (r >= p.r0 && r <= p.r1 && ang >= Math.min(p.a0, p.a1) && ang <= Math.max(p.a0, p.a1)) return p.room;
            }
        }
        return "";
    }

    Canvas {
        id: canvas
        width: 1300 * plan.k
        height: plan.logicalHeight * plan.k
        anchors.horizontalCenter: parent.horizontalCenter

        function path(ctx, p) {
            ctx.beginPath();
            if (p.t === "r") {
                ctx.rect(p.x, p.y, p.w, p.h);
            } else {
                var a0 = -p.a0 * Math.PI / 180, a1 = -p.a1 * Math.PI / 180;
                ctx.arc(p.cx, p.cy, p.r1, a0, a1, p.a0 > p.a1 ? false : true);
                ctx.arc(p.cx, p.cy, p.r0, a1, a0, p.a0 > p.a1 ? true : false);
                ctx.closePath();
            }
        }
        function centre(p) {
            if (p.t === "r") return [p.x + p.w / 2, p.y + p.h / 2];
            var mid = (p.a0 + p.a1) / 2 * Math.PI / 180, r = (p.r0 + p.r1) / 2;
            return [p.cx + r * Math.cos(mid), p.cy - r * Math.sin(mid)];
        }
        function heading(ctx, y, name, detail) {
            ctx.fillStyle = "black";
            ctx.fillRect(0, y, 1300, 56);
            ctx.fillStyle = "white";
            ctx.textAlign = "left";
            ctx.font = "bold 34px sans-serif";
            ctx.fillText(name, 20, y + 29);
            ctx.font = "28px sans-serif";
            ctx.fillText(detail, 250, y + 29);
        }
        function label(ctx, lines, x, y, size, bold, colour) {
            ctx.fillStyle = colour;
            ctx.font = (bold ? "bold " : "") + size + "px sans-serif";
            for (var i = 0; i < lines.length; i++)
                ctx.fillText(lines[i], x, y + (i - (lines.length - 1) / 2) * size * 1.15);
        }

        onPaint: {
            var ctx = getContext("2d");
            ctx.reset();
            ctx.scale(plan.k, plan.k);
            ctx.fillStyle = "white";
            ctx.fillRect(0, 0, 1300, plan.logicalHeight);
            ctx.textBaseline = "middle";
            heading(ctx, 0, "NIVEAU A", "hall Amazonie, entrée et accueil");
            heading(ctx, 440, "NIVEAU B", "hall Brocéliande");
            heading(ctx, 1000, "NIVEAU D", "hall Daintree, tout en bas");
            ctx.textAlign = "center";

            for (var i = 0; i < plan.shapes.length; i++) {
                var p = plan.shapes[i];
                var chosen = p.room !== "" && p.room === plan.selected;
                var n = p.kind === "room" ? plan.countFor(p.room) : 0;
                path(ctx, p);
                ctx.fillStyle = chosen ? "black" : p.kind === "amphi" ? "#d8d8d8" : p.kind === "hall" ? "#f0f0f0" : "white";
                ctx.fill();
                ctx.lineWidth = p.kind === "room" && n > 0 ? 5 : 2.5;
                ctx.strokeStyle = "black";
                ctx.stroke();
                if (p.kind === "amphi") {
                    ctx.lineWidth = 2;
                    for (var r = p.r0 + 55; r < p.r1 - 20; r += 55) {
                        ctx.beginPath();
                        ctx.arc(p.cx, p.cy, r, -(p.a0 - 3) * Math.PI / 180, -(p.a1 + 3) * Math.PI / 180, false);
                        ctx.stroke();
                    }
                }
                var c = centre(p);
                var ink = chosen ? "white" : (p.kind === "room" && n === 0) ? "#777777" : "black";
                if (p.kind === "room") {
                    label(ctx, [p.label], c[0], c[1] - 14, 46, true, ink);
                    label(ctx, ["" + n], c[0], c[1] + 28, 24, false, ink);
                } else {
                    label(ctx, p.label.split("\n"), c[0], c[1], 26, true, ink);
                }
            }

            // Family names and landmarks.
            ctx.textAlign = "center";
            label(ctx, ["ACACIA"], 350, 400, 30, true, "black");
            label(ctx, ["AUBÉPINE"], 950, 400, 30, true, "black");
            label(ctx, ["entrée"], 650, 400, 28, false, "black");
            ctx.beginPath();
            ctx.moveTo(650, 372); ctx.lineTo(634, 388); ctx.lineTo(666, 388); ctx.closePath();
            ctx.fillStyle = "black";
            ctx.fill();
            label(ctx, ["BAOBAB"], 650, 514, 30, true, "black");
            label(ctx, ["hall Brocéliande, escalators"], 650, 962, 26, false, "black");
            label(ctx, ["DRAGONNIER"], 650, 1078, 30, true, "black");
            label(ctx, ["DATTIER"], 160, 1180, 30, true, "black");
            label(ctx, ["DAVIDIA"], 1140, 1180, 30, true, "black");
            label(ctx, ["hall Daintree, escalators"], 650, 1670, 26, false, "black");
        }
    }

    MouseArea {
        anchors.fill: canvas
        onClicked: function(mouse) {
            var room = plan.hit(mouse.x / plan.k, mouse.y / plan.k);
            if (room) plan.roomPicked(room);
        }
    }
}
