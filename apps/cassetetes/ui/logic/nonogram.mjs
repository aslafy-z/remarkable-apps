// Nonogram (logimage) generator and line solver.
//
// A picture is accepted only when the line solver alone finishes it: each
// row and column is settled from its clue and the cells already known,
// over and over, with no guessing. Such a picture has a unique solution and
// can be solved by a human one line at a time.

import * as Rng from "./rng.mjs";

export const LEVELS = [
    { key: "10", name: "10 x 10", size: 10 },
    { key: "15", name: "15 x 15", size: 15 },
    { key: "20", name: "20 x 20", size: 20 }
];

export const UNKNOWN = 0;
export const FILLED = 1;
export const EMPTY = 2;

// Runs of filled cells in a line of booleans (or FILLED codes).
export function runs(line) {
    const out = [];
    let n = 0;
    for (let i = 0; i < line.length; i++) {
        if (line[i] === true || line[i] === FILLED) {
            n++;
        } else if (n) {
            out.push(n);
            n = 0;
        }
    }
    if (n)
        out.push(n);
    return out;
}

export function clues(size, cells) {
    const rows = [], cols = [];
    for (let r = 0; r < size; r++)
        rows.push(runs(cells.slice(r * size, r * size + size)));
    for (let c = 0; c < size; c++) {
        const col = [];
        for (let r = 0; r < size; r++)
            col.push(cells[r * size + c]);
        cols.push(runs(col));
    }
    return { rows: rows, cols: cols };
}

// Settles one line. line holds UNKNOWN, FILLED or EMPTY; returns the line
// with every cell forced by the clue, or null when no arrangement fits.
export function solveLine(clue, line) {
    const n = line.length, k = clue.length;
    // fw[j][i]: cells [0, i) hold exactly blocks [0, j) and a block may
    // start at i. bw[j][i]: cells [i, n) hold exactly blocks [j, k).
    const fw = [], bw = [];
    for (let j = 0; j <= k; j++) {
        fw.push(new Uint8Array(n + 1));
        bw.push(new Uint8Array(n + 2));
    }
    // noEmpty[i]: number of EMPTY cells in [0, i).
    const empties = new Int32Array(n + 1);
    for (let i = 0; i < n; i++)
        empties[i + 1] = empties[i] + (line[i] === EMPTY ? 1 : 0);
    const fits = (s, len) => s + len <= n && empties[s + len] - empties[s] === 0 && (s + len === n || line[s + len] !== FILLED);
    const after = (s, len) => Math.min(n, s + len + 1);

    fw[0][0] = 1;
    for (let j = 0; j <= k; j++)
        for (let i = 0; i <= n; i++) {
            if (!fw[j][i])
                continue;
            if (i < n && line[i] !== FILLED)
                fw[j][i + 1] = 1;
            if (j < k && fits(i, clue[j]))
                fw[j + 1][after(i, clue[j])] = 1;
        }
    if (!fw[k][n])
        return null;
    bw[k][n] = 1;
    for (let j = k; j >= 0; j--)
        for (let i = n - 1; i >= 0; i--) {
            let ok = line[i] !== FILLED && bw[j][i + 1];
            if (!ok && j < k && fits(i, clue[j]) && bw[j + 1][after(i, clue[j])])
                ok = 1;
            if (ok)
                bw[j][i] = 1;
        }

    const canEmpty = new Uint8Array(n);
    const fillMark = new Int32Array(n + 1);
    for (let j = 0; j <= k; j++)
        for (let i = 0; i < n; i++) {
            if (!fw[j][i])
                continue;
            if (line[i] !== FILLED && bw[j][i + 1])
                canEmpty[i] = 1;
            if (j < k && fits(i, clue[j])) {
                const end = after(i, clue[j]);
                if (bw[j + 1][end]) {
                    fillMark[i]++;
                    fillMark[i + clue[j]]--;
                    if (i + clue[j] < n)
                        canEmpty[i + clue[j]] = 1;
                }
            }
        }
    const out = line.slice();
    let mark = 0;
    for (let i = 0; i < n; i++) {
        mark += fillMark[i];
        const canFill = mark > 0;
        if (!canFill && !canEmpty[i])
            return null;
        if (canFill && !canEmpty[i])
            out[i] = FILLED;
        else if (!canFill)
            out[i] = EMPTY;
    }
    return out;
}

