// Writes the bundled puzzle sets, used when the on-device stock is empty:
// node tools/bundle.mjs [count]. Seeds are fixed, so the output is stable.
import { writeFileSync, mkdirSync } from "node:fs";
import * as Game from "../ui/logic/game.mjs";

const count = Number(process.argv[2] || 60);
const dir = new URL("../ui/bundle/", import.meta.url);
mkdirSync(dir, { recursive: true });
for (const g of Game.GENRES)
    g.levels.forEach((lv, level) => {
        const list = [];
        for (let k = 0; k < count; k++)
            list.push(Game.generate(g.key, level, 0x5eed0000 + level * 1000 + k));
        writeFileSync(new URL(`${g.key}-${lv.key}.json`, dir), JSON.stringify(list) + "\n");
        console.log(g.key, lv.key, list.length);
    });
