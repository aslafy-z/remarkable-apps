// Bulk checks run by `mise run test` under Node, where they are fast:
// deeper perft counts, and every bundled puzzle replayed with the app's
// own rules (ui/Chess.js, ui/Logic.js).
"use strict";
const fs = require("fs");
const path = require("path");
const { load } = require("./load-chess");

const Chess = load("Chess.js");
const Themes = load("Themes.js");
let failures = 0;
function fail(msg) { failures++; if (failures < 30) console.error("FAIL " + msg); }

const PERFT = [
    ["rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", [20, 400, 8902, 197281]],
    ["r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", [48, 2039, 97862]],
    ["8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", [14, 191, 2812, 43238]],
    ["r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", [6, 264, 9467]],
    ["rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", [44, 1486, 62379]],
    ["r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10", [46, 2079, 89890]],
];
for (const [fen, counts] of PERFT) {
    const pos = Chess.parseFen(fen);
    counts.forEach((want, i) => {
        const got = Chess.perft(pos, i + 1);
        if (got !== want) fail(`perft ${fen} depth ${i + 1}: ${got}, want ${want}`);
    });
}
console.log("perft: " + PERFT.length + " positions");

const codes = {};
for (const t of Themes.list) codes[t.key] = t.code;
const MATE = { [codes.mateIn1]: 1, [codes.mateIn2]: 2, [codes.mateIn3]: 3 };
const dataDir = path.join(__dirname, "..", "data");
const seen = new Set();
let total = 0;
for (let band = Themes.FIRST_BAND; band <= Themes.LAST_BAND; band++) {
    const name = "r" + String(band).padStart(2, "0") + ".txt";
    const lines = fs.readFileSync(path.join(dataDir, name), "utf8").split("\n").filter(Boolean);
    if (lines.length !== Themes.bandCounts[band - Themes.FIRST_BAND]) fail(`${name}: ${lines.length} lines, Themes.js says ${Themes.bandCounts[band - Themes.FIRST_BAND]}`);
    if (lines.length > Themes.BAND_SIZE) fail(`${name}: more than BAND_SIZE puzzles`);
    for (const line of lines) {
        total++;
        const [id, fen, moves, rating, themeCodes] = line.split("|");
        if (seen.has(id)) fail(`${id}: duplicate`);
        seen.add(id);
        if (Math.floor(Number(rating) / 100) !== band) fail(`${id}: rating ${rating} in ${name}`);
        const list = moves.split(" ");
        if (list.length < 2 || list.length % 2) fail(`${id}: ${list.length} moves, expected an even count`);
        let pos;
        try { pos = Chess.parseFen(fen + " 0 1"); } catch (e) { fail(`${id}: ${e.message}`); continue; }
        let ok = true;
        for (const uci of list) {
            const m = Chess.findUci(pos, uci);
            if (!m) { fail(`${id}: illegal ${uci} in ${Chess.toFen(pos)}`); ok = false; break; }
            pos = Chess.play(pos, m);
        }
        if (!ok) continue;
        for (const c of themeCodes) {
            if (MATE[c] === undefined) continue;
            if (!Chess.isCheckmate(pos)) fail(`${id}: mate theme but the line does not end in mate`);
            if (list.length / 2 !== MATE[c]) fail(`${id}: mate in ${MATE[c]} with ${list.length / 2} player moves`);
        }
    }
}
console.log(`puzzles: ${total} replayed`);
if (failures) {
    console.error(failures + " failure(s)");
    process.exit(1);
}
