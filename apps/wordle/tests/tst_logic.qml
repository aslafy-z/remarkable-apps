import QtQuick 2.15
import QtTest 1.15
import "../ui/Logic.js" as Logic
import "../ui/Words.js" as Words

TestCase {
    name: "Logic"

    function marks(s) {
        // "c" correct, "p" present, "." absent.
        var out = [];
        for (var i = 0; i < s.length; i++)
            out.push(s[i] === "c" ? Logic.CORRECT : (s[i] === "p" ? Logic.PRESENT : Logic.ABSENT));
        return out;
    }

    function test_score() {
        compare(Logic.score("TABLE", "TABLE"), marks("ccccc"));
        compare(Logic.score("BLATE", "TABLE"), marks("ppppc"));
        compare(Logic.score("XYZWV", "TABLE"), marks("....."));
    }

    function test_scoreRepeatedLetters() {
        // Only one E in the answer: the exact one wins, the other is absent.
        compare(Logic.score("EERIE", "TABLE"), marks("....c"));
        // Two Ls guessed, one in the answer, elsewhere: only the first marks.
        compare(Logic.score("LLAMA", "TABLE"), marks("p.p.."));
        // Two Ss in both.
        compare(Logic.score("SASSE", "BASSE"), marks(".cccc"));
    }

    function test_keyMarksKeepBest() {
        var k = Logic.keyMarks(["BLATE", "TABLE"], "TABLE");
        compare(k.T, Logic.CORRECT);
        compare(k.B, Logic.CORRECT);
        k = Logic.keyMarks(["BLATE", "XYZWV"], "TABLE");
        compare(k.B, Logic.PRESENT);
        compare(k.X, Logic.ABSENT);
        verify(k.Q === undefined);
    }

    function test_lists() {
        var langs = ["fr", "en"];
        for (var n = 0; n < langs.length; n++) {
            var l = Logic.lang(langs[n]);
            compare(l.guesses.length % 5, 0);
            compare(l.answers.length % 5, 0);
            verify(/^[A-Z]+$/.test(l.guesses));
            for (var i = 1; i < Logic.count(l.guesses); i++)
                verify(Logic.wordAt(l.guesses, i - 1) < Logic.wordAt(l.guesses, i), "sorted at " + i);
            // Every answer is an accepted guess.
            for (i = 0; i < Logic.count(l.answers); i++)
                verify(Logic.isWord(l, Logic.wordAt(l.answers, i)), Logic.wordAt(l.answers, i));
            // Each keyboard holds the 26 letters once.
            compare(l.rows.join("").split("").sort().join(""), "ABCDEFGHIJKLMNOPQRSTUVWXYZ");
        }
        verify(Logic.isWord(Logic.lang("fr"), "TABLE"));
        verify(Logic.isWord(Logic.lang("fr"), "ECOLE"), "accents are folded");
        verify(!Logic.isWord(Logic.lang("fr"), "XQZWK"));
        verify(Logic.isWord(Logic.lang("en"), "HOUSE"));
    }

    function test_daily() {
        compare(Logic.dayNumber(new Date(2026, 0, 1, 23, 59)), 0);
        compare(Logic.dayNumber(new Date(2026, 11, 2, 0, 1)), 335);
        var l = Logic.lang("fr");
        compare(Logic.dailyWord(l, 0), Logic.wordAt(l.answers, 0));
        verify(Logic.dailyWord(l, 1) !== Logic.dailyWord(l, 0));
        compare(Logic.dailyWord(l, Logic.count(l.answers)), Logic.dailyWord(l, 0));
    }

    function test_record() {
        var s = Logic.emptyStats();
        s = Logic.record(s, ["TABLE"], "TABLE", 10);
        s = Logic.record(s, ["CHAIR", "TABLE"], "TABLE", 11);
        compare(s.played, 2);
        compare(s.won, 2);
        compare(s.streak, 2);
        compare(s.dist, [1, 1, 0, 0, 0, 0]);
        compare(Logic.currentStreak(s, 12), 2);
        compare(Logic.currentStreak(s, 13), 0, "a skipped day breaks the streak");
        // A free game does not touch the streak.
        s = Logic.record(s, ["A", "B", "C", "D", "E", "F"], "TABLE", null);
        compare(s.streak, 2);
        compare(s.played, 3);
        // A lost day does.
        s = Logic.record(s, ["A", "B", "C", "D", "E", "F"], "TABLE", 12);
        compare(s.streak, 0);
        compare(s.best, 2);
        // After a gap, a win starts at 1.
        s = Logic.record(s, ["TABLE"], "TABLE", 20);
        compare(s.streak, 1);
    }

    function test_over() {
        verify(!Logic.over([], "TABLE"));
        verify(Logic.over(["TABLE"], "TABLE"));
        verify(Logic.over(["A", "B", "C", "D", "E", "F"], "TABLE"));
        verify(!Logic.won(["A", "B", "C", "D", "E", "F"], "TABLE"));
    }
}
