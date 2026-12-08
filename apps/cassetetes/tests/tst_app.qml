import QtQuick 2.15
import QtTest 1.15
import QtCore
import "../ui"
import "../ui/logic/game.mjs" as Game
import "../ui/logic/hashi.mjs" as Hashi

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

        function settings() {
            host.serial++;
            return host.dir + "/cassetetes-test-" + Date.now() + "-" + host.serial + ".ini";
        }

        function make(file, generating) {
            var app = createTemporaryObject(appComponent, host, {
                settingsFile: file || settings(),
                batteryFile: "",
                generating: generating === true
            });
            verify(app);
            waitForRendering(app);
            return app;
        }

        function find(app, name) {
            var item = findChild(app, name);
            verify(item, name);
            return item;
        }

        function tap(item, x, y) {
            mouseClick(item, x === undefined ? item.width / 2 : x, y === undefined ? item.height / 2 : y);
        }

        function openTile(app, name) {
            tap(find(app, name));
            tryVerify(function () { return app.view === "game" && app.game !== null; }, 3000);
            waitForRendering(app);
        }

        function board(app) {
            return find(app, "board");
        }

        function test_home_lists_every_level_and_daily() {
            var app = make();
            for (var g = 0; g < Game.GENRES.length; g++) {
                for (var l = 0; l < Game.GENRES[g].levels.length; l++)
                    find(app, "tile-" + Game.GENRES[g].key + "-" + l);
                find(app, "tile-" + Game.GENRES[g].key + "-daily");
            }
        }

        function test_rail_buttons_share_the_right_edge() {
            var app = make();
            openTile(app, "tile-sudoku-0");
            var names = ["undo", "verify", "home", "close"];
            var xs = names.map(function (n) {
                var b = find(app, n);
                return b.mapToItem(app, 0, 0).x;
            });
            for (var k = 0; k < xs.length; k++)
                verify(xs[k] > app.width * 0.83, names[k] + " at " + xs[k]);
            // Accueil and Fermer stacked at the bottom.
            var home = find(app, "home").mapToItem(app, 0, 0).y, close = find(app, "close").mapToItem(app, 0, 0).y;
            verify(close > home && close - home < 120);
            verify(close > app.height - 200);
        }

        function test_sudoku_select_key_undo_redo() {
            var app = make();
            openTile(app, "tile-sudoku-0");
            compare(app.game.genre, "sudoku");
            var b = board(app);
            var cell = b.width / 9;
            var i = app.info.given.indexOf(0);
            var d = app.info.solution[i];
            tap(b, (i % 9 + 0.5) * cell, (Math.floor(i / 9) + 0.5) * cell);
            tap(find(app, "key" + d));
            compare(Game.digitOf(app.game.cells[i]), d);
            tap(find(app, "undo"));
            compare(app.game.cells[i], 0);
            tap(find(app, "redo"));
            compare(Game.digitOf(app.game.cells[i]), d);
            // Notes mode: a key toggles a note on an empty cell.
            var j = app.info.given.indexOf(0, i + 1);
            tap(find(app, "notes"));
            tap(b, (j % 9 + 0.5) * cell, (Math.floor(j / 9) + 0.5) * cell);
            tap(find(app, "key1"));
            compare(Game.notesOf(app.game.cells[j]), 1);
        }

        function test_sudoku_armed_digit_and_verify() {
            var app = make();
            openTile(app, "tile-sudoku-1");
            var b = board(app);
            var cell = b.width / 9;
            // No cell selected: the key arms its digit, cells then take it.
            var empties = [];
            for (var k = 0; k < 81 && empties.length < 2; k++)
                if (!app.info.given[k])
                    empties.push(k);
            tap(find(app, "key5"));
            for (k = 0; k < 2; k++)
                tap(b, (empties[k] % 9 + 0.5) * cell, (Math.floor(empties[k] / 9) + 0.5) * cell);
            compare(Game.digitOf(app.game.cells[empties[0]]), 5);
            compare(Game.digitOf(app.game.cells[empties[1]]), 5);
            tap(find(app, "verify"));
            var conflicts = Game.check(app.game, app.info);
            compare(app.marks.length, conflicts.length);
            verify(app.message.length > 0);
        }

        function test_sudoku_win_records_stats() {
            var app = make();
            openTile(app, "tile-sudoku-0");
            app.elapsed = 300;
            var move = [];
            for (var i = 0; i < 81; i++)
                if (!app.info.given[i])
                    move.push(i, app.game.cells[i], app.info.solution[i]);
            app.play(move);
            verify(app.game.solved);
            compare(app.stats["sudoku/facile"].solved, 1);
            compare(app.stats["sudoku/facile"].best, 300);
            verify(find(app, "winBox").visible);
            compare(find(app, "winBox").text, "Résolu en 5 min");
            // The clock stops at the win and the history is dropped.
            wait(1500);
            compare(app.elapsed, 300);
            compare(app.game.undo.length, 0);
            // Suivante starts another grid of the same level.
            var old = app.game.puzzle.givens;
            tap(find(app, "winBoxYes"));
            tryVerify(function () { return app.game && !app.game.solved; }, 3000);
            verify(app.game.puzzle.givens !== old);
        }

        function test_nonogram_drag_paints_on_release() {
            var app = make();
            openTile(app, "tile-nonogram-0");
            compare(app.game.genre, "nonogram");
            var b = board(app);
            var cell = b.width / app.info.size;
            mousePress(b, 0.5 * cell, 0.5 * cell);
            mouseMove(b, 1.5 * cell, 0.6 * cell);
            mouseMove(b, 3.5 * cell, 0.7 * cell);
            // Nothing painted while dragging, only the outline shows.
            compare(app.game.cells.slice(0, 4).join(""), "0000");
            verify(find(app, "runOutline").visible);
            mouseRelease(b, 3.5 * cell, 0.7 * cell);
            compare(app.game.cells.slice(0, 5).join(""), "11110");
            verify(!find(app, "runOutline").visible);
            // Cross mode, a single tap.
            tap(find(app, "cross"));
            tap(b, 0.5 * cell, 2.5 * cell);
            compare(app.game.cells[2 * app.info.size], 2);
            tap(find(app, "undo"));
            tap(find(app, "undo"));
            compare(app.game.cells.slice(0, 4).join(""), "0000");
        }

        function test_hashi_tap_and_drag() {
            var app = make();
            openTile(app, "tile-hashi-0");
            compare(app.game.genre, "hashi");
            var b = board(app);
            var cell = b.width / app.info.size;
            // A gap cell of the first possible bridge.
            var k = 0;
            var e = app.info.edges[k];
            var gapCell = e.cells[0];
            var r = Math.floor(gapCell / app.info.size), c = gapCell % app.info.size;
            var target = Game.hashiEdgeAt(app.game, app.info, r, c);
            if (target === k) {
                tap(b, (c + 0.5) * cell, (r + 0.5) * cell);
                compare(app.game.cells[k], 1);
                tap(b, (c + 0.5) * cell, (r + 0.5) * cell);
                compare(app.game.cells[k], 2);
                tap(b, (c + 0.5) * cell, (r + 0.5) * cell);
                compare(app.game.cells[k], 0);
            }
            // Drag from island a towards island b adds a bridge.
            var a = app.info.islands[e.a];
            var to = app.info.islands[e.b];
            var x0 = (a.c + 0.5) * cell, y0 = (a.r + 0.5) * cell;
            var dx = Math.sign(to.c - a.c) * cell, dy = Math.sign(to.r - a.r) * cell;
            mousePress(b, x0, y0);
            mouseMove(b, x0 + dx / 2, y0 + dy / 2);
            mouseMove(b, x0 + dx, y0 + dy);
            mouseRelease(b, x0 + dx, y0 + dy);
            compare(app.game.cells[k], 1);
            tap(find(app, "undo"));
            compare(app.game.cells[k], 0);
        }

        function test_hashi_solved_by_moves() {
            var app = make();
            openTile(app, "tile-hashi-1");
            var move = [];
            for (var k = 0; k < app.info.solution.length; k++)
                move.push(k, 0, app.info.solution[k]);
            app.play(move);
            verify(app.game.solved);
            compare(app.stats["hashi/moyen"].solved, 1);
        }

        function test_loop_tap_and_drag() {
            var app = make();
            openTile(app, "tile-loop-0");
            compare(app.game.genre, "loop");
            var b = board(app);
            var s = app.info.shape;
            var cell = (b.width - 0.8 * (b.width / (app.info.w + 0.8))) / app.info.w;
            var m = (b.width - cell * app.info.w) / 2;
            // A tap on the middle of the top side of cell (0, 0).
            tap(b, m + 0.5 * cell, m + 0.05 * cell);
            compare(app.game.cells[s.hEdge(0, 0)], 1);
            tap(b, m + 0.5 * cell, m + 0.05 * cell);
            compare(app.game.cells[s.hEdge(0, 0)], 2);
            // A drag from dot (1, 0) down to dot (1, 2): two vertical sides.
            mousePress(b, m + 1.02 * cell, m + 0.02 * cell);
            mouseMove(b, m + cell, m + 0.5 * cell);
            mouseMove(b, m + cell, m + 1.0 * cell);
            mouseMove(b, m + cell, m + 1.5 * cell);
            mouseMove(b, m + cell, m + 2.0 * cell);
            // Not applied before the pen lifts.
            compare(app.game.cells[s.vEdge(0, 1)], 0);
            mouseRelease(b, m + cell, m + 2.0 * cell);
            compare(app.game.cells[s.vEdge(0, 1)], 1);
            compare(app.game.cells[s.vEdge(1, 1)], 1);
            tap(find(app, "undo"));
            compare(app.game.cells[s.vEdge(0, 1)], 0);
            // One jump from dot to dot three sides away, as an injected
            // swipe arrives on the tablet.
            mousePress(b, m + 3 * cell, m);
            mouseRelease(b, m + 3 * cell, m + 3 * cell);
            compare(app.game.cells[s.vEdge(0, 3)], 1);
            compare(app.game.cells[s.vEdge(2, 3)], 1);
        }

        function test_resume_after_closing() {
            var file = settings();
            var app = make(file);
            openTile(app, "tile-nonogram-1");
            var b = board(app);
            var cell = b.width / app.info.size;
            tap(b, 0.5 * cell, 0.5 * cell);
            compare(app.game.cells[0], 1);
            app.elapsed = 125;
            var puzzle = JSON.stringify(app.game.puzzle);
            app.unloading();
            app.destroy();
            wait(50);
            var again = make(file);
            // The tile says the game is in progress, and opens it as left.
            var tile = find(again, "tile-nonogram-1");
            compare(tile.line1, "en cours");
            openTile(again, "tile-nonogram-1");
            compare(JSON.stringify(again.game.puzzle), puzzle);
            compare(again.game.cells[0], 1);
            verify(again.elapsed >= 125 && again.elapsed <= 127, again.elapsed);
            compare(again.game.undo.length, 1);
            tap(find(again, "undo"));
            compare(again.game.cells[0], 0);
        }

        function test_new_game_needs_confirmation() {
            var app = make();
            openTile(app, "tile-sudoku-2");
            var first = app.game.puzzle.givens;
            tap(find(app, "new"));
            verify(find(app, "confirmBox").visible);
            compare(app.game.puzzle.givens, first);
            tap(find(app, "confirmBoxYes"));
            tryVerify(function () { return app.game.puzzle.givens !== first; }, 3000);
        }

        function test_hint_and_restart() {
            var app = make();
            openTile(app, "tile-hashi-0");
            tap(find(app, "hint"));
            compare(app.game.hints, 1);
            verify(app.game.cells.some(function (v) { return v > 0; }));
            tap(find(app, "restart"));
            verify(app.game.cells.every(function (v) { return v === 0; }));
            tap(find(app, "undo"));
            verify(app.game.cells.some(function (v) { return v > 0; }));
        }

        function test_worker_makes_daily_and_stock() {
            var app = make(settings(), true);
            app.stockDepth = 1;
            tryVerify(function () {
                return app.dailyReady("sudoku") && app.dailyReady("nonogram") && app.dailyReady("hashi");
            }, 60000);
            tap(find(app, "tile-hashi-daily"));
            tryVerify(function () { return app.view === "game"; }, 3000);
            compare(app.game.daily, app.today);
            compare(app.game.level, 1);
            // The same day gives the same puzzle on every device.
            var want = Game.generate("hashi", 1, Game.dailySeed(app.today, "hashi"));
            compare(JSON.stringify(app.game.puzzle), JSON.stringify(want));
            tryVerify(function () { return (app.stock["sudoku/0"] || []).length >= 1; }, 60000);
        }

        function test_close_swipe_from_bottom_edge() {
            var app = make();
            var closed = false;
            app.close.connect(function () { closed = true; });
            mousePress(app, 700, app.height - 20);
            mouseMove(app, 700, app.height - 200);
            mouseMove(app, 700, app.height - 400);
            mouseRelease(app, 700, app.height - 400);
            verify(closed);
        }
    }
}
