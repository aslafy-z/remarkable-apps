// Generator, solver and rules tests: node --test tests/
import { test } from "node:test";
import assert from "node:assert/strict";
import * as Rng from "../ui/logic/rng.mjs";
import * as Sudoku from "../ui/logic/sudoku.mjs";
import * as Nonogram from "../ui/logic/nonogram.mjs";
import * as Hashi from "../ui/logic/hashi.mjs";
import * as Loop from "../ui/logic/loop.mjs";
import * as Game from "../ui/logic/game.mjs";
import { readFileSync, existsSync } from "node:fs";

const digits = s => s.split("").map(Number);

test("sudoku: singles-only grid grades as Facile", () => {
    // Project Euler problem 96, grid 01.
    const g = digits("003020600900305001001806400008102900700000008006708200002609500800203009005010300");
    const r = Sudoku.grade(g);
    assert.equal(r.solved, true);
    assert.equal(r.tier, 1);
    assert.equal(Sudoku.countSolutions(g, 2), 1);
});

test("sudoku: a puzzle beyond the techniques is not graded but still unique", () => {
    // Arto Inkala's 2012 puzzle needs chains this solver does not know.
    const g = digits("800000000003600000070090200050007000000045700000100030001000068008500010090000400");
    assert.equal(Sudoku.grade(g).solved, false);
    assert.equal(Sudoku.countSolutions(g, 2), 1);
});

test("sudoku: grid with two solutions is refused by the grader", () => {
    const sol = Sudoku.fullGrid(Rng.make(4));
    // Find two cells forming a swappable rectangle is hard; an almost empty
    // grid is enough to have many solutions.
    const g = new Array(81).fill(0);
    g[0] = sol[0];
    assert.equal(Sudoku.countSolutions(g, 2), 2);
    assert.equal(Sudoku.grade(g).solved, false);
});

test("sudoku: full grids are valid", () => {
    for (let s = 0; s < 20; s++) {
        const g = Sudoku.fullGrid(Rng.make(s));
        assert.equal(Sudoku.conflicts(g).length, 0);
        assert.equal(g.indexOf(0), -1);
    }
});

test("sudoku: every level generates unique puzzles of exactly that grade", () => {
    for (let level = 0; level < Sudoku.LEVELS.length; level++)
        for (let k = 0; k < 8; k++) {
            const p = Sudoku.generate(level, Rng.make(100 * level + k));
            const g = digits(p.givens);
            assert.equal(Sudoku.countSolutions(g, 2), 1, `level ${level} seed ${k}`);
            const r = Sudoku.grade(g);
            assert.equal(r.tier, level + 1, `level ${level} seed ${k}`);
            assert.equal(r.grid.join(""), p.solution);
            for (let i = 0; i < 81; i++)
                if (g[i])
                    assert.equal(g[i], Number(p.solution[i]));
        }
});

test("sudoku: easy puzzles keep at least 36 givens, harder ones fewer", () => {
    const easy = digits(Sudoku.generate(0, Rng.make(1)).givens).filter(x => x).length;
    const hard = digits(Sudoku.generate(3, Rng.make(1)).givens).filter(x => x).length;
    assert.ok(easy >= 36 && easy <= 38, `easy ${easy}`);
    assert.ok(hard < 32, `hard ${hard}`);
});

test("sudoku: generation is deterministic for a seed", () => {
    assert.deepEqual(Sudoku.generate(1, Rng.make(9)), Sudoku.generate(1, Rng.make(9)));
});

test("nonogram: line solver settles overlaps and contradictions", () => {
    const U = Nonogram.UNKNOWN, F = Nonogram.FILLED, E = Nonogram.EMPTY;
    // 3 in 5: the middle cell is forced.
    assert.deepEqual(Nonogram.solveLine([3], [U, U, U, U, U]), [U, U, F, U, U]);
    // 5 in 5: all filled.
    assert.deepEqual(Nonogram.solveLine([5], [U, U, U, U, U]), [F, F, F, F, F]);
    // 1 1 in 3: alternating.
    assert.deepEqual(Nonogram.solveLine([1, 1], [U, U, U]), [F, E, F]);
    // Empty clue: all empty.
    assert.deepEqual(Nonogram.solveLine([], [U, U]), [E, E]);
    // A known filled cell pins the block.
    assert.deepEqual(Nonogram.solveLine([2], [F, U, U, U]), [F, F, E, E]);
    // Impossible.
    assert.equal(Nonogram.solveLine([3], [U, E, U, U]), null);
    assert.equal(Nonogram.solveLine([], [F]), null);
});

