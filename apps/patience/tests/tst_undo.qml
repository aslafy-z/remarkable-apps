import QtQuick 2.15
import QtTest 1.15
import "../ui/Engine.js" as E

// Undo of every kind of move, and rebuilding a game from its history.
TestCase {
    name: "Undo"

    // Plays up to `count` random legal user steps (with the stock) and
    // returns the groups applied.
    function randomPlay(g, count, seed, auto) {
        const r = E.rng(seed);
        const hist = [];
        for (let i = 0; i < count; i++) {
            const moves = E.legalMoves(g);
            const stock = E.stockMove(g);
            const total = moves.length + (stock ? 1 : 0);
            if (!total)
                break;
            const k = Math.floor(r() * total);
            const m = k < moves.length ? E.makeMove(g, moves[k][0], moves[k][1], moves[k][2]) : stock;
            hist.push(E.play(g, m, auto));
        }
        return hist;
    }

    function test_undoAll_data() {
        const rows = [];
        for (const v of [["klondike", 1], ["klondike", 3], ["freecell", 1], ["spider", 1], ["spider", 4]])
            for (const auto of [false, true])
                rows.push({ tag: v[0] + v[1] + (auto ? " auto" : ""), variant: v[0], opt: v[1], auto: auto });
        return rows;
    }

    // Every position is restored exactly, back to the deal.
    function test_undoAll(data) {
        for (let seed = 1; seed <= 5; seed++) {
            const g = E.newGame(data.variant, { draw: data.opt, suits: data.opt }, seed);
            const keys = [E.positionKey(g) + JSON.stringify(g.up)];
            const r = E.rng(seed * 31);
            const hist = [];
            for (let i = 0; i < 120; i++) {
                const step = randomPlay(g, 1, Math.floor(r() * 1e9), data.auto);
                if (!step.length)
                    break;
                hist.push(step[0]);
                keys.push(E.positionKey(g) + JSON.stringify(g.up));
            }
            for (let i = hist.length - 1; i >= 0; i--) {
                E.undoGroup(g, hist[i]);
                compare(E.positionKey(g) + JSON.stringify(g.up), keys[i], "after undoing step " + i);
            }
            // Redo walks forward to the same positions.
            for (let i = 0; i < hist.length; i++) {
                E.applyGroup(g, hist[i]);
                compare(E.positionKey(g) + JSON.stringify(g.up), keys[i + 1]);
            }
        }
    }

    // The saved form (deal plus history as JSON) rebuilds the same game.
    function test_replayFromJson() {
        for (const v of [[E.KLONDIKE, { draw: 3 }], [E.FREECELL, {}], [E.SPIDER, { suits: 2 }]]) {
            const g = E.newGame(v[0], v[1], 1234);
            const hist = randomPlay(g, 150, 5, true);
            const text = JSON.stringify(hist);
            const back = E.replay(v[0], v[1], 1234, JSON.parse(text));
            compare(E.positionKey(back), E.positionKey(g));
            compare(JSON.stringify(back.up), JSON.stringify(g.up));
        }
    }

    // Cards are never lost or duplicated, whatever is played.
    function test_cardsAreConserved() {
        for (const v of [[E.KLONDIKE, { draw: 1 }], [E.FREECELL, {}], [E.SPIDER, { suits: 4 }]]) {
            const g = E.newGame(v[0], v[1], 77);
            randomPlay(g, 300, 9, true);
            const seen = {};
            let count = 0;
            for (const pile of g.piles)
                for (const c of pile) {
                    verify(!seen[c], "card " + c + " once");
                    seen[c] = true;
                    count++;
                }
            compare(count, g.n);
        }
    }

    function test_collectIsOneUndoStep() {
        const g = E.newGame(E.FREECELL, {}, 1);
        const before = E.positionKey(g);
        // Take every card off the columns into the foundations by hand.
        for (const p of g.tabs.concat(g.cells))
            g.piles[p] = [];
        for (let s = 0; s < 4; s++)
            g.piles[g.found[s]] = [];
        const order = [];
        for (let r = 1; r <= 13; r++)
            for (let c = 0; c < 52; c++)
                if (g.rank[c] === r)
                    order.push(c);
        // Columns hold the cards high to low, so all of them can go up.
        for (let i = order.length - 1; i >= 0; i--)
            g.piles[g.tabs[i % 8]].push(order[i]);
        const start = E.positionKey(g);
        const group = E.collect(g);
        compare(group.length, 52);
        verify(E.isWon(g));
        E.undoGroup(g, group);
        compare(E.positionKey(g), start);
        verify(start !== before);
    }

    // A history from another build (other shuffle or rules) is refused
    // rather than replayed into an impossible table.
    function test_replayRefusesIllegalHistory() {
        const g = E.newGame(E.FREECELL, {}, 5);
        const hist = randomPlay(g, 20, 3, true);
        verify(E.replay(E.FREECELL, {}, 5, hist) !== null);
        verify(E.replay(E.FREECELL, {}, 6, hist) === null, "same moves on another deal");
        const bad = JSON.parse(JSON.stringify(hist));
        bad[0][0][3] = 7;
        verify(E.replay(E.FREECELL, {}, 5, bad) === null, "a run that cannot move");
        verify(E.replay(E.KLONDIKE, { draw: 1 }, 5, [[[E.RECYCLE, 3]]]) === null, "recycle with a full stock");
        const sp = E.newGame(E.SPIDER, { suits: 1 }, 2);
        const spHist = randomPlay(sp, 60, 4, false);
        verify(E.replay(E.SPIDER, { suits: 1 }, 2, spHist) !== null);
    }
}
