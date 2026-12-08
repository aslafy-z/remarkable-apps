.pragma library

// Pinball table and physics in table units (1000 x 1600, y pointing down).
// The QML layer scales these units to the screen.

var W = 1000;
var H = 1600;
var R = 18;             // ball radius
var GRAV = 1500;        // units/s^2, the table tilt
var MAXV = 3200;        // speed cap, keeps a substep below the ball radius
var LANE_X = 880;       // inner wall of the plunger lane
var FLOOR_Y = 1560;     // plunger head, where a new ball rests
var START = { x: 920, y: 1560 - 18 };

var FL = { len: 155, r: 15, speed: 24, rest: 0.5236 };
var PIVOTS = [{ x: 290, y: 1400 }, { x: 630, y: 1400 }];

var ARC = { x: 500, y: 460, r: 460 };
var bumpers = [
    { x: 330, y: 430, r: 52 },
    { x: 590, y: 430, r: 52 },
    { x: 460, y: 620, r: 52 }
];
var lanes = [{ x: 300, y: 150 }, { x: 460, y: 150 }, { x: 620, y: 150 }];
var LANE_R = 34;

var segs = [];

function seg(ax, ay, bx, by, o) {
    o = o || {};
    return { ax: ax, ay: ay, bx: bx, by: by,
             e: o.e === undefined ? 0.4 : o.e, kick: o.kick || 0, kind: o.kind || "" };
}

function tri(a, b, c, kickEdge) {
    segs.push(seg(a[0], a[1], b[0], b[1], { e: 0.5, kick: kickEdge, kind: "sling" }));
    segs.push(seg(b[0], b[1], c[0], c[1]));
    segs.push(seg(c[0], c[1], a[0], a[1]));
}

(function build() {
    var n = 32, prev = null;
    for (var i = 0; i <= n; i++) {
        var a = Math.PI + Math.PI * i / n;
        var p = [ARC.x + ARC.r * Math.cos(a), ARC.y + ARC.r * Math.sin(a)];
        if (prev) segs.push(seg(prev[0], prev[1], p[0], p[1], { e: 0.3 }));
        prev = p;
    }
    segs.push(seg(40, 460, 40, 1180));                    // left wall
    segs.push(seg(960, 460, 960, FLOOR_Y));               // right wall
    segs.push(seg(LANE_X, 600, LANE_X, FLOOR_Y));         // plunger lane wall
    segs.push(seg(LANE_X, FLOOR_Y, 960, FLOOR_Y, { e: 0.05 }));
    segs.push(seg(40, 1180, 297.5, 1387));                // left inlane guide, ends on the flipper cap
    segs.push(seg(LANE_X, 1180, 622.5, 1387));            // right inlane guide
    segs.push(seg(380, 95, 380, 195));                    // top lane posts
    segs.push(seg(540, 95, 540, 195));
    tri([110, 980], [240, 1240], [110, 1160], 380);       // slingshots
    tri([810, 980], [680, 1240], [810, 1160], 380);
})();

function newBall(st) {
    st.ball = { x: START.x, y: START.y, vx: 0, vy: 0 };
    st.still = 0;
}

function newGame() {
    var st = {
        score: 0, balls: 3, mult: 1, over: false,
        lit: [false, false, false], inLane: [false, false, false],
        flips: [
            { px: PIVOTS[0].x, py: PIVOTS[0].y, restA: FL.rest, upA: -FL.rest, a: FL.rest, w: 0, up: false },
            { px: PIVOTS[1].x, py: PIVOTS[1].y, restA: Math.PI - FL.rest, upA: Math.PI + FL.rest,
              a: Math.PI - FL.rest, w: 0, up: false }
        ]
    };
    newBall(st);
    return st;
}

function tip(f) {
    return { x: f.px + FL.len * Math.cos(f.a), y: f.py + FL.len * Math.sin(f.a) };
}

function closest(ax, ay, bx, by, px, py) {
    var dx = bx - ax, dy = by - ay, l2 = dx * dx + dy * dy;
    var t = l2 > 0 ? ((px - ax) * dx + (py - ay) * dy) / l2 : 0;
    t = t < 0 ? 0 : (t > 1 ? 1 : t);
    return { x: ax + t * dx, y: ay + t * dy };
}

