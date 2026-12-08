import QtQuick 2.15
import QtTest 1.15
import QtCore
import "../ui"
import "../ui/Chess.js" as Chess

// The app driven through its board and rail, on the three puzzles of
// tests/fixtures/r15.txt (every other shard is empty).
Item {
    id: host
    width: 1404
    height: 1872

    readonly property string dir: String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "")
    property int serial: 0

    Component {
        id: appComponent
        Main {}
    }

    TestCase {
        name: "App"
        when: windowShown

        function make(file) {
            var app = createTemporaryObject(appComponent, host, {
                settingsFile: file || (host.dir + "/tactiques-test-" + Date.now() + "-" + (host.serial++) + ".ini"),
                dataUrl: Qt.resolvedUrl("fixtures/"),
                now: function () { return new Date(2026, 11, 4, 10, 0); },
                rand: function () { return 0; },
                introDelay: 0,
                replyDelay: 0
            });
            verify(app);
            tryCompare(app, "phase", "play");
            return app;
        }

        function open(app, id) {
            app.openById(id, 15, true);
            tryVerify(function () { return app.phase === "play" && app.attempt.puzzle.id === id; });
        }

        function tapSquare(app, name) {
            var board = findChild(app, "board");
            var sq = Chess.square(name);
            mouseClick(board, board.squareX(sq) + board.cell / 2, board.squareY(sq) + board.cell / 2);
        }

        function play(app, uci) {
            tapSquare(app, uci.substring(0, 2));
            tapSquare(app, uci.substring(2, 4));
        }

        function button(app, name) {
            var b = findChild(app, name);
            verify(b, name);
            return b;
        }

        function click(app, name) {
            // The rail column places newly shown buttons on the next polish.
            wait(20);
            var b = button(app, name);
            verify(b.enabled, name + " enabled");
            mouseClick(b);
        }

        function test_1_solveByTapping() {
            var app = make();
            open(app, "0fB4Q");
            compare(app.attempt.player, "b");
            verify(!button(app, "nextButton").enabled);
            // Selecting shows the legal targets.
            tapSquare(app, "e1");
            compare(app.selected, Chess.square("e1"));
            verify(app.targets.indexOf(Chess.square("g1")) >= 0);
            tapSquare(app, "g1");
            compare(app.attempt.ply, 3);
            verify(app.message.indexOf("Bon coup") === 0);
            play(app, "e5f3");
            play(app, "f3d4");
            compare(app.phase, "done");
            verify(app.over);
            verify(app.ratingValue > 1500);
            compare(app.history.length, 1);
            verify(app.history[0].ok);
            compare(app.stats["S"][1], 1);
            verify(button(app, "nextButton").enabled);
            // Review: a tap on the first move shows that position.
            app.reviewPly = 1;
            compare(app.shownPosition, app.attempt.positions[1]);
        }

        function test_2_wrongRetrySolution() {
            var app = make();
            open(app, "0fB4Q");
            play(app, "h8h7");
            verify(app.message.indexOf("Raté") === 0);
            var after = app.ratingValue;
            verify(after < 1500);
            verify(button(app, "retryButton").enabled);
            click(app, "retryButton");
            verify(app.attempt.wrong === null);
            click(app, "hintButton");
            compare(app.hintSquare, Chess.square("e1"));
            // Only the first result counts.
            compare(app.ratingValue, after);
            click(app, "solutionButton");
            click(app, "solutionButton");
            click(app, "solutionButton");
            verify(app.over);
            compare(app.ratingValue, after);
            compare(app.history.length, 1);
            verify(!app.history[0].ok);
        }

        function test_3_alternativeMateAndReplay() {
            var app = make();
            open(app, "192cL");
            play(app, "e6d8");
            verify(app.over);
            verify(app.message.indexOf("autre mat") > 0);
            var rating = app.ratingValue;
            // A replay from the history is never rated.
            app.openById("192cL", 15);
            tryVerify(function () { return app.phase === "play" && app.replay; });
            verify(app.replay);
            play(app, "e6g5");
            verify(app.over);
            compare(app.ratingValue, rating);
            compare(app.history[0].m, "r");
        }

        function test_4_promotion() {
            var app = make();
            open(app, "1X6ON");
            play(app, "f5g3");
            play(app, "f3f2");
            play(app, "f2f1");
            verify(app.promotion !== null);
            var picker = findChild(app, "promotion");
            verify(picker.visible);
            var q = findChild(app, "promote_q");
            mouseClick(q);
            verify(app.over);
            verify(app.history[0].ok);
        }

        function test_5_modesAndThemes() {
            var app = make();
            click(app, "modeButton");
            compare(app.view, "modes");
            verify(findChild(app, "modesView").visible);
            mouseClick(findChild(app, "theme_fork"));
            compare(app.view, "board");
            compare(app.modeKey, "theme");
            tryCompare(app, "phase", "play");
            // The only fork puzzle of the fixtures.
            compare(app.attempt.puzzle.id, "0fB4Q");
        }

        function test_6_historyReplayFailed() {
            var app = make();
            open(app, "0fB4Q");
            play(app, "h8h7");
            open(app, "192cL");
            play(app, "e6g5");
            click(app, "historyButton");
            compare(app.view, "history");
            var hv = findChild(app, "historyView");
            compare(hv.entries.length, 2);
            compare(hv.failedCount, 1);
            click(app, "filterButton");
            compare(hv.entries.length, 1);
            click(app, "replayFailedButton");
            compare(app.view, "board");
            tryVerify(function () { return app.phase === "play" && app.attempt.puzzle.id === "0fB4Q"; });
            verify(app.replay);
            // A tap on a history row opens that puzzle.
            click(app, "historyButton");
            click(app, "filterButton");
            wait(20);
            mouseClick(findChild(app, "historyRow0"));
            tryVerify(function () { return app.phase === "play" && app.attempt.puzzle.id === "192cL"; });
        }

        function test_7_resume() {
            var file = host.dir + "/tactiques-resume-" + Date.now() + ".ini";
            var app = make(file);
            open(app, "1X6ON");
            play(app, "h1h2");      // not a legal move: nothing happens
            app.unloading();
            app.destroy();
            wait(100);
            var again = make(file);
            compare(again.attempt.puzzle.id, "1X6ON");
            // A finished puzzle is not reopened.
            again.openById("192cL", 15, true);
            tryVerify(function () { return again.phase === "play" && again.attempt.puzzle.id === "192cL"; });
            play(again, "e6g5");
            verify(again.over);
            again.unloading();
            again.destroy();
            wait(100);
            var third = make(file);
            verify(!third.attempt.recorded);
        }

        function test_8a_streakSwipeAndAbandon() {
            var app = make();
            app.setMode("streak", "");
            tryCompare(app, "phase", "play");
            // Solve the first puzzle: the next one comes by itself, and a
            // swipe in the meantime does not load another.
            var n = 0;
            while (!app.over && n++ < 10) {
                var pos = app.attempt.positions[app.attempt.ply];
                var m = Chess.findUci(pos, app.attempt.puzzle.moves[app.attempt.ply]);
                app.tryMove(m.from, m.to);
                if (app.promotion) app.choosePromotion(m.promo);
            }
            compare(app.streakSolved, 1);
            var seq = app.loadSeq;
            app.next();
            compare(app.loadSeq, seq);
            tryVerify(function () { return app.loadSeq === seq + 1 && app.phase === "play"; }, 3000);
            // Abandon from the Mode button: the run ends, the puzzle counts as failed.
            click(app, "modeButton");
            verify(app.confirmAbandon);
            click(app, "abandonButton");
            compare(app.view, "modes");
            verify(app.streakOver);
            verify(app.attempt.recorded);
            compare(app.ratingValue, 1500);
        }

        function test_8_streakEndsAtFirstMistake() {
            var app = make();
            app.setMode("streak", "");
            tryCompare(app, "phase", "play");
            verify(app.streakActive);
            verify(!button(app, "solutionButton").enabled);
            verify(!button(app, "hintButton").enabled);
            // Any wrong move ends the run.
            var pos = app.attempt.positions[app.attempt.ply];
            var exp = Chess.uci(Chess.findUci(pos, app.attempt.puzzle.moves[app.attempt.ply]));
            var wrong = Chess.legalMoves(pos).filter(function (m) { return Chess.uci(m) !== exp && !Chess.isCheckmate(Chess.play(pos, m)); })[0];
            app.tryMove(wrong.from, wrong.to);
            if (app.promotion) app.choosePromotion("n");
            verify(app.streakOver);
            verify(!app.streakActive);
            compare(button(app, "nextButton").text, "Nouvelle série");
            compare(app.ratingValue, 1500);
            verify(button(app, "solutionButton").enabled);
        }

        function test_9_railLayout() {
            var app = make();
            var names = ["solutionButton", "hintButton", "retryButton", "nextButton",
                         "historyButton", "modeButton", "backButton", "closeButton"];
            var prev = null;
            for (var i = 0; i < names.length; i++) {
                var b = button(app, names[i]);
                var p = b.mapToItem(app, 0, 0);
                verify(p.x > 0.85 * app.width, names[i]);
                if (prev) {
                    compare(p.x, prev.x);
                    verify(p.y > prev.y && p.y - prev.y < 150, names[i]);
                }
                prev = p;
            }
            var closed = false;
            app.close.connect(function () { closed = true; });
            click(app, "closeButton");
            verify(closed);
        }
    }
}
