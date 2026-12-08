// Boucle (slitherlink) generator and solver.
//
// A number in a cell says how many of its four sides the loop uses. The
// loop runs along the grid lines, never branches or crosses itself, and is
// a single closed loop.
//
// Edges are numbered horizontals first: the edge above row r (0..h), column
// c is r * w + c; then verticals: the edge left of column c (0..w), row r
// is (h + 1) * w + r * (w + 1) + c. An edge is UNKNOWN, LINE or CROSS.
//
// The solver applies three tiers of rules:
//   1 a cell's number, a corner's degree (0 or 2 lines), and no loop
//     closed before the end
//   2 each cell checked with its four corners: a side forced in every
//     arrangement that fits the number and the corners
//   3 trial: a side whose state leads to a contradiction under 1 and 2
// A puzzle is accepted only when the solver finishes it, which proves the
// solution unique.

import * as Rng from "./rng.mjs";

export const LEVELS = [
    { key: "facile", name: "Facile", w: 6, h: 6, tier: 1, trials: 0 },
    { key: "moyen", name: "Moyen", w: 7, h: 7, tier: 2, trials: 0 },
    { key: "difficile", name: "Difficile", w: 8, h: 8, tier: 3, trials: 1 },
    { key: "expert", name: "Expert", w: 10, h: 10, tier: 3, trials: 3 }
];

export const UNKNOWN = 0;
export const LINE = 1;
export const CROSS = 2;

// Edge numbering and adjacency of a w x h grid, cached per size.
const shapes = new Map();
export function shape(w, h) {
    const key = w + "x" + h;
    if (shapes.has(key))
        return shapes.get(key);
    const H = (h + 1) * w;
    const hEdge = (r, c) => r * w + c;
    const vEdge = (r, c) => H + r * (w + 1) + c;
    const edges = H + h * (w + 1);
    const cellEdges = [];
    for (let r = 0; r < h; r++)
        for (let c = 0; c < w; c++)
            cellEdges.push([hEdge(r, c), hEdge(r + 1, c), vEdge(r, c), vEdge(r, c + 1)]);
    const vertexEdges = [];
    for (let r = 0; r <= h; r++)
        for (let c = 0; c <= w; c++) {
            const list = [];
            if (r > 0)
                list.push(vEdge(r - 1, c));
            if (r < h)
                list.push(vEdge(r, c));
            if (c > 0)
                list.push(hEdge(r, c - 1));
            if (c < w)
                list.push(hEdge(r, c));
            vertexEdges.push(list);
        }
    // Ends of each edge (vertex indexes) and cells beside it.
    const ends = [], sides = [];
    for (let e = 0; e < edges; e++) {
        if (e < H) {
            const r = Math.floor(e / w), c = e % w;
            ends.push([r * (w + 1) + c, r * (w + 1) + c + 1]);
            sides.push([r > 0 ? (r - 1) * w + c : -1, r < h ? r * w + c : -1]);
        } else {
            const k = e - H, r = Math.floor(k / (w + 1)), c = k % (w + 1);
            ends.push([r * (w + 1) + c, (r + 1) * (w + 1) + c]);
            sides.push([c > 0 ? r * w + c - 1 : -1, c < w ? r * w + c : -1]);
        }
    }
    // Corner vertexes of each cell, top-left, top-right, bottom-left,
    // bottom-right.
    const cellCorners = [];
    for (let r = 0; r < h; r++)
        for (let c = 0; c < w; c++)
            cellCorners.push([r * (w + 1) + c, r * (w + 1) + c + 1, (r + 1) * (w + 1) + c, (r + 1) * (w + 1) + c + 1]);
    // For each cell corner, the sides of that corner outside the cell.
    const cornerOutside = cellCorners.map((corners, i) => corners.map(v => vertexEdges[v].filter(e => cellEdges[i].indexOf(e) < 0)));
    const s = { w, h, H, edges, cellEdges, vertexEdges, ends, sides, cellCorners, cornerOutside, hEdge, vEdge };
    shapes.set(key, s);
    return s;
}