test("nonogram: line solver matches brute force on random lines", () => {
    const rnd = Rng.make(3);
    for (let t = 0; t < 300; t++) {
        const n = 1 + Rng.int(rnd, 9);
        const truth = [];
        for (let i = 0; i < n; i++)
            truth.push(rnd() < 0.5);
        const clue = Nonogram.runs(truth);
        const line = truth.map(v => rnd() < 0.3 ? (v ? Nonogram.FILLED : Nonogram.EMPTY) : Nonogram.UNKNOWN);
        // Brute force: every line matching the clue and the known cells.
        const fits = [];
        for (let m = 0; m < (1 << n); m++) {
            const cand = [];
            for (let i = 0; i < n; i++)
                cand.push(!!(m & (1 << i)));
            if (!line.every((c, i) => c === Nonogram.UNKNOWN || (c === Nonogram.FILLED) === cand[i]))
                continue;
            const r = Nonogram.runs(cand);
            if (r.length === clue.length && r.every((x, k) => x === clue[k]))
                fits.push(cand);
        }
        const want = line.map((c, i) => {
            if (fits.every(f => f[i]))
                return Nonogram.FILLED;
            if (fits.every(f => !f[i]))
                return Nonogram.EMPTY;
            return Nonogram.UNKNOWN;
        });
        assert.deepEqual(Nonogram.solveLine(clue, line), want);
    }
});

test("nonogram: every size generates line-solvable pictures", () => {
    for (let level = 0; level < Nonogram.LEVELS.length; level++)
        for (let k = 0; k < 10; k++) {
            const p = Nonogram.generate(level, Rng.make(50 * level + k));
            assert.equal(p.size, Nonogram.LEVELS[level].size);
            const cells = p.solution.split("").map(c => c === "1");
            const c = Nonogram.clues(p.size, cells);
            const r = Nonogram.solve(p.size, c.rows, c.cols);
            assert.ok(r && r.solved);
            assert.equal(r.grid.map(v => v === Nonogram.FILLED ? "1" : "0").join(""), p.solution);
        }
});

test("nonogram: a picture with two solutions is not line-solvable", () => {
    // Diagonal 2x2: clues 1/1 both ways, also met by the other diagonal.
    const r = Nonogram.solve(2, [[1], [1]], [[1], [1]]);
    assert.equal(r.solved, false);
});

test("hashi: every level generates unique puzzles at its grade", () => {
    for (let level = 0; level < Hashi.LEVELS.length; level++) {
        const cfg = Hashi.LEVELS[level];
        for (let k = 0; k < (level === 3 ? 3 : 6); k++) {
            const p = Hashi.generate(level, Rng.make(70 * level + k));
            assert.equal(p.size, cfg.size);
            assert.equal(Hashi.countSolutions(p, 2), 1, `level ${level} seed ${k}`);
            const r = Hashi.solve(p);
            assert.ok(r.solved);
            assert.equal(r.tier, cfg.tier);
            assert.ok(r.trials >= cfg.trials);
            // Islands never touch: every bridge has a gap cell to tap.
            for (const a of p.islands)
                for (const b of p.islands)
                    assert.ok(Math.abs(a.r - b.r) + Math.abs(a.c - b.c) !== 1);
            assert.ok(Hashi.isSolved(p, Hashi.edges(p), r.bridges));
        }
    }
});

test("hashi: solver refuses an ambiguous square", () => {
    // Four islands of 3 on a square: doubles on the top and bottom sides
    // or on the left and right sides.
    const p = { size: 3, islands: [{ r: 0, c: 0, n: 3 }, { r: 0, c: 2, n: 3 }, { r: 2, c: 0, n: 3 }, { r: 2, c: 2, n: 3 }] };
    assert.equal(Hashi.countSolutions(p, 3), 2);
    assert.equal(Hashi.solve(p).solved, false);
});

test("hashi: a square of 2s has one answer, the loop", () => {
    // Two doubles would leave two separate pairs.
    const p = { size: 3, islands: [{ r: 0, c: 0, n: 2 }, { r: 0, c: 2, n: 2 }, { r: 2, c: 0, n: 2 }, { r: 2, c: 2, n: 2 }] };
    assert.equal(Hashi.countSolutions(p, 3), 1);
    const r = Hashi.solve(p);
    assert.ok(r.solved);
    assert.deepEqual(r.bridges, [1, 1, 1, 1]);
});

