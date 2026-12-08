// Loads ui/Engine.js and ui/Solver.js in node. They are QML JavaScript
// libraries: the .pragma and .import lines are dropped and the import is
// provided as a global.
import { readFileSync } from "node:fs";
import vm from "node:vm";

const dir = new URL("../ui/", import.meta.url);

function load(name, globals) {
    const src = readFileSync(new URL(name, dir), "utf8")
        .split("\n")
        .filter((l) => !l.startsWith(".pragma") && !l.startsWith(".import"))
        .join("\n");
    const ctx = vm.createContext({ ...globals });
    vm.runInContext(src, ctx, { filename: name });
    return ctx;
}

export const E = load("Engine.js", {});
export const S = load("Solver.js", { E });
