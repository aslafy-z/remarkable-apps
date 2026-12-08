// Sudoku generator and grader.
//
// A level is the hardest solving technique a human needs, found by a
// logical solver that tries the simplest techniques first:
//   1 Facile     naked and hidden singles
//   2 Moyen      + locked candidates, naked and hidden pairs
//   3 Difficile  + naked and hidden triples, X-wing, XY-wing
//   4 Expert     + swordfish, XYZ-wing, quads, simple colouring
// A puzzle is accepted only when this solver finishes it, which also proves
// that the solution is unique: every technique is a sound deduction and
// none of them assumes uniqueness.

import * as Rng from "./rng.mjs";

export const LEVELS = [
    { key: "facile", name: "Facile", tier: 1 },
    { key: "moyen", name: "Moyen", tier: 2 },
    { key: "difficile", name: "Difficile", tier: 3 },
    { key: "expert", name: "Expert", tier: 4 }
];

// Digging stops at this many givens, to keep the easy level gentle.
const FLOOR = [0, 36, 0, 0, 0];

const ALL = 0x1ff;
export const ROW = [];
export const COL = [];
export const BOX = [];
export const UNITS = [];
const CELL_UNITS = [];
export const PEERS = [];
const SEES = new Uint8Array(81 * 81);
const POP = new Uint8Array(512);
const DIGIT = new Uint8Array(512);

(function init() {
    for (let i = 0; i < 81; i++) {
        const r = Math.floor(i / 9), c = i % 9;
        ROW.push(r);
        COL.push(c);
        BOX.push(Math.floor(r / 3) * 3 + Math.floor(c / 3));
    }
    for (let u = 0; u < 27; u++)
        UNITS.push([]);
    for (let i = 0; i < 81; i++) {
        UNITS[ROW[i]].push(i);
        UNITS[9 + COL[i]].push(i);
        UNITS[18 + BOX[i]].push(i);
        CELL_UNITS.push([ROW[i], 9 + COL[i], 18 + BOX[i]]);
    }
    for (let i = 0; i < 81; i++) {
        const p = [];
        for (let j = 0; j < 81; j++)
            if (j !== i && (ROW[i] === ROW[j] || COL[i] === COL[j] || BOX[i] === BOX[j])) {
                p.push(j);
                SEES[i * 81 + j] = 1;
            }
        PEERS.push(p);
    }
    for (let m = 0; m < 512; m++) {
        let n = 0;
        for (let d = 0; d < 9; d++)
            if (m & (1 << d))
                n++;
        POP[m] = n;
    }
    for (let d = 0; d < 9; d++)
        DIGIT[1 << d] = d + 1;
})();

export function popcount(mask) {
    return POP[mask & ALL];
}

// Counts solutions of a grid (81 numbers, 0 = empty), stopping at limit.
export function countSolutions(grid, limit) {
    const g = grid.slice();
    const used = new Int32Array(27);
    for (let i = 0; i < 81; i++) {
        if (!g[i])
            continue;
        const b = 1 << (g[i] - 1);
        const units = CELL_UNITS[i];
        if ((used[units[0]] | used[units[1]] | used[units[2]]) & b)
            return 0;
        used[units[0]] |= b;
        used[units[1]] |= b;
        used[units[2]] |= b;
    }
    let count = 0;
    function rec() {
        let best = -1, bestMask = 0, bestN = 10;
        for (let i = 0; i < 81; i++) {
            if (g[i])
                continue;
            const u = CELL_UNITS[i];
            const m = ALL & ~(used[u[0]] | used[u[1]] | used[u[2]]);
            const n = POP[m];
            if (n === 0)
                return false;
            if (n < bestN) {
                best = i;
                bestMask = m;
                bestN = n;
                if (n === 1)
                    break;
            }
        }
        if (best < 0) {
            count++;
            return count >= limit;
        }
        const u = CELL_UNITS[best];
        for (let m = bestMask; m; m &= m - 1) {
            const b = m & -m;
            g[best] = DIGIT[b];
            used[u[0]] |= b;
            used[u[1]] |= b;
            used[u[2]] |= b;
            const stop = rec();
            used[u[0]] &= ~b;
            used[u[1]] &= ~b;
            used[u[2]] &= ~b;
            g[best] = 0;
            if (stop)
                return true;
        }
        return false;
    }
    rec();
    return count;
}

