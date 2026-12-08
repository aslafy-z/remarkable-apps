import QtQuick 2.15
import "Geo.js" as Geo
import "Timetable.js" as TT
import "Area.js" as Area

// The map: a base layer (land, borders, départements, rail network, the
// train's track and stations) painted only when the view changes, and an
// overlay (travelled part, train) repainted at each clock tick.
//
// Projection: azimuthal equidistant. "trajet" fits the passenger's
// segment, north up; "region" is centred on the train, its direction of
// travel up (rounded to 30 degrees), scaled to about 20 minutes of travel.
Item {
    id: map

    property real s: 1
    property var jn: null          // journey (Timetable.journey)
    property var rec: null         // saved journey record
    property var st: null          // state (Timetable.state)
    property string zoom: "trajet"
    // The map data is loaded (Area.load).
    property bool ready: false
    // A full redraw is pending: its label is on screen first, since the
    // redraw blocks the screen for a moment.
    property bool drawing: false

    property var view: null
    property var centre: null
    property bool baseDirty: false
    property bool overlayDirty: false

    readonly property string family: Qt.fontFamilies().indexOf("Noto Sans") >= 0 ? "Noto Sans" : "sans-serif"

    function fontPx(px, bold) {
        return (bold ? "bold " : "") + Math.round(px * s) + "px " + family;
    }

    function paintBase() {
        if (!visible) {
            baseDirty = true;
            return;
        }
        drawing = true;
        drawTimer.restart();
    }

    Timer {
        id: drawTimer
        interval: 150
        onTriggered: base.requestPaint()
    }

    function paintOverlay() {
        if (visible)
            overlay.requestPaint();
        else
            overlayDirty = true;
    }

    onVisibleChanged: {
        if (!visible)
            return;
        if (baseDirty)
            paintBase();
        if (overlayDirty)
            overlay.requestPaint();
        baseDirty = false;
        overlayDirty = false;
    }

    function rebuild() {
        view = null;
        if (ready && jn && rec && width > 0 && height > 0)
            view = zoom === "region" && st ? regionView() : routeView();
        paintBase();
        paintOverlay();
    }

    // Flat local projection (km east and north of a centre, turned so that
    // `up` points up): at the scale of France its error is a few percent,
    // and it costs a fraction of the azimuthal one per point.
    function flat(lat0, lon0, up) {
        var kx = 111.32 * Math.cos(lat0 * Math.PI / 180), ky = 110.57;
        var r = (up || 0) * Math.PI / 180, cr = Math.cos(r), sr = Math.sin(r);
        return function (lat, lon) {
            var x = (lon - lon0) * kx, y = (lat - lat0) * ky;
            return { x: x * cr - y * sr, y: x * sr + y * cr, c: 0 };
        };
    }

    function routeView() {
        var k0 = jn.stops[rec.fromPos].km, k1 = jn.stops[rec.toPos].km;
        var mid = TT.along(jn, (k0 + k1) / 2);
        var proj = flat(mid.lat, mid.lon, 0);
        var minX = 1e9, maxX = -1e9, minY = 1e9, maxY = -1e9;
        var n = 60;
        for (var i = 0; i <= n; i++) {
            var a = TT.along(jn, k0 + (k1 - k0) * i / n);
            var p = proj(a.lat, a.lon);
            minX = Math.min(minX, p.x);
            maxX = Math.max(maxX, p.x);
            minY = Math.min(minY, p.y);
            maxY = Math.max(maxY, p.y);
        }
        var bw = Math.max(40, maxX - minX), bh = Math.max(40, maxY - minY);
        var margin = 90 * s;
        var k = Math.min((width - 2 * margin) / bw, (height - 2 * margin) / bh);
        return { proj: proj, k: k, ox: (minX + maxX) / 2, oy: (minY + maxY) / 2, up: 0, lat0: mid.lat, lon0: mid.lon,
                 radiusKm: Math.sqrt(width * width + height * height) / 2 / k + Math.sqrt(bw * bw + bh * bh) / 2 };
    }

    // Half of the shorter side, km: 20 minutes at the current speed.
    function regionRadius() {
        var v = st && st.moving ? st.speed : 80;
        return Math.max(25, Math.min(120, v / 3));
    }

    function regionView() {
        var c = centre;
        if (!c) {
            c = { lat: st.lat, lon: st.lon, up: Math.round(st.course / 30) * 30, radius: regionRadius() };
            centre = c;
        }
        var k = Math.min(width, height) / 2 / c.radius;
        return { proj: flat(c.lat, c.lon, c.up), k: k, ox: 0, oy: 0, up: c.up, lat0: c.lat, lon0: c.lon,
                 radiusKm: Math.sqrt(width * width + height * height) / 2 / k };
    }

    // Re-centre the region view only when the train leaves the middle half
    // of the map or turns by 30 degrees or more.
    function follow() {
        if (zoom !== "region" || !st || !view || !centre)
            return;
        var p = screen(st.lat, st.lon);
        var turned = Math.abs(Geo.wrap180(Math.round(st.course / 30) * 30 - centre.up)) >= 30;
        if (Math.abs(p.x - width / 2) > width / 4 || Math.abs(p.y - height / 2) > height / 4 || turned) {
            centre = null;
            rebuild();
        }
    }

    function screen(lat, lon) {
        var p = view.proj(lat, lon);
        return { x: width / 2 + (p.x - view.ox) * view.k, y: height / 2 - (p.y - view.oy) * view.k, c: p.c };
    }

    function boxDistance(box) {
        var lat = Math.max(box[1], Math.min(box[3], view.lat0));
        var lon = Math.max(box[0], Math.min(box[2], view.lon0));
        return Geo.distance(view.lat0, view.lon0, lat, lon);
    }

    function trace(ctx, ring, closed) {
        var xs = ring.xs, ys = ring.ys, lx = -1e9, ly = -1e9;
        for (var i = 0; i < xs.length; i++) {
            var p = screen(ys[i], xs[i]);
            if (i === 0)
                ctx.moveTo(p.x, p.y);
            else if (Math.abs(p.x - lx) + Math.abs(p.y - ly) >= 1.5 || i === xs.length - 1)
                ctx.lineTo(p.x, p.y);
            else
                continue;
            lx = p.x;
            ly = p.y;
        }
        if (closed)
            ctx.closePath();
    }

    function traceAll(ctx, rings, closed) {
        for (var i = 0; i < rings.length; i++)
            if (boxDistance(rings[i].box) <= view.radiusKm)
                trace(ctx, rings[i], closed);
    }

    function traceTrack(ctx, from, to) {
        if (to <= from)
            return;
        var track = jn.track, cum = jn.cum;
        var a = TT.along(jn, from), p = screen(a.lat, a.lon);
        ctx.moveTo(p.x, p.y);
        for (var i = 0; i < track.length; i++) {
            if (cum[i] <= from || cum[i] >= to)
                continue;
            var q = screen(track[i].lat, track[i].lon);
            ctx.lineTo(q.x, q.y);
        }
        var b = TT.along(jn, to), e = screen(b.lat, b.lon);
        ctx.lineTo(e.x, e.y);
    }

    function label(ctx, text, x, y, px, bold, align) {
        ctx.font = fontPx(px, bold);
        ctx.textAlign = align || "left";
        ctx.textBaseline = "middle";
        ctx.lineJoin = "round";
        ctx.lineWidth = Math.max(4, 7 * s);
        ctx.strokeStyle = "white";
        ctx.strokeText(text, x, y);
        ctx.fillStyle = "black";
        ctx.fillText(text, x, y);
    }

    function inView(p, margin) {
        return p.x >= -margin && p.x <= width + margin && p.y >= -margin && p.y <= height + margin;
    }

    function paintStations(ctx) {
        var placed = [];
        var stops = jn.stops;
        for (var i = 0; i < stops.length; i++) {
            var st = stops[i];
            var p = screen(st.lat, st.lon);
            if (!inView(p, 20 * s))
                continue;
            var mine = i === rec.fromPos || i === rec.toPos;
            var inside = i >= rec.fromPos && i <= rec.toPos;
            ctx.beginPath();
            ctx.arc(p.x, p.y, (mine ? 12 : 8) * s, 0, 2 * Math.PI);
            ctx.fillStyle = st.flag === 3 ? "white" : (inside ? "black" : "white");
            ctx.fill();
            ctx.lineWidth = Math.max(2, 3 * s);
            ctx.strokeStyle = "black";
            ctx.stroke();
            if (mine) {
                ctx.beginPath();
                ctx.arc(p.x, p.y, 4 * s, 0, 2 * Math.PI);
                ctx.fillStyle = "white";
                ctx.fill();
            }
            var w = (st.name.length * 0.58 * (mine ? 28 : 22) + 24) * s;
            var left = p.x + w > width;
            var cx = left ? p.x - w / 2 : p.x + w / 2;
            var clash = placed.some(function (o) { return Math.abs(o.x - cx) < (o.w + w) / 2 && Math.abs(o.y - p.y) < 34 * s; });
            if (clash && !mine)
                continue;
            placed.push({ x: cx, y: p.y, w: w });
            label(ctx, st.name, left ? p.x - 18 * s : p.x + 18 * s, p.y, mine ? 28 : 22, mine || inside, left ? "right" : "left");
        }
        return placed;
    }

    function paintPlaces(ctx, placed) {
        var count = 0;
        for (var i = 0; i < Area.places.length && count < 12; i++) {
            var c = Area.places[i];
            var p = screen(c[1] / 1e4, c[2] / 1e4);
            if (!inView(p, -30 * s))
                continue;
            var w = (c[0].length * 0.58 * 22 + 24) * s;
            if (placed.some(function (o) { return Math.abs(o.x - (p.x + w / 2)) < (o.w + w) / 2 && Math.abs(o.y - p.y) < 34 * s; }))
                continue;
            placed.push({ x: p.x + w / 2, y: p.y, w: w });
            ctx.beginPath();
            ctx.rect(p.x - 4 * s, p.y - 4 * s, 8 * s, 8 * s);
            ctx.fillStyle = "black";
            ctx.fill();
            label(ctx, c[0], p.x + 12 * s, p.y, 22, false, "left");
            count++;
        }
    }

    function paintScale(ctx) {
        var raw = 220 * s / view.k;
        var nice = [5, 10, 20, 25, 50, 100, 200, 250, 500];
        var v = nice[0];
        for (var i = 0; i < nice.length; i++)
            if (nice[i] <= raw)
                v = nice[i];
        var len = v * view.k, x = 24 * s, y = height - 30 * s;
        ctx.fillStyle = "white";
        ctx.fillRect(x - 8 * s, y - 40 * s, len + 16 * s, 56 * s);
        ctx.beginPath();
        ctx.moveTo(x, y - 10 * s);
        ctx.lineTo(x, y);
        ctx.lineTo(x + len, y);
        ctx.lineTo(x + len, y - 10 * s);
        ctx.lineWidth = Math.max(2, 3 * s);
        ctx.strokeStyle = "black";
        ctx.stroke();
        label(ctx, v + " km", x + len / 2, y - 22 * s, 22, false, "center");
    }

    function paintNorth(ctx) {
        var c = screen(view.lat0, view.lon0), n = screen(view.lat0 + 0.2, view.lon0);
        var dx = n.x - c.x, dy = n.y - c.y, l = Math.sqrt(dx * dx + dy * dy);
        dx /= l;
        dy /= l;
        var x = width - 60 * s, y = 60 * s, a = 30 * s;
        ctx.beginPath();
        ctx.arc(x, y, 44 * s, 0, 2 * Math.PI);
        ctx.fillStyle = "white";
        ctx.fill();
        ctx.lineWidth = Math.max(1, 2 * s);
        ctx.strokeStyle = "black";
        ctx.stroke();
        ctx.beginPath();
        ctx.moveTo(x + dx * a, y + dy * a);
        ctx.lineTo(x - dy * 10 * s - dx * a * 0.6, y + dx * 10 * s - dy * a * 0.6);
        ctx.lineTo(x + dy * 10 * s - dx * a * 0.6, y - dx * 10 * s - dy * a * 0.6);
        ctx.closePath();
        ctx.fillStyle = "black";
        ctx.fill();
        label(ctx, "N", x - dx * 30 * s, y - dy * 30 * s, 20, true, "center");
    }

    Canvas {
        id: base
        anchors.fill: parent
        onPaint: {
            var ctx = getContext("2d");
            ctx.reset();
            ctx.fillStyle = "white";
            ctx.fillRect(0, 0, width, height);
            if (!map.view || !Area.map) {
                map.drawing = false;
                return;
            }
            var t0 = Date.now();
            var m = Area.map;
            ctx.beginPath();
            map.traceAll(ctx, m.land, true);
            ctx.fillRule = Qt.OddEvenFill;
            ctx.fillStyle = "#dedede";
            ctx.fill();
            ctx.lineWidth = Math.max(1, 2 * map.s);
            ctx.strokeStyle = "black";
            ctx.stroke();
            ctx.beginPath();
            map.traceAll(ctx, m.departments, true);
            ctx.setLineDash([6 * map.s, 6 * map.s]);
            ctx.lineWidth = Math.max(1, 1.5 * map.s);
            ctx.strokeStyle = "#6a6a6a";
            ctx.stroke();
            ctx.setLineDash([]);
            ctx.beginPath();
            map.traceAll(ctx, m.countries, true);
            ctx.lineWidth = Math.max(2, 3 * map.s);
            ctx.strokeStyle = "black";
            ctx.stroke();
            // The rail network, thin, under the train's track.
            ctx.beginPath();
            map.traceAll(ctx, m.network, false);
            ctx.lineWidth = Math.max(1, 1.5 * map.s);
            ctx.strokeStyle = "#8a8a8a";
            ctx.stroke();
            // The passenger's segment as a solid line, the rest of the train
            // dashed and thin. Legs without a matched track are dotted.
            var jn = map.jn, k0 = jn.stops[map.rec.fromPos].km, k1 = jn.stops[map.rec.toPos].km;
            for (var i = 0; i < jn.legs.length; i++) {
                var leg = jn.legs[i];
                var inside = leg.k0 >= k0 - 1e-6 && leg.k1 <= k1 + 1e-6;
                ctx.beginPath();
                map.traceTrack(ctx, leg.k0, leg.k1);
                ctx.setLineDash(leg.approx ? [3 * map.s, 9 * map.s] : inside ? [] : [14 * map.s, 8 * map.s]);
                ctx.lineWidth = Math.max(2, (inside ? 4 : 2.5) * map.s);
                ctx.strokeStyle = "black";
                ctx.stroke();
            }
            ctx.setLineDash([]);
            var placed = map.paintStations(ctx);
            map.paintPlaces(ctx, placed);
            map.paintScale(ctx);
            if (map.zoom === "region")
                map.paintNorth(ctx);
            ctx.lineWidth = Math.max(2, 3 * map.s);
            ctx.strokeStyle = "black";
            ctx.strokeRect(0, 0, width, height);
            console.log("voie: map drawn in " + (Date.now() - t0) + " ms");
            map.drawing = false;
        }
    }

    Canvas {
        id: overlay
        anchors.fill: parent
        onPaint: {
            var ctx = getContext("2d");
            ctx.reset();
            if (!map.view || !map.st)
                return;
            var st = map.st, jn = map.jn;
            var k0 = jn.stops[map.rec.fromPos].km;
            if (st.km > k0) {
                ctx.beginPath();
                map.traceTrack(ctx, k0, Math.min(st.km, jn.stops[map.rec.toPos].km));
                ctx.lineWidth = Math.max(4, 8 * map.s);
                ctx.lineCap = "round";
                ctx.strokeStyle = "black";
                ctx.stroke();
            }
            var p = map.screen(st.lat, st.lon);
            var ahead = TT.along(jn, Math.min(jn.length, st.km + 0.5)), q = map.screen(ahead.lat, ahead.lon);
            var angle = st.km >= jn.length ? 0 : Math.atan2(q.x - p.x, -(q.y - p.y));
            map.paintTrain(ctx, p.x, p.y, angle);
        }
    }

    // The train seen from above: a long rounded body with a pointed nose,
    // along `angle` (radians, clockwise from the top of the screen).
    function paintTrain(ctx, x, y, angle) {
        var k = 2.4 * s;
        var shape = [[0, -20], [6, -12], [6, 16], [-6, 16], [-6, -12]];
        ctx.save();
        ctx.translate(x, y);
        ctx.rotate(angle);
        ctx.beginPath();
        for (var i = 0; i < shape.length; i++) {
            if (i === 0)
                ctx.moveTo(shape[i][0] * k, shape[i][1] * k);
            else
                ctx.lineTo(shape[i][0] * k, shape[i][1] * k);
        }
        ctx.closePath();
        ctx.lineJoin = "round";
        ctx.lineWidth = 8 * s;
        ctx.strokeStyle = "white";
        ctx.stroke();
        ctx.fillStyle = "black";
        ctx.fill();
        ctx.fillStyle = "white";
        ctx.fillRect(-3 * k, -8 * k, 6 * k, 3 * k);
        ctx.restore();
    }

    // Shown while the map data loads and while a full redraw is pending.
    Rectangle {
        anchors.centerIn: parent
        visible: !map.ready || map.drawing
        width: waitText.implicitWidth + Math.round(48 * map.s)
        height: waitText.implicitHeight + Math.round(28 * map.s)
        radius: Math.round(12 * map.s)
        color: "white"
        border.width: Math.max(2, Math.round(3 * map.s))
        border.color: "black"
        Text {
            id: waitText
            anchors.centerIn: parent
            text: map.ready ? "Dessin de la carte…" : "Chargement de la carte…"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(32 * map.s)
        }
    }

    onReadyChanged: rebuild()
    onJnChanged: {
        centre = null;
        rebuild();
    }
    // A new record comes with every calibration or seat change; only a
    // change of journey or stops moves the map.
    property string recKey: ""
    onRecChanged: {
        var key = rec ? rec.id + "/" + rec.fromPos + "/" + rec.toPos : "";
        if (key !== recKey) {
            recKey = key;
            rebuild();
        }
    }
    onZoomChanged: {
        centre = null;
        rebuild();
    }
    onWidthChanged: rebuild()
    onHeightChanged: rebuild()
    onStChanged: {
        if (zoom === "region" && st && (!view || !centre))
            rebuild();
        follow();
        paintOverlay();
    }
}
