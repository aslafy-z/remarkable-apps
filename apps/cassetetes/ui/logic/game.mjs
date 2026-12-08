// Game state shared by the three puzzles: creation, moves with unlimited
// undo and redo, win checks, stats. Pure functions over plain objects, so
// that a game saves as JSON and the rules run under node for the tests.
//
// A game is { genre, level, daily, puzzle, cells, undo, redo, elapsed,
// solved }. cells holds one number per cell (sudoku, logimage) or per
// possible bridge (ponts). A move is a flat list [index, before, after,
// ...] of the cells it changed.

import * as Rng from "./rng.mjs";
import * as Sudoku from "./sudoku.mjs";
import * as Nonogram from "./nonogram.mjs";
import * as Hashi from "./hashi.mjs";
import * as Loop from "./loop.mjs";

export const GENRES = [
    { key: "sudoku", name: "Sudoku", levels: Sudoku.LEVELS, daily: 1 },
    { key: "nonogram", name: "Logimage", levels: Nonogram.LEVELS, daily: 1 },
    { key: "hashi", name: "Ponts", levels: Hashi.LEVELS, daily: 1 },
    { key: "loop", name: "Boucle", levels: Loop.LEVELS, daily: 1 }
];

// Levels too slow to generate on the tablet (a minute or more each, from
// the timings measured there): they come from the bundled sets only.
export const BUNDLE_ONLY = ["hashi/3", "loop/2", "loop/3"];

export function genre(key) {
    for (const g of GENRES)
        if (g.key === key)
            return g;
    return null;
}

// Sudoku cell: digit in bits 0-3, notes (digits 1-9) in bits 4-12.
export const NOTE_SHIFT = 4;

// Generated puzzles in the compact form kept in saved games.
export function generate(genreKey, level, seed) {
    const rnd = Rng.make(seed);
    if (genreKey === "loop") {
        const p = Loop.generate(level, rnd);
        return { w: p.w, h: p.h, clues: p.clues, solution: p.solution };
    }
    if (genreKey === "sudoku") {
        const p = Sudoku.generate(level, rnd);
        return { givens: p.givens, solution: p.solution };
    }
    if (genreKey === "nonogram") {
        const p = Nonogram.generate(level, rnd);
        return { size: p.size, solution: p.solution };
    }
    const p = Hashi.generate(level, rnd);
    return { size: p.size, islands: p.islands.map(i => [i.r, i.c, i.n]), solution: Hashi.solve(p).bridges };
}

export function dailySeed(date, genreKey) {
    return Rng.hash(date + "/" + genreKey);
}

// Data computed from the puzzle when a game is opened, not saved.
export function derive(game) {
    const p = game.puzzle;
    if (game.genre === "sudoku") {
        return {
            given: p.givens.split("").map(Number),
            solution: p.solution.split("").map(Number)
        };
    }
    if (game.genre === "nonogram") {
        const cells = p.solution.split("").map(c => c === "1");
        const c = Nonogram.clues(p.size, cells);
        return { size: p.size, solution: cells, rows: c.rows, cols: c.cols };
    }
    if (game.genre === "loop") {
        return {
            w: p.w,
            h: p.h,
            clues: p.clues.split("").map(c => c === "." ? -1 : Number(c)),
            solution: p.solution.split("").map(Number),
            shape: Loop.shape(p.w, p.h)
        };
    }
    const puzzle = hashiPuzzle(p);
    return { size: p.size, islands: puzzle.islands, edges: Hashi.edges(puzzle), puzzle: puzzle, solution: p.solution };
}

function hashiPuzzle(p) {
    return { size: p.size, islands: p.islands.map(i => ({ r: i[0], c: i[1], n: i[2] })) };
}

export function create(genreKey, level, puzzle, daily) {
    const game = {
        genre: genreKey,
        level: level,
        daily: daily || "",
        puzzle: puzzle,
        cells: [],
        undo: [],
        redo: [],
        elapsed: 0,
        hints: 0,
        solved: false
    };
    if (genreKey === "sudoku")
        game.cells = puzzle.givens.split("").map(Number);
    else if (genreKey === "nonogram")
        game.cells = new Array(puzzle.size * puzzle.size).fill(0);
    else if (genreKey === "loop")
        game.cells = new Array(Loop.shape(puzzle.w, puzzle.h).edges).fill(0);
    else
        game.cells = new Array(Hashi.edges(hashiPuzzle(puzzle)).length).fill(0);
    return game;
}