// A random region whose outline is one simple loop: grown cell by cell
// from a seed, keeping the outside connected to the border (no holes) and
// never letting two cells touch by a corner only (a corner with four lines).
function region(w, h, rnd, target) {
    const inside = new Uint8Array(w * h);
    const at = (r, c) => r >= 0 && c >= 0 && r < h && c < w && inside[r * w + c] === 1;
    const checker = (r, c) => {
        // Any 2 x 2 window holding (r, c) in a checkerboard pattern.
        for (const dr of [-1, 0])
            for (const dc of [-1, 0]) {
                const a = at(r + dr, c + dc), b = at(r + dr, c + dc + 1);
                const d = at(r + dr + 1, c + dc), e = at(r + dr + 1, c + dc + 1);
                if (a === e && b === d && a !== b)
                    return true;
            }
        return false;
    };
    const outsideConnected = () => {
        // Flood from every border cell that is outside.
        const seen = new Uint8Array(w * h);
        const stack = [];
        for (let r = 0; r < h; r++)
            for (let c = 0; c < w; c++)
                if ((r === 0 || c === 0 || r === h - 1 || c === w - 1) && !inside[r * w + c]) {
                    seen[r * w + c] = 1;
                    stack.push(r * w + c);
                }
        while (stack.length) {
            const i = stack.pop(), r = Math.floor(i / w), c = i % w;
            for (const d of [[0, 1], [1, 0], [0, -1], [-1, 0]]) {
                const rr = r + d[0], cc = c + d[1];
                if (rr < 0 || cc < 0 || rr >= h || cc >= w)
                    continue;
                const j = rr * w + cc;
                if (!inside[j] && !seen[j]) {
                    seen[j] = 1;
                    stack.push(j);
                }
            }
        }
        for (let i = 0; i < w * h; i++)
            if (!inside[i] && !seen[i])
                return false;
        return true;
    };
    inside[Rng.int(rnd, h) * w + Rng.int(rnd, w)] = 1;
    let size = 1;
    for (let tries = 0; tries < w * h * 30 && size < target; tries++) {
        const r = Rng.int(rnd, h), c = Rng.int(rnd, w);
        if (inside[r * w + c] || !(at(r - 1, c) || at(r + 1, c) || at(r, c - 1) || at(r, c + 1)))
            continue;
        inside[r * w + c] = 1;
        if (checker(r, c) || !outsideConnected()) {
            inside[r * w + c] = 0;
            continue;
        }
        size++;
    }
    return inside;
}

// Loop edges of a region: the sides between inside and outside.
function outline(s, inside) {
    const line = new Uint8Array(s.edges);
    for (let e = 0; e < s.edges; e++) {
        const a = s.sides[e][0], b = s.sides[e][1];
        const ia = a >= 0 && inside[a] === 1, ib = b >= 0 && inside[b] === 1;
        if (ia !== ib)
            line[e] = 1;
    }
    return line;
}

// Sides of a cell (top, bottom, left, right) that meet at each of its
// corners (top-left, top-right, bottom-left, bottom-right).
const OWN = [[0, 2], [0, 3], [1, 2], [1, 3]];

function Solver(s, clues) {
    this.s = s;
    this.clues = clues;
    this.edge = new Uint8Array(s.edges);
    this.broken = false;
}

Solver.prototype.clone = function () {
    const t = Object.create(Solver.prototype);
    t.s = this.s;
    t.clues = this.clues;
    t.edge = this.edge.slice();
    t.broken = this.broken;
    return t;
};

Solver.prototype.set = function (e, v) {
    if (this.edge[e] === v)
        return false;
    if (this.edge[e] !== UNKNOWN) {
        this.broken = true;
        return false;
    }
    this.edge[e] = v;
    return true;
};