// Pushes the ball out of a disc of radius rad at (cx, cy) moving at (svx, svy)
// and reflects its relative velocity. Returns true on a real impact.
function resolve(b, cx, cy, rad, e, kick, svx, svy) {
    var dx = b.x - cx, dy = b.y - cy, d2 = dx * dx + dy * dy, m = R + rad;
    if (d2 >= m * m || d2 === 0)
        return false;
    var d = Math.sqrt(d2), nx = dx / d, ny = dy / d;
    b.x = cx + nx * m;
    b.y = cy + ny * m;
    var rvx = b.vx - svx, rvy = b.vy - svy, vn = rvx * nx + rvy * ny;
    if (vn < 0) {
        rvx -= (1 + e) * vn * nx;
        rvy -= (1 + e) * vn * ny;
    }
    var impact = vn < -60;
    if (kick && vn < -250) {
        rvx += nx * kick;
        rvy += ny * kick;
    }
    b.vx = rvx + svx;
    b.vy = rvy + svy;
    return impact;
}

function ballInLane(st) {
    return st.ball.x > LANE_X && st.ball.y > 1400;
}

// Launches the ball if it rests on the plunger; pull is 0..1.
function launch(st, pull) {
    var b = st.ball;
    if (st.over || !ballInLane(st) || Math.abs(b.vy) > 200)
        return false;
    b.vy = -(1700 + 1500 * pull);
    return true;
}

function addScore(st, pts) {
    st.score += pts * st.mult;
}

// Advances the game by dt seconds in n substeps. Returns the events that
// happened: "bumper0".."bumper2", "sling", "lane0".."lane2", "bonus", "drain".
function step(st, dt, n) {
    var ev = [];
    if (st.over)
        return ev;
    var h = dt / n, b = st.ball;
    for (var k = 0; k < n; k++) {
        for (var i = 0; i < 2; i++) {
            var f = st.flips[i];
            var d = (f.up ? f.upA : f.restA) - f.a, maxd = FL.speed * h;
            d = d > maxd ? maxd : (d < -maxd ? -maxd : d);
            f.a += d;
            f.w = d / h;
        }

        b.vy += GRAV * h;
        b.x += b.vx * h;
        b.y += b.vy * h;

        for (i = 0; i < segs.length; i++) {
            var s = segs[i], c = closest(s.ax, s.ay, s.bx, s.by, b.x, b.y);
            if (resolve(b, c.x, c.y, 0, s.e, s.kick, 0, 0) && s.kind === "sling") {
                ev.push("sling");
                addScore(st, 10);
            }
        }
        for (i = 0; i < bumpers.length; i++) {
            var bp = bumpers[i];
            if (resolve(b, bp.x, bp.y, bp.r, 0.6, 650, 0, 0)) {
                ev.push("bumper" + i);
                addScore(st, 100);
            }
        }
        for (i = 0; i < 2; i++) {
            f = st.flips[i];
            var t = tip(f);
            c = closest(f.px, f.py, t.x, t.y, b.x, b.y);
            resolve(b, c.x, c.y, FL.r, 0.25, 0, -f.w * (c.y - f.py), f.w * (c.x - f.px));
        }

        var v = Math.sqrt(b.vx * b.vx + b.vy * b.vy);
        if (v > MAXV) {
            b.vx *= MAXV / v;
            b.vy *= MAXV / v;
        }

        for (i = 0; i < lanes.length; i++) {
            var dx = b.x - lanes[i].x, dy = b.y - lanes[i].y;
            var inside = dx * dx + dy * dy < LANE_R * LANE_R;
            if (inside && !st.inLane[i] && !st.lit[i]) {
                st.lit[i] = true;
                ev.push("lane" + i);
                addScore(st, 50);
            }
            st.inLane[i] = inside;
        }
        if (st.lit[0] && st.lit[1] && st.lit[2]) {
            st.lit = [false, false, false];
            addScore(st, 1000);
            st.mult = Math.min(st.mult + 1, 5);
            ev.push("bonus");
        }
    }

    // A ball at rest outside the flippers and the lane gets a small kick.
    var speed = Math.sqrt(b.vx * b.vx + b.vy * b.vy);
    if (speed < 25 && b.y < 1300 && !ballInLane(st)) {
        st.still += dt;
        if (st.still > 1.5) {
            b.vx = (b.x < 460 ? 1 : -1) * 300;
            b.vy = -300;
            st.still = 0;
        }
    } else {
        st.still = 0;
    }

    if (b.y > H + 60) {
        ev.push("drain");
        st.balls--;
        st.mult = 1;
        if (st.balls <= 0)
            st.over = true;
        else
            newBall(st);
    }
    return ev;
}