function setAll(game, move, which) {
    for (let k = 0; k < move.length; k += 3)
        game.cells[move[k]] = move[k + which];
}

// Records and applies a move; returns the indexes it changed.
export function play(game, move) {
    if (!move.length)
        return [];
    setAll(game, move, 2);
    game.undo.push(move);
    game.redo = [];
    return touched(move);
}

export function undo(game) {
    const move = game.undo.pop();
    if (!move)
        return [];
    setAll(game, move, 1);
    game.redo.push(move);
    return touched(move);
}

export function redo(game) {
    const move = game.redo.pop();
    if (!move)
        return [];
    setAll(game, move, 2);
    game.undo.push(move);
    return touched(move);
}

function touched(move) {
    const out = [];
    for (let k = 0; k < move.length; k += 3)
        out.push(move[k]);
    return out;
}

function change(game, move, i, value) {
    if (game.cells[i] !== value)
        move.push(i, game.cells[i], value);
}

// ---- Sudoku

export function digitOf(cell) {
    return cell & 15;
}

export function notesOf(cell) {
    return cell >> NOTE_SHIFT;
}

// Digit key d on cell i. With notes, toggles the note; otherwise places d
// (or clears it when already there) and removes d from the notes of the
// cells that see i.
export function sudokuKey(game, info, i, d, notes) {
    const move = [];
    if (info.given[i])
        return move;
    const cell = game.cells[i];
    if (notes) {
        if (digitOf(cell))
            return move;
        change(game, move, i, cell ^ (1 << (d - 1 + NOTE_SHIFT)));
        return move;
    }
    if (digitOf(cell) === d) {
        change(game, move, i, 0);
        return move;
    }
    return sudokuPlace(game, i, d);
}

export function sudokuErase(game, info, i) {
    const move = [];
    if (!info.given[i])
        change(game, move, i, 0);
    return move;
}

export function sudokuValues(game) {
    return game.cells.map(digitOf);
}

// Digits 1-9: how many are still to place.
export function sudokuRemaining(game) {
    const left = [0, 9, 9, 9, 9, 9, 9, 9, 9, 9];
    for (const c of game.cells)
        if (digitOf(c))
            left[digitOf(c)]--;
    return left;
}

// ---- Logimage

// A run of cells painted in mode mark (FILLED or EMPTY). The first cell
// decides: when it is blank the run's blank cells get the mark; when it
// holds a mark (either one) that mark is erased along the run. Cells
// holding another mark are never overwritten.
export function nonogramPaint(game, run, mark) {
    const move = [];
    if (!run.length)
        return move;
    const first = game.cells[run[0]];
    for (const i of run) {
        const c = game.cells[i];
        if (first !== 0) {
            if (c === first)
                change(game, move, i, 0);
        } else if (c === 0) {
            change(game, move, i, mark);
        }
    }
    return move;
}

// Cells from a to b, along the row or the column with the larger travel.
export function nonogramRun(size, a, b) {
    const ar = Math.floor(a / size), ac = a % size;
    const br = Math.floor(b / size), bc = b % size;
    const out = [];
    if (Math.abs(bc - ac) >= Math.abs(br - ar)) {
        const step = bc >= ac ? 1 : -1;
        for (let c = ac; c !== bc + step; c += step)
            out.push(ar * size + c);
    } else {
        const step = br >= ar ? 1 : -1;
        for (let r = ar; r !== br + step; r += step)
            out.push(r * size + ac);
    }
    return out;
}

function lineRuns(game, size, isRow, x) {
    const line = [];
    for (let t = 0; t < size; t++)
        line.push(game.cells[isRow ? x * size + t : t * size + x]);
    return Nonogram.runs(line);
}

function sameRuns(a, b) {
    if (a.length !== b.length)
        return false;
    for (let k = 0; k < a.length; k++)
        if (a[k] !== b[k])
            return false;
    return true;
}

// For each row then each column: true when its filled runs match the clue.
export function nonogramLinesDone(game, info) {
    const out = [];
    for (let r = 0; r < info.size; r++)
        out.push(sameRuns(lineRuns(game, info.size, true, r), info.rows[r]));
    for (let c = 0; c < info.size; c++)
        out.push(sameRuns(lineRuns(game, info.size, false, c), info.cols[c]));
    return out;
}