// Tier 1 rules, to a fixed point.
Solver.prototype.basic = function () {
    const s = this.s;
    let changed = true, any = false;
    while (changed && !this.broken) {
        changed = false;
        for (let i = 0; i < s.cellEdges.length; i++) {
            const n = this.clues[i];
            if (n < 0)
                continue;
            let lines = 0, open = 0;
            for (const e of s.cellEdges[i]) {
                if (this.edge[e] === LINE)
                    lines++;
                else if (this.edge[e] === UNKNOWN)
                    open++;
            }
            if (lines > n || lines + open < n) {
                this.broken = true;
                return any;
            }
            if (open && (lines === n || lines + open === n))
                for (const e of s.cellEdges[i])
                    if (this.edge[e] === UNKNOWN && this.set(e, lines === n ? CROSS : LINE))
                        changed = true;
        }
        for (let v = 0; v < s.vertexEdges.length; v++) {
            let lines = 0, open = 0;
            for (const e of s.vertexEdges[v]) {
                if (this.edge[e] === LINE)
                    lines++;
                else if (this.edge[e] === UNKNOWN)
                    open++;
            }
            if (lines > 2 || (lines === 1 && open === 0)) {
                this.broken = true;
                return any;
            }
            if (!open)
                continue;
            let to = -1;
            if (lines === 2 || (lines === 0 && open === 1))
                to = CROSS;
            else if (lines === 1 && open === 1)
                to = LINE;
            if (to >= 0)
                for (const e of s.vertexEdges[v])
                    if (this.edge[e] === UNKNOWN && this.set(e, to))
                        changed = true;
        }
        if (!changed && this.noEarlyLoop())
            changed = true;
        if (changed)
            any = true;
    }
    return any;
};

// Path ends: an open side whose two ends belong to one path would close a
// loop; it is only allowed when that loop is the whole answer.
Solver.prototype.noEarlyLoop = function () {
    const s = this.s;
    const parent = new Int32Array(s.vertexEdges.length);
    for (let i = 0; i < parent.length; i++)
        parent[i] = i;
    const find = i => {
        while (parent[i] !== i) {
            parent[i] = parent[parent[i]];
            i = parent[i];
        }
        return i;
    };
    let lines = 0;
    for (let e = 0; e < s.edges; e++)
        if (this.edge[e] === LINE) {
            lines++;
            parent[find(s.ends[e][0])] = find(s.ends[e][1]);
        }
    if (!lines)
        return false;
    let progress = false;
    for (let e = 0; e < s.edges; e++) {
        if (this.edge[e] !== UNKNOWN || find(s.ends[e][0]) !== find(s.ends[e][1]))
            continue;
        // Closing here is fine only if it ends the puzzle: every line in
        // this path and every number met once this side is drawn.
        this.edge[e] = LINE;
        const ends = this.complete(true);
        this.edge[e] = UNKNOWN;
        if (!ends)
            progress = this.set(e, CROSS) || progress;
    }
    return progress;
};

// True when the lines form one loop that meets every number. With loose,
// unknown sides count as crosses.
Solver.prototype.complete = function (loose) {
    const s = this.s;
    for (let e = 0; e < s.edges; e++)
        if (this.edge[e] === UNKNOWN && !loose)
            return false;
    for (let i = 0; i < s.cellEdges.length; i++) {
        if (this.clues[i] < 0)
            continue;
        let n = 0;
        for (const e of s.cellEdges[i])
            if (this.edge[e] === LINE)
                n++;
        if (n !== this.clues[i])
            return false;
    }
    return isLoop(s, this.edge);
};

