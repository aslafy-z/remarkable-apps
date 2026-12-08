import QtQuick 2.15
import QtTest 1.15
import QtCore
import "../ui"
import "../ui/Logic.js" as Logic

Item {
    id: host
    width: 1404
    height: 1872

    readonly property string dir: String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "")
    property int serial: 0
    property var clock: new Date(2026, 11, 2, 10, 0)

    Component {
        id: appComponent
        Main {}
    }

    TestCase {
        name: "App"
        when: windowShown

        // One settings file per test, unless a test passes its own.
        function make(file) {
            var app = createTemporaryObject(appComponent, host, {
                settingsFile: file || (host.dir + "/mots-test-" + Date.now() + "-" + (host.serial++) + ".ini"),
                now: function () { return host.clock; },
                rand: function () { return 0.5; }
            });
            verify(app);
            waitForRendering(app);
            return app;
        }

        function key(app, name) {
            var k = findChild(app, name);
            verify(k, name);
            mouseClick(k);
        }

        function typeWord(app, word) {
            for (var i = 0; i < word.length; i++)
                key(app, "key" + word[i]);
        }

        function wrongWord(app) {
            // An accepted word that is not today's answer.
            return app.answer === "TABLE" ? "CHAIR" : "TABLE";
        }

        function test_1_typeAndSubmit() {
            var app = make();
            compare(app.langKey, "fr");
            verify(app.daily);
            compare(app.answer, Logic.dailyWord(Logic.lang("fr"), 335));
            typeWord(app, "TAB");
            compare(app.typed, "TAB");
            key(app, "keyEnter");
            compare(app.message, "Il faut 5 lettres");
            compare(app.guesses.length, 0);
            key(app, "keyErase");
            compare(app.typed, "TA");
            typeWord(app, "XQZ");
            key(app, "keyEnter");
            verify(app.message.indexOf("pas dans la liste") > 0);
            compare(app.guesses.length, 0);
            for (var i = 0; i < 5; i++)
                key(app, "keyErase");
            var w = wrongWord(app);
            typeWord(app, w);
            key(app, "keyEnter");
            compare(app.guesses, [w]);
            compare(app.typed, "");
            verify(app.keyMarks[w[0]] > 0);
        }

        function test_2_winDailyAndRestore() {
            var file = host.dir + "/mots-test-restore-" + Date.now() + ".ini";
            var app = make(file);
            typeWord(app, wrongWord(app));
            key(app, "keyEnter");
            typeWord(app, app.answer);
            key(app, "keyEnter");
            verify(app.finished);
            verify(app.won);
            compare(app.message, "Superbe !  2/6");
            compare(app.stats.played, 1);
            compare(app.stats.dist[1], 1);
            compare(Logic.currentStreak(app.stats, app.today), 1);
            // Typing after the end does nothing.
            key(app, "keyA");
            compare(app.typed, "");
            var guesses = app.guesses.slice();
            app.destroy();
            wait(50);
            var again = make(file);
            compare(again.guesses, guesses);
            verify(again.finished);
            compare(again.stats.played, 1);
        }

        function test_3_loseShowsWord() {
            var app = make();
            var w = wrongWord(app);
            for (var i = 0; i < 6; i++) {
                typeWord(app, w);
                key(app, "keyEnter");
            }
            verify(app.finished);
            verify(!app.won);
            compare(app.message, "Le mot était " + app.answer);
            compare(app.stats.won, 0);
        }

        function test_4_freeGameAndLanguages() {
            var app = make();
            app.newGame();
            verify(!app.daily);
            compare(app.answer, Logic.randomWord(Logic.lang("fr"), function () { return 0.5; }));
            compare(app.guesses.length, 0);
            app.setLang("en");
            verify(findChild(app, "keyZ"));
            compare(app.lang.rows[0], "QWERTYUIOP");
            verify(!app.daily, "the mode is kept across languages");
            app.setDaily(true);
            compare(app.answer, Logic.dailyWord(Logic.lang("en"), 335));
        }

        function test_5_newDay() {
            var app = make();
            typeWord(app, wrongWord(app));
            key(app, "keyEnter");
            compare(app.guesses.length, 1);
            host.clock = new Date(2026, 11, 3, 0, 5);
            app.today = Logic.dayNumber(host.clock);
            app.load();
            compare(app.guesses.length, 0);
            compare(app.answer, Logic.dailyWord(Logic.lang("fr"), 336));
            host.clock = new Date(2026, 11, 2, 10, 0);
        }

        function test_6_layoutFits() {
            var app = make();
            var grid = findChild(app, "grid"), kb = findChild(app, "keyboard");
            var g = grid.mapToItem(app, 0, 0), k = kb.mapToItem(app, 0, 0);
            verify(g.y + grid.height < k.y, "grid above keyboard");
            verify(grid.width / 5 >= 140, "tiles stay large: " + grid.width / 5);
            var enter = findChild(app, "keyEnter").mapToItem(app, 0, 0);
            verify(enter.x + findChild(app, "keyEnter").width <= kb.mapToItem(app, kb.width, 0).x + 1, "Entrée fits");
            app.setLang("en");
            enter = findChild(app, "keyEnter");
            verify(enter.mapToItem(app, enter.width, 0).x <= kb.mapToItem(app, kb.width, 0).x + 1, "Entrée fits with 7 letters");
            verify(findChild(app, "keyM").mapToItem(app, 0, 0).x >= kb.mapToItem(app, 0, 0).x, "last row starts inside");
        }
    }
}
