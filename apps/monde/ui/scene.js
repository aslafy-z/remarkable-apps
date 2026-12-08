.pragma library

// Pure helpers of the Monde frontend: hit testing, gesture classification,
// map layout and number formatting. Scene coordinates are 0..1000.

var SCENE = 1000;

// Thresholds in screen pixels at full scale (1404 px wide).
var TAP_SLOP = 40;
var SWIPE_MIN = 250;
var LONG_PRESS_MS = 600;
var TAP_MAX_MS = 600;
// Object boxes are inflated by this many scene units for taps.
var OBJECT_PAD = 20;
// "Point where you go": a finger moving up walks north. Set to -1 to make
// the swipe drag the world instead.
var SWIPE_SIGN = 1;

function area(b) {
    return Math.max(1, b[2]) * Math.max(1, b[3]);
}

function inBox(b, x, y, pad) {
    return x >= b[0] - pad && x <= b[0] + b[2] + pad && y >= b[1] - pad && y <= b[1] + b[3] + pad;
}

function isObject(g) {
    return g.id.indexOf("o-") === 0;
}

// Returns the group under (x, y) in scene units, or null. Objects win over
// scenery; among candidates of the same kind the smallest box wins. With
// objectsOnly, scenery is never returned.
function hitTest(groups, x, y, objectsOnly) {
    var best = null;
    var bestObj = false;
    for (var i = 0; i < groups.length; i++) {
        var g = groups[i];
        var obj = isObject(g);
        if (objectsOnly && !obj)
            continue;
        if (!inBox(g.box, x, y, obj ? OBJECT_PAD : 0))
            continue;
        if (best === null || (obj && !bestObj) || (obj === bestObj && area(g.box) < area(best.box))) {
            best = g;
            bestObj = obj;
        }
    }
    return best;
}

// Classifies a finished one-finger gesture. dx, dy in screen pixels at
// full scale, ms the touch duration. Returns "tap", "n", "e", "s", "o" or
// "" (nothing).
function classify(dx, dy, ms) {
    var dist = Math.sqrt(dx * dx + dy * dy);
    if (dist <= TAP_SLOP)
        return ms <= TAP_MAX_MS ? "tap" : "";
    if (dist < SWIPE_MIN)
        return "";
    var ax = Math.abs(dx), ay = Math.abs(dy);
    if (ax >= 2 * ay)
        return (dx * SWIPE_SIGN > 0) ? "e" : "o";
    if (ay >= 2 * ax)
        return (dy * SWIPE_SIGN < 0) ? "n" : "s";
    return "";
}

var DIR_NAMES = { n: "nord", e: "est", s: "sud", o: "ouest" };
var DIR_LABELS = { n: "Nord", e: "Est", s: "Sud", o: "Ouest" };

function exitOf(place, dir) {
    if (!place || !place.sorties)
        return null;
    for (var i = 0; i < place.sorties.length; i++)
        if (place.sorties[i].dir === dir)
            return place.sorties[i];
    return null;
}

// Text of an exit label: the neighbour's name, "inconnu" or
// "pas de passage".
function exitText(place, dir) {
    var e = exitOf(place, dir);
    if (e === null)
        return "pas de passage";
    return e.visite ? e.voisin : "inconnu";
}

// "Vers le nord : ..." line for a long press on an exit label.
function rumourLine(place, dir) {
    var e = exitOf(place, dir);
    if (e === null)
        return "Pas de passage vers " + article(dir) + ".";
    if (e.visite)
        return "Vers " + article(dir) + " : " + e.voisin + ".";
    return "Vers " + article(dir) + " : " + e.rumeur;
}

function article(dir) {
    return dir === "e" || dir === "o" ? "l'" + DIR_NAMES[dir] : "le " + DIR_NAMES[dir];
}