// Tier 2: each numbered cell with its corners, one pass.
Solver.prototype.cellCorners = function () {
    const s = this.s;
    let progress = false;
    for (let i = 0; i < s.cellEdges.length && !this.broken; i++) {
        const n = this.clues[i];
        const ce = s.cellEdges[i];
        if (ce.every(e => this.edge[e] !== UNKNOWN))
            continue;
        // Each corner meets two of the cell's sides (OWN) and the sides
        // outside the cell, whose lines and open sides are counted here.
        const outLines = [0, 0, 0, 0], outOpen = [0, 0, 0, 0];
        for (let k = 0; k < 4; k++)
            for (const e of s.cornerOutside[i][k]) {
                if (this.edge[e] === LINE)
                    outLines[k]++;
                else if (this.edge[e] === UNKNOWN)
                    outOpen[k]++;
            }
        let canLine = 0, canCross = 0, fits = 0;
        for (let m = 0; m < 16; m++) {
            let count = 0, ok = true;
            for (let k = 0; k < 4 && ok; k++) {
                const on = (m >> k) & 1;
                const st = this.edge[ce[k]];
                if ((st === LINE && !on) || (st === CROSS && on))
                    ok = false;
                count += on;
            }
            if (!ok || (n >= 0 && count !== n))
                continue;
            for (let k = 0; k < 4 && ok; k++) {
                const inner = ((m >> OWN[k][0]) & 1) + ((m >> OWN[k][1]) & 1);
                const lo = inner + outLines[k], hi = lo + outOpen[k];
                // Degree 0 or 2 must stay reachable.
                if (!(lo === 0 || (lo <= 2 && hi >= 2)))
                    ok = false;
            }
            if (!ok)
                continue;
            fits++;
            canLine |= m;
            canCross |= ~m & 15;
        }
        if (!fits) {
            this.broken = true;
            return progress;
        }
        for (let k = 0; k < 4; k++) {
            if (this.edge[ce[k]] !== UNKNOWN)
                continue;
            if (!((canCross >> k) & 1))
                progress = this.set(ce[k], LINE) || progress;
            else if (!((canLine >> k) & 1))
                progress = this.set(ce[k], CROSS) || progress;
        }
    }
    return progress;
};

Solver.prototype.decided = function () {
    for (let e = 0; e < this.edge.length; e++)
        if (this.edge[e] === UNKNOWN)
            return false;
    return true;
};

Solver.prototype.settle = function () {
    this.basic();
    while (!this.broken && this.cellCorners())
        this.basic();
    if (!this.broken && this.decided() && !this.complete(false))
        this.broken = true;
};

// Tier 3, one pass over the open sides next to a line or a number: a state
// that breaks the rules is impossible, so the side takes the other one.
// Returns the number of sides settled that way.
Solver.prototype.trial = function () {
    const s = this.s;
    let found = 0;
    for (let e = 0; e < this.edge.length && !this.broken; e++) {
        if (this.edge[e] !== UNKNOWN || !this.near(e))
            continue;
        for (const v of [LINE, CROSS]) {
            const t = this.clone();
            t.edge[e] = v;
            t.settle();
            if (t.broken) {
                this.set(e, v === LINE ? CROSS : LINE);
                this.settle();
                found++;
                break;
            }
        }
    }
    return found;
};

// True when side e touches a line at one of its ends or borders a number.
Solver.prototype.near = function (e) {
    const s = this.s;
    for (const v of s.ends[e])
        for (const x of s.vertexEdges[v])
            if (this.edge[x] === LINE)
                return true;
    for (const c of s.sides[e])
        if (c >= 0 && this.clues[c] >= 0)
            return true;
    return false;
};