test("hashi: isolation rule forbids closing two islands of 1", () => {
    // 1 - 1 - ... must not pair the two ends off; the middle 2 takes both.
    const p = { size: 5, islands: [{ r: 0, c: 0, n: 1 }, { r: 0, c: 2, n: 2 }, { r: 0, c: 4, n: 1 }] };
    const r = Hashi.solve(p);
    assert.ok(r.solved);
    assert.deepEqual(r.bridges, [1, 1]);
});

test("game: sudoku keys, notes, peers and undo/redo", () => {
    const puzzle = Game.generate("sudoku", 0, 5);
    const game = Game.create("sudoku", 0, puzzle, "");
    const info = Game.derive(game);
    const i = info.given.indexOf(0);
    const d = info.solution[i];
    const peer = Sudoku.PEERS[i].find(j => !info.given[j]);
    Game.play(game, Game.sudokuKey(game, info, peer, d, true));
    assert.equal(Game.notesOf(game.cells[peer]), 1 << (d - 1));
    Game.play(game, Game.sudokuKey(game, info, i, d, false));
    assert.equal(Game.digitOf(game.cells[i]), d);
    // Placing d removed the note d from the peer, in the same move.
    assert.equal(Game.notesOf(game.cells[peer]), 0);
    Game.undo(game);
    assert.equal(game.cells[i], 0);
    assert.equal(Game.notesOf(game.cells[peer]), 1 << (d - 1));
    Game.redo(game);
    assert.equal(Game.digitOf(game.cells[i]), d);
    // Same key again clears; givens never change.
    Game.play(game, Game.sudokuKey(game, info, i, d, false));
    assert.equal(game.cells[i], 0);
    assert.deepEqual(Game.sudokuKey(game, info, info.given.findIndex(x => x), 1, false), []);
    // Filling the solution wins.
    for (let k = 0; k < 81; k++)
        game.cells[k] = info.solution[k];
    assert.ok(Game.isSolved(game, info));
    assert.equal(Game.check(game, info).length, 0);
});

test("game: sudoku conflicts", () => {
    const values = new Array(81).fill(0);
    values[0] = 5;
    values[8] = 5;
    values[40] = 5;
    assert.deepEqual(Sudoku.conflicts(values), [0, 8]);
});

test("game: logimage runs, paint semantics and win", () => {
    const puzzle = Game.generate("nonogram", 0, 8);
    const game = Game.create("nonogram", 0, puzzle, "");
    const info = Game.derive(game);
    assert.deepEqual(Game.nonogramRun(10, 0, 3), [0, 1, 2, 3]);
    assert.deepEqual(Game.nonogramRun(10, 23, 2), [23, 13, 3]);
    assert.deepEqual(Game.nonogramRun(10, 5, 5), [5]);
    Game.play(game, Game.nonogramPaint(game, [0, 1], Nonogram.EMPTY));
    // Filling over a cross leaves the cross.
    Game.play(game, Game.nonogramPaint(game, [2, 1, 0], Nonogram.FILLED));
    assert.deepEqual(game.cells.slice(0, 3), [2, 2, 1]);
    // Starting on a filled cell clears filled cells only.
    Game.play(game, Game.nonogramPaint(game, [2, 1], Nonogram.FILLED));
    assert.deepEqual(game.cells.slice(0, 3), [2, 2, 0]);
    // Starting on a cross, in fill mode, erases crosses.
    Game.play(game, Game.nonogramPaint(game, [1, 2], Nonogram.FILLED));
    assert.deepEqual(game.cells.slice(0, 3), [2, 0, 0]);
    Game.undo(game);
    Game.undo(game);
    Game.undo(game);
    Game.undo(game);
    assert.equal(game.cells.slice(0, 3).join(""), "000");
    for (let k = 0; k < game.cells.length; k++)
        game.cells[k] = info.solution[k] ? Nonogram.FILLED : 0;
    assert.ok(Game.nonogramLinesDone(game, info).every(x => x));
    assert.ok(Game.isSolved(game, info));
    assert.equal(Game.progress(game, info), 100);
});

