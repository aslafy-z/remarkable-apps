import QtQuick 2.15
import QtTest 1.15
import "../ui/Engine.js" as E

// Rules of each variant, on hand-built positions and on real deals.
TestCase {
    name: "Rules"

    // Card id of rank r and suit s in a 52-card game.
    function card(g, r, s) {
        for (let c = 0; c < g.n; c++)
            if (g.rank[c] === r && g.suit[c] === s)
                return c;
        return -1;
    }

    // Empties every pile, then lays out piles from a description
    // { pileIndex: [[rank, suit, up], ...] }. Cards not listed go to the
    // foundations or the stock so that the game stays consistent.
    function setup(g, layout) {
        for (let p = 0; p < g.piles.length; p++)
            g.piles[p] = [];
        const used = {};
        for (const key in layout) {
            const p = +key;
            for (const spec of layout[key]) {
                let c = -1;
                for (let id = 0; id < g.n; id++)
                    if (!used[id] && g.rank[id] === spec[0] && g.suit[id] === spec[1]) {
                        c = id;
                        break;
                    }
                used[c] = true;
                g.up[c] = spec[2] !== false;
                g.piles[p].push(c);
            }
        }
        const rest = g.stock >= 0 ? g.stock : g.cells[0];
        for (let id = 0; id < g.n; id++)
            if (!used[id]) {
                g.up[id] = false;
                if (g.stock >= 0)
                    g.piles[rest].push(id);
            }
        return g;
    }

    function names(g, p) {
        return g.piles[p].map(c => E.cardName(g, c)).join(" ");
    }

    function test_freecellDealOneMatchesTheClassicGame() {
        const g = E.newGame(E.FREECELL, {}, 1);
        compare(g.tabs.map(p => E.cardName(g, g.piles[p][0])).join(" "), "V♦ 2♦ 9♥ V♣ 5♦ 7♥ 7♣ 5♥");
        compare(g.tabs.map(p => g.piles[p].length).join(","), "7,7,7,7,6,6,6,6");
        compare(E.cardName(g, E.top(g, g.tabs[0])), "6♠");
        verify(g.up.every(u => u));
    }

    function test_klondikeDeal() {
        const g = E.newGame(E.KLONDIKE, { draw: 1 }, 42);
        compare(g.tabs.map(p => g.piles[p].length).join(","), "1,2,3,4,5,6,7");
        compare(g.piles[g.stock].length, 24);
        for (const p of g.tabs) {
            const pile = g.piles[p];
            verify(g.up[pile[pile.length - 1]]);
            for (let i = 0; i < pile.length - 1; i++)
                verify(!g.up[pile[i]]);
        }
        // Same seed, same deal.
        compare(E.positionKey(E.newGame(E.KLONDIKE, { draw: 1 }, 42)), E.positionKey(g));
        verify(E.positionKey(E.newGame(E.KLONDIKE, { draw: 1 }, 43)) !== E.positionKey(g));
    }

    function test_spiderDeal_data() {
        return [{ tag: "1 suit", suits: 1, count: 1 }, { tag: "2 suits", suits: 2, count: 2 }, { tag: "4 suits", suits: 4, count: 4 }];
    }

    function test_spiderDeal(data) {
        const g = E.newGame(E.SPIDER, { suits: data.suits }, 7);
        compare(g.n, 104);
        compare(g.tabs.map(p => g.piles[p].length).join(","), "6,6,6,6,5,5,5,5,5,5");
        compare(g.piles[g.stock].length, 50);
        const suits = {};
        for (let c = 0; c < 104; c++)
            suits[g.suit[c]] = (suits[g.suit[c]] || 0) + 1;
        compare(Object.keys(suits).length, data.count);
        for (const s in suits)
            compare(suits[s], 104 / data.count);
    }

    function test_klondikeColumnsAlternateAndKingsOnly() {
        const g = E.newGame(E.KLONDIKE, { draw: 1 }, 1);
        const t = g.tabs;
        setup(g, { [t[0]]: [[8, 1]], [t[1]]: [[7, 0]], [t[2]]: [[7, 3]], [t[3]]: [], [t[4]]: [[13, 2]], [t[5]]: [[5, 0, false], [12, 1]] });
        verify(E.canMove(g, t[1], t[0], 1), "black 7 on red 8");
        verify(!E.canMove(g, t[2], t[0], 1), "red 7 not on red 8");
        verify(!E.canMove(g, t[1], t[3], 1), "only a king on an empty column");
        verify(E.canMove(g, t[4], t[3], 1), "king on an empty column");
        // Moving the queen turns the card below face up, and undo turns it back.
        const m = E.makeMove(g, t[5], t[4], 1);
        compare(m[4], 1);
        E.apply(g, m);
        verify(g.up[E.top(g, t[5])]);
        E.undo(g, m);
        verify(!g.up[g.piles[t[5]][0]]);
        compare(names(g, t[5]), "5♠ D♥");
    }

    function test_foundationsBuildUpBySuit() {
        const g = E.newGame(E.KLONDIKE, { draw: 1 }, 1);
        const t = g.tabs, f = g.found;
        setup(g, { [t[0]]: [[1, 1]], [t[1]]: [[2, 1]], [t[2]]: [[2, 0]] });
        verify(!E.canMove(g, t[1], f[0], 1), "a two does not start a foundation");
        verify(E.canMove(g, t[0], f[0], 1));
        E.apply(g, E.makeMove(g, t[0], f[0], 1));
        verify(E.canMove(g, t[1], f[0], 1), "2 of hearts on the ace of hearts");
        verify(!E.canMove(g, t[2], f[0], 1), "2 of spades not on the ace of hearts");
        compare(E.foundationFor(g, t[1]), f[0]);
        // Klondike lets a card come back from a foundation, FreeCell does not.
        verify(E.canPick(g, f[0], 1));
        const fc = E.newGame(E.FREECELL, {}, 1);
        fc.piles[fc.found[0]].push(fc.piles[fc.tabs[0]].pop());
        verify(!E.canPick(fc, fc.found[0], 1));
    }

    function test_klondikeDrawAndRecycle_data() {
        return [{ tag: "draw 1", draw: 1, first: 1 }, { tag: "draw 3", draw: 3, first: 3 }];
    }

    function test_klondikeDrawAndRecycle(data) {
        const g = E.newGame(E.KLONDIKE, { draw: data.draw }, 3);
        const before = E.positionKey(g);
        const m = E.stockMove(g);
        compare(m[0], E.DRAW);
        compare(m[1], data.first);
        const stockTop = E.top(g, g.stock);
        E.apply(g, m);
        compare(E.top(g, g.waste), g.piles[g.waste][g.piles[g.waste].length - 1]);
        compare(g.piles[g.waste][0], stockTop, "the first card drawn lies at the bottom of the waste");
        verify(g.piles[g.waste].every(c => g.up[c]));
        // Draw the whole stock, then the stock action recycles the waste.
        let moves = [m];
        let next;
        while ((next = E.stockMove(g))[0] === E.DRAW) {
            E.apply(g, next);
            moves.push(next);
        }
        compare(next[0], E.RECYCLE);
        compare(next[1], 24);
        E.apply(g, next);
        moves.push(next);
        compare(g.piles[g.stock].length, 24);
        verify(g.piles[g.stock].every(c => !g.up[c]));
        for (let i = moves.length - 1; i >= 0; i--)
            E.undo(g, moves[i]);
        compare(E.positionKey(g), before);
    }

    function test_drawThreeLeavesTheWasteToThePlayer() {
        const g = E.newGame(E.KLONDIKE, { draw: 3 }, 1);
        setup(g, { [g.waste]: [[1, 0]], [g.tabs[0]]: [[1, 1]] });
        const group = E.play(g, E.makeMove(g, g.tabs[0], g.found[0], 1), true);
        compare(group.length, 1, "the ace of spades stays on the waste");
        const g1 = E.newGame(E.KLONDIKE, { draw: 1 }, 1);
        setup(g1, { [g1.waste]: [[1, 0]], [g1.tabs[0]]: [[1, 1]] });
        compare(E.play(g1, E.makeMove(g1, g1.tabs[0], g1.found[0], 1), true).length, 2, "draw 1 sends it up");
    }

    function test_safeAutoMoves() {
        const g = E.newGame(E.FREECELL, {}, 1);
        const t = g.tabs, f = g.found;
        // Hearts at 2, spades at 1, clubs at 1, diamonds empty.
        setup(g, { [f[0]]: [[1, 1], [2, 1]], [f[1]]: [[1, 0]], [f[2]]: [[1, 2]], [t[0]]: [[3, 1]], [t[1]]: [[2, 0]], [t[2]]: [[1, 3]] });
        verify(E.isSafe(g, card(g, 2, 0), E.foundRanks(g)), "twos are always safe");
        verify(!E.isSafe(g, card(g, 3, 1), E.foundRanks(g)), "3 of hearts may still hold a black 2");
        const group = E.play(g, E.makeMove(g, t[2], f[3], 1), true);
        // The ace of diamonds, then the 2 of spades; the 3 of hearts waits
        // for the 2 of clubs.
        compare(group.length, 2);
        compare(E.cardName(g, E.top(g, f[1])), "2♠");
        compare(g.piles[t[0]].length, 1);
        E.undoGroup(g, group);
        compare(E.cardName(g, E.top(g, t[1])), "2♠");
    }

    function test_freecellCapacity() {
        const g = E.newGame(E.FREECELL, {}, 1);
        const t = g.tabs, c = g.cells;
        // A run of five (9 down to 5) on column 0, a red 10 on column 1.
        setup(g, {
            [t[0]]: [[9, 0], [8, 1], [7, 2], [6, 3], [5, 0]], [t[1]]: [[10, 1]],
            [t[2]]: [[13, 0]], [t[3]]: [[13, 1]], [t[4]]: [[13, 2]], [t[5]]: [[13, 3]], [t[6]]: [], [t[7]]: [],
            [c[0]]: [[12, 0]], [c[1]]: [[12, 1]]
        });
        // 2 free cells, 2 empty columns: (2 + 1) * 4 = 12.
        compare(E.capacity(g, t[1]), 12);
        // Onto an empty column, the other empty column only: (2 + 1) * 2.
        compare(E.capacity(g, t[6]), 6);
        verify(E.canMove(g, t[0], t[1], 5));
        verify(E.runOK(g, t[0], 5));
        g.piles[c[2]].push(card(g, 12, 2));
        g.piles[c[3]].push(card(g, 12, 3));
        g.piles[t[7]].push(card(g, 11, 0));
        // No free cell, one empty column: 2.
        compare(E.capacity(g, t[1]), 2);
        verify(!E.canMove(g, t[0], t[1], 5), "five cards need more room");
        verify(!E.canMove(g, g.found[0], t[6], 1) || g.piles[g.found[0]].length === 0);
    }

    function test_freecellCellsHoldOneCard() {
        const g = E.newGame(E.FREECELL, {}, 1);
        const t = g.tabs, c = g.cells;
        verify(E.canMove(g, t[0], c[0], 1));
        verify(!E.canMove(g, t[0], c[0], 2));
        E.apply(g, E.makeMove(g, t[0], c[0], 1));
        verify(!E.canMove(g, t[1], c[0], 1), "an occupied cell");
        compare(E.bestTarget(g, c[0], 1) === c[1], false, "a cell card never goes to another cell");
    }

    function test_bestTargetOrder() {
        const g = E.newGame(E.FREECELL, {}, 1);
        const t = g.tabs, f = g.found, c = g.cells;
        setup(g, { [t[0]]: [[5, 0], [1, 1]], [t[1]]: [[9, 0], [6, 3]], [t[2]]: [], [t[3]]: [[9, 2], [7, 2]] });
        compare(E.bestTarget(g, t[0], 1), f[0], "an ace goes up first");
        E.apply(g, E.makeMove(g, t[0], f[0], 1));
        compare(E.bestTarget(g, t[0], 1), t[1], "5 of spades onto the 6 of diamonds");
        compare(E.bestTarget(g, t[3], 1), c[0], "a free cell before an empty column");
        g.piles[c[0]].push(g.piles[t[1]].shift());
        g.piles[c[1]].push(g.piles[t[1]].shift());
        g.piles[c[2]].push(card(g, 12, 0));
        g.piles[c[3]].push(card(g, 13, 1));
        compare(E.bestTarget(g, t[3], 1), t[1], "then the first empty column");
        compare(E.bestTarget(g, c[3], 1), t[1], "a cell card to an empty column");
    }

    function test_spiderRunsAndDeals() {
        const g = E.newGame(E.SPIDER, { suits: 2 }, 1);
        const t = g.tabs;
        const layout = {};
        layout[t[0]] = [[9, 0, false], [8, 0], [7, 0], [6, 1]];
        layout[t[1]] = [[10, 1]];
        layout[t[2]] = [[9, 1]];
        layout[t[3]] = [[7, 1]];
        for (let i = 4; i < 10; i++)
            layout[t[i]] = [[13, i % 2]];
        setup(g, layout);
        verify(!E.runOK(g, t[0], 3), "a run of mixed suits does not move");
        verify(E.canMove(g, t[0], t[3], 1), "any suit may go on the next rank");
        verify(E.canMove(g, t[2], t[1], 1));
        verify(!E.canMove(g, t[0], g.found[0], 1), "Spider foundations only take whole runs");
        compare(E.maxRun(g, t[0]), 1);
        // A deal needs every column filled.
        verify(E.stockMove(g) !== null);
        g.piles[t[3]].length = 0;
        compare(E.stockMove(g), null);
    }

    function test_spiderCompletedRunLeaves() {
        const g = E.newGame(E.SPIDER, { suits: 1 }, 1);
        const t = g.tabs;
        const layout = {};
        const run = [[5, 0, false]];
        for (let r = 13; r >= 2; r--)
            run.push([r, 0]);
        layout[t[0]] = run;
        layout[t[1]] = [[1, 0]];
        for (let i = 2; i < 10; i++)
            layout[t[i]] = [[13, 0]];
        setup(g, layout);
        const group = E.play(g, E.makeMove(g, t[1], t[0], 1), false);
        compare(group.length, 2);
        compare(group[1][0], E.MOVE);
        compare(group[1][3], 13);
        compare(group[1][4], 1, "the card under the run turns face up");
        compare(g.piles[g.found[0]].length, 13);
        compare(g.piles[t[0]].length, 1);
        verify(g.up[g.piles[t[0]][0]]);
        E.undoGroup(g, group);
        compare(g.piles[t[0]].length, 13);
        compare(g.piles[t[1]].length, 1);
        verify(!g.up[g.piles[t[0]][0]]);
    }

    function test_spiderDealIsUndone() {
        const g = E.newGame(E.SPIDER, { suits: 4 }, 5);
        const before = E.positionKey(g);
        const m = E.stockMove(g);
        compare(m[1], 10);
        E.apply(g, m);
        compare(g.piles[g.stock].length, 40);
        verify(g.tabs.every(p => g.up[E.top(g, p)]));
        E.undo(g, m);
        compare(E.positionKey(g), before);
    }

    // The move list matches a brute-force scan of every source, length and
    // target, apart from the duplicates it leaves out on purpose.
    function test_legalMovesMatchBruteForce() {
        for (const variant of [E.KLONDIKE, E.FREECELL, E.SPIDER]) {
            const r = E.rng(99);
            for (let seed = 1; seed <= 6; seed++) {
                const g = E.newGame(variant, { draw: 1, suits: 2 }, seed);
                for (let step = 0; step < 40; step++) {
                    const fast = E.legalMoves(g).map(m => m.join(",")).sort();
                    const slow = [];
                    for (let from = 0; from < g.piles.length; from++)
                        for (let n = 1; n <= g.piles[from].length; n++)
                            for (let to = 0; to < g.piles.length; to++)
                                if (E.canMove(g, from, to, n))
                                    slow.push([from, to, n]);
                    for (const m of fast)
                        verify(slow.some(s => s.join(",") === m), variant + " move " + m + " is legal");
                    for (const s of slow) {
                        const dest = g.piles[s[1]];
                        // Empty targets are listed once per kind.
                        const dup = dest.length === 0;
                        if (!dup)
                            verify(fast.indexOf(s.join(",")) >= 0, variant + " lists " + s);
                    }
                    if (!fast.length)
                        break;
                    const pick = fast[Math.floor(r() * fast.length)].split(",").map(Number);
                    E.play(g, E.makeMove(g, pick[0], pick[1], pick[2]), false);
                }
            }
        }
    }

    function test_winDetection() {
        const g = E.newGame(E.FREECELL, {}, 1);
        verify(!E.isWon(g));
        for (let p of g.tabs.concat(g.cells))
            g.piles[p] = [];
        for (let s = 0; s < 4; s++) {
            g.piles[g.found[s]] = [];
            for (let r = 1; r <= 13; r++)
                g.piles[g.found[s]].push(card(g, r, s));
        }
        verify(E.isWon(g));
    }
}