// True when the LINE edges form exactly one closed loop.
export function isLoop(s, edge) {
    const deg = new Uint8Array(s.vertexEdges.length);
    let start = -1, total = 0;
    for (let e = 0; e < s.edges; e++)
        if (edge[e] === LINE) {
            deg[s.ends[e][0]]++;
            deg[s.ends[e][1]]++;
            start = e;
            total++;
        }
    if (!total)
        return false;
    for (let v = 0; v < deg.length; v++)
        if (deg[v] !== 0 && deg[v] !== 2)
            return false;
    // Walk the loop from one edge and count.
    let prev = start, at = s.ends[start][1], walked = 1;
    while (at !== s.ends[start][0]) {
        let next = -1;
        for (const e of s.vertexEdges[at])
            if (e !== prev && edge[e] === LINE) {
                next = e;
                break;
            }
        if (next < 0)
            return false;
        at = s.ends[next][0] === at ? s.ends[next][1] : s.ends[next][0];
        prev = next;
        walked++;
    }
    return walked === total;
}

// Solves { w, h, clues } (clues: -1 for none) with rules up to maxTier.
export function solve(puzzle, maxTier) {
    const limit = maxTier || 3;
    const s = shape(puzzle.w, puzzle.h);
    const t = new Solver(s, puzzle.clues);
    let tier = 1, trials = 0;
    for (;;) {
        t.basic();
        if (t.broken || t.decided())
            break;
        if (limit >= 2 && t.cellCorners()) {
            tier = Math.max(tier, 2);
            continue;
        }
        if (limit >= 3) {
            const found = t.trial();
            if (found) {
                tier = 3;
                trials += found;
                continue;
            }
        }
        break;
    }
    const solved = !t.broken && t.decided() && t.complete(false);
    return { solved: solved, tier: solved ? tier : 0, trials: trials, edges: Array.from(t.edge) };
}

// Brute-force count of solutions up to limit, for the tests.
export function countSolutions(puzzle, limit) {
    const s = shape(puzzle.w, puzzle.h);
    let count = 0;
    function rec(t) {
        t.settle();
        if (t.broken)
            return false;
        let e = -1;
        for (let x = 0; x < t.edge.length; x++)
            if (t.edge[x] === UNKNOWN) {
                e = x;
                break;
            }
        if (e < 0) {
            count++;
            return count >= limit;
        }
        for (const v of [LINE, CROSS]) {
            const c = t.clone();
            c.edge[e] = v;
            if (rec(c))
                return true;
        }
        return false;
    }
    rec(new Solver(s, puzzle.clues));
    return count;
}

// A puzzle of the given level: { w, h, clues, solution } where clues has
// one character per cell ("0"-"3", or "." for none) and solution one per
// edge ("1" on the loop).
export function generate(level, rnd) {
    const cfg = LEVELS[level];
    const s = shape(cfg.w, cfg.h);
    for (let attempt = 1; ; attempt++) {
        const cells = cfg.w * cfg.h;
        const inside = region(cfg.w, cfg.h, rnd, Math.floor(cells * (0.4 + 0.2 * rnd())));
        const line = outline(s, inside);
        const full = [];
        for (let i = 0; i < cells; i++) {
            let n = 0;
            for (const e of s.cellEdges[i])
                n += line[e];
            full.push(n);
        }
        // Clues are removed while the puzzle stays solvable: first with the
        // cheap rules only, then the remaining ones with every rule allowed
        // at this level, which is where trials cost time.
        const clues = full.slice();
        const order = Rng.shuffle(rnd, Array.from({ length: cells }, (_, i) => i));
        for (let tier = Math.min(2, cfg.tier); tier <= cfg.tier; tier++)
            for (const i of order) {
                if (clues[i] < 0)
                    continue;
                clues[i] = -1;
                if (!solve({ w: cfg.w, h: cfg.h, clues: clues }, tier).solved)
                    clues[i] = full[i];
            }
        const res = solve({ w: cfg.w, h: cfg.h, clues: clues }, cfg.tier);
        if (res.solved && res.tier === cfg.tier && res.trials >= cfg.trials)
            return {
                w: cfg.w,
                h: cfg.h,
                clues: clues.map(n => n < 0 ? "." : String(n)).join(""),
                solution: Array.from(line).join(""),
                attempts: attempt
            };
    }
}
