import QtQuick 2.15
import QtTest 1.15
import "../ui/Chess.js" as Chess
import "../ui/Logic.js" as Logic
import "../ui/Themes.js" as Themes

// Puzzle parsing, the solving state machine, choice of puzzles, history.
TestCase {
    name: "Logic"

    readonly property string forkLine: "0fB4Q|7r/ppk5/3b3p/3Pn1p1/P5Q1/6P1/1P3PKP/R1B1r3 w - -|g4d4 e1g1 g2g1 e5f3 g1g2 f3d4|1500|SkdWQi"
    readonly property string mateLine: "192cL|r1b2b1r/pp4p1/1npqNnkp/8/2BP4/3Q4/PPP2PPP/R1B1R1K1 b - -|g6f7 e6g5|1538|hEaUP"

    function move(a, uci) {
        return Chess.findUci(Logic.current(a), uci);
    }

    function test_parseLine() {
        var p = Logic.parseLine(forkLine, 15, 7);
        compare(p.id, "0fB4Q");
        compare(p.moves.length, 6);
        compare(p.rating, 1500);
        compare(p.band, 15);
        compare(p.index, 7);
        compare(Logic.splitShard("a\nb\n"), ["a", "b"]);
        compare(Logic.shardName(6), "r06.txt");
        compare(Logic.bandOf(450), Themes.FIRST_BAND);
        compare(Logic.bandOf(3000), Themes.LAST_BAND);
    }

    function test_findInShard() {
        var lines = ["aa|x", "bb|x", "cc|x"];
        compare(Logic.findInShard(lines, "bb", 1), 1);
        // The index moved (new puzzle data): found by id.
        compare(Logic.findInShard(lines, "cc", 0), 2);
        compare(Logic.findInShard(lines, "zz", 0), -1);
        compare(Logic.findInShard(lines, "b", 1), -1);
        compare(Logic.findInShard(lines, "", 1), 1);
        compare(Logic.findInShard(lines, "", 5), -1);
    }

    function test_solveLine() {
        var a = Logic.startAttempt(Logic.parseLine(forkLine, 15, 0));
        compare(a.player, "b");
        compare(a.sans, ["Dd4", "Tg1+", "Rxg1", "Cf3+", "Rg2", "Cxd4"]);
        verify(!Logic.playerToMove(a));
        Logic.advance(a);                   // opponent's first move
        verify(Logic.playerToMove(a));
        compare(Logic.lastMove(a).to, Chess.square("d4"));
        compare(Logic.playerMove(a, move(a, "e1g1")), "next");
        Logic.advance(a);
        compare(Logic.playerMove(a, move(a, "e5f3")), "next");
        Logic.advance(a);
        compare(Logic.playerMove(a, move(a, "f3d4")), "solved");
        verify(Logic.finished(a));
        verify(a.solved);
        verify(!a.failed);
    }

    function test_wrongRetrySolution() {
        var a = Logic.startAttempt(Logic.parseLine(forkLine, 15, 0));
        Logic.advance(a);
        compare(Logic.playerMove(a, move(a, "h8h7")), "wrong");
        verify(a.failed);
        compare(a.wrong.san, "Th7");
        compare(Logic.lastMove(a).to, Chess.square("h7"));
        verify(!Logic.playerToMove(a));
        Logic.retry(a);
        verify(Logic.playerToMove(a));
        compare(Logic.expectedMove(a).from, Chess.square("e1"));
        // The rest of the line is shown one move at a time.
        while (!Logic.finished(a)) Logic.advance(a);
        compare(a.ply, 6);
        verify(!a.solved);
    }

    function test_alternativeMate() {
        // Both Cd8# and Cg5# mate; the stored line has Cg5.
        var a = Logic.startAttempt(Logic.parseLine(mateLine, 15, 1));
        Logic.advance(a);
        compare(Logic.playerMove(a, move(a, "e6d8")), "solved");
        verify(a.solved);
        compare(a.altMate.san, "Cd8#");
        verify(Chess.isCheckmate(Logic.current(a)));
    }

    function test_seenSet() {
        var s = "";
        verify(!Logic.seenHas(s, 0));
        s = Logic.seenAdd(s, 0);
        s = Logic.seenAdd(s, 49999);
        s = Logic.seenAdd(s, 7);
        verify(Logic.seenHas(s, 0));
        verify(Logic.seenHas(s, 7));
        verify(Logic.seenHas(s, 49999));
        verify(!Logic.seenHas(s, 6));
        verify(!Logic.seenHas(s, 49998));
        verify(s.length <= Math.ceil(50000 / 6));
        // Clearing one band keeps the others.
        var t = Logic.seenAdd(Logic.seenAdd(Logic.seenAdd("", Logic.globalIndex(14, 2499)),
                                            Logic.globalIndex(15, 0)), Logic.globalIndex(15, 2499));
        t = Logic.seenAdd(t, Logic.globalIndex(16, 0));
        t = Logic.seenClearBand(t, 15);
        verify(Logic.seenHas(t, Logic.globalIndex(14, 2499)));
        verify(!Logic.seenHas(t, Logic.globalIndex(15, 0)));
        verify(!Logic.seenHas(t, Logic.globalIndex(15, 2499)));
        verify(Logic.seenHas(t, Logic.globalIndex(16, 0)));
        compare(Logic.seenClearBand("", 15), "");
    }

    function test_pick() {
        var lines = ["a|8/8/8/8/8/8/8/8 w - -|a1a2 a2a3|1490|a",
                     "b|8/8/8/8/8/8/8/8 w - -|a1a2 a2a3|1510|b",
                     "c|8/8/8/8/8/8/8/8 w - -|a1a2 a2a3|1590|ab"];
        var zero = function () { return 0; };
        compare(Logic.pickInBand(lines, 15, 1500, "", "", zero, 1), 0);
        compare(Logic.pickInBand(lines, 15, 1600, "", "", zero, 1), 2);
        compare(Logic.pickInBand(lines, 15, 1500, "b", "", zero, 1), 1);
        var seen = Logic.seenAdd("", Logic.globalIndex(15, 1));
        compare(Logic.pickInBand(lines, 15, 1500, "b", seen, zero, 1), 2);
        seen = Logic.seenAdd(seen, Logic.globalIndex(15, 2));
        compare(Logic.pickInBand(lines, 15, 1500, "b", seen, zero, 1), -1);
    }

    function test_bandOrder() {
        var order = Logic.bandOrder(1550, "");
        compare(order[0], 15);
        compare(order.slice(1, 3), [16, 14]);
        compare(order.length, Themes.LAST_BAND - Themes.FIRST_BAND + 1);
        compare(Logic.bandOrder(300, "")[0], Themes.FIRST_BAND);
    }

    function test_historyAndStats() {
        var h = [];
        h = Logic.addHistory(h, { id: "x", ok: false });
        h = Logic.addHistory(h, { id: "y", ok: false });
        h = Logic.addHistory(h, { id: "x", ok: true });
        compare(Logic.failedQueue(h).map(function (e) { return e.id; }), ["y"]);
        for (var i = 0; i < Logic.HISTORY_MAX + 5; i++) h = Logic.addHistory(h, { id: "z" + i, ok: true });
        compare(h.length, Logic.HISTORY_MAX);
        var st = Logic.addStats({}, "ab", true);
        st = Logic.addStats(st, "a", false);
        compare(st.a, [2, 1]);
        compare(st.b, [1, 1]);
        compare(Logic.statText(st.a), "1/2 · 50 %");
        compare(Logic.statText(undefined), "");
        verify(Logic.weak([10, 5]));
        verify(!Logic.weak([9, 1]));
        verify(!Logic.weak([10, 6]));
    }

    function test_themes() {
        compare(Logic.themeLabel(Themes.list[0].code), "Mat en 1");
        compare(Logic.themeLabels("bWa"), ["Mat en 2", "Mat en 1", Logic.themeLabel("W")]);
        verify(Logic.pickableThemes().length >= 24);
    }

    function test_streak() {
        compare(Logic.streakTarget(0), 800);
        compare(Logic.streakTarget(10), 1400);
        compare(Logic.clockText(300), "5:00");
        compare(Logic.clockText(59.2), "1:00");
        compare(Logic.clockText(9), "0:09");
        compare(Logic.clockText(-3), "0:00");
    }
}
