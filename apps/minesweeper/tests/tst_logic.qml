import QtQuick 2.15
import QtTest 1.15
import "../ui/Logic.js" as Logic

TestCase {
    name: "Logic"

    // Deterministic generator (mulberry32).
    function seeded(seed) {
        var a = seed >>> 0;
        return function () {
            a = (a + 0x6D2B79F5) >>> 0;
            var t = a;
            t = Math.imul(t ^ (t >>> 15), t | 1);
            t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
            return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
        };
    }

    function count(arr, value) {
        var c = 0;
        for (var i = 0; i < arr.length; i++)
            if (arr[i] === value)
                c++;
        return c;
    }

    // Builds a board from rows of "." and "*".
    function board(rows) {
        var g = Logic.create(rows[0].length, rows.length, 0);
        for (var y = 0; y < rows.length; y++)
            for (var x = 0; x < rows[y].length; x++)
                if (rows[y].charAt(x) === "*") {
                    g.mine[y * g.cols + x] = true;
                    g.mines++;
                }
        Logic.computeAdj(g);
        g.placed = true;
        return g;
    }

    function test_firstTapIsSafeAndOpensArea() {
        for (var seed = 1; seed <= 50; seed++) {
            var lv = Logic.level("expert");
            var g = Logic.create(lv.cols, lv.rows, lv.mines);
            var first = 5 * lv.cols + 7;
            Logic.open(g, first, seeded(seed));
            compare(count(g.mine, true), lv.mines);
            verify(!g.over, "seed " + seed);
            compare(g.adj[first], 0);
            verify(g.opened > 1);
        }
    }

    function test_neighboursAtCorner() {
        var g = Logic.create(4, 3, 1);
        compare(Logic.neighbours(g, 0).sort(), [1, 4, 5]);
        compare(Logic.neighbours(g, 5).length, 8);
    }

    function test_floodStopsAtNumbers() {
        var g = board([
            "....",
            "....",
            "...*"
        ]);
        Logic.open(g, 0);
        compare(g.opened, 11);
        verify(g.over && g.won);
        compare(g.state[11], Logic.FLAG);
        compare(g.flags, 1);
    }

    function test_hitMineLoses() {
        var g = board(["*..", "...", "..."]);
        Logic.open(g, 0);
        verify(g.over);
        verify(!g.won);
        compare(g.boom, 0);
        compare(Logic.view(g)[0], Logic.V_BOOM);
        verify(!Logic.open(g, 4), "no move after the end");
    }

    function test_flagBlocksOpenAndCounts() {
        var g = board(["*..", "...", "..*"]);
        verify(Logic.toggleFlag(g, 0));
        compare(g.flags, 1);
        verify(!Logic.open(g, 0));
        verify(Logic.toggleFlag(g, 0));
        compare(g.flags, 0);
        Logic.open(g, 1);
        verify(!Logic.toggleFlag(g, 1), "open cells take no flag");
    }

    function test_chord() {
        var g = board([
            "*..",
            "...",
            "..."
        ]);
        Logic.open(g, 4);
        compare(g.adj[4], 1);
        verify(!Logic.chord(g, 4), "no flag yet");
        Logic.toggleFlag(g, 0);
        verify(Logic.chord(g, 4));
        verify(g.over && g.won);
    }

    function test_chordOnWrongFlagLoses() {
        var g = board(["*..", "...", "..."]);
        Logic.open(g, 4);
        Logic.toggleFlag(g, 1);
        verify(Logic.chord(g, 4));
        verify(g.over && !g.won);
        var v = Logic.view(g);
        compare(v[1], Logic.V_WRONG);
        compare(v[0], Logic.V_BOOM);
    }

    function test_saveLoadRoundTrip() {
        var lv = Logic.level("medium");
        var g = Logic.create(lv.cols, lv.rows, lv.mines);
        Logic.open(g, 40, seeded(7));
        for (var i = 0; i < g.mine.length; i++)
            if (g.mine[i] && g.state[i] === Logic.HIDDEN) {
                Logic.toggleFlag(g, i);
                break;
            }
        var h = Logic.load(Logic.save(g));
        verify(h !== null);
        compare(h.mine, g.mine);
        compare(h.state, g.state);
        compare(h.adj, g.adj);
        compare(h.opened, g.opened);
        compare(h.flags, g.flags);
        verify(h.placed);
    }

    function test_loadRejectsGarbage() {
        compare(Logic.load(""), null);
        compare(Logic.load("3:3:1:1:12"), null);
        compare(Logic.load("2:1:1:1:73"), null);
    }

    function test_formatTime() {
        compare(Logic.formatTime(0), "0:00");
        compare(Logic.formatTime(65), "1:05");
    }
}
