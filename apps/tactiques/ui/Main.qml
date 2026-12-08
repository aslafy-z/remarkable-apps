pragma ComponentBehavior: Bound
import QtQuick 2.15
import Qt.labs.settings 1.0
import "Chess.js" as Chess
import "Logic.js" as Logic
import "Rating.js" as Rating
import "Themes.js" as Themes

// Tactiques: chess puzzles from the Lichess database, fully offline.
// Layout, top to bottom left of the control rail: header, information
// panel, status line, board, file letters.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() { saveCurrent(); }

    // Injected by the tests and the screenshot tool.
    property string settingsFile: "/home/root/.config/tactiques.ini"
    property url dataUrl: Qt.resolvedUrl("../data/")
    property var rand: Math.random
    property var now: function () { return new Date(); }
    // Delays before the opponent's moves, in milliseconds (0 in tests).
    property int introDelay: 700
    property int replyDelay: 500

    readonly property real s: width / 1404
    readonly property real railW: rail.width
    readonly property real contentW: width - railW

    Settings {
        id: store
        fileName: root.settingsFile
        category: "tactiques"
        property int rating: Rating.START
        property int rd: Rating.START_RD
        property string history: "[]"
        property string stats: "{}"
        property string seen: ""
        property int bestStreak: 0
        property string mode: "train"
        property string theme: ""
        property string current: ""
    }

    // ---- State -----------------------------------------------------------

    property string view: "board"        // board, modes, history
    property var attempt: null
    // Bumped after every change inside `attempt`, which bindings cannot see.
    property int rev: 0
    // intro (before the opponent's first move), play, reply, done, loading
    property string phase: "loading"
    property string message: ""
    property int selected: -1
    property var targets: []
    property int hintSquare: -1
    // Move waiting for its promotion piece: {from, to}, or null.
    property var promotion: null
    // Ply shown while reviewing a finished puzzle, or -1 for the live board.
    property int reviewPly: -1
    property bool replay: false
    property var queue: []
    property int lastDelta: 0
    property bool deltaShown: false
    property int sessionSolved: 0
    property int sessionFailed: 0
    property var shards: ({})
    property var history: []
    property var stats: ({})
    property bool confirmAbandon: false
    // Counter of puzzle requests; a shard answer for an older one is dropped.
    property int loadSeq: 0
    // Start of the status line when the opponent answers.
    property string replyPrefix: "Bon coup. "
    readonly property int bestStreakValue: store.bestStreak
    readonly property string modeKey: store.mode
    readonly property string themeKey: store.theme
    readonly property int ratingValue: store.rating
    // Milliseconds spent loading and parsing the last shard.
    property int loadMs: 0

    // Série
    property bool streakActive: false
    property bool streakOver: false
    property int streakSolved: 0
    property int streakMaxRating: 0
    property real streakLeftMs: Logic.STREAK_SECONDS * 1000
    property string clockShown: Logic.clockText(Logic.STREAK_SECONDS)

    readonly property bool running: attempt !== null && rev >= 0 && !Logic.finished(attempt)
    readonly property bool over: attempt !== null && rev >= 0 && Logic.finished(attempt)
    readonly property var shownPosition: {
        if (!attempt || rev < 0) return null;
        if (reviewPly >= 0) return attempt.positions[reviewPly];
        return Logic.current(attempt);
    }

    function sideName(color) { return color === "w" ? "les Blancs" : "les Noirs"; }
    function capital(t) { return t.charAt(0).toUpperCase() + t.slice(1); }
    function ratingText() { return store.rating + (store.rd > 110 ? " ?" : ""); }
    function modeLabel() {
        if (store.mode === "streak") return "Série";
        if (store.mode === "theme") return Logic.themeLabel(store.theme);
        return "Entraînement";
    }

    Component.onCompleted: {
        history = JSON.parse(store.history);
        stats = JSON.parse(store.stats);
        if (store.mode === "streak") store.mode = "train";
        var cur = store.current ? JSON.parse(store.current) : null;
        if (cur && cur.b !== undefined && !cur.done) {
            replay = !!cur.replay;
            var seq = ++loadSeq;
            withShard(cur.b, function (lines) {
                if (seq !== loadSeq) return;
                // The index is checked against the id: new puzzle data may
                // have moved or dropped the puzzle.
                var i = Logic.findInShard(lines, cur.id, cur.i);
                if (i >= 0) startPuzzle(Logic.parseLine(lines[i], cur.b, i), cur);
                else nextPuzzle();
            });
        } else {
            nextPuzzle();
        }
    }

    // ---- Data --------------------------------------------------------------

    function withShard(band, done) {
        if (shards[band]) {
            done(shards[band]);
            return;
        }
        var t0 = Date.now();
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var lines = Logic.splitShard(xhr.responseText || "");
            // An empty answer is a failed read: not cached, so that it is
            // tried again next time.
            if (lines.length) {
                var next = Object.assign({}, shards);
                next[band] = lines;
                shards = next;
            }
            loadMs = Date.now() - t0;
            console.log("tactiques: shard", band, lines.length, "puzzles in", loadMs, "ms");
            done(lines);
        };
        xhr.open("GET", dataUrl + Logic.shardName(band));
        xhr.send();
    }

    // Finds an unseen puzzle near `target`, trying the bands in order.
    // When every matching puzzle was seen, forgets the seen puzzles of
    // those bands once and starts over. `seq` drops the answer of a
    // request that a newer one replaced.
    function pickFrom(seq, bands, target, code, spread, k, retried) {
        if (seq !== loadSeq) return;
        if (k >= bands.length) {
            if (retried) {
                phase = "done";
                message = "Aucun problème trouvé.";
                return;
            }
            var seen = store.seen;
            for (var j = 0; j < bands.length; j++) seen = Logic.seenClearBand(seen, bands[j]);
            store.seen = seen;
            pickFrom(seq, bands, target, code, spread, 0, true);
            return;
        }
        withShard(bands[k], function (lines) {
            if (seq !== loadSeq) return;
            var i = Logic.pickInBand(lines, bands[k], target, code, store.seen, root.rand, spread);
            if (i < 0) {
                pickFrom(seq, bands, target, code, spread, k + 1, retried);
                return;
            }
            startPuzzle(Logic.parseLine(lines[i], bands[k], i), null);
        });
    }

    function stopTimers() {
        introTimer.stop();
        replyTimer.stop();
        streakNextTimer.stop();
    }

    function nextPuzzle() {
        stopTimers();
        var seq = ++loadSeq;
        phase = "loading";
        message = "Chargement…";
        if (queue.length && store.mode !== "streak") {
            var q = queue[0];
            queue = queue.slice(1);
            openById(q.id, q.b);
            return;
        }
        replay = false;
        if (store.mode === "streak") {
            var target = Logic.streakTarget(streakSolved);
            pickFrom(seq, Logic.bandOrder(target, ""), target, "", 10, 0, false);
        } else if (store.mode === "theme" && store.theme) {
            pickFrom(seq, Logic.bandOrder(store.rating, store.theme), store.rating, store.theme, 30, 0, false);
        } else {
            pickFrom(seq, Logic.bandOrder(store.rating, ""), store.rating, "", 30, 0, false);
        }
    }

    // Opens a puzzle by its id: a replay from the history, never rated,
    // unless `rated` is set.
    function openById(id, band, rated) {
        stopTimers();
        var seq = ++loadSeq;
        replay = !rated;
        phase = "loading";
        withShard(band, function (lines) {
            if (seq !== loadSeq) return;
            var i = Logic.findInShard(lines, id, -1);
            if (i >= 0) startPuzzle(Logic.parseLine(lines[i], band, i), null);
            else nextPuzzle();
        });
    }

    // ---- Solving -------------------------------------------------------------

    function startPuzzle(puzzle, restored) {
        var t0 = Date.now();
        var a = Logic.startAttempt(puzzle);
        var t1 = Date.now();
        Chess.legalMoves(a.positions[1]);
        console.log("tactiques: puzzle", puzzle.id, "line prepared in", t1 - t0, "ms, legal moves in",
                    Date.now() - t1, "ms");
        stopTimers();
        a.recorded = false;
        if (restored) {
            a.failed = !!restored.failed;
            a.recorded = !!restored.recorded;
        }
        store.seen = Logic.seenAdd(store.seen, Logic.globalIndex(puzzle.band, puzzle.index));
        attempt = a;
        selected = -1;
        targets = [];
        hintSquare = -1;
        promotion = null;
        reviewPly = -1;
        deltaShown = false;
        rev++;
        saveCurrent();
        phase = "intro";
        message = capital(sideName(a.positions[0].turn)) + " vont jouer…";
        if (introDelay > 0) introTimer.restart(); else playIntro();
    }

    function playIntro() {
        if (!attempt || attempt.ply !== 0) return;
        Logic.advance(attempt);
        rev++;
        phase = "play";
        message = capital(sideName(attempt.positions[0].turn)) + " ont joué " + attempt.sans[0]
            + ". À vous, trait " + (attempt.player === "w" ? "aux Blancs" : "aux Noirs") + ".";
    }

    Timer { id: introTimer; interval: root.introDelay; onTriggered: root.playIntro() }
    Timer { id: replyTimer; interval: root.replyDelay; onTriggered: root.playReply() }
    Timer { id: streakNextTimer; interval: 900; onTriggered: root.nextPuzzle() }

    function playReply() {
        if (!attempt || Logic.finished(attempt)) return;
        var k = attempt.ply;
        Logic.advance(attempt);
        rev++;
        phase = "play";
        message = replyPrefix + capital(sideName(attempt.positions[k].turn)) + " ont joué "
            + attempt.sans[k] + ". À vous.";
    }

    function canMove() {
        return attempt !== null && phase === "play" && Logic.playerToMove(attempt) && reviewPly < 0;
    }

    function legalFrom(sq) {
        var pos = Logic.current(attempt);
        return Chess.legalMoves(pos).filter(function (m) { return m.from === sq; });
    }

    function select(sq) {
        selected = sq;
        targets = sq < 0 ? [] : legalFrom(sq).map(function (m) { return m.to; })
            .filter(function (t, i, all) { return all.indexOf(t) === i; });
    }

    function tapSquare(sq) {
        if (!canMove()) return;
        if (selected >= 0 && targets.indexOf(sq) >= 0) {
            tryMove(selected, sq);
            return;
        }
        var p = Logic.current(attempt).board[sq];
        if (p !== "" && Chess.colorOf(p) === attempt.player)
            select(sq === selected ? -1 : sq);
        else
            select(-1);
    }

    function dragMove(from, to) {
        if (!canMove()) return;
        var p = Logic.current(attempt).board[from];
        if (p === "" || Chess.colorOf(p) !== attempt.player) return;
        select(from);
        if (targets.indexOf(to) >= 0) tryMove(from, to);
    }

    function tryMove(from, to) {
        var moves = legalFrom(from).filter(function (m) { return m.to === to; });
        if (!moves.length) return;
        if (moves.length > 1) {
            promotion = { from: from, to: to };
            return;
        }
        commit(moves[0]);
    }

    function choosePromotion(piece) {
        var p = promotion;
        promotion = null;
        if (!p) return;
        var moves = legalFrom(p.from).filter(function (m) { return m.to === p.to && m.promo === piece; });
        if (moves.length) commit(moves[0]);
    }

    function commit(move) {
        select(-1);
        hintSquare = -1;
        var result = Logic.playerMove(attempt, move);
        rev++;
        if (result === "next") {
            phase = "reply";
            replyPrefix = "Bon coup. ";
            message = "Bon coup…";
            if (replyDelay > 0) replyTimer.restart(); else playReply();
        } else if (result === "solved") {
            finish();
        } else {
            record(false);
            if (store.mode === "streak") {
                endStreak("Raté : " + attempt.wrong.san + " n'était pas le bon coup.");
            } else {
                phase = "play";
                message = "Raté : " + attempt.wrong.san + ". Réessayez ou voyez la solution.";
            }
        }
        saveCurrent();
    }

    function finish() {
        phase = "done";
        record(!attempt.failed);
        if (store.mode === "streak" && streakActive) {
            if (!attempt.failed) {
                streakSolved++;
                streakMaxRating = Math.max(streakMaxRating, attempt.puzzle.rating);
                if (streakSolved > store.bestStreak) store.bestStreak = streakSolved;
                updateClock(true);
                message = "Résolu ! Série : " + streakSolved + ".";
                streakNextTimer.restart();
                return;
            }
        }
        message = attempt.failed ? "Ligne terminée. Problème compté comme raté."
                                 : (attempt.altMate ? "Résolu, par un autre mat !" : "Résolu !");
    }

    // Stores the result of the first attempt at the current puzzle.
    function record(ok) {
        if (!attempt || attempt.recorded) return;
        attempt.recorded = true;
        var p = attempt.puzzle;
        var rated = !replay && store.mode !== "streak";
        var delta = 0;
        if (rated) {
            var r = Rating.update(store.rating, store.rd, p.rating, ok);
            delta = r.rating - store.rating;
            store.rating = r.rating;
            store.rd = r.rd;
            stats = Logic.addStats(stats, p.codes, ok);
            store.stats = JSON.stringify(stats);
        }
        lastDelta = delta;
        deltaShown = rated;
        if (ok) sessionSolved++; else sessionFailed++;
        history = Logic.addHistory(history, {
            id: p.id, b: p.band, r: p.rating, ok: ok, t: Math.floor(now().getTime() / 1000),
            m: replay ? "r" : store.mode === "streak" ? "s" : store.mode === "theme" ? "t" : "e",
            c: p.codes, d: delta
        });
        store.history = JSON.stringify(history);
        saveCurrent();
    }

    // The puzzle to reopen at the next launch. A Série puzzle is not kept:
    // the app reopens in Entraînement, where it would become rated.
    function saveCurrent() {
        if (!attempt) return;
        if (store.mode === "streak") {
            store.current = "";
            return;
        }
        store.current = JSON.stringify({
            id: attempt.puzzle.id, b: attempt.puzzle.band, i: attempt.puzzle.index, replay: replay,
            failed: attempt.failed, recorded: !!attempt.recorded, done: Logic.finished(attempt)
        });
    }

    function useHint() {
        if (!canMove() || hintSquare >= 0) return;
        Logic.giveUp(attempt);
        record(false);
        hintSquare = Logic.expectedMove(attempt).from;
        rev++;
        message = "Indice : jouez la pièce encadrée. Problème compté comme raté.";
    }

    function showSolutionStep() {
        if (!attempt || Logic.finished(attempt) || phase === "reply" || phase === "intro") return;
        if (store.mode === "streak" && streakActive) return;
        Logic.giveUp(attempt);
        record(false);
        select(-1);
        hintSquare = -1;
        promotion = null;
        var k = attempt.ply;
        Logic.advance(attempt);
        rev++;
        saveCurrent();
        if (Logic.finished(attempt)) {
            phase = "done";
            message = "Solution : " + attempt.sans[k] + ". Fin de la ligne.";
            return;
        }
        phase = "reply";
        message = "Solution : " + attempt.sans[k] + ".";
        replyPrefix = message + " ";
        if (replyDelay > 0) replyTimer.restart(); else playReply();
    }

    function retryMove() {
        if (!attempt || !attempt.wrong || (store.mode === "streak" && streakActive)) return;
        Logic.retry(attempt);
        rev++;
        phase = "play";
        message = "À vous, cherchez un autre coup.";
    }

    function next() {
        // During a run the next puzzle comes by itself.
        if (store.mode === "streak" && streakActive) return;
        if (!over && !(store.mode === "streak" && streakOver)) return;
        if (store.mode === "streak" && streakOver) {
            startStreak();
            return;
        }
        nextPuzzle();
    }

    // ---- Modes -----------------------------------------------------------------

    function setMode(mode, theme) {
        confirmAbandon = false;
        stopStreak();
        queue = [];
        store.mode = mode;
        store.theme = theme || "";
        view = "board";
        if (mode === "streak") startStreak();
        else nextPuzzle();
    }

    // Switches mode without loading a puzzle (used before a replay).
    function setModeQuiet(mode) {
        store.mode = mode;
        store.theme = "";
    }

    function startStreak() {
        queue = [];
        store.mode = "streak";
        streakActive = true;
        streakOver = false;
        streakSolved = 0;
        streakMaxRating = 0;
        streakLeftMs = Logic.STREAK_SECONDS * 1000;
        updateClock(true);
        streakClock.restart();
        nextPuzzle();
    }

    function streakNextTimerStop() { streakNextTimer.stop(); }

    function stopStreak() {
        streakActive = false;
        streakOver = false;
        streakClock.stop();
        streakNextTimer.stop();
    }

    // Ends the run. The puzzle on the board stays open for review but
    // counts as failed, so finishing it later records nothing.
    function endStreak(why) {
        if (attempt && !Logic.finished(attempt)) {
            Logic.giveUp(attempt);
            record(false);
        }
        promotion = null;
        streakActive = false;
        streakOver = true;
        streakClock.stop();
        streakNextTimer.stop();
        updateClock(true);
        phase = attempt && !Logic.finished(attempt) ? "play" : "done";
        message = why + " Série terminée : " + streakSolved + (streakSolved > 1 ? " résolus." : " résolu.");
    }

    // Refreshes the shown clock: on each move, and every 10 s in the last
    // minute, so that e-ink does not repaint every second.
    function updateClock(force) {
        var secs = Math.ceil(streakLeftMs / 1000);
        if (force || (secs <= 60 && secs % 10 === 0)) clockShown = Logic.clockText(secs);
    }

    Timer {
        id: streakClock
        interval: 1000
        repeat: true
        onTriggered: {
            // The clock runs only while the player has the move.
            if (root.phase !== "play" || !root.streakActive) return;
            root.streakLeftMs -= interval;
            root.updateClock(false);
            if (root.streakLeftMs <= 0) {
                root.streakLeftMs = 0;
                root.endStreak("Temps écoulé.");
            }
        }
    }

    // ---- Layout ----------------------------------------------------------------

    readonly property real headerH: Math.round(72 * s)
    readonly property real infoH: Math.round(448 * s)
    readonly property real statusH: Math.round(96 * s)
    readonly property real gutter: Math.round(68 * s)
    readonly property real boardSize: contentW - gutter

    Item {
        id: header
        width: root.contentW
        height: root.headerH

        Text {
            anchors.left: parent.left
            anchors.leftMargin: Math.round(24 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            text: "Tactiques"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: Math.round(40 * root.s)
        }

        // Série clock: ten segments, one removed every 30 s.
        Row {
            id: clockBar
            objectName: "clockBar"
            visible: store.mode === "streak"
            anchors.right: clockText.left
            anchors.rightMargin: Math.round(16 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(6 * root.s)
            Repeater {
                model: 10
                Rectangle {
                    required property int index
                    width: Math.round(28 * root.s)
                    height: Math.round(28 * root.s)
                    border.color: "black"
                    border.width: Math.max(1, Math.round(2 * root.s))
                    color: index < Math.ceil(root.streakLeftMs / 30000) ? "black" : "white"
                }
            }
        }

        Text {
            id: clockText
            visible: store.mode === "streak"
            anchors.right: ratingLabel.left
            anchors.rightMargin: Math.round(24 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            text: root.clockShown
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(34 * root.s)
        }

        Text {
            id: ratingLabel
            anchors.right: parent.right
            anchors.rightMargin: Math.round(24 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            text: "Classement " + root.ratingText()
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * root.s)
        }

        Rectangle {
            anchors.bottom: parent.bottom
            width: parent.width
            height: Math.max(1, Math.round(2 * root.s))
            color: "black"
        }
    }

    // ---- Board view -------------------------------------------------------------

    Item {
        id: boardView
        visible: root.view === "board"
        y: root.headerH
        width: root.contentW
        height: root.height - root.headerH

        InfoPanel {
            id: info
            app: root
            s: root.s
            width: parent.width
            height: root.infoH
        }

        Text {
            id: statusLine
            objectName: "status"
            y: root.infoH
            x: root.gutter
            width: root.boardSize
            height: root.statusH
            verticalAlignment: Text.AlignVCenter
            text: root.message
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round((root.message.length > 60 ? 28 : 34) * root.s)
        }

        Board {
            id: chessBoard
            objectName: "board"
            x: root.gutter
            y: root.infoH + root.statusH
            width: root.boardSize
            height: root.boardSize
            s: root.s
            position: root.shownPosition
            flipped: root.attempt !== null && root.attempt.player === "b"
            selected: root.selected
            targets: root.targets
            hint: root.hintSquare
            dragMoves: !root.over
            last: {
                if (!root.attempt || root.rev < 0) return null;
                if (root.reviewPly >= 0)
                    return root.reviewPly === 0 ? null
                        : Chess.findUci(root.attempt.positions[root.reviewPly - 1], root.attempt.puzzle.moves[root.reviewPly - 1]);
                return Logic.lastMove(root.attempt);
            }
            check: {
                var p = root.shownPosition;
                return p && Chess.inCheck(p) ? p.kings[p.turn] : -1;
            }
            onSquareTapped: sq => root.tapSquare(sq)
            onDragged: (from, to) => root.dragMove(from, to)
            onSwipedLeft: root.next()
        }

        // Rank numbers in the left gutter, file letters under the board.
        Repeater {
            model: 8
            Text {
                required property int index
                x: 0
                y: chessBoard.y + index * chessBoard.cell
                width: root.gutter
                height: chessBoard.cell
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
                text: chessBoard.flipped ? String(index + 1) : String(8 - index)
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * root.s)
                color: "#555555"
            }
        }
        Repeater {
            model: 8
            Text {
                required property int index
                x: chessBoard.x + index * chessBoard.cell
                y: chessBoard.y + chessBoard.height
                width: chessBoard.cell
                height: Math.round(40 * root.s)
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
                text: "abcdefgh"[chessBoard.flipped ? 7 - index : index]
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * root.s)
                color: "#555555"
            }
        }

        Promotion {
            id: promo
            objectName: "promotion"
            visible: root.promotion !== null
            anchors.fill: chessBoard
            s: root.s
            board: chessBoard
            square: root.promotion ? root.promotion.to : -1
            white: root.attempt !== null && root.attempt.player === "w"
            onChosen: piece => root.choosePromotion(piece)
            onCanceled: root.promotion = null
        }
    }

    ModesView {
        id: modesView
        objectName: "modesView"
        visible: root.view === "modes"
        app: root
        s: root.s
        y: root.headerH
        width: root.contentW
        height: root.height - root.headerH
    }

    HistoryView {
        id: historyView
        objectName: "historyView"
        visible: root.view === "history"
        app: root
        s: root.s
        y: root.headerH
        width: root.contentW
        height: root.height - root.headerH
    }

    // ---- Rail ------------------------------------------------------------------

    Rail {
        id: rail
        s: root.s
        anchors.right: parent.right
        height: parent.height

        RailButton {
            objectName: "solutionButton"
            s: root.s
            visible: root.view === "board" && !root.confirmAbandon
            text: "Solution"
            enabled: root.attempt !== null && !root.over && (root.phase === "play")
                     && !(store.mode === "streak" && root.streakActive)
            onClicked: root.showSolutionStep()
        }
        RailButton {
            objectName: "hintButton"
            s: root.s
            visible: root.view === "board" && !root.confirmAbandon
            text: "Indice"
            enabled: root.canMoveNow && root.hintSquare < 0
                     && !(store.mode === "streak" && root.streakActive)
            onClicked: root.useHint()
        }
        RailButton {
            objectName: "retryButton"
            s: root.s
            visible: root.view === "board" && !root.confirmAbandon
            text: "Réessayer"
            enabled: root.attempt !== null && root.rev >= 0 && root.attempt.wrong !== null
                     && !(store.mode === "streak" && root.streakActive)
            onClicked: root.retryMove()
        }
        RailButton {
            objectName: "nextButton"
            s: root.s
            visible: root.view === "board" && !root.confirmAbandon
            text: store.mode === "streak" && root.streakOver ? "Nouvelle série" : "Suivant"
            textSize: store.mode === "streak" && root.streakOver ? 19 : 26
            enabled: (root.over && !(store.mode === "streak" && root.streakActive))
                     || (store.mode === "streak" && root.streakOver)
            onClicked: root.next()
        }
        // Gap between the puzzle controls and the navigation.
        Item {
            visible: root.view === "board"
            width: 1
            height: Math.round(12 * root.s)
        }

        // History view controls.
        RailButton {
            objectName: "replayFailedButton"
            s: root.s
            visible: root.view === "history"
            text: "Rejouer ratés"
            textSize: 22
            enabled: historyView.failedCount > 0
            onClicked: historyView.replayFailed()
        }
        RailButton {
            objectName: "filterButton"
            s: root.s
            visible: root.view === "history"
            caption: "Afficher"
            value: historyView.onlyFailed ? "Ratés" : "Tous"
            onClicked: historyView.onlyFailed = !historyView.onlyFailed
        }
        RailButton {
            objectName: "pageUpButton"
            s: root.s
            visible: root.view === "history"
            text: "Page préc."
            textSize: 22
            enabled: historyView.page > 0
            onClicked: historyView.page--
        }
        RailButton {
            objectName: "pageDownButton"
            s: root.s
            visible: root.view === "history"
            text: "Page suiv."
            textSize: 22
            enabled: historyView.page < historyView.pages - 1
            onClicked: historyView.page++
        }

        // Abandon a running Série.
        RailButton {
            objectName: "abandonButton"
            s: root.s
            visible: root.confirmAbandon
            text: "Abandonner"
            textSize: 22
            selected: true
            onClicked: {
                root.confirmAbandon = false;
                root.endStreak("Série abandonnée.");
                root.view = "modes";
            }
        }
        RailButton {
            objectName: "continueButton"
            s: root.s
            visible: root.confirmAbandon
            text: "Continuer"
            onClicked: root.confirmAbandon = false
        }

        RailButton {
            objectName: "historyButton"
            s: root.s
            text: "Historique"
            textSize: 24
            selected: root.view === "history"
            enabled: !root.confirmAbandon
            onClicked: {
                if (root.view === "history") { root.view = "board"; return; }
                if (store.mode === "streak" && root.streakActive) { root.confirmAbandon = true; return; }
                historyView.page = 0;
                root.view = "history";
            }
        }
        RailButton {
            objectName: "modeButton"
            s: root.s
            caption: "Mode"
            value: root.modeLabel()
            valueSize: value.length > 9 ? 17 : 24
            selected: root.view === "modes"
            enabled: !root.confirmAbandon
            onClicked: {
                if (root.view === "modes") { root.view = "board"; return; }
                if (store.mode === "streak" && root.streakActive) { root.confirmAbandon = true; return; }
                root.view = "modes";
            }
        }
        RailButton {
            objectName: "backButton"
            s: root.s
            text: "Retour"
            enabled: root.view !== "board" && !root.confirmAbandon
            onClicked: root.view = "board"
        }
        RailButton {
            objectName: "closeButton"
            s: root.s
            text: "Fermer"
            onClicked: { root.saveCurrent(); root.close(); }
        }
    }

    readonly property bool canMoveNow: rev >= 0 && phase === "play" && attempt !== null
                                       && Logic.playerToMove(attempt) && reviewPly < 0

    Text {
        id: abandonNote
        visible: root.confirmAbandon
        anchors.right: rail.left
        anchors.rightMargin: Math.round(24 * root.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(260 * root.s)
        width: Math.round(560 * root.s)
        horizontalAlignment: Text.AlignRight
        wrapMode: Text.WordWrap
        text: "Abandonner la série en cours ? Score actuel : " + root.streakSolved + ", record : " + store.bestStreak + "."
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(30 * root.s)
        Rectangle {
            z: -1
            anchors.fill: parent
            anchors.margins: -Math.round(20 * root.s)
            border.color: "black"
            border.width: Math.max(2, Math.round(3 * root.s))
            radius: Math.round(16 * root.s)
        }
    }

    EdgeClose {
        anchors.fill: parent
        unit: root.s
        onSwipedUp: { root.saveCurrent(); root.close(); }
    }
}