test("game: ponts tap target, cycle, crossing and win", () => {
    // A plus sign: centre-less cross of two pairs that would cross.
    const puzzle = { size: 5, islands: [[0, 2, 1], [4, 2, 1], [2, 0, 1], [2, 4, 1]] };
    const game = Game.create("hashi", 0, puzzle, "");
    const info = Game.derive(game);
    assert.equal(info.edges.length, 2);
    const v = Game.hashiEdgeAt(game, info, 1, 2);
    assert.ok(v >= 0 && !info.edges[v].horizontal);
    // The centre lies on both pairs: a drag from an island decides.
    assert.equal(Game.hashiEdgeAt(game, info, 2, 2), -2);
    const h = Game.hashiEdgeFrom(info, Game.hashiIslandAt(info, 2, 0), 0, 1);
    assert.ok(info.edges[h].horizontal);
    assert.equal(Game.hashiEdgeFrom(info, Game.hashiIslandAt(info, 2, 0), 0, -1), -1);
    assert.equal(Game.hashiEdgeAt(game, info, 0, 0), -1);
    Game.play(game, Game.hashiCycle(game, info, v));
    // The vertical pair now holds the shared gap cell.
    assert.equal(Game.hashiEdgeAt(game, info, 2, 2), v);
    assert.deepEqual(Game.hashiCycle(game, info, h), []);
    assert.ok(Game.hashiBlocked(game, info, h));
    Game.play(game, Game.hashiCycle(game, info, v));
    Game.play(game, Game.hashiCycle(game, info, v));
    assert.equal(game.cells[v], 0);
});

test("game: ponts generated puzzle solves through moves", () => {
    const puzzle = Game.generate("hashi", 1, 12);
    const game = Game.create("hashi", 1, puzzle, "");
    const info = Game.derive(game);
    const sol = Hashi.solve(info.puzzle).bridges;
    assert.equal(Game.isSolved(game, info), false);
    for (let k = 0; k < sol.length; k++)
        for (let t = 0; t < sol[k]; t++)
            Game.play(game, Game.hashiCycle(game, info, k));
    assert.ok(Game.isSolved(game, info));
    assert.equal(Game.check(game, info).length, 0);
    assert.equal(Game.progress(game, info), 100);
});

test("game: hints, restart and auto notes", () => {
    for (const genre of ["sudoku", "nonogram", "hashi"]) {
        const game = Game.create(genre, 1, Game.generate(genre, 1, 21), "");
        const info = Game.derive(game);
        let n = 0;
        while (!Game.isSolved(game, info)) {
            const move = Game.hint(game, info, -1);
            assert.ok(move.length > 0, genre);
            Game.play(game, move);
            assert.ok(++n < 1000);
        }
        Game.play(game, Game.restart(game));
        assert.deepEqual(game.cells, Game.create(genre, 1, game.puzzle, "").cells);
        Game.undo(game);
        assert.ok(Game.isSolved(game, info));
    }
    // A wrong ponts bridge is what a hint fixes first.
    const g = Game.create("hashi", 0, Game.generate("hashi", 0, 2), "");
    const info = Game.derive(g);
    const wrong = info.solution.findIndex(x => x < 2);
    Game.play(g, [wrong, 0, info.solution[wrong] + 1]);
    assert.deepEqual(Game.check(g, info), [wrong]);
    const move = Game.hint(g, info, -1);
    assert.deepEqual(move.slice(0, 3), [wrong, info.solution[wrong] + 1, info.solution[wrong]]);
    const s = Game.create("sudoku", 0, Game.generate("sudoku", 0, 2), "");
    Game.play(s, Game.sudokuAutoNotes(s));
    const si = Game.derive(s);
    const empty = si.given.indexOf(0);
    assert.ok(Game.notesOf(s.cells[empty]) & (1 << (si.solution[empty] - 1)));
});

