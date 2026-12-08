// Hashi (bridges) generator and solver.
//
// Islands carry the number of bridges that end on them. Bridges run
// straight between two islands that see each other, at most two per pair,
// never cross, and connect all islands into one group.
//
// The solver keeps, for each possible bridge, the set of counts still
// allowed (bits for 0, 1, 2) and narrows them with three tiers of rules:
//   1 capacity  an island's number against what its neighbours can take,
//               and no crossing
//   2 isolation a count that would close a group of islands off from the
//               rest is impossible
//   3 trial     a count that leads to a contradiction under rules 1 and 2
//               is impossible
// A puzzle is accepted only when the solver finishes it, which proves the
// solution unique.

import * as Rng from "./rng.mjs";

export const LEVELS = [
    { key: "facile", name: "Facile", size: 7, islands: 12, tier: 1, trials: 0 },
    { key: "moyen", name: "Moyen", size: 9, islands: 18, tier: 2, trials: 0 },
    { key: "difficile", name: "Difficile", size: 11, islands: 26, tier: 3, trials: 1 },
    { key: "expert", name: "Expert", size: 13, islands: 36, tier: 3, trials: 3 }
];

const BIT = [1, 2, 4];
const MIN = [9, 0, 1, 0, 2, 0, 1, 0];
const MAX = [-1, 0, 1, 1, 2, 2, 2, 2];
// Mask of the counts in [lo, hi].
function range(lo, hi) {
    let m = 0;
    for (let v = Math.max(0, lo); v <= Math.min(2, hi); v++)
        m |= BIT[v];
    return m;
}

// Possible bridges of a puzzle { size, islands: [{ r, c, n }] }: each
// island with the first island to its right and below. cells are the grid
// cells the bridge passes over.
export function edges(puzzle) {
    const size = puzzle.size;
    const at = new Int32Array(size * size).fill(-1);
    puzzle.islands.forEach((isl, i) => at[isl.r * size + isl.c] = i);
    const list = [];
    puzzle.islands.forEach((isl, a) => {
        for (const dir of [[0, 1], [1, 0]]) {
            const cells = [];
            let r = isl.r + dir[0], c = isl.c + dir[1];
            while (r < size && c < size && at[r * size + c] < 0) {
                cells.push(r * size + c);
                r += dir[0];
                c += dir[1];
            }
            if (r < size && c < size && cells.length > 0)
                list.push({ a: a, b: at[r * size + c], horizontal: dir[1] === 1, cells: cells });
        }
    });
    const owner = new Map();
    list.forEach((e, k) => e.cells.forEach(cell => {
        if (!owner.has(cell))
            owner.set(cell, []);
        owner.get(cell).push(k);
    }));
    list.forEach(e => e.crosses = []);
    owner.forEach(ks => {
        for (const x of ks)
            for (const y of ks)
                if (x !== y && list[x].horizontal !== list[y].horizontal && list[x].crosses.indexOf(y) < 0)
                    list[x].crosses.push(y);
    });
    return list;
}

function Solver(puzzle) {
    this.need = puzzle.islands.map(i => i.n);
    this.edges = edges(puzzle);
    this.incident = puzzle.islands.map(() => []);
    this.dom = new Int8Array(this.edges.length);
    this.edges.forEach((e, k) => {
        this.incident[e.a].push(k);
        this.incident[e.b].push(k);
        this.dom[k] = range(0, Math.min(2, this.need[e.a], this.need[e.b]));
    });
    this.broken = false;
}

Solver.prototype.clone = function () {
    const s = Object.create(Solver.prototype);
    s.need = this.need;
    s.edges = this.edges;
    s.incident = this.incident;
    s.dom = this.dom.slice();
    s.broken = this.broken;
    return s;
};

Solver.prototype.restrict = function (k, mask) {
    const m = this.dom[k] & mask;
    if (m === this.dom[k])
        return false;
    this.dom[k] = m;
    if (!m)
        this.broken = true;
    return true;
};

// Tier 1, to a fixed point.
Solver.prototype.capacity = function () {
    let any = false, changed = true;
    while (changed && !this.broken) {
        changed = false;
        for (let i = 0; i < this.need.length; i++) {
            const inc = this.incident[i];
            let lo = 0, hi = 0;
            for (const k of inc) {
                lo += MIN[this.dom[k]];
                hi += MAX[this.dom[k]];
            }
            const need = this.need[i];
            if (lo > need || hi < need) {
                this.broken = true;
                return any;
            }
            for (const k of inc) {
                const d = this.dom[k];
                const m = range(need - (hi - MAX[d]), need - (lo - MIN[d]));
                if (this.restrict(k, m))
                    changed = true;
            }
        }
        for (let k = 0; k < this.edges.length; k++)
            if (MIN[this.dom[k]] > 0)
                for (const x of this.edges[k].crosses)
                    if (this.restrict(x, 1))
                        changed = true;
        if (changed)
            any = true;
    }
    return any;
};