export function nonogramErrors(game, info) {
    const bad = [];
    for (let i = 0; i < game.cells.length; i++)
        if ((game.cells[i] === Nonogram.FILLED && !info.solution[i]) || (game.cells[i] === Nonogram.EMPTY && info.solution[i]))
            bad.push(i);
    return bad;
}

// ---- Ponts

// The possible bridge for a tap in grid cell (r, c): -1 when the cell is
// not in a gap, -2 when two pairs cross there and neither has bridges (the
// player then drags from an island). A pair that has bridges wins.
export function hashiEdgeAt(game, info, r, c) {
    const cell = r * info.size + c;
    let h = -1, v = -1;
    info.edges.forEach((e, k) => {
        if (e.cells.indexOf(cell) >= 0) {
            if (e.horizontal)
                h = k;
            else
                v = k;
        }
    });
    if (h < 0 || v < 0)
        return h >= 0 ? h : v;
    if (game.cells[h] && !game.cells[v])
        return h;
    if (game.cells[v] && !game.cells[h])
        return v;
    return -2;
}

// Island at grid cell (r, c), or -1.
export function hashiIslandAt(info, r, c) {
    for (let i = 0; i < info.islands.length; i++)
        if (info.islands[i].r === r && info.islands[i].c === c)
            return i;
    return -1;
}

// The possible bridge leaving island i in direction (dr, dc), or -1.
export function hashiEdgeFrom(info, i, dr, dc) {
    for (let k = 0; k < info.edges.length; k++) {
        const e = info.edges[k];
        if (e.a !== i && e.b !== i)
            continue;
        const o = info.islands[e.a === i ? e.b : e.a], me = info.islands[i];
        if (Math.sign(o.r - me.r) === dr && Math.sign(o.c - me.c) === dc)
            return k;
    }
    return -1;
}

// Next count (0, 1, 2, 0...) for bridge k; an empty move when a bridge in
// the way blocks it.
export function hashiCycle(game, info, k) {
    const move = [];
    const next = (game.cells[k] + 1) % 3;
    if (next > 0 && info.edges[k].crosses.some(x => game.cells[x] > 0))
        return move;
    change(game, move, k, next);
    return move;
}

export function hashiBlocked(game, info, k) {
    return game.cells[k] === 0 && info.edges[k].crosses.some(x => game.cells[x] > 0);
}

// Bridges ending on each island.
export function hashiCounts(game, info) {
    const have = info.islands.map(() => 0);
    info.edges.forEach((e, k) => {
        have[e.a] += game.cells[k];
        have[e.b] += game.cells[k];
    });
    return have;
}

// ---- Boucle

// Next state of side e: blank, line, cross, blank...
export function loopCycle(game, e) {
    const move = [];
    change(game, move, e, (game.cells[e] + 1) % 3);
    return move;
}

// The side nearest to point (x, y), in cell units from the grid's top-left
// corner, or -1 when the point is away from the grid.
export function loopEdgeAt(info, x, y) {
    const s = info.shape;
    if (x < -0.5 || y < -0.5 || x > s.w + 0.5 || y > s.h + 0.5)
        return -1;
    const hr = Math.round(y), hc = Math.min(s.w - 1, Math.max(0, Math.floor(x)));
    const vc = Math.round(x), vr = Math.min(s.h - 1, Math.max(0, Math.floor(y)));
    const dh = Math.abs(y - hr) + (x < 0 || x > s.w ? 1 : 0);
    const dv = Math.abs(x - vc) + (y < 0 || y > s.h ? 1 : 0);
    if (dh <= dv)
        return hr >= 0 && hr <= s.h ? s.hEdge(hr, hc) : -1;
    return vc >= 0 && vc <= s.w ? s.vEdge(vr, vc) : -1;
}

// The vertex nearest to (x, y) in cell units, or -1 when farther than
// reach.
export function loopVertexAt(info, x, y, reach) {
    const s = info.shape;
    const r = Math.round(y), c = Math.round(x);
    if (r < 0 || c < 0 || r > s.h || c > s.w)
        return -1;
    if (Math.abs(y - r) > reach || Math.abs(x - c) > reach)
        return -1;
    return r * (s.w + 1) + c;
}

// The side between two neighbouring vertexes, or -1.
export function loopEdgeBetween(info, a, b) {
    const s = info.shape;
    for (const e of s.vertexEdges[a])
        if (s.ends[e][0] === b || s.ends[e][1] === b)
            return e;
    return -1;
}

