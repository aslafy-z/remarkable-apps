import QtQuick 2.15
import QtTest 1.15
import QtCore
import "../ui"
import "../ui/Logic.js" as Logic

Item {
    id: host
    width: 1404
    height: 1872

    readonly property string settingsFile: String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "") + "/minesweeper-test-" + Date.now() + ".ini"

    Component {
        id: appComponent
        Main {}
    }

    TestCase {
        name: "App"
        when: windowShown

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

        function make() {
            var app = createTemporaryObject(appComponent, host, { settingsFile: host.settingsFile, rand: seeded(3) });
            verify(app);
            waitForRendering(app);
            return app;
        }

        function boardOf(app) {
            return findChild(app, "board");
        }

        function centre(app, i) {
            var cell = boardOf(app).width / app.level.cols;
            return { x: (i % app.level.cols + 0.5) * cell, y: (Math.floor(i / app.level.cols) + 0.5) * cell };
        }

        function tapCell(app, i) {
            var p = centre(app, i);
            mouseClick(boardOf(app), p.x, p.y);
        }

        function holdCell(app, i) {
            var p = centre(app, i);
            mousePress(boardOf(app), p.x, p.y);
            wait(700);
            mouseRelease(boardOf(app), p.x, p.y);
        }

        function test_1_tapOpensAndHoldFlags() {
            var app = make();
            app.restart("easy");
            compare(app.cells[0], Logic.V_HIDDEN);
            tapCell(app, 50);
            verify(app.cells[50] === 0, "first tap opens an empty cell");
            verify(app.running);
            var hidden = app.cells.indexOf(Logic.V_HIDDEN);
            verify(hidden >= 0);
            holdCell(app, hidden);
            compare(app.cells[hidden], Logic.V_FLAG);
            compare(app.info.left, app.level.mines - 1);
            tapCell(app, hidden);
            compare(app.cells[hidden], Logic.V_FLAG, "a tap does not open a flag");
        }

        function test_2_flagModeSwapsGestures() {
            var app = make();
            app.restart("easy");
            tapCell(app, 50);
            app.flagMode = true;
            var hidden = app.cells.indexOf(Logic.V_HIDDEN);
            tapCell(app, hidden);
            compare(app.cells[hidden], Logic.V_FLAG);
            app.flagMode = false;
            app.persist();
        }

        function test_3_gameIsRestored() {
            var app = make();
            app.restart("medium");
            tapCell(app, 60);
            var before = app.cells.slice();
            app.persist();
            app.destroy();
            wait(50);
            var again = make();
            compare(again.level.key, "medium");
            compare(again.cells, before);
            verify(again.running);
        }

        function test_4_winRecordsBest() {
            var app = make();
            app.restart("easy");
            tapCell(app, 50);
            app.elapsed = 42;
            for (var i = 0; i < app.game.mine.length && !app.info.over; i++)
                if (!app.game.mine[i] && app.cells[i] === Logic.V_HIDDEN)
                    tapCell(app, i);
            verify(app.info.won);
            compare(app.best.easy, 42);
            verify(app.newRecord);
            verify(!app.running);
        }

        function test_5_levelPicker() {
            var app = make();
            app.picking = true;
            app.restart("expert");
            verify(!app.picking);
            compare(app.cells.length, 18 * 24);
            var cell = boardOf(app).width / 18;
            verify(cell >= 60, "expert cells stay finger sized: " + cell);
        }
    }
}
