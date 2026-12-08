// Puzzle generation off the UI thread. Request { id, genre, level, seed };
// answer { id, genre, level, seed, puzzle, ms }, or error instead of puzzle.
import * as Game from "./game.mjs";

WorkerScript.onMessage = function (m) {
    const start = Date.now();
    const out = { id: m.id, genre: m.genre, level: m.level, seed: m.seed };
    try {
        out.puzzle = Game.generate(m.genre, m.level, m.seed);
    } catch (e) {
        out.error = String(e);
    }
    out.ms = Date.now() - start;
    WorkerScript.sendMessage(out);
};