// Sides from vertex a to vertex b when both are on one grid line, in
// order; empty otherwise.
export function loopStraight(info, a, b) {
    const s = info.shape, n = s.w + 1;
    const ar = Math.floor(a / n), ac = a % n, br = Math.floor(b / n), bc = b % n;
    if (ar !== br && ac !== bc)
        return [];
    const out = [];
    const dr = Math.sign(br - ar), dc = Math.sign(bc - ac);
    for (let r = ar, c = ac; r !== br || c !== bc; r += dr, c += dc)
        out.push(loopEdgeBetween(info, r * n + c, (r + dr) * n + c + dc));
    return out;
}

// A path of sides drawn with a drag: all become lines, or all lines are
// erased when the first side already is one. Crosses are left alone.
export function loopPath(game, path) {
    const move = [];
    if (!path.length)
        return move;
    const erase = game.cells[path[0]] === Loop.LINE;
    for (const e of path) {
        if (erase && game.cells[e] === Loop.LINE)
            change(game, move, e, 0);
        else if (!erase && game.cells[e] === 0)
            change(game, move, e, Loop.LINE);
    }
    return move;
}

// For each cell: true when its number is met by the lines drawn. A 0 is
// met before anything is drawn, so it never shows as done.
export function loopCluesDone(game, info) {
    const s = info.shape;
    return info.clues.map((n, i) => {
        if (n <= 0)
            return false;
        let lines = 0;
        for (const e of s.cellEdges[i])
            if (game.cells[e] === Loop.LINE)
                lines++;
        return lines === n;
    });
}

// ---- Shared

export function isSolved(game, info) {
    if (game.genre === "sudoku") {
        for (let i = 0; i < 81; i++)
            if (digitOf(game.cells[i]) !== info.solution[i])
                return false;
        return true;
    }
    if (game.genre === "nonogram")
        return nonogramLinesDone(game, info).every(x => x);
    if (game.genre === "loop") {
        for (let e = 0; e < game.cells.length; e++)
            if ((game.cells[e] === Loop.LINE) !== (info.solution[e] === 1))
                return false;
        return true;
    }
    return Hashi.isSolved(info.puzzle, info.edges, game.cells);
}

// Islands holding more bridges than their number.
export function hashiOverfull(game, info) {
    const have = hashiCounts(game, info);
    const bad = [];
    for (let i = 0; i < have.length; i++)
        if (have[i] > info.islands[i].n)
            bad.push(i);
    return bad;
}

// What Vérifier marks: sudoku cells whose digit repeats in a row, column
// or box; logimage cells and boucle sides marked against the solution;
// ponts bridges whose count differs from the solution (only those already
// drawn).
export function check(game, info) {
    if (game.genre === "sudoku")
        return Sudoku.conflicts(sudokuValues(game));
    if (game.genre === "nonogram")
        return nonogramErrors(game, info);
    if (game.genre === "loop") {
        const bad = [];
        for (let e = 0; e < game.cells.length; e++)
            if ((game.cells[e] === Loop.LINE && !info.solution[e]) || (game.cells[e] === Loop.CROSS && info.solution[e]))
                bad.push(e);
        return bad;
    }
    const bad = [];
    for (let k = 0; k < game.cells.length; k++)
        if (game.cells[k] && game.cells[k] !== info.solution[k])
            bad.push(k);
    return bad;
}

// One revealed cell or bridge, as a move. The selected cell when it is
// not right yet, else the first wrong one, else the first missing one.
export function hint(game, info, selected) {
    const move = [];
    const want = k => {
        if (game.genre === "sudoku")
            return info.solution[k];
        if (game.genre === "nonogram")
            return info.solution[k] ? Nonogram.FILLED : Nonogram.EMPTY;
        if (game.genre === "loop")
            return info.solution[k] ? Loop.LINE : Loop.CROSS;
        return info.solution[k];
    };
    // A boucle side is wrong only when marked against the solution; a
    // blank side where no line goes needs no hint.
    const missing = k => game.genre === "loop" ? info.solution[k] === 1 && game.cells[k] !== Loop.LINE : have(k) !== want(k);
    const have = k => game.genre === "sudoku" ? digitOf(game.cells[k]) : game.cells[k];
    const editable = k => game.genre !== "sudoku" || !info.given[k];
    let target = -1;
    if (selected >= 0 && selected < game.cells.length && editable(selected) && have(selected) !== want(selected))
        target = selected;
    for (let k = 0; k < game.cells.length && target < 0; k++)
        if (editable(k) && have(k) && have(k) !== want(k))
            target = k;
    for (let k = 0; k < game.cells.length && target < 0; k++)
        if (editable(k) && missing(k))
            target = k;
    if (target < 0)
        return move;
    if (game.genre === "sudoku")
        return sudokuPlace(game, target, want(target));
    if (game.genre === "hashi" && want(target) > 0) {
        // Bridges in the way of the revealed one are removed in the same move.
        for (const x of info.edges[target].crosses)
            change(game, move, x, 0);
    }
    change(game, move, target, want(target));
    return move;
}