// Map layout: cell size and the grid origin so the current place is in
// view. cells: [{x, y, ...}], here: id of the current cell. w, h: view size
// in px at full scale. Returns {cell, ox, oy} where a cell at (x, y) sits
// at (ox + x * cell, oy + y * cell).
function mapLayout(cells, here, w, h) {
    if (cells.length === 0)
        return { cell: 240, ox: w / 2 - 120, oy: h / 2 - 120 };
    var minX = 1e9, minY = 1e9, maxX = -1e9, maxY = -1e9, hx = 0, hy = 0;
    for (var i = 0; i < cells.length; i++) {
        var c = cells[i];
        minX = Math.min(minX, c.x); maxX = Math.max(maxX, c.x);
        minY = Math.min(minY, c.y); maxY = Math.max(maxY, c.y);
        if (c.id === here) { hx = c.x; hy = c.y; }
    }
    var spanX = maxX - minX + 1, spanY = maxY - minY + 1;
    // As large as the view allows with half a cell of margin on each
    // side, between 80 and 240 px.
    var cell = Math.max(80, Math.min(240, Math.floor(Math.min(w / (spanX + 1), h / (spanY + 1)))));
    var ox, oy;
    if (spanX * cell <= w)
        ox = (w - spanX * cell) / 2 - minX * cell;
    else
        ox = w / 2 - (hx + 0.5) * cell;
    if (spanY * cell <= h)
        oy = (h - spanY * cell) / 2 - minY * cell;
    else
        oy = h / 2 - (hy + 0.5) * cell;
    return { cell: cell, ox: ox, oy: oy };
}

// Cell under a point of the map view, or null.
function mapHit(cells, layout, px, py) {
    for (var i = 0; i < cells.length; i++) {
        var c = cells[i];
        var x = layout.ox + c.x * layout.cell, y = layout.oy + c.y * layout.cell;
        if (px >= x && px < x + layout.cell && py >= y && py < y + layout.cell)
            return c;
    }
    return null;
}

// 41200 -> "41 200" (narrow no-break space is missing from some fonts,
// a plain space is used).
function thousands(n) {
    var s = String(Math.round(n));
    var out = "";
    while (s.length > 3) {
        out = " " + s.slice(s.length - 3) + out;
        s = s.slice(0, s.length - 3);
    }
    return s + out;
}

function seconds(ms) {
    if (ms < 10000)
        return (Math.round(ms / 100) / 10).toString().replace(".", ",") + " s";
    return Math.round(ms / 1000) + " s";
}

// Cost in millionths of a dollar, as "0,14 ct".
function cents(micro) {
    var c = micro / 10000;
    return (c < 1 ? c.toFixed(2) : c.toFixed(1)).replace(".", ",") + " ct";
}

// Bounding box of a list of prims, in scene units: [x, y, w, h].
function primsBox(prims) {
    var minX = 1e9, minY = 1e9, maxX = -1e9, maxY = -1e9, pad = 0;
    for (var i = 0; i < prims.length; i++) {
        var p = prims[i].p;
        pad = Math.max(pad, prims[i].w || 0);
        for (var k = 0; k + 1 < p.length; k += 2) {
            minX = Math.min(minX, p[k]); maxX = Math.max(maxX, p[k]);
            minY = Math.min(minY, p[k + 1]); maxY = Math.max(maxY, p[k + 1]);
        }
    }
    if (minX > maxX)
        return [0, 0, 0, 0];
    pad = Math.ceil(pad / 2) + 2;
    return [minX - pad, minY - pad, maxX - minX + 2 * pad, maxY - minY + 2 * pad];
}

// Draws prims on a 2D context already scaled to scene units, offset by
// (-ox, -oy).
function drawPrims(ctx, prims, ox, oy, minWidth) {
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    for (var i = 0; i < prims.length; i++) {
        var pr = prims[i];
        var p = pr.p;
        if (p.length < 2)
            continue;
        ctx.beginPath();
        ctx.moveTo(p[0] - ox, p[1] - oy);
        for (var k = 2; k + 1 < p.length; k += 2)
            ctx.lineTo(p[k] - ox, p[k + 1] - oy);
        if (pr.z)
            ctx.closePath();
        if (pr.f !== undefined && pr.f >= 0) {
            ctx.fillStyle = grayCss(pr.f);
            ctx.fill();
        }
        if (pr.w > 0) {
            ctx.lineWidth = Math.max(minWidth, pr.w);
            ctx.strokeStyle = grayCss(pr.s || 0);
            ctx.stroke();
        }
    }
}

function grayCss(v) {
    return "rgb(" + v + "," + v + "," + v + ")";
}
