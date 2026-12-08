pragma ComponentBehavior: Bound

import QtQuick 2.15
import Qt.labs.settings 1.0
import "logic/game.mjs" as Game

// Casse-têtes: logic puzzles for the reMarkable 2, as an AppLoad frontend
// (QML only). Three views: the home page (one tile per genre and level),
// a game, the stats. Puzzles come from a stock generated on the device by
// a WorkerScript; a bundled set covers the time the stock needs to refill.
Rectangle {
    id: root

    signal close
    function unloading() {
        saveNow();
    }

    // Where games, stats and stock are kept. The tests point it elsewhere.
    property string settingsFile: "/home/root/.config/cassetetes.ini"
    // Battery level file of the rM2; empty to hide the battery.
    property string batteryFile: "/sys/class/power_supply/max77818_battery/capacity"
    // Puzzles kept ready per genre and level.
    property int stockDepth: 2
    // Set by the tests: no background generation.
    property bool generating: true

    // Layout scale: 1 on the full 1404 px wide screen.
    readonly property real s: width / 1404

    property string view: "home"
    // Current game and what is derived from its puzzle.
    property var game: null
    property var info: null
    property string slot: ""
    // Bumped after every change of game.cells, so bindings re-read it.
    property int rev: 0
    // Bumped when the home tiles must re-read the games.
    property int homeRev: 0
    // Indexes flagged by Vérifier until the next move.
    property var marks: []
    property string message: ""
    property int elapsed: 0
    property real lastInput: 0

    // Saved state, see Settings below.
    property var games: ({})
    property var stats: ({})
    property var stock: ({})
    property var bundleNext: ({})
    property bool showTimer: true
    property string lastSlot: ""

    property string today: Qt.formatDate(new Date(), "yyyy-MM-dd")
    property string clock: Qt.formatTime(new Date(), "hh:mm")
    property int battery: -1

    // Background generation: requests waiting, the one in the worker.
    property var queue: []
    property var running: null
    // Genre whose daily puzzle the player is waiting for.
    property string waitingDaily: ""
    property var bundles: ({})

    anchors.fill: parent
    color: "white"

    Settings {
        id: store
        fileName: root.settingsFile
        category: "cassetetes"
        property string games: "{}"
        property string stats: "{}"
        property string stock: "{}"
        property string bundleNext: "{}"
        property bool showTimer: true
        property string lastSlot: ""
    }

    function parse(text) {
        try {
            return JSON.parse(text) || {};
        } catch (e) {
            return {};
        }
    }

    Component.onCompleted: {
        games = parse(store.games);
        stats = parse(store.stats);
        stock = parse(store.stock);
        bundleNext = parse(store.bundleNext);
        showTimer = store.showTimer;
        lastSlot = store.lastSlot;
        tick();
        refill();
    }

    // Games change in place at every move, so they are always written; the
    // other parts only when they were replaced since the last save.
    property bool supplyDirty: false
    onStatsChanged: supplyDirty = true
    onStockChanged: supplyDirty = true
    onBundleNextChanged: supplyDirty = true

    function saveNow() {
        if (game)
            game.elapsed = elapsed;
        saveTimer.stop();
        store.games = JSON.stringify(games);
        if (supplyDirty) {
            store.stats = JSON.stringify(stats);
            store.stock = JSON.stringify(stock);
            store.bundleNext = JSON.stringify(bundleNext);
            supplyDirty = false;
        }
        store.showTimer = showTimer;
        store.lastSlot = lastSlot;
    }

    function scheduleSave() {
        saveTimer.restart();
    }

    Timer {
        id: saveTimer
        interval: 2000
        onTriggered: root.saveNow()
    }

    onVisibleChanged: {
        if (!visible)
            saveNow();
        else
            tick();
    }
    // AppLoad does not always reach unloading() (window.qml logs a
    // TypeError on close for several apps), so save on teardown too.
    Component.onDestruction: saveNow()

    // ---- Keys and labels

    function genreOf(key) {
        return Game.genre(key);
    }

    function levelKey(genre, level) {
        return Game.genre(genre).levels[level].key;
    }

    function slotKey(genre, level, daily) {
        return genre + "/" + (daily ? "daily" : levelKey(genre, level));
    }

    // Level of the daily puzzle per genre.
    function dailyLevel(genre) {
        return Game.genre(genre).daily;
    }

    function title() {
        if (!game)
            return "";
        var g = Game.genre(game.genre);
        if (game.daily)
            return g.name + " · défi du " + dayLabel(game.daily);
        return g.name + " · " + g.levels[game.level].name;
    }

    function dayLabel(date) {
        var months = ["janv.", "févr.", "mars", "avril", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."];
        var p = date.split("-");
        return Number(p[2]) + " " + months[Number(p[1]) - 1];
    }

    // ---- Clock, battery, timer

    function tick() {
        var now = new Date();
        clock = Qt.formatTime(now, "hh:mm");
        var day = Qt.formatDate(now, "yyyy-MM-dd");
        if (day !== today) {
            today = day;
            refill();
        }
        if (batteryFile === "")
            return;
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE)
                return;
            var n = parseInt(xhr.responseText, 10);
            root.battery = isNaN(n) ? -1 : n;
        };
        xhr.open("GET", "file://" + batteryFile);
        xhr.send();
    }

    Timer {
        interval: 30000
        repeat: true
        running: root.visible
        onTriggered: root.tick()
    }

    // Counts play time while a game is open and the player touched it in
    // the last two minutes.
    Timer {
        interval: 1000
        repeat: true
        running: root.view === "game" && root.game !== null && !root.game.solved && root.visible
        onTriggered: {
            if (root.game.solved || Date.now() - root.lastInput > 120000)
                return;
            root.elapsed++;
            root.game.elapsed = root.elapsed;
            if (root.elapsed % 30 === 0)
                root.scheduleSave();
        }
    }

    // ---- Puzzle supply

    function stockKey(genre, level) {
        return genre + "/" + level;
    }

    function dailyKey(genre) {
        return "daily/" + genre;
    }

    // Requests for key waiting or running; a daily request counts only for
    // its own day.
    function queued(key, date) {
        var same = function (r) {
            return r.key === key && (date === undefined || r.date === date);
        };
        var n = running && same(running) ? 1 : 0;
        for (var k = 0; k < queue.length; k++)
            if (same(queue[k]))
                n++;
        return n;
    }

    // True when today's daily puzzle of genre can be opened now.
    function dailyReady(genre) {
        var saved = games[slotKey(genre, 0, true)];
        if (saved && saved.daily === today)
            return true;
        var d = stock[dailyKey(genre)];
        return !!(d && d.date === today);
    }

    // Queues what is missing: today's daily puzzles first, then the stock,
    // easy levels before hard ones since they are quicker to make.
    function refill() {
        if (!generating)
            return;
        // Daily requests of another day are dropped.
        var q = queue.filter(function (r) {
            return r.date === undefined || r.date === root.today;
        });
        queue = q;
        var genres = Game.GENRES;
        for (var g = 0; g < genres.length; g++) {
            var key = dailyKey(genres[g].key);
            if (!dailyReady(genres[g].key) && !queued(key, today))
                q.unshift({ key: key, genre: genres[g].key, level: dailyLevel(genres[g].key), seed: Game.dailySeed(today, genres[g].key), date: today });
        }
        for (var level = 0; level < 4; level++)
            for (g = 0; g < genres.length; g++) {
                if (level >= genres[g].levels.length)
                    continue;
                var sk = stockKey(genres[g].key, level);
                if (Game.BUNDLE_ONLY.indexOf(sk) >= 0)
                    continue;
                var have = (stock[sk] || []).length + queued(sk);
                for (; have < stockDepth; have++)
                    q.push({ key: sk, genre: genres[g].key, level: level, seed: Math.floor(Math.random() * 4294967296) });
            }
        queue = q;
        pump();
    }

    function pump() {
        if (running || !queue.length || !generating)
            return;
        var q = queue.slice();
        running = q.shift();
        running.id = ++requestId;
        queue = q;
        watchdog.restart();
        worker.sendMessage({ id: running.id, genre: running.genre, level: running.level, seed: running.seed });
    }

    property int requestId: 0

    WorkerScript {
        id: worker
        source: "logic/worker.mjs"
        onMessage: m => root.generated(m)
    }

    // A request without an answer for this long is given up, so the queue
    // moves on; a late answer is then ignored.
    Timer {
        id: watchdog
        interval: 15 * 60 * 1000
        onTriggered: {
            console.log("[cassetetes] worker gave no answer, request dropped");
            root.running = null;
            root.pump();
        }
    }

    function generated(m) {
        var req = running;
        if (!req || req.id !== m.id)
            return;
        running = null;
        watchdog.stop();
        console.log("[cassetetes] generated " + m.genre + " level " + m.level + " in " + m.ms + " ms" + (m.error ? " error " + m.error : ""));
        if (req.date !== undefined && req.date !== today) {
            refill();
            return;
        }
        if (m.puzzle) {
            var copy = Object.assign({}, stock);
            if (req.date !== undefined) {
                copy[req.key] = { date: req.date, puzzle: m.puzzle };
            } else {
                copy[req.key] = (copy[req.key] || []).concat([m.puzzle]);
            }
            stock = copy;
            scheduleSave();
            if (req.date !== undefined && waitingDaily === req.genre && view === "home") {
                waitingDaily = "";
                openDaily(req.genre);
            }
        }
        pump();
    }

    // A bundled puzzle, passed to done once its file is read.
    function bundled(genre, level, done) {
        var key = genre + "-" + levelKey(genre, level);
        var use = function (list) {
            var n = bundleNext[key] || 0;
            var copy = Object.assign({}, bundleNext);
            copy[key] = n + 1;
            bundleNext = copy;
            done(list[n % list.length]);
        };
        if (bundles[key])
            return use(bundles[key]);
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE)
                return;
            var list = root.parse(xhr.responseText);
            if (!list.length) {
                console.log("[cassetetes] bundle " + key + " unreadable");
                return;
            }
            var b = Object.assign({}, root.bundles);
            b[key] = list;
            root.bundles = b;
            use(list);
        };
        xhr.open("GET", Qt.resolvedUrl("bundle/" + key + ".json"));
        xhr.send();
    }

    // ---- Opening games

    function open(key) {
        waitingDaily = "";
        slot = key;
        lastSlot = key;
        // info first: boards bound to game must never see the new cells
        // with the old puzzle.
        info = Game.derive(games[key]);
        game = games[key];
        elapsed = game.elapsed;
        marks = [];
        message = "";
        lastInput = Date.now();
        rev++;
        view = "game";
    }

    function setGame(key, g) {
        var copy = Object.assign({}, games);
        copy[key] = g;
        games = copy;
    }

    function startWith(genre, level, puzzle) {
        var key = slotKey(genre, level, false);
        setGame(key, Game.create(genre, level, puzzle, ""));
        open(key);
        scheduleSave();
    }

    // Home tile: resume the game in progress, or start a new one.
    function playLevel(genre, level) {
        var key = slotKey(genre, level, false);
        var saved = games[key];
        if (saved && !saved.solved)
            return open(key);
        newGame(genre, level);
    }

    function newGame(genre, level) {
        var sk = stockKey(genre, level);
        var list = stock[sk] || [];
        if (list.length) {
            var copy = Object.assign({}, stock);
            copy[sk] = list.slice(1);
            stock = copy;
            startWith(genre, level, list[0]);
            refill();
            return;
        }
        bundled(genre, level, function (p) {
            root.startWith(genre, level, p);
        });
        refill();
    }

    function openDaily(genre) {
        var key = slotKey(genre, 0, true);
        var saved = games[key];
        if (saved && saved.daily === today)
            return open(key);
        var d = stock[dailyKey(genre)];
        if (d && d.date === today) {
            setGame(key, Game.create(genre, dailyLevel(genre), d.puzzle, today));
            open(key);
            scheduleSave();
            return;
        }
        // Not generated yet: open it as soon as the worker delivers.
        waitingDaily = genre;
        refill();
    }

    function home() {
        saveNow();
        homeRev++;
        view = "home";
        game = null;
        info = null;
        marks = [];
        message = "";
    }

    // ---- Moves

    // Applies a move of the current game; returns false when it was empty.
    function play(move) {
        lastInput = Date.now();
        if (!game || game.solved || !move.length)
            return false;
        Game.play(game, move);
        afterMove();
        return true;
    }

    function afterMove() {
        if (marks.length)
            marks = [];
        message = "";
        // Kept in the game for the home tiles, which then need no derive().
        game.progress = Game.progress(game, info);
        if (Game.isSolved(game, info)) {
            game.solved = true;
            game.elapsed = elapsed;
            // A solved game is never edited again: its history goes.
            game.undo = [];
            game.redo = [];
            stats = Game.recordWin(stats, game);
            message = "";
            rev++;
            saveNow();
            return;
        }
        rev++;
        scheduleSave();
    }

    function undo() {
        lastInput = Date.now();
        if (game && !game.solved && Game.undo(game).length)
            afterMove();
    }

    function redo() {
        lastInput = Date.now();
        if (game && !game.solved && Game.redo(game).length)
            afterMove();
    }

    function verify() {
        lastInput = Date.now();
        if (!game || game.solved)
            return;
        marks = Game.check(game, info);
        var n = marks.length;
        if (game.genre === "sudoku")
            message = n ? n + (n > 1 ? " cases en conflit" : " case en conflit") : "Aucun conflit";
        else if (game.genre === "nonogram")
            message = n ? n + (n > 1 ? " cases fausses" : " case fausse") : "Aucune erreur";
        else if (game.genre === "loop")
            message = n ? n + (n > 1 ? " traits faux" : " trait faux") : "Aucune erreur";
        else
            message = n ? n + (n > 1 ? " ponts faux" : " pont faux") : "Aucune erreur";
    }

    function hint(selected) {
        lastInput = Date.now();
        if (!game || game.solved)
            return;
        var move = Game.hint(game, info, selected);
        if (!move.length)
            return;
        game.hints = (game.hints || 0) + 1;
        play(move);
        if (!game.solved)
            message = "Indice " + game.hints;
    }

    function restartGame() {
        play(Game.restart(game));
    }

    // Current run of daily puzzles solved, 0 once a day was missed.
    function streak(genre) {
        var d = stats[genre + "/daily"];
        return d && (d.last === today || Game.dayAfter(d.last) === today) ? d.streak : 0;
    }

    function toggleTimer() {
        showTimer = !showTimer;
        scheduleSave();
    }

    // ---- Views

    Home {
        anchors.fill: parent
        visible: root.view === "home"
        app: root
    }

    Loader {
        anchors.fill: parent
        active: root.view === "game" && root.game !== null
        sourceComponent: GameView {
            app: root
        }
    }

    StatsView {
        anchors.fill: parent
        visible: root.view === "stats"
        app: root
    }

    EdgeClose {
        anchors.fill: parent
        unit: root.s
        onSwipedUp: {
            root.saveNow();
            root.close();
        }
    }
}
