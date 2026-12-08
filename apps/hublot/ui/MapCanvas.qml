import QtQuick 2.15
import "Geo.js" as Geo
import "World.js" as World

// The map: a base layer (land, borders, graticule, day/night line, the
// planned route, airports, cities) painted only when the view changes or
// every 10 minutes for the day/night line, and an overlay (flown part,
// aircraft, its uncertainty) repainted at each clock tick. On e-ink this
// keeps the per-minute refresh to a small area.
//
// Projection: azimuthal equidistant. "route" is centred on the middle of
// the route, north up; "region" is centred on the aircraft, track up, so
// that left and right on the map are left and right in the cabin.
Item {
    id: map

    property real s: 1
    property var r: null          // resolved flight (Flight.resolve)
    property var st: null         // state (Flight.state)
    property string zoom: "route"
    property real now: 0
    property bool hasRegionData: false

    // Half of the shorter side of the region view, in km.
    readonly property real regionRadius: 650

    property var view: null       // {proj, k, ox, oy, radiusKm, up}
    property var regionCentre: null
    property int sunStamp: Math.floor(now / 600000)

    // The tablet has Noto Sans; a PC without it renders with its default.
    readonly property string family: Qt.fontFamilies().indexOf("Noto Sans") >= 0 ? "Noto Sans" : "sans-serif"

    function fontPx(px, bold) {
        return (bold ? "bold " : "") + Math.round(px * s) + "px " + family;
    }

    // Paints wait while the map is hidden behind another view; it then
    // repaints once when shown again.
    property bool baseDirty: false
    property bool overlayDirty: false

    function paintBase() {
        if (visible)
            base.requestPaint();
        else
            baseDirty = true;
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
            base.requestPaint();
        if (overlayDirty)
            overlay.requestPaint();
        baseDirty = false;
        overlayDirty = false;
    }

    function rebuild() {
        view = null;
        if (r && width > 0 && height > 0)
            view = zoom === "region" && st ? regionView() : routeView();
        paintBase();
        paintOverlay();
    }

    function routeView() {
        var mid = Geo.along(r.route, r.route.length / 2);
        var proj = Geo.projector(mid.lat, mid.lon, 0);
        var pts = Geo.sample(r.route, Math.max(20, r.route.length / 100));
        var minX = 1e9, maxX = -1e9, minY = 1e9, maxY = -1e9;
        for (var i = 0; i < pts.length; i++) {
            var p = proj(pts[i].lat, pts[i].lon);
            minX = Math.min(minX, p.x);
            maxX = Math.max(maxX, p.x);
            minY = Math.min(minY, p.y);
            maxY = Math.max(maxY, p.y);
        }
        // At least 600 km across, so that a short hop still shows its region.
        var bw = Math.max(600, maxX - minX), bh = Math.max(600, maxY - minY);
        var margin = 80 * s;
        var k = Math.min((width - 2 * margin) / bw, (height - 2 * margin) / bh);
        return {
            proj: proj, k: k, ox: (minX + maxX) / 2, oy: (minY + maxY) / 2, up: 0,
            lat0: mid.lat, lon0: mid.lon,
            radiusKm: Math.sqrt(width * width + height * height) / 2 / k + Math.sqrt(bw * bw + bh * bh) / 2
        };
    }

    function regionView() {
        var c = regionCentre;
        if (!c) {
            c = { lat: st.lat, lon: st.lon, course: st.course };
            regionCentre = c;
        }
        var k = Math.min(width, height) / 2 / regionRadius;
        return {
            proj: Geo.projector(c.lat, c.lon, c.course), k: k, ox: 0, oy: 0, up: c.course,
            lat0: c.lat, lon0: c.lon,
            radiusKm: Math.sqrt(width * width + height * height) / 2 / k
        };
    }

    // Re-centre the region view only when the aircraft drifts away from the
    // middle or turns, so the base layer is not repainted every minute.
    function follow() {
        if (zoom !== "region" || !st || !view || !regionCentre)
            return;
        var c = regionCentre;
        var moved = Geo.distance(c.lat, c.lon, st.lat, st.lon);
        var turned = Math.abs(Geo.wrap180(st.course - c.course));
        if (moved > regionRadius * 0.35 || turned > 20) {
            regionCentre = { lat: st.lat, lon: st.lon, course: st.course };
            rebuild();
        }
    }

    function screen(lat, lon) {
        var p = view.proj(lat, lon);
        return { x: width / 2 + (p.x - view.ox) * view.k, y: height / 2 - (p.y - view.oy) * view.k, c: p.c };
    }

    // Shortest distance from the view centre to a ring's bounding box, km.
    function boxDistance(box) {
        var lat = Math.max(box[1], Math.min(box[3], view.lat0));
        var lon = view.lon0;
        var inside = false;
        for (var k = -1; k <= 1; k++) {
            var l = view.lon0 + 360 * k;
            if (l >= box[0] && l <= box[2])
                inside = true;
        }
        if (!inside) {
            var d0 = Math.abs(Geo.wrap180(view.lon0 - box[0])), d2 = Math.abs(Geo.wrap180(view.lon0 - box[2]));
            lon = d0 < d2 ? box[0] : box[2];
        }
        return Geo.distance(view.lat0, view.lon0, lat, lon);
    }

    function tracePath(ctx, ring, closed) {
        var xs = ring.xs, ys = ring.ys;
        var started = false, lx = 0, ly = 0;
        for (var i = 0; i < xs.length; i++) {
            var p = screen(ys[i], xs[i]);
            // Close to the antipode the projection tears; lift the pen.
            if (p.c > 2.6) {
                started = false;
                continue;
            }
            if (!started) {
                ctx.moveTo(p.x, p.y);
                started = true;
                lx = p.x;
                ly = p.y;
            } else if (Math.abs(p.x - lx) + Math.abs(p.y - ly) >= 1.5 || i === xs.length - 1) {
                ctx.lineTo(p.x, p.y);
                lx = p.x;
                ly = p.y;
            }
        }
        if (closed && started)
            ctx.closePath();
    }

    function traceAll(ctx, rings, closed) {
        for (var i = 0; i < rings.length; i++)
            if (boxDistance(rings[i].box) <= view.radiusKm)
                tracePath(ctx, rings[i], closed);
    }

    function traceRoute(ctx, from, to) {
        if (to <= from)
            return;
        var n = Math.max(2, Math.ceil((to - from) / Math.max(5, r.route.length / 300)));
        for (var i = 0; i <= n; i++) {
            var a = Geo.along(r.route, from + (to - from) * i / n);
            var p = screen(a.lat, a.lon);
            if (i === 0)
                ctx.moveTo(p.x, p.y);
            else
                ctx.lineTo(p.x, p.y);
        }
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
        return p.c < 2.6 && p.x >= -margin && p.x <= width + margin && p.y >= -margin && p.y <= height + margin;
    }

    function paintGraticule(ctx) {
        var stepDeg = view.radiusKm > 3000 ? 30 : 10;
        ctx.beginPath();
        for (var lon = -180; lon < 180; lon += stepDeg) {
            var first = true;
            for (var lat = -80; lat <= 80; lat += 2) {
                var p = screen(lat, lon);
                if (p.c > 2.6) {
                    first = true;
                    continue;
                }
                if (first)
                    ctx.moveTo(p.x, p.y);
                else
                    ctx.lineTo(p.x, p.y);
                first = false;
            }
        }
        for (var la = -60; la <= 80; la += stepDeg) {
            var f = true;
            for (var lo = -180; lo <= 180; lo += 2) {
                var q = screen(la, lo);
                if (q.c > 2.6) {
                    f = true;
                    continue;
                }
                if (f)
                    ctx.moveTo(q.x, q.y);
                else
                    ctx.lineTo(q.x, q.y);
                f = false;
            }
        }
        ctx.setLineDash([2, 6]);
        ctx.lineWidth = Math.max(1, 2 * s);
        ctx.strokeStyle = "#808080";
        ctx.stroke();
        ctx.setLineDash([]);
    }

    // The day/night line: thick dashes with short ticks on the night side.
    function paintTerminator(ctx) {
        var t = now;
        ctx.beginPath();
        var first = true, prev = null;
        var ticks = [];
        for (var lon = -180; lon <= 180; lon += 1) {
            var lat = Geo.terminatorLat(lon, t);
            var p = screen(lat, lon);
            if (p.c > 2.6 || (prev && Math.abs(p.x - prev.x) + Math.abs(p.y - prev.y) > width)) {
                first = true;
                prev = null;
                continue;
            }
            if (first)
                ctx.moveTo(p.x, p.y);
            else
                ctx.lineTo(p.x, p.y);
            first = false;
            prev = p;
            if (lon % 5 === 0 && inView(p, 0)) {
                var north = Geo.sunElevation(lat + 1, lon, t) < 0;
                var q = screen(lat + (north ? 2 : -2), lon);
                ticks.push({ p: p, q: q });
            }
        }
        ctx.setLineDash([14 * s, 10 * s]);
        ctx.lineWidth = Math.max(2, 4 * s);
        ctx.strokeStyle = "black";
        ctx.stroke();
        ctx.setLineDash([]);
        ctx.beginPath();
        var len = 16 * s;
        var labelled = false;
        for (var i = 0; i < ticks.length; i++) {
            var a = ticks[i].p, b = ticks[i].q;
            var dx = b.x - a.x, dy = b.y - a.y, n = Math.sqrt(dx * dx + dy * dy);
            if (n < 1e-6)
                continue;
            ctx.moveTo(a.x, a.y);
            ctx.lineTo(a.x + dx / n * len, a.y + dy / n * len);
            if (!labelled && i === Math.floor(ticks.length / 2)) {
                ticks.labelAt = { x: a.x + dx / n * 60 * s + 40 * s, y: a.y + dy / n * 60 * s };
                labelled = true;
            }
        }
        ctx.lineWidth = Math.max(2, 3 * s);
        ctx.stroke();
        if (ticks.labelAt)
            label(ctx, "nuit", ticks.labelAt.x, ticks.labelAt.y, 26, true, "center");
    }

    function paintCities(ctx, limit, px) {
        var placed = [];
        var airports = [r.dep, r.arr].concat(r.via);
        for (var a = 0; a < airports.length; a++) {
            var ap = screen(airports[a].lat, airports[a].lon);
            placed.push({ x: ap.x, y: ap.y + 16 * s, w: 150 * s });
        }
        var list = World.places;
        var count = 0;
        for (var i = 0; i < list.length && count < limit; i++) {
            var c = list[i];
            var lat = c[1] / 100, lon = c[2] / 100;
            if (Geo.distance(view.lat0, view.lon0, lat, lon) > view.radiusKm)
                continue;
            var p = screen(lat, lon);
            if (!inView(p, -40 * s))
                continue;
            var w = (c[0].length * 0.6 * px + 20) * s, h = px * 1.4 * s;
            var cx = p.x + w > width ? p.x - w / 2 : p.x + w / 2;
            var clash = false;
            for (var j = 0; j < placed.length; j++) {
                var o = placed[j];
                if (Math.abs(o.x - cx) < (o.w + w) / 2 + 10 * s && Math.abs(o.y - p.y) < h + 6 * s)
                    clash = true;
            }
            if (clash)
                continue;
            var left = p.x + w > width;
            placed.push({ x: left ? p.x - w / 2 : p.x + w / 2, y: p.y, w: w });
            ctx.beginPath();
            ctx.arc(p.x, p.y, 5 * s, 0, 2 * Math.PI);
            ctx.fillStyle = "black";
            ctx.fill();
            label(ctx, c[0], left ? p.x - 10 * s : p.x + 10 * s, p.y, px, false, left ? "right" : "left");
            count++;
        }
    }

    function paintAirport(ctx, a, main) {
        var p = screen(a.lat, a.lon);
        ctx.beginPath();
        if (main) {
            ctx.arc(p.x, p.y, 11 * s, 0, 2 * Math.PI);
            ctx.fillStyle = "white";
            ctx.fill();
            ctx.lineWidth = Math.max(2, 4 * s);
            ctx.strokeStyle = "black";
            ctx.stroke();
            ctx.beginPath();
            ctx.arc(p.x, p.y, 4 * s, 0, 2 * Math.PI);
            ctx.fillStyle = "black";
            ctx.fill();
        } else {
            ctx.rect(p.x - 7 * s, p.y - 7 * s, 14 * s, 14 * s);
            ctx.fillStyle = "black";
            ctx.fill();
        }
        label(ctx, a.iata || a.icao, p.x, p.y + 32 * s, main ? 30 : 24, true, "center");
    }

    function paintScale(ctx) {
        var targetPx = 220 * s;
        var kmPerPx = 1 / view.k;
        var raw = targetPx * kmPerPx;
        var nice = [50, 100, 200, 250, 500, 1000, 2000, 2500, 5000];
        var v = nice[0];
        for (var i = 0; i < nice.length; i++)
            if (nice[i] <= raw)
                v = nice[i];
        var len = v * view.k;
        var x = 24 * s, y = height - 30 * s;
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
        label(ctx, Geo.grouped(v) + " km", x + len / 2, y - 22 * s, 22, false, "center");
    }

    function paintNorth(ctx) {
        // Where north is on screen, from a point a little north of the centre.
        var c = screen(view.lat0, view.lon0);
        var n = screen(Math.min(89.9, view.lat0 + 1), view.lon0);
        var dx = n.x - c.x, dy = n.y - c.y, l = Math.sqrt(dx * dx + dy * dy);
        dx /= l;
        dy /= l;
        var x = width - 60 * s, y = 70 * s, a = 34 * s;
        ctx.fillStyle = "white";
        ctx.beginPath();
        ctx.arc(x, y, 50 * s, 0, 2 * Math.PI);
        ctx.fill();
        ctx.lineWidth = Math.max(1, 2 * s);
        ctx.strokeStyle = "black";
        ctx.stroke();
        ctx.beginPath();
        ctx.moveTo(x + dx * a, y + dy * a);
        ctx.lineTo(x - dy * 12 * s - dx * a * 0.6, y + dx * 12 * s - dy * a * 0.6);
        ctx.lineTo(x + dy * 12 * s - dx * a * 0.6, y - dx * 12 * s - dy * a * 0.6);
        ctx.closePath();
        ctx.fillStyle = "black";
        ctx.fill();
        label(ctx, "N", x - dx * 36 * s, y - dy * 36 * s, 22, true, "center");
    }

    Canvas {
        id: base
        anchors.fill: parent
        onPaint: {
            var ctx = getContext("2d");
            ctx.reset();
            ctx.fillStyle = "white";
            ctx.fillRect(0, 0, width, height);
            if (!map.view || !World.world)
                return;
            var v = map.view;
            var detailed = map.zoom === "region" && map.hasRegionData && World.region;
            var data = detailed ? World.region : World.world;
            map.paintGraticule(ctx);
            ctx.beginPath();
            map.traceAll(ctx, data.land, true);
            ctx.fillRule = Qt.OddEvenFill;
            ctx.fillStyle = "#d4d4d4";
            ctx.fill();
            ctx.lineWidth = Math.max(1, 2 * map.s);
            ctx.strokeStyle = "black";
            ctx.stroke();
            ctx.beginPath();
            map.traceAll(ctx, data.borders, false);
            if (detailed) {
                ctx.setLineDash([8 * map.s, 6 * map.s]);
                ctx.strokeStyle = "black";
                ctx.lineWidth = Math.max(1, 2 * map.s);
            } else {
                ctx.strokeStyle = "#5a5a5a";
                ctx.lineWidth = Math.max(1, 1.5 * map.s);
            }
            ctx.stroke();
            ctx.setLineDash([]);
            map.paintTerminator(ctx);
            // Planned route, dashed; the overlay draws the flown part solid.
            ctx.beginPath();
            map.traceRoute(ctx, 0, map.r.route.length);
            ctx.setLineDash([12 * map.s, 9 * map.s]);
            ctx.lineWidth = Math.max(2, 3 * map.s);
            ctx.strokeStyle = "black";
            ctx.stroke();
            ctx.setLineDash([]);
            map.paintCities(ctx, map.zoom === "region" ? 14 : 8, map.zoom === "region" ? 24 : 22);
            for (var i = 0; i < map.r.via.length; i++)
                map.paintAirport(ctx, map.r.via[i], false);
            map.paintAirport(ctx, map.r.dep, true);
            map.paintAirport(ctx, map.r.arr, true);
            map.paintScale(ctx);
            if (map.zoom === "region")
                map.paintNorth(ctx);
            ctx.lineWidth = Math.max(2, 3 * map.s);
            ctx.strokeStyle = "black";
            ctx.strokeRect(0, 0, width, height);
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
            var st = map.st, r = map.r;
            if (st.flown > 0) {
                // Uncertainty: the stretch of route the aircraft is likely on.
                ctx.beginPath();
                map.traceRoute(ctx, Math.max(0, st.flown - st.spread), Math.min(r.route.length, st.flown + st.spread));
                ctx.lineCap = "round";
                ctx.lineWidth = 18 * map.s;
                ctx.strokeStyle = "#a8a8a8";
                ctx.stroke();
                ctx.beginPath();
                map.traceRoute(ctx, 0, st.flown);
                ctx.lineWidth = Math.max(3, 6 * map.s);
                ctx.strokeStyle = "black";
                ctx.stroke();
                ctx.lineCap = "butt";
            }
            var p = map.screen(st.lat, st.lon);
            var ahead = Geo.along(r.route, Math.min(r.route.length, st.flown + 5));
            var q = map.screen(ahead.lat, ahead.lon);
            var angle = st.flown >= r.route.length ? 0 : Math.atan2(q.x - p.x, -(q.y - p.y));
            map.paintAircraft(ctx, p.x, p.y, angle);
        }
    }

    // Aircraft seen from above, nose along `angle` (radians, clockwise from
    // the top of the screen).
    function paintAircraft(ctx, x, y, angle) {
        var k = 2.2 * s;
        var shape = [[0, -16], [2, -13], [2, -4], [14, 3], [14, 6], [2, 2], [2, 10], [6, 14], [6, 16], [0, 14],
                     [-6, 16], [-6, 14], [-2, 10], [-2, 2], [-14, 6], [-14, 3], [-2, -4], [-2, -13]];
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
        ctx.restore();
    }

    onRChanged: {
        regionCentre = null;
        rebuild();
    }
    onZoomChanged: {
        regionCentre = null;
        rebuild();
    }
    onWidthChanged: rebuild()
    onHeightChanged: rebuild()
    onSunStampChanged: paintBase()
    onHasRegionDataChanged: if (zoom === "region") paintBase()
    onStChanged: {
        // Opened in the region zoom: the view waits for the first position.
        if (zoom === "region" && st && (!view || !regionCentre))
            rebuild();
        follow();
        paintOverlay();
    }
}