test("game: stats, daily streak and time format", () => {
    let stats = {};
    const g = { genre: "sudoku", level: 2, elapsed: 600, daily: "" };
    stats = Game.recordWin(stats, g);
    stats = Game.recordWin(stats, { genre: "sudoku", level: 2, elapsed: 400, daily: "" });
    assert.deepEqual(stats["sudoku/difficile"], { solved: 2, best: 400, total: 1000 });
    stats = Game.recordWin(stats, { genre: "sudoku", level: 2, elapsed: 100, daily: "", hints: 2 });
    assert.deepEqual(stats["sudoku/difficile"], { solved: 3, best: 400, total: 1100, hinted: 1 });
    stats = Game.recordWin(stats, { genre: "hashi", level: 1, elapsed: 60, daily: "2026-12-31" });
    stats = Game.recordWin(stats, { genre: "hashi", level: 1, elapsed: 60, daily: "2027-01-01" });
    stats = Game.recordWin(stats, { genre: "hashi", level: 1, elapsed: 60, daily: "2027-01-01" });
    assert.deepEqual(stats["hashi/daily"], { solved: 2, streak: 2, last: "2027-01-01" });
    stats = Game.recordWin(stats, { genre: "hashi", level: 1, elapsed: 60, daily: "2027-01-03" });
    assert.equal(stats["hashi/daily"].streak, 1);
    assert.equal(Game.dayAfter("2028-02-28"), "2028-02-29");
    assert.equal(Game.minutes(59), "0 min");
    assert.equal(Game.minutes(3725), "1 h 02");
});

test("game: daily seeds differ per genre and day, and are stable", () => {
    assert.equal(Game.dailySeed("2026-12-04", "sudoku"), Game.dailySeed("2026-12-04", "sudoku"));
    assert.notEqual(Game.dailySeed("2026-12-04", "sudoku"), Game.dailySeed("2026-12-05", "sudoku"));
    assert.notEqual(Game.dailySeed("2026-12-04", "sudoku"), Game.dailySeed("2026-12-04", "hashi"));
});

test("game: a saved game survives a JSON round trip", () => {
    const game = Game.create("nonogram", 1, Game.generate("nonogram", 1, 3), "2026-12-04");
    const info = Game.derive(game);
    Game.play(game, Game.nonogramPaint(game, [0, 1, 2], Nonogram.FILLED));
    const back = JSON.parse(JSON.stringify(game));
    assert.deepEqual(back, game);
    Game.undo(back);
    assert.equal(back.cells.slice(0, 3).join(""), "000");
    assert.equal(Game.isSolved(back, info), false);
});

const loopClues = p => p.clues.split("").map(c => c === "." ? -1 : Number(c));

test("boucle: every level generates unique puzzles at its grade", () => {
    for (let level = 0; level < Loop.LEVELS.length; level++) {
        const cfg = Loop.LEVELS[level];
        for (let k = 0; k < (level >= 2 ? 2 : 5); k++) {
            const p = Loop.generate(level, Rng.make(90 * level + k));
            assert.equal(p.w, cfg.w);
            const q = { w: p.w, h: p.h, clues: loopClues(p) };
            assert.equal(Loop.countSolutions(q, 2), 1, `level ${level} seed ${k}`);
            const r = Loop.solve(q);
            assert.ok(r.solved);
            assert.equal(r.tier, cfg.tier);
            assert.ok(r.trials >= cfg.trials);
            assert.equal(r.edges.map(v => v === Loop.LINE ? "1" : "0").join(""), p.solution);
            assert.ok(Loop.isLoop(Loop.shape(p.w, p.h), p.solution.split("").map(Number)));
        }
    }
});

test("boucle: a 1 x 1 grid with a 4 is the square, two 1 x 2 with 3s too", () => {
    const one = Loop.solve({ w: 1, h: 1, clues: [4] });
    assert.ok(one.solved);
    assert.deepEqual(one.edges, [1, 1, 1, 1]);
    const two = Loop.solve({ w: 2, h: 1, clues: [3, 3] });
    assert.ok(two.solved);
    // Top and bottom rows of two sides each, outer verticals, no middle.
    const s = Loop.shape(2, 1);
    assert.equal(two.edges[s.vEdge(0, 1)], Loop.CROSS);
});

test("boucle: refuses two loops and an ambiguous grid", () => {
    const s = Loop.shape(3, 1);
    const edges = new Array(s.edges).fill(0);
    // Unit squares around cells 0 and 2: two loops.
    for (const c of [0, 2])
        for (const e of s.cellEdges[c])
            edges[e] = Loop.LINE;
    assert.equal(Loop.isLoop(s, edges), false);
    // No clue at all on 2 x 2: many loops.
    assert.equal(Loop.solve({ w: 2, h: 2, clues: [-1, -1, -1, -1] }).solved, false);
    assert.ok(Loop.countSolutions({ w: 2, h: 2, clues: [-1, -1, -1, -1] }, 3) >= 2);
});