function sudokuPlace(game, i, d) {
    const move = [];
    change(game, move, i, d);
    const bit = 1 << (d - 1 + NOTE_SHIFT);
    for (const j of Sudoku.PEERS[i])
        if (game.cells[j] & bit)
            change(game, move, j, game.cells[j] & ~bit);
    return move;
}

// Back to the start, as one move that can be undone.
export function restart(game) {
    const move = [];
    const fresh = create(game.genre, game.level, game.puzzle, game.daily);
    for (let k = 0; k < game.cells.length; k++)
        change(game, move, k, fresh.cells[k]);
    return move;
}

// Sudoku: every candidate written as a note in the empty cells.
export function sudokuAutoNotes(game) {
    const move = [];
    const values = sudokuValues(game);
    for (let i = 0; i < 81; i++) {
        if (values[i])
            continue;
        let notes = 0;
        for (let d = 1; d <= 9; d++)
            if (!Sudoku.PEERS[i].some(j => values[j] === d))
                notes |= 1 << (d - 1);
        change(game, move, i, notes << NOTE_SHIFT);
    }
    return move;
}

// Share of the puzzle done, 0 to 100, for the home tiles.
export function progress(game, info) {
    let done = 0, total = 0;
    if (game.genre === "sudoku") {
        for (let i = 0; i < 81; i++)
            if (!info.given[i]) {
                total++;
                if (digitOf(game.cells[i]))
                    done++;
            }
    } else if (game.genre === "nonogram") {
        for (let i = 0; i < game.cells.length; i++)
            if (info.solution[i]) {
                total++;
                if (game.cells[i] === Nonogram.FILLED)
                    done++;
            }
    } else if (game.genre === "loop") {
        for (let e = 0; e < game.cells.length; e++)
            if (info.solution[e]) {
                total++;
                if (game.cells[e] === Loop.LINE)
                    done++;
            }
    } else {
        const have = hashiCounts(game, info);
        for (let i = 0; i < have.length; i++) {
            total += info.islands[i].n;
            done += Math.min(have[i], info.islands[i].n);
        }
    }
    return total ? Math.round(100 * done / total) : 0;
}

// Stats: { "<genre>/<level>": { solved, best, total }, "<genre>/daily":
// { solved, streak, last } }. Returns a new object.
export function recordWin(stats, game, today) {
    const out = JSON.parse(JSON.stringify(stats || {}));
    const levelKey = genre(game.genre).levels[game.level].key;
    const key = game.genre + "/" + levelKey;
    const s = out[key] || { solved: 0, best: 0, total: 0 };
    s.solved++;
    s.total += game.elapsed;
    // A record needs a game solved without hints.
    if (!game.hints && (!s.best || game.elapsed < s.best))
        s.best = game.elapsed;
    if (game.hints)
        s.hinted = (s.hinted || 0) + 1;
    out[key] = s;
    if (game.daily) {
        const dk = game.genre + "/daily";
        const d = out[dk] || { solved: 0, streak: 0, last: "" };
        if (d.last !== game.daily) {
            d.solved++;
            d.streak = d.last && dayAfter(d.last) === game.daily ? d.streak + 1 : 1;
            d.last = game.daily;
        }
        out[dk] = d;
    }
    return out;
}

// "YYYY-MM-DD" of the day after.
export function dayAfter(date) {
    const p = date.split("-").map(Number);
    const d = new Date(Date.UTC(p[0], p[1] - 1, p[2] + 1));
    return d.toISOString().slice(0, 10);
}

export function minutes(seconds) {
    const m = Math.floor(seconds / 60);
    if (m < 60)
        return m + " min";
    return Math.floor(m / 60) + " h " + String(m % 60).padStart(2, "0");
}
