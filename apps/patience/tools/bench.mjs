// Solver benchmark: node tools/bench.mjs <variant> <deals> <budget> [draw]
// [json weights]. Prints the totals over deals 1..n.
import { E, S } from "./load.mjs";

const [variant, count, budget, draw, weights] = process.argv.slice(2);
if (weights)
    Object.assign(S.W, JSON.parse(weights));
let nodes = 0, won = 0, lost = 0, unknown = 0;
const t0 = Date.now();
for (let d = 1; d <= +count; d++) {
    const r = S.solveBest(E.newGame(variant, { draw: +(draw || 1) }, d), +budget, 0, true);
    nodes += r.nodes;
    if (r.path) won++;
    else if (r.complete) lost++;
    else unknown++;
}
console.log(JSON.stringify(S.W), "won", won, "lost", lost, "unknown", unknown, "nodes", nodes, "ms", Date.now() - t0);