test("game: boucle taps, paths, clues and win", () => {
    const puzzle = Game.generate("loop", 0, 4);
    const game = Game.create("loop", 0, puzzle, "");
    const info = Game.derive(game);
    const s = info.shape;
    // Near the top side of cell (0, 0), then near its left side.
    assert.equal(Game.loopEdgeAt(info, 0.5, 0.1), s.hEdge(0, 0));
    assert.equal(Game.loopEdgeAt(info, 0.1, 0.5), s.vEdge(0, 0));
    assert.equal(Game.loopEdgeAt(info, 9, 9), -1);
    const e = s.hEdge(0, 0);
    Game.play(game, Game.loopCycle(game, e));
    assert.equal(game.cells[e], Loop.LINE);
    Game.play(game, Game.loopCycle(game, e));
    assert.equal(game.cells[e], Loop.CROSS);
    Game.play(game, Game.loopCycle(game, e));
    assert.equal(game.cells[e], 0);
    // A drag from dot (0,0) to dot (0,2): two sides.
    const a = Game.loopVertexAt(info, 0.1, 0.1, 0.3), b = Game.loopVertexAt(info, 1, 0, 0.3), c = Game.loopVertexAt(info, 2, 0, 0.3);
    const path = [Game.loopEdgeBetween(info, a, b), Game.loopEdgeBetween(info, b, c)];
    assert.deepEqual(path, [s.hEdge(0, 0), s.hEdge(0, 1)]);
    assert.equal(Game.loopVertexAt(info, 0.5, 0.5, 0.3), -1);
    // A jump over a dot along a line gives both sides; off-line nothing.
    assert.deepEqual(Game.loopStraight(info, a, c), path);
    assert.deepEqual(Game.loopStraight(info, c, a), path.slice().reverse());
    assert.deepEqual(Game.loopStraight(info, a, Game.loopVertexAt(info, 1, 1, 0.3)), []);
    Game.play(game, Game.loopPath(game, path));
    assert.equal(game.cells[path[1]], Loop.LINE);
    // Starting on a line erases.
    Game.play(game, Game.loopPath(game, path));
    assert.equal(game.cells[path[1]], 0);
    // The solution drawn wins, crosses or not.
    for (let k = 0; k < game.cells.length; k++)
        game.cells[k] = info.solution[k] ? Loop.LINE : 0;
    assert.ok(Game.isSolved(game, info));
    assert.ok(Game.loopCluesDone(game, info).every((d, i) => d || info.clues[i] <= 0));
    assert.equal(Game.progress(game, info), 100);
    game.cells[path[0]] = game.cells[path[0]] === Loop.LINE ? Loop.CROSS : Loop.LINE;
    assert.equal(Game.isSolved(game, info), false);
    assert.deepEqual(Game.check(game, info), [path[0]]);
});

test("game: boucle hints lead to the solution", () => {
    const game = Game.create("loop", 1, Game.generate("loop", 1, 6), "");
    const info = Game.derive(game);
    game.cells[0] = info.solution[0] ? Loop.CROSS : Loop.LINE;
    let n = 0;
    while (!Game.isSolved(game, info)) {
        const move = Game.hint(game, info, -1);
        assert.ok(move.length);
        Game.play(game, move);
        assert.ok(++n < 500);
    }
});

test("bundles: present for every level and valid", () => {
    for (const g of Game.GENRES)
        g.levels.forEach((lv, level) => {
            const file = new URL(`../ui/bundle/${g.key}-${lv.key}.json`, import.meta.url);
            assert.ok(existsSync(file), file.pathname);
            const list = JSON.parse(readFileSync(file, "utf8"));
            assert.ok(list.length >= 100, `${g.key} ${lv.key}: ${list.length}`);
            // Spot check: the first and last puzzles are complete and solvable.
            for (const p of [list[0], list[list.length - 1]]) {
                const game = Game.create(g.key, level, p, "");
                const info = Game.derive(game);
                if (g.key === "sudoku") {
                    assert.equal(Sudoku.countSolutions(info.given, 2), 1);
                    assert.equal(Sudoku.grade(info.given).tier, level + 1);
                } else if (g.key === "nonogram") {
                    assert.ok(Nonogram.solve(info.size, info.rows, info.cols).solved);
                } else if (g.key === "hashi") {
                    assert.equal(Hashi.solve(info.puzzle).tier, Hashi.LEVELS[level].tier);
                } else {
                    const r = Loop.solve({ w: info.w, h: info.h, clues: info.clues });
                    assert.ok(r.solved);
                    assert.equal(r.tier, Loop.LEVELS[level].tier);
                }
            }
        });
});