// Islands linked by bridges known to exist, as a component id per island.
Solver.prototype.groups = function (extra, value) {
    const n = this.need.length;
    const parent = new Int32Array(n);
    for (let i = 0; i < n; i++)
        parent[i] = i;
    const find = i => {
        while (parent[i] !== i) {
            parent[i] = parent[parent[i]];
            i = parent[i];
        }
        return i;
    };
    for (let k = 0; k < this.edges.length; k++) {
        const v = k === extra ? value : MIN[this.dom[k]];
        if (v > 0)
            parent[find(this.edges[k].a)] = find(this.edges[k].b);
    }
    const id = new Int32Array(n);
    for (let i = 0; i < n; i++)
        id[i] = find(i);
    return id;
};

// Tier 2, one pass: a count is impossible when it would close a group of
// islands that does not hold them all, every island of the group then
// having all its bridges. Groups are those of the bridges known to exist;
// a group's deficit is the number of bridge ends it still lacks. Run after
// capacity(), so that no count exceeds an island's number.
Solver.prototype.isolation = function () {
    const n = this.need.length;
    const id = this.groups(-1, 0);
    const deficit = new Int32Array(n);
    const members = new Int32Array(n);
    for (let i = 0; i < n; i++) {
        let have = 0;
        for (const x of this.incident[i])
            have += MIN[this.dom[x]];
        deficit[id[i]] += this.need[i] - have;
        members[id[i]]++;
    }
    let any = false;
    for (let k = 0; k < this.edges.length && !this.broken; k++) {
        const d = this.dom[k];
        if (MIN[d] === MAX[d])
            continue;
        const ga = id[this.edges[k].a], gb = id[this.edges[k].b];
        const total = deficit[ga] + (ga !== gb ? deficit[gb] : 0);
        const size = members[ga] + (ga !== gb ? members[gb] : 0);
        if (size >= n)
            continue;
        for (let v = 1; v <= 2; v++)
            if ((d & BIT[v]) && total - 2 * (v - MIN[d]) === 0 && this.restrict(k, ~BIT[v] & 7))
                any = true;
    }
    return any;
};

Solver.prototype.decided = function () {
    for (let k = 0; k < this.dom.length; k++)
        if (MIN[this.dom[k]] !== MAX[this.dom[k]])
            return false;
    return true;
};

Solver.prototype.connected = function () {
    const id = this.groups(-1, 0);
    for (let i = 1; i < id.length; i++)
        if (id[i] !== id[0])
            return false;
    return true;
};

// Rules 1 and 2 until nothing moves; also flags a finished but
// disconnected network as broken.
Solver.prototype.settle = function () {
    this.capacity();
    while (!this.broken && this.isolation())
        this.capacity();
    if (!this.broken && this.decided() && !this.connected())
        this.broken = true;
};

// Tier 3: one count removed by contradiction.
Solver.prototype.trial = function () {
    for (let k = 0; k < this.edges.length; k++) {
        const d = this.dom[k];
        if (MIN[d] === MAX[d])
            continue;
        for (let v = 0; v <= 2; v++) {
            if (!(d & BIT[v]))
                continue;
            const t = this.clone();
            t.dom[k] = BIT[v];
            t.settle();
            if (t.broken) {
                this.restrict(k, ~BIT[v] & 7);
                return true;
            }
        }
    }
    return false;
};

// Solves with rules up to maxTier. Returns { solved, tier, trials, bridges }
// with bridges[k] the count of edges(puzzle)[k].
export function solve(puzzle, maxTier) {
    const limit = maxTier || 3;
    const s = new Solver(puzzle);
    let tier = 1, trials = 0;
    for (;;) {
        s.capacity();
        if (s.broken || s.decided())
            break;
        if (limit >= 2 && s.isolation()) {
            tier = Math.max(tier, 2);
            continue;
        }
        if (limit >= 3 && s.trial()) {
            tier = 3;
            trials++;
            continue;
        }
        break;
    }
    const solved = !s.broken && s.decided() && s.connected();
    return {
        solved: solved,
        tier: solved ? tier : 0,
        trials: trials,
        bridges: Array.from(s.dom).map(d => MIN[d])
    };
}

