import QtQuick 2.15
import QtTest 1.15
import "../ui/Engine.js" as E
import "../ui/Solver.js" as S
import "../ui/Deals.js" as Deals

// Solvers, hints and the offline deal lists.
TestCase {
    name: "Solver"

    // Plays a solver path through the same checks as the UI and returns the
    // final game.
    function replayPath(g, path) {
        for (const step of path) {
            if (step[0] < 0) {
                verify(E.stockMove(g) !== null, "stock step allowed");
            } else {
                verify(E.canMove(g, step[0], step[1], step[2]), "step " + step + " is legal");
            }
            verify(S.playStep(g, step, true) !== null);
        }
        return g;
    }

    function test_freecellDealsAreWon_data() {
        return [1, 2, 3, 7, 10].map(d => ({ tag: "deal " + d, deal: d }));
    }

    function test_freecellDealsAreWon(data) {
        const g = E.newGame(E.FREECELL, {}, data.deal);
        const res = S.solveBest(g, 30000, 0, true);
        verify(res.path !== null, "solved");
        const before = E.positionKey(g);
        replayPath(g, res.path);
        verify(E.isWon(g));
        verify(before !== E.positionKey(g));
    }

    function test_solveLeavesTheGameUntouched() {
        const g = E.newGame(E.KLONDIKE, { draw: 1 }, 2);
        const key = E.positionKey(g);
        S.solve(g, 2000, 0, true);
        S.solveBest(g, 2000, 0, true);
        compare(E.positionKey(g), key);
    }

    function test_klondikeWinnableSeedsAreWon_data() {
        return [
            { tag: "draw 1", draw: 1, list: Deals.klondike1 },
            { tag: "draw 3", draw: 3, list: Deals.klondike3 }
        ];
    }

    function test_klondikeWinnableSeedsAreWon(data) {
        verify(data.list.length >= 3);
        // The first listed seeds are won again by either search.
        for (let i = 0; i < 2; i++) {
            const g = E.newGame(E.KLONDIKE, { draw: data.draw }, data.list[i]);
            let res = S.solveBest(g, 30000, 0, true);
            if (!res.path)
                res = S.solve(g, 120000, 0, true);
            verify(res.path !== null, "seed " + data.list[i] + " won");
            replayPath(g, res.path);
            verify(E.isWon(g));
        }
    }

    function test_freecellSkipList() {
        compare(Deals.freecellCount, 32000);
        verify(Deals.freecellSkip.indexOf(11982) >= 0, "the one deal known to have no solution is skipped");
        verify(Deals.freecellSkip.length < 100, "the solver wins nearly every deal");
    }

    // A position with no way forward: the search proves it lost.
    function test_lostPositionIsReported() {
        const g = E.newGame(E.FREECELL, {}, 1);
        // Four kings in the cells, every column a stack of the same colour
        // that cannot move anywhere.
        for (const p of g.piles.keys())
            g.piles[p] = [];
        const bySuit = [[], [], [], []];
        for (let c = 0; c < 52; c++)
            bySuit[g.suit[c]][g.rank[c]] = c;
        for (let s = 0; s < 4; s++)
            g.piles[g.cells[s]].push(bySuit[s][13]);
        // Columns: 2..12 of each suit in rising order (low cards buried),
        // spread so no card can land on another; aces deepest.
        let col = 0;
        for (let s = 0; s < 4; s++)
            for (let r = 1; r <= 12; r++) {
                g.piles[g.tabs[col % 8]].push(bySuit[s][r]);
                if (r % 6 === 0)
                    col++;
            }
        const res = S.solve(g, 50000, 0, true);
        verify(res.path === null);
        verify(res.complete, "explored to the end");
        const h = S.hint(g, null, 50000, 0, true);
        compare(h.how, "lost");
        compare(h.step, null);
    }

    function test_hintIsLegal_data() {
        return [
            { tag: "klondike", variant: E.KLONDIKE },
            { tag: "freecell", variant: E.FREECELL },
            { tag: "spider", variant: E.SPIDER }
        ];
    }

    // Following the hints keeps the game legal and makes progress.
    function test_hintIsLegal(data) {
        const g = E.newGame(data.variant, { draw: 1, suits: 1 }, 11);
        let last = null;
        for (let i = 0; i < 30; i++) {
            const h = S.hint(g, last, 400, 0, true);
            if (!h.step)
                break;
            verify(h.how === "solver" || h.how === "guess");
            if (h.step[0] >= 0) {
                verify(E.canMove(g, h.step[0], h.step[1], h.step[2]), "hint " + h.step + " is legal");
                verify(!(last && last[0] === h.step[1] && last[1] === h.step[0] && last[2] === h.step[2]), "no back-and-forth");
                last = h.step;
            } else {
                verify(E.stockMove(g) !== null);
                last = null;
            }
            S.playStep(g, h.step, true);
        }
    }

    function test_spiderHintPrefersSameSuit() {
        const g = E.newGame(E.SPIDER, { suits: 2 }, 1);
        const t = g.tabs;
        for (const p of g.piles.keys())
            g.piles[p] = [];
        const pick = (r, s) => {
            for (let c = 0; c < 104; c++)
                if (g.rank[c] === r && g.suit[c] === s && g.piles.every(p => p.indexOf(c) < 0))
                    return c;
            return -1;
        };
        const put = (p, r, s, up) => {
            const c = pick(r, s);
            g.up[c] = up !== false;
            g.piles[p].push(c);
        };
        put(t[0], 5, 0);
        put(t[1], 6, 1);
        put(t[2], 6, 0);
        for (let i = 3; i < 10; i++)
            put(t[i], 13, i % 2);
        compare(S.heuristicHint(g, null).join(","), [t[0], t[2], 1].join(","));
    }

    function test_hintRespectsTheTimeLimit() {
        const g = E.newGame(E.KLONDIKE, { draw: 3 }, 4);
        const t0 = Date.now();
        const h = S.hint(g, null, 1e9, 200, true);
        verify(Date.now() - t0 < 1500, "stopped near the limit");
        verify(h.step !== null);
    }

    // Spider: with an empty column and cards left in the stock, the hint
    // fills the column, since the stock cannot be dealt before.
    function test_spiderHintFillsAnEmptyColumn() {
        const g = E.newGame(E.SPIDER, { suits: 4 }, 3);
        const t = g.tabs;
        // Empty column 0 by moving its cards onto the stock pile.
        while (g.piles[t[0]].length)
            g.piles[g.stock].push(g.piles[t[0]].pop());
        compare(E.stockMove(g), null);
        const h = S.hint(g, null, 100, 0, true);
        verify(h.step !== null);
        verify(h.step[0] >= 0);
        compare(h.how, "guess");
    }

    // The way back is left out of the search, so an exhausted search with
    // it left out is not reported as lost.
    function test_noFalseLostAfterSkippingTheWayBack() {
        const g = E.newGame(E.FREECELL, {}, 1);
        const m = E.legalMoves(g)[0];
        S.playStep(g, m, true);
        const h = S.hint(g, m, 3, 0, true);
        verify(h.how !== "lost");
    }
}