// A random complete grid.
export function fullGrid(rnd) {
    const g = new Array(81).fill(0);
    const used = new Int32Array(27);
    function rec() {
        let best = -1, bestMask = 0, bestN = 10;
        for (let i = 0; i < 81; i++) {
            if (g[i])
                continue;
            const u = CELL_UNITS[i];
            const m = ALL & ~(used[u[0]] | used[u[1]] | used[u[2]]);
            const n = POP[m];
            if (n === 0)
                return false;
            if (n < bestN) {
                best = i;
                bestMask = m;
                bestN = n;
            }
        }
        if (best < 0)
            return true;
        const digits = [];
        for (let m = bestMask; m; m &= m - 1)
            digits.push(m & -m);
        Rng.shuffle(rnd, digits);
        const u = CELL_UNITS[best];
        for (const b of digits) {
            g[best] = DIGIT[b];
            used[u[0]] |= b;
            used[u[1]] |= b;
            used[u[2]] |= b;
            if (rec())
                return true;
            used[u[0]] &= ~b;
            used[u[1]] &= ~b;
            used[u[2]] &= ~b;
            g[best] = 0;
        }
        return false;
    }
    rec();
    return g;
}

// Logical solver. State: val (digits) and cand (candidate masks, 0 once
// placed). Each technique returns true when it placed or eliminated
// something; broken is set on a contradiction.
function Solver(grid) {
    this.val = new Int8Array(81);
    this.cand = new Int32Array(81).fill(ALL);
    this.broken = false;
    this.left = 81;
    for (let i = 0; i < 81; i++)
        if (grid[i])
            this.place(i, grid[i]);
}

Solver.prototype.place = function (i, d) {
    if (this.val[i])
        return;
    const b = 1 << (d - 1);
    if (!(this.cand[i] & b)) {
        this.broken = true;
        return;
    }
    this.val[i] = d;
    this.cand[i] = 0;
    this.left--;
    const p = PEERS[i];
    for (let k = 0; k < 20; k++) {
        const j = p[k];
        if (this.val[j] === d)
            this.broken = true;
        this.cand[j] &= ~b;
    }
};

Solver.prototype.eliminate = function (i, mask) {
    if (this.cand[i] & mask) {
        this.cand[i] &= ~mask;
        if (!this.cand[i] && !this.val[i])
            this.broken = true;
        return true;
    }
    return false;
};

Solver.prototype.nakedSingles = function () {
    let progress = false;
    for (let i = 0; i < 81; i++) {
        if (this.val[i])
            continue;
        const m = this.cand[i];
        if (!m) {
            this.broken = true;
            return false;
        }
        if (POP[m] === 1) {
            this.place(i, DIGIT[m]);
            progress = true;
        }
    }
    return progress;
};

Solver.prototype.hiddenSingles = function () {
    let progress = false;
    for (let u = 0; u < 27; u++) {
        const cells = UNITS[u];
        let placed = 0;
        for (let k = 0; k < 9; k++)
            if (this.val[cells[k]])
                placed |= 1 << (this.val[cells[k]] - 1);
        for (let d = 0; d < 9; d++) {
            const b = 1 << d;
            if (placed & b)
                continue;
            let at = -1, n = 0;
            for (let k = 0; k < 9; k++)
                if (this.cand[cells[k]] & b) {
                    at = cells[k];
                    n++;
                }
            if (n === 0) {
                this.broken = true;
                return false;
            }
            if (n === 1) {
                this.place(at, d + 1);
                progress = true;
                placed |= b;
            }
        }
    }
    return progress;
};

// Pointing and claiming.
Solver.prototype.lockedCandidates = function () {
    let progress = false;
    for (let u = 0; u < 27; u++) {
        const cells = UNITS[u];
        for (let d = 0; d < 9; d++) {
            const b = 1 << d;
            let rows = 0, cols = 0, boxes = 0, n = 0;
            for (let k = 0; k < 9; k++) {
                const i = cells[k];
                if (this.cand[i] & b) {
                    rows |= 1 << ROW[i];
                    cols |= 1 << COL[i];
                    boxes |= 1 << BOX[i];
                    n++;
                }
            }
            if (n < 2)
                continue;
            const targets = [];
            if (u >= 18) {
                if (POP[rows] === 1)
                    targets.push(DIGIT[rows] - 1);
                if (POP[cols] === 1)
                    targets.push(9 + DIGIT[cols] - 1);
            } else if (POP[boxes] === 1) {
                targets.push(18 + DIGIT[boxes] - 1);
            }
            for (const t of targets) {
                const other = UNITS[t];
                for (let k = 0; k < 9; k++) {
                    const i = other[k];
                    if (cells.indexOf(i) < 0 && this.eliminate(i, b))
                        progress = true;
                }
            }
        }
    }
    return progress;
};

function combinations(list, size, fn) {
    const pick = [];
    function rec(start) {
        if (pick.length === size)
            return fn(pick);
        for (let k = start; k < list.length; k++) {
            pick.push(list[k]);
            if (rec(k + 1))
                return true;
            pick.pop();
        }
        return false;
    }
    return rec(0);
}

