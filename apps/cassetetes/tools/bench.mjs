// Times the generators: node tools/bench.mjs [genre] [count]
import * as Rng from "../ui/logic/rng.mjs";
const genre = process.argv[2] || "sudoku";
const count = Number(process.argv[3] || 20);
const mod = await import(`../ui/logic/${genre}.mjs`);
for (let level = 0; level < mod.LEVELS.length; level++) {
    const times = [];
    let attempts = 0;
    for (let k = 0; k < count; k++) {
        const rnd = Rng.make(1000 * level + k);
        const t = performance.now();
        const p = mod.generate(level, rnd);
        times.push(performance.now() - t);
        attempts += p.attempts || 1;
    }
    times.sort((a, b) => a - b);
    const avg = times.reduce((a, b) => a + b, 0) / count;
    console.log(`${genre} ${mod.LEVELS[level].key}: avg ${avg.toFixed(1)} ms, median ${times[count >> 1].toFixed(1)}, max ${times[count - 1].toFixed(1)}, attempts/puzzle ${(attempts / count).toFixed(1)}`);
}