// Brute-force count of solutions up to limit, for the tests.
export function countSolutions(puzzle, limit) {
    let count = 0;
    function rec(s) {
        s.settle();
        if (s.broken)
            return false;
        let k = -1;
        for (let x = 0; x < s.dom.length; x++)
            if (MIN[s.dom[x]] !== MAX[s.dom[x]]) {
                k = x;
                break;
            }
        if (k < 0) {
            count++;
            return count >= limit;
        }
        for (let v = 0; v <= 2; v++) {
            if (!(s.dom[k] & BIT[v]))
                continue;
            const t = s.clone();
            t.dom[k] = BIT[v];
            if (rec(t))
                return true;
        }
        return false;
    }
    rec(new Solver(puzzle));
    return count;
}

// A random connected network of islands and bridges.
function network(cfg, rnd) {
    const size = cfg.size;
    // 0 free, 1 island, 2 under a bridge.
    const cell = new Int8Array(size * size);
    const islands = [];
    const bridges = [];
    const free = (r, c) => r >= 0 && c >= 0 && r < size && c < size && cell[r * size + c] === 0;
    const nearIsland = (r, c) => [[0, 1], [1, 0], [0, -1], [-1, 0]].some(d => {
        const rr = r + d[0], cc = c + d[1];
        return rr >= 0 && cc >= 0 && rr < size && cc < size && cell[rr * size + cc] === 1;
    });
    const add = (r, c) => {
        cell[r * size + c] = 1;
        islands.push({ r: r, c: c, n: 0 });
        return islands.length - 1;
    };
    const link = (a, b, path) => {
        for (const x of path)
            cell[x] = 2;
        const count = rnd() < 0.4 ? 2 : 1;
        bridges.push({ a: a, b: b, count: count });
        islands[a].n += count;
        islands[b].n += count;
    };
    add(Rng.int(rnd, size), Rng.int(rnd, size));
    const dirs = [[0, 1], [1, 0], [0, -1], [-1, 0]];
    for (let tries = 0; tries < 4000 && islands.length < cfg.islands; tries++) {
        const from = Rng.int(rnd, islands.length);
        const d = dirs[Rng.int(rnd, 4)];
        const len = 2 + Rng.int(rnd, Math.max(1, Math.floor(size / 2) - 1));
        const r = islands[from].r + d[0] * len, c = islands[from].c + d[1] * len;
        if (!free(r, c) || nearIsland(r, c))
            continue;
        const path = [];
        let ok = true;
        for (let t = 1; t < len && ok; t++) {
            const rr = islands[from].r + d[0] * t, cc = islands[from].c + d[1] * t;
            if (!free(rr, cc))
                ok = false;
            path.push(rr * size + cc);
        }
        if (!ok)
            continue;
        link(from, add(r, c), path);
    }
    // A few extra bridges between islands that see each other close loops.
    const puzzle = { size: size, islands: islands };
    for (const e of edges(puzzle)) {
        if (bridges.some(b => (b.a === e.a && b.b === e.b) || (b.a === e.b && b.b === e.a)))
            continue;
        if (e.cells.some(x => cell[x] !== 0) || rnd() > 0.35)
            continue;
        link(e.a, e.b, e.cells);
    }
    return puzzle;
}

// A puzzle of the given level: { size, islands: [{ r, c, n }] }.
export function generate(level, rnd) {
    const cfg = LEVELS[level];
    for (let attempt = 1; ; attempt++) {
        const puzzle = network(cfg, rnd);
        if (puzzle.islands.length < cfg.islands * 0.85)
            continue;
        const res = solve(puzzle, cfg.tier);
        if (res.solved && res.tier === cfg.tier && res.trials >= cfg.trials)
            return { size: puzzle.size, islands: puzzle.islands, attempts: attempt };
    }
}

// Checks a player's bridges, given as counts per edges(puzzle) entry:
// every number met, no crossing, one group.
export function isSolved(puzzle, list, counts) {
    const have = puzzle.islands.map(() => 0);
    for (let k = 0; k < list.length; k++) {
        if (!counts[k])
            continue;
        have[list[k].a] += counts[k];
        have[list[k].b] += counts[k];
        for (const x of list[k].crosses)
            if (counts[x])
                return false;
    }
    for (let i = 0; i < have.length; i++)
        if (have[i] !== puzzle.islands[i].n)
            return false;
    const s = new Solver(puzzle);
    for (let k = 0; k < list.length; k++)
        s.dom[k] = BIT[counts[k] || 0];
    return s.connected();
}