Solver.prototype.nakedSubset = function (size) {
    let progress = false;
    for (let u = 0; u < 27; u++) {
        const cells = UNITS[u];
        const open = cells.filter(i => !this.val[i] && POP[this.cand[i]] <= size);
        if (open.length < size)
            continue;
        combinations(open, size, pick => {
            let union = 0;
            for (const i of pick)
                union |= this.cand[i];
            if (POP[union] !== size)
                return false;
            for (const i of cells)
                if (!this.val[i] && pick.indexOf(i) < 0 && this.eliminate(i, union))
                    progress = true;
            return progress;
        });
        if (progress)
            return true;
    }
    return false;
};

Solver.prototype.hiddenSubset = function (size) {
    let progress = false;
    for (let u = 0; u < 27; u++) {
        const cells = UNITS[u];
        const where = [];
        const digits = [];
        for (let d = 0; d < 9; d++) {
            let pos = 0, n = 0;
            for (let k = 0; k < 9; k++)
                if (this.cand[cells[k]] & (1 << d)) {
                    pos |= 1 << k;
                    n++;
                }
            where.push(pos);
            if (n >= 2 && n <= size)
                digits.push(d);
        }
        if (digits.length < size)
            continue;
        combinations(digits, size, pick => {
            let pos = 0, keep = 0;
            for (const d of pick) {
                pos |= where[d];
                keep |= 1 << d;
            }
            if (POP[pos] !== size)
                return false;
            for (let k = 0; k < 9; k++)
                if ((pos & (1 << k)) && this.eliminate(cells[k], ALL & ~keep))
                    progress = true;
            return progress;
        });
        if (progress)
            return true;
    }
    return false;
};

// X-wing (size 2) and swordfish (size 3).
Solver.prototype.fish = function (size) {
    for (let d = 0; d < 9; d++) {
        const b = 1 << d;
        for (let byRow = 0; byRow < 2; byRow++) {
            const base = [];
            const lines = [];
            for (let l = 0; l < 9; l++) {
                const cells = UNITS[byRow ? l : 9 + l];
                let pos = 0;
                for (let k = 0; k < 9; k++)
                    if (this.cand[cells[k]] & b)
                        pos |= 1 << k;
                lines.push(pos);
                if (POP[pos] >= 2 && POP[pos] <= size)
                    base.push(l);
            }
            if (base.length < size)
                continue;
            let progress = false;
            combinations(base, size, pick => {
                let cover = 0;
                for (const l of pick)
                    cover |= lines[l];
                if (POP[cover] !== size)
                    return false;
                for (let k = 0; k < 9; k++) {
                    if (!(cover & (1 << k)))
                        continue;
                    const cells = UNITS[byRow ? 9 + k : k];
                    for (let l = 0; l < 9; l++)
                        if (pick.indexOf(l) < 0 && this.eliminate(cells[l], b))
                            progress = true;
                }
                return progress;
            });
            if (progress)
                return true;
        }
    }
    return false;
};

Solver.prototype.xyWing = function () {
    for (let p = 0; p < 81; p++) {
        const pm = this.cand[p];
        if (POP[pm] !== 2)
            continue;
        const wings = PEERS[p].filter(i => POP[this.cand[i]] === 2 && POP[this.cand[i] & pm] === 1);
        for (let a = 0; a < wings.length; a++)
            for (let c = a + 1; c < wings.length; c++) {
                const am = this.cand[wings[a]], cm = this.cand[wings[c]];
                const z = am & cm & ~pm;
                if (POP[z] !== 1 || (am & pm) === (cm & pm))
                    continue;
                let progress = false;
                for (let i = 0; i < 81; i++)
                    if (i !== wings[a] && i !== wings[c] && SEES[i * 81 + wings[a]] && SEES[i * 81 + wings[c]] && this.eliminate(i, z))
                        progress = true;
                if (progress)
                    return true;
            }
    }
    return false;
};

Solver.prototype.xyzWing = function () {
    for (let p = 0; p < 81; p++) {
        const pm = this.cand[p];
        if (POP[pm] !== 3)
            continue;
        const wings = PEERS[p].filter(i => POP[this.cand[i]] === 2 && (this.cand[i] & pm) === this.cand[i]);
        for (let a = 0; a < wings.length; a++)
            for (let c = a + 1; c < wings.length; c++) {
                const am = this.cand[wings[a]], cm = this.cand[wings[c]];
                const z = am & cm;
                if (POP[z] !== 1 || (am | cm) !== pm)
                    continue;
                let progress = false;
                for (let i = 0; i < 81; i++)
                    if (i !== p && i !== wings[a] && i !== wings[c] && SEES[i * 81 + p] && SEES[i * 81 + wings[a]] && SEES[i * 81 + wings[c]] && this.eliminate(i, z))
                        progress = true;
                if (progress)
                    return true;
            }
    }
    return false;
};