// Line solving of the whole grid. Returns { grid, solved, passes } or null
// on a contradiction.
export function solve(size, rowClues, colClues) {
    const grid = new Array(size * size).fill(UNKNOWN);
    const dirty = [];
    for (let l = 0; l < 2 * size; l++)
        dirty.push(true);
    let passes = 0, changed = true;
    while (changed) {
        changed = false;
        passes++;
        for (let l = 0; l < 2 * size; l++) {
            if (!dirty[l])
                continue;
            dirty[l] = false;
            const isRow = l < size, x = l % size;
            const line = [];
            for (let t = 0; t < size; t++)
                line.push(grid[isRow ? x * size + t : t * size + x]);
            const out = solveLine(isRow ? rowClues[x] : colClues[x], line);
            if (!out)
                return null;
            for (let t = 0; t < size; t++) {
                if (out[t] === line[t])
                    continue;
                grid[isRow ? x * size + t : t * size + x] = out[t];
                dirty[isRow ? size + t : t] = true;
                changed = true;
            }
        }
    }
    return { grid: grid, solved: grid.indexOf(UNKNOWN) < 0, passes: passes };
}

// Mirror image of cell i across the vertical axis.
function mirror(size, i) {
    return i - (i % size) + size - 1 - (i % size);
}

// A random picture: noise smoothed into blobs, so it reads as shapes and
// keeps runs long enough for line solving. Half of them are symmetric,
// which makes them look like emblems.
function picture(size, rnd, symmetric) {
    let cells = [];
    for (let i = 0; i < size * size; i++)
        cells.push(symmetric && i % size >= size / 2 ? cells[mirror(size, i)] : rnd() < 0.52);
    for (let pass = 0; pass < 1; pass++) {
        const next = [];
        for (let r = 0; r < size; r++)
            for (let c = 0; c < size; c++) {
                let on = 0, all = 0;
                for (let dr = -1; dr <= 1; dr++)
                    for (let dc = -1; dc <= 1; dc++) {
                        const rr = r + dr, cc = c + dc;
                        if (rr < 0 || cc < 0 || rr >= size || cc >= size)
                            continue;
                        all++;
                        if (cells[rr * size + cc])
                            on++;
                    }
                const v = 2 * on > all ? true : (2 * on < all ? false : cells[r * size + c]);
                next.push(v);
            }
        cells = next;
    }
    return cells;
}

// A puzzle of the given level: { size, solution } with solution a string of
// "1" (filled) and "0".
export function generate(level, rnd) {
    const size = LEVELS[level].size;
    for (let attempt = 1; ; attempt++) {
        const symmetric = rnd() < 0.5;
        const cells = picture(size, rnd, symmetric);
        // Repair: while the solver gets stuck, fill one undecided cell of
        // the picture. Filling more makes lines easier to settle.
        for (let fix = 0; fix < size * 2; fix++) {
            const c = clues(size, cells);
            const res = solve(size, c.rows, c.cols);
            if (res && res.solved) {
                const filled = cells.filter(v => v).length;
                if (filled < size * size * 0.35 || filled > size * size * 0.8)
                    break;
                return { size: size, solution: cells.map(v => v ? "1" : "0").join(""), attempts: attempt, passes: res.passes };
            }
            const open = [];
            for (let i = 0; i < size * size; i++)
                if (res && res.grid[i] === UNKNOWN)
                    open.push(i);
            if (!open.length)
                break;
            const i = open[Rng.int(rnd, open.length)];
            cells[i] = !cells[i];
            if (symmetric && mirror(size, i) !== i)
                cells[mirror(size, i)] = cells[i];
        }
    }
}