// Simple colouring: chains of conjugate pairs of one digit, two colours.
Solver.prototype.colouring = function () {
    for (let d = 0; d < 9; d++) {
        const b = 1 << d;
        const links = [];
        for (let i = 0; i < 81; i++)
            links.push([]);
        for (let u = 0; u < 27; u++) {
            const pos = UNITS[u].filter(i => this.cand[i] & b);
            if (pos.length === 2) {
                links[pos[0]].push(pos[1]);
                links[pos[1]].push(pos[0]);
            }
        }
        const colour = new Int8Array(81).fill(-1);
        for (let s = 0; s < 81; s++) {
            if (colour[s] >= 0 || !links[s].length)
                continue;
            const group = [[], []];
            const stack = [s];
            colour[s] = 0;
            while (stack.length) {
                const i = stack.pop();
                group[colour[i]].push(i);
                for (const j of links[i])
                    if (colour[j] < 0) {
                        colour[j] = 1 - colour[i];
                        stack.push(j);
                    }
            }
            // Two cells of one colour see each other: that colour is false.
            for (let c = 0; c < 2; c++) {
                const g = group[c];
                let clash = false;
                for (let x = 0; x < g.length && !clash; x++)
                    for (let y = x + 1; y < g.length; y++)
                        if (SEES[g[x] * 81 + g[y]]) {
                            clash = true;
                            break;
                        }
                if (clash) {
                    for (const i of g)
                        this.eliminate(i, b);
                    return true;
                }
            }
            // A cell outside the chain that sees both colours loses the digit.
            let progress = false;
            for (let i = 0; i < 81; i++) {
                if (!(this.cand[i] & b) || colour[i] >= 0)
                    continue;
                const seesA = group[0].some(j => SEES[i * 81 + j]);
                if (seesA && group[1].some(j => SEES[i * 81 + j]) && this.eliminate(i, b))
                    progress = true;
            }
            if (progress)
                return true;
        }
    }
    return false;
};

const TECHNIQUES = [
    [2, s => s.lockedCandidates()],
    [2, s => s.nakedSubset(2)],
    [2, s => s.hiddenSubset(2)],
    [3, s => s.nakedSubset(3)],
    [3, s => s.hiddenSubset(3)],
    [3, s => s.fish(2)],
    [3, s => s.xyWing()],
    [4, s => s.fish(3)],
    [4, s => s.xyzWing()],
    [4, s => s.nakedSubset(4)],
    [4, s => s.hiddenSubset(4)],
    [4, s => s.colouring()]
];

// Solves with techniques up to maxTier. Returns { solved, tier, grid }:
// tier is the hardest level used, grid the digits found.
export function grade(grid, maxTier) {
    const limit = maxTier || 4;
    const s = new Solver(grid);
    let tier = 1;
    while (!s.broken && s.left > 0) {
        if (s.nakedSingles() || s.hiddenSingles())
            continue;
        if (s.broken)
            break;
        let progress = false;
        for (const t of TECHNIQUES) {
            if (t[0] > limit)
                break;
            if (t[1](s)) {
                tier = Math.max(tier, t[0]);
                progress = true;
                break;
            }
        }
        if (!progress)
            break;
    }
    const solved = !s.broken && s.left === 0;
    return { solved: solved, tier: solved ? tier : 0, grid: Array.from(s.val) };
}

// A puzzle of the given level: { givens, solution } as 81-digit strings.
export function generate(level, rnd) {
    const tier = level + 1;
    for (let attempt = 1; ; attempt++) {
        const solution = fullGrid(rnd);
        const puzzle = solution.slice();
        const order = [];
        for (let i = 0; i <= 40; i++)
            order.push(i);
        Rng.shuffle(rnd, order);
        let givens = 81;
        for (const i of order) {
            if (givens <= FLOOR[tier])
                break;
            const j = 80 - i;
            puzzle[i] = 0;
            puzzle[j] = 0;
            if (grade(puzzle, tier).solved) {
                givens -= i === j ? 1 : 2;
            } else {
                puzzle[i] = solution[i];
                puzzle[j] = solution[j];
            }
        }
        if (grade(puzzle, tier).tier === tier)
            return { givens: puzzle.join(""), solution: solution.join(""), attempts: attempt };
    }
}

// Cells whose digit repeats in a row, column or box.
export function conflicts(values) {
    const bad = [];
    for (let i = 0; i < 81; i++) {
        if (!values[i])
            continue;
        const p = PEERS[i];
        for (let k = 0; k < 20; k++)
            if (values[p[k]] === values[i]) {
                bad.push(i);
                break;
            }
    }
    return bad;
}
