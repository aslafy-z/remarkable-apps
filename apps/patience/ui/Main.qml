pragma ComponentBehavior: Bound

import QtQuick 2.15
import Qt.labs.settings 1.0
import "Engine.js" as Engine
import "Solver.js" as Solver
import "Layout.js" as Layout
import "Deals.js" as Deals

// Patience (Klondike, FreeCell, Spider) for the reMarkable 2, as an AppLoad
// frontend. Tap a card to select it with the cards above it, tap where it
// goes; tap it again to send it to the best place. Controls sit in one
// column along the right edge, stacked from the bottom.
Rectangle {
    id: root

    signal close
    function unloading() {
        persist();
    }

    // Where options, games in progress and statistics are kept. The test
    // harness points it elsewhere.
    property string settingsFile: "/home/root/.config/patience.ini"
    // Random source for new deals; tests pass a seeded one.
    property var rand: Math.random
    // Hint search limits; the tablet is far slower than a PC.
    property int hintNodes: 4000
    property int hintMillis: 1500

    // Layout scale: 1 on the full 1404 px wide screen.
    readonly property real s: width / 1404

    readonly property var variants: [
        { key: "klondike1", variant: Engine.KLONDIKE, opts: { draw: 1 }, name: "Klondike", detail: "pioche 1" },
        { key: "klondike3", variant: Engine.KLONDIKE, opts: { draw: 3 }, name: "Klondike", detail: "pioche 3" },
        { key: "freecell", variant: Engine.FREECELL, opts: {}, name: "FreeCell", detail: "4 cases libres" },
        { key: "spider1", variant: Engine.SPIDER, opts: { suits: 1 }, name: "Spider", detail: "1 couleur" },
        { key: "spider2", variant: Engine.SPIDER, opts: { suits: 2 }, name: "Spider", detail: "2 couleurs" },
        { key: "spider4", variant: Engine.SPIDER, opts: { suits: 4 }, name: "Spider", detail: "4 couleurs" }
    ]

    property string vkey: "klondike1"
    readonly property var variant: variantOf(vkey)
    // The game is mutated in place; refresh() republishes what the view
    // binds to.
    property var game: Engine.newGame(Engine.KLONDIKE, { draw: 1 }, 1)
    property var hist: []
    property var redoStack: []
    property var geo: null
    property var pos: []
    property var faceUp: []
    property var faces: []
    property var inRun: []
    property var sel: null
    // Time of the last selection or move, for the double-tap guard.
    property double actionTime: 0
    property var hintStep: null
    property string message: ""
    property int elapsed: 0
    property bool started: false
    property bool won: false
    property bool autoMove: true
    property bool winnable: true
    property var stats: ({})
    // Saved game per variant key, as written in the settings file.
    property var games: ({})
    // Version of the saved game format; another version is ignored.
    readonly property int saveFormat: 1
    // "" (the table), "jeu" (variants and statistics) or "confirm".
    property string page: ""
    property bool flashing: false

    // Stock action available now (draw, deal, recycle) and Spider deals left.
    property var stockStep: null
    property int dealsLeft: 0

    anchors.fill: parent
    color: "white"

    Settings {
        id: store
        fileName: root.settingsFile
        category: "patience"
        property string vkey: "klondike1"
        property bool autoMove: true
        property bool winnable: true
        property string stats: "{}"
    }

    Component.onCompleted: {
        autoMove = store.autoMove;
        winnable = store.winnable;
        stats = parseJson(store.stats);
        var saved = {};
        for (var i = 0; i < variants.length; i++) {
            var entry = parseJson(store.value("game_" + variants[i].key, ""));
            if (entry.v === root.saveFormat)
                saved[variants[i].key] = entry;
        }
        games = saved;
        load(variantOf(store.vkey) ? store.vkey : "klondike1");
    }

    onWidthChanged: refresh()
    onHeightChanged: refresh()

    function parseJson(text) {
        try {
            var v = JSON.parse(text);
            return v && typeof v === "object" ? v : {};
        } catch (e) {
            return {};
        }
    }

    function variantOf(key) {
        for (var i = 0; i < variants.length; i++)
            if (variants[i].key === key)
                return variants[i];
        return null;
    }

    // --- state ------------------------------------------------------------

    function refresh() {
        if (!game || board.width <= 0)
            return;
        var lay = Layout.compute(game, board.width, board.height, s);
        var runs = [];
        for (var c = 0; c < game.n; c++)
            runs.push(false);
        if (game.variant === Engine.SPIDER)
            for (var t = 0; t < game.tabs.length; t++) {
                var pile = game.piles[game.tabs[t]];
                for (var i = 1; i < pile.length; i++) {
                    var a = pile[i], b = pile[i - 1];
                    if (game.up[a] && game.up[b] && game.suit[a] === game.suit[b] && game.rank[b] === game.rank[a] + 1) {
                        runs[a] = true;
                        runs[b] = true;
                    }
                }
            }
        stockStep = Engine.stockMove(game);
        dealsLeft = game.variant === Engine.SPIDER ? Math.ceil(game.piles[game.stock].length / 10) : 0;
        geo = lay;
        pos = lay.pos;
        faceUp = game.up.slice();
        inRun = runs;
    }

    function setFaces() {
        var f = [];
        for (var c = 0; c < game.n; c++)
            f.push({ rank: game.rank[c], suit: game.suit[c] });
        faces = f;
    }

    // Writes the current variant's game only (one settings key each), the
    // options and the statistics.
    function persist() {
        var entry = { v: saveFormat, seed: game.seed, hist: hist, redo: redoStack, elapsed: elapsed, started: started, won: won };
        var copy = {};
        for (var k in games)
            copy[k] = games[k];
        copy[vkey] = entry;
        games = copy;
        store.setValue("game_" + vkey, JSON.stringify(entry));
        store.vkey = vkey;
        store.autoMove = autoMove;
        store.winnable = winnable;
        store.stats = JSON.stringify(stats);
    }

    // Opens the saved game of a variant, or deals a new one.
    function load(key) {
        vkey = key;
        var saved = games[key];
        var v = variantOf(key);
        sel = null;
        hintStep = null;
        message = "";
        // A won game is over: its variant opens on a new deal.
        if (saved && saved.seed !== undefined && !saved.won) {
            var replayed = null;
            try {
                replayed = Engine.replay(v.variant, v.opts, saved.seed, saved.hist || []);
            } catch (e) {
                replayed = null;
            }
            if (replayed) {
                game = replayed;
                hist = saved.hist || [];
                redoStack = saved.redo || [];
                elapsed = saved.elapsed || 0;
                started = !!saved.started;
                won = false;
                setFaces();
                refresh();
                return;
            }
            console.log("patience: saved", key, "game does not replay, new deal");
        }
        deal(pickSeed(v));
    }

    function pickSeed(v) {
        if (v.variant === Engine.FREECELL) {
            for (;;) {
                var d = 1 + Math.floor(rand() * Deals.freecellCount);
                if (Deals.freecellSkip.indexOf(d) < 0)
                    return d;
            }
        }
        if (v.variant === Engine.KLONDIKE && winnable) {
            var list = v.opts.draw === 3 ? Deals.klondike3 : Deals.klondike1;
            if (list.length)
                return list[Math.floor(rand() * list.length)];
        }
        return 1 + Math.floor(rand() * 999999);
    }

    function deal(seed) {
        var v = variant;
        game = Engine.newGame(v.variant, v.opts, seed);
        hist = [];
        redoStack = [];
        elapsed = 0;
        started = false;
        won = false;
        sel = null;
        hintStep = null;
        message = "";
        flash();
        setFaces();
        refresh();
        persist();
    }

    function stat(key) {
        var st = stats[key] || {};
        return { played: st.played || 0, won: st.won || 0, best: st.best || 0, streak: st.streak || 0, bestStreak: st.bestStreak || 0 };
    }

    function setStat(key, st) {
        var copy = JSON.parse(JSON.stringify(stats));
        copy[key] = st;
        stats = copy;
    }

    // A deal counts as played from its first move; leaving it unwon for
    // another deal counts as a loss.
    function abandon() {
        if (started && !won) {
            var st = stat(vkey);
            st.streak = 0;
            setStat(vkey, st);
        }
    }

    function newDeal() {
        page = "";
        abandon();
        deal(pickSeed(variant));
    }

    function commit(group) {
        if (!started) {
            started = true;
            var st = stat(vkey);
            st.played++;
            setStat(vkey, st);
        }
        hist = hist.concat([group]);
        redoStack = [];
        sel = null;
        hintStep = null;
        message = "";
        actionTime = Date.now();
        if (Engine.isWon(game)) {
            won = true;
            var w = stat(vkey);
            w.won++;
            w.streak++;
            w.bestStreak = Math.max(w.bestStreak, w.streak);
            var record = !w.best || elapsed < w.best;
            if (record)
                w.best = elapsed;
            setStat(vkey, w);
            message = "Gagné en " + clock(elapsed) + (record ? ", record !" : " !");
        }
        refresh();
        persist();
    }

    function clock(sec) {
        var m = Math.floor(sec / 60), r = sec % 60;
        return m + ":" + (r < 10 ? "0" : "") + r;
    }

    // --- actions ----------------------------------------------------------

    function name(card) {
        return Engine.cardName(game, card);
    }

    // Index of the card to select when pile p is tapped at index i: the
    // nearest card that starts a run that can move, or -1.
    function snap(p, i) {
        var pile = game.piles[p];
        if (!pile.length)
            return -1;
        if (game.kind[p] !== Engine.TAB)
            return Engine.canPick(game, p, 1) ? pile.length - 1 : -1;
        var max = Engine.maxRun(game, p);
        if (!max)
            return -1;
        if (i < 0)
            i = pile.length - 1;
        return Math.max(pile.length - max, Math.min(pile.length - 1, i));
    }

    function select(p, i) {
        sel = { pile: p, index: i };
        actionTime = Date.now();
        message = "";
    }

    function tap(x, y) {
        // E-ink shows a change late, which invites a second tap: a tap this
        // soon after a move or a selection belongs to it.
        if (won || page !== "" || Date.now() - actionTime < 400)
            return;
        hintStep = null;
        var h = Layout.hit(game, geo, x, y);
        if (!h) {
            sel = null;
            message = "";
            return;
        }
        var p = h.pile;
        if (game.kind[p] === Engine.STOCK) {
            sel = null;
            stock();
            return;
        }
        var idx = snap(p, h.index);
        if (sel) {
            if (p === sel.pile) {
                // Only a tap on the selected cards themselves (or below the
                // column) sends them; one on a card underneath drops them.
                var onRun = h.index < 0 || h.index >= sel.index;
                if (idx === sel.index && onRun) {
                    send();
                } else if (idx >= 0 && idx !== sel.index) {
                    select(p, idx);
                } else {
                    sel = null;
                }
                return;
            }
            var n = game.piles[sel.pile].length - sel.index;
            if (Engine.canMove(game, sel.pile, p, n)) {
                move(sel.pile, p, n);
                return;
            }
            // The run fits on that card but is too long for the free room:
            // say so rather than selecting the target.
            var base = game.piles[sel.pile][sel.index];
            var t = Engine.top(game, p);
            if (game.variant === Engine.FREECELL && game.kind[p] === Engine.TAB && t >= 0 && Engine.stacks(game, base, t)) {
                message = refusal(sel.pile, p, n);
                return;
            }
            if (idx >= 0 && game.kind[p] !== Engine.FOUND) {
                select(p, idx);
                return;
            }
            message = refusal(sel.pile, p, n);
            return;
        }
        if (idx >= 0)
            select(p, idx);
        else
            message = "";
    }

    function refusal(from, to, n) {
        if (game.variant === Engine.FREECELL && game.kind[to] === Engine.TAB) {
            var cap = Engine.capacity(game, to);
            if (n > cap)
                return cap === 1 ? "Une seule carte à la fois ici" : "Pas plus de " + cap + " cartes à la fois ici";
        }
        if (game.kind[to] === Engine.TAB && game.variant === Engine.KLONDIKE && !game.piles[to].length)
            return "Seul un roi va sur une colonne vide";
        return "Impossible ici";
    }

    function move(from, to, n) {
        commit(Engine.play(game, Engine.makeMove(game, from, to, n), autoMove));
    }

    // Second tap on the selection: best destination.
    function send() {
        var n = game.piles[sel.pile].length - sel.index;
        var to = Engine.bestTarget(game, sel.pile, n);
        if (to < 0) {
            message = "Aucune place pour " + name(game.piles[sel.pile][sel.index]);
            sel = null;
            return;
        }
        move(sel.pile, to, n);
    }

    function stock() {
        var m = Engine.stockMove(game);
        if (!m) {
            if (game.variant === Engine.SPIDER && game.piles[game.stock].length)
                message = "Remplissez les colonnes vides avant de distribuer";
            return;
        }
        if (game.variant === Engine.SPIDER)
            flash();
        commit(Engine.play(game, m, autoMove));
    }

    function undoMove() {
        if (!hist.length || won)
            return;
        var h = hist.slice();
        var group = h.pop();
        Engine.undoGroup(game, group);
        hist = h;
        redoStack = redoStack.concat([group]);
        sel = null;
        hintStep = null;
        message = "";
        refresh();
        persist();
    }

    function redoMove() {
        if (!redoStack.length || won)
            return;
        var r = redoStack.slice();
        var group = r.pop();
        if (!Engine.groupLegal(game, group)) {
            redoStack = [];
            persist();
            return;
        }
        Engine.applyGroup(game, group);
        redoStack = r;
        hist = hist.concat([group]);
        sel = null;
        hintStep = null;
        message = "";
        if (Engine.isWon(game)) {
            // A win reached again through Rétablir counts like any other.
            var keep = redoStack;
            hist = hist.slice(0, -1);
            commit(group);
            redoStack = keep;
            persist();
            return;
        }
        refresh();
        persist();
    }

    // Back to the deal; every move stays available through Rétablir.
    function replayDeal() {
        if (!hist.length || won)
            return;
        var r = redoStack.slice();
        for (var i = hist.length - 1; i >= 0; i--) {
            Engine.undoGroup(game, hist[i]);
            r.push(hist[i]);
        }
        hist = [];
        redoStack = r;
        sel = null;
        hintStep = null;
        message = "";
        flash();
        refresh();
        persist();
    }

    function collect() {
        var group = Engine.collect(game);
        if (group.length)
            commit(group);
        else
            message = "Rien à ranger";
    }

    function lastStep() {
        if (!hist.length)
            return null;
        var m = hist[hist.length - 1][0];
        return m[0] === Engine.MOVE ? [m[1], m[2], m[3]] : null;
    }

    function hint() {
        if (won)
            return;
        sel = null;
        hintStep = null;
        message = "Recherche…";
        hintTimer.start();
    }

    // Runs after the "Recherche…" line is on screen.
    Timer {
        id: hintTimer
        interval: 60
        onTriggered: {
            var res = Solver.hint(root.game, root.lastStep(), root.hintNodes, root.hintMillis, root.autoMove);
            console.log("patience: hint", root.vkey, res.how, "nodes", res.nodes, "ms", res.ms);
            root.showHint(res);
        }
    }

    function showHint(res) {
        if (res.how === "lost") {
            message = "Plus de victoire possible : annulez";
            return;
        }
        if (!res.step) {
            message = "Aucun coup utile";
            return;
        }
        hintStep = res.step;
        if (res.step[0] < 0) {
            var m = Engine.stockMove(game);
            message = "Indice : " + (game.variant === Engine.SPIDER ? "distribuer" : (m && m[0] === Engine.RECYCLE ? "retourner la pioche" : "piocher"));
            return;
        }
        var from = res.step[0], to = res.step[1], n = res.step[2];
        var pile = game.piles[from];
        var what = name(pile[pile.length - n]) + (n > 1 ? " et " + (n - 1) + (n > 2 ? " cartes" : " carte") : "");
        var where;
        var k = game.kind[to];
        if (k === Engine.FOUND)
            where = "en fondation";
        else if (k === Engine.CELL)
            where = "dans une case libre";
        else if (!game.piles[to].length)
            where = "sur une colonne vide";
        else
            where = "sur " + name(Engine.top(game, to));
        message = "Indice : " + what + " " + where;
    }

    function flash() {
        flashing = true;
        flashTimer.restart();
    }

    function leave() {
        persist();
        root.close();
    }

    Timer {
        id: flashTimer
        interval: 250
        onTriggered: root.flashing = false
    }

    Timer {
        interval: 1000
        repeat: true
        running: root.started && !root.won && root.page === "" && root.visible
        onTriggered: root.elapsed++
    }

    // --- header -------------------------------------------------------------

    Item {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: parent.top
        height: Math.round(88 * root.s)

        Column {
            id: title
            anchors.left: parent.left
            anchors.leftMargin: Math.round(20 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(380 * root.s)

            Text {
                width: parent.width
                elide: Text.ElideRight
                text: root.variant.name + " · " + root.variant.detail
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(28 * root.s)
            }
            Text {
                width: parent.width
                elide: Text.ElideRight
                // Minutes only, so the e-ink is not repainted every second.
                text: "n° " + root.game.seed + " · " + root.hist.length + " coups · " + Math.floor(root.elapsed / 60) + " min"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(24 * root.s)
            }
        }

        Text {
            objectName: "message"
            anchors.left: title.right
            anchors.right: parent.right
            anchors.leftMargin: Math.round(20 * root.s)
            anchors.rightMargin: Math.round(20 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideRight
            text: root.message
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(30 * root.s)
        }

        Rectangle {
            anchors.bottom: parent.bottom
            width: parent.width
            height: Math.max(1, Math.round(2 * root.s))
            color: "black"
        }
    }

    // --- board --------------------------------------------------------------

    Item {
        id: board
        objectName: "board"
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: header.bottom
        anchors.bottom: parent.bottom

        onWidthChanged: root.refresh()
        onHeightChanged: root.refresh()

        // Empty places: foundations, cells, waste, stock, columns.
        Repeater {
            model: root.geo ? root.game.piles.length : 0
            Rectangle {
                required property int index
                readonly property var slot: root.geo.slots[index] || ({ x: 0, y: 0 })
                readonly property int kind: root.game.kind[index]
                x: slot.x + (kind === Engine.STOCK && root.game.variant === Engine.SPIDER ? 4 * root.geo.fan : 0)
                y: slot.y
                width: root.geo.cw
                height: root.geo.ch
                radius: Math.round(9 * root.s)
                color: "white"
                border.color: "#555555"
                border.width: Math.max(2, Math.round(2 * root.s))

                Text {
                    anchors.centerIn: parent
                    width: parent.width - Math.round(12 * root.s)
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.WordWrap
                    color: "#555555"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * root.s)
                    text: parent.kind === Engine.FOUND && root.game.variant !== Engine.SPIDER ? "A"
                        : (parent.kind === Engine.STOCK && root.game.variant === Engine.KLONDIKE && root.stockStep ? "Retourner" : "")
                }
            }
        }

        // FreeCell: a rule between the foundations (left) and the free cells.
        Rectangle {
            visible: root.geo !== null && root.game.variant === Engine.FREECELL
            x: root.geo ? Math.round((root.geo.colX[3] + root.geo.cw + root.geo.colX[4]) / 2) - width / 2 : 0
            y: root.geo ? root.geo.topY - Math.round(4 * root.s) : 0
            width: Math.max(2, Math.round(4 * root.s))
            height: root.geo ? root.geo.ch + Math.round(8 * root.s) : 0
            color: "black"
        }

        Repeater {
            model: root.faces.length
            Card {
                required property int index
                s: root.s
                x: root.pos[index] ? root.pos[index].x : 0
                y: root.pos[index] ? root.pos[index].y : 0
                z: root.pos[index] ? root.pos[index].z : 0
                width: root.geo ? root.geo.cw : 0
                height: root.geo ? root.geo.ch : 0
                rank: root.faces[index] ? root.faces[index].rank : 1
                suit: root.faces[index] ? root.faces[index].suit : 0
                faceUp: root.faceUp[index] === true
                inRun: root.inRun[index] === true
            }
        }

        // Selection: a heavy frame around the run and a bar beside it.
        Item {
            id: selection
            objectName: "selection"
            visible: root.sel !== null && root.geo !== null
            z: 500
            readonly property var r: root.sel && root.geo ? Layout.runRect(root.game, root.geo, root.sel.pile, root.sel.index) : ({ x: 0, y: 0, w: 0, h: 0 })
            x: r.x
            y: r.y
            width: r.w
            height: r.h

            Rectangle {
                anchors.fill: parent
                radius: Math.round(9 * root.s)
                color: "transparent"
                border.color: "black"
                border.width: Math.round(8 * root.s)
            }
            Rectangle {
                x: -Math.round(12 * root.s)
                width: Math.round(7 * root.s)
                height: parent.height
                color: "black"
            }
        }

        // Hint: grey frames around the cards to move and where they go.
        Repeater {
            model: root.hintStep && root.hintStep[0] >= 0 ? 2 : (root.hintStep ? 1 : 0)
            Rectangle {
                required property int index
                readonly property var r: {
                    var g = root.game, st = root.hintStep;
                    if (st[0] < 0)
                        return Layout.runRect(g, root.geo, g.stock, g.piles[g.stock].length - 1);
                    if (index === 0)
                        return Layout.runRect(g, root.geo, st[0], g.piles[st[0]].length - st[2]);
                    return Layout.runRect(g, root.geo, st[1], g.piles[st[1]].length - 1);
                }
                z: 499
                x: r.x - Math.round(6 * root.s)
                y: r.y - Math.round(6 * root.s)
                width: r.w + Math.round(12 * root.s)
                height: r.h + Math.round(12 * root.s)
                radius: Math.round(12 * root.s)
                color: "transparent"
                border.color: "#777777"
                border.width: Math.round(7 * root.s)
            }
        }

        TapArea {
            id: tableTap
            anchors.fill: parent
            z: 600
            slop: Math.round(30 * root.s)
            onTapped: root.tap(tableTap.downX, tableTap.downY)
        }
    }

    // --- variants and statistics ------------------------------------------

    Rectangle {
        id: jeu
        objectName: "jeu"
        visible: root.page === "jeu"
        anchors.fill: board
        anchors.topMargin: -header.height
        z: 700
        color: "white"

        // Swallows taps meant for the table underneath.
        MouseArea {
            anchors.fill: parent
        }

        Text {
            id: jeuTitle
            x: Math.round(30 * root.s)
            y: Math.round(24 * root.s)
            text: "Choisir un jeu"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(40 * root.s)
        }

        Column {
            anchors.top: jeuTitle.bottom
            anchors.topMargin: Math.round(24 * root.s)
            x: Math.round(24 * root.s)
            width: parent.width - Math.round(48 * root.s)
            spacing: Math.round(14 * root.s)

            Repeater {
                model: root.variants
                Rectangle {
                    id: row
                    required property var modelData
                    readonly property var st: root.stat(modelData.key)
                    readonly property bool current: modelData.key === root.vkey
                    readonly property var saved: root.games[modelData.key]
                    width: parent.width
                    height: Math.round(190 * root.s)
                    radius: Math.round(16 * root.s)
                    color: rowTap.armed ? "#cccccc" : "white"
                    border.color: "black"
                    border.width: current ? Math.round(7 * root.s) : Math.max(2, Math.round(2 * root.s))

                    Column {
                        x: Math.round(28 * root.s)
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(6 * root.s)

                        Text {
                            text: row.modelData.name + " · " + row.modelData.detail
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(36 * root.s)
                        }
                        Text {
                            text: row.saved && row.saved.started && !row.saved.won
                                ? "Partie en cours · " + (row.saved.hist ? row.saved.hist.length : 0) + " coups"
                                : "Nouvelle donne"
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(26 * root.s)
                        }
                        Text {
                            text: "Jouées " + row.st.played + " · gagnées " + row.st.won
                                + (row.st.played ? " (" + Math.round(100 * row.st.won / row.st.played) + " %)" : "")
                                + " · record " + (row.st.best ? root.clock(row.st.best) : "–")
                                + " · série " + row.st.streak + " (max " + row.st.bestStreak + ")"
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(26 * root.s)
                        }
                    }

                    TapArea {
                        id: rowTap
                        anchors.fill: parent
                        onTapped: {
                            root.persist();
                            root.page = "";
                            root.load(row.modelData.key);
                            root.persist();
                        }
                    }
                }
            }
        }
    }

    // Confirmation before a new deal drops a game in progress.
    Rectangle {
        visible: root.page === "confirm"
        z: 700
        anchors.right: rail.left
        anchors.rightMargin: Math.round(20 * root.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(40 * root.s)
        width: Math.round(640 * root.s)
        height: Math.round(220 * root.s)
        radius: Math.round(16 * root.s)
        color: "white"
        border.color: "black"
        border.width: Math.round(5 * root.s)

        MouseArea {
            anchors.fill: parent
        }

        Text {
            anchors.fill: parent
            anchors.margins: Math.round(30 * root.s)
            wrapMode: Text.WordWrap
            verticalAlignment: Text.AlignVCenter
            text: "Abandonner cette partie ? Elle compte comme perdue et la série repart à zéro."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * root.s)
        }
    }

    // --- control column ---------------------------------------------------

    Rail {
        id: rail
        s: root.s
        width: Math.round(176 * root.s)
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom

        // Variants page.
        RailButton {
            s: root.s
            visible: root.page === "jeu"
            caption: "Donne Klondike"
            value: root.winnable ? "gagnable" : "au hasard"
            selected: root.winnable
            onClicked: {
                root.winnable = !root.winnable;
                root.persist();
            }
        }
        RailButton {
            s: root.s
            visible: root.page === "jeu"
            caption: "Aux fondations"
            value: root.autoMove ? "auto" : "à la main"
            selected: root.autoMove
            onClicked: {
                root.autoMove = !root.autoMove;
                root.persist();
            }
        }
        RailButton {
            s: root.s
            visible: root.page === "jeu"
            text: "Retour"
            onClicked: root.page = ""
        }

        // Confirmation.
        RailButton {
            s: root.s
            visible: root.page === "confirm"
            text: "Abandonner"
            onClicked: root.newDeal()
        }
        RailButton {
            s: root.s
            visible: root.page === "confirm"
            text: "Continuer"
            onClicked: root.page = ""
        }

        // Table.
        RailButton {
            s: root.s
            visible: root.page === ""
            caption: "Jeu"
            value: root.variant.name
            onClicked: {
                root.sel = null;
                root.page = "jeu";
            }
        }
        RailButton {
            s: root.s
            visible: root.page === ""
            text: "Nouvelle"
            selected: root.won
            onClicked: {
                if (root.started && !root.won)
                    root.page = "confirm";
                else
                    root.newDeal();
            }
        }
        RailButton {
            s: root.s
            visible: root.page === ""
            text: "Rejouer"
            enabled: root.hist.length > 0 && !root.won
            onClicked: root.replayDeal()
        }
        Item {
            visible: root.page === ""
            width: 1
            height: Math.round(40 * root.s)
        }
        RailButton {
            s: root.s
            visible: root.page === "" && root.game.variant !== Engine.SPIDER
            text: "Ranger"
            enabled: !root.won
            onClicked: root.collect()
        }
        RailButton {
            s: root.s
            visible: root.page === ""
            text: "Indice"
            enabled: !root.won
            onClicked: root.hint()
        }
        RailButton {
            s: root.s
            visible: root.page === ""
            text: "Rétablir"
            enabled: root.redoStack.length > 0 && !root.won
            onClicked: root.redoMove()
        }
        RailButton {
            s: root.s
            visible: root.page === ""
            caption: root.game.variant === Engine.SPIDER ? "Distribuer" : ""
            value: root.game.variant === Engine.SPIDER ? "reste " + root.dealsLeft : ""
            text: root.stockStep && root.stockStep[0] === Engine.RECYCLE ? "Retourner" : "Piocher"
            enabled: root.stockStep !== null && !root.won
            onClicked: root.stock()
        }
        RailButton {
            s: root.s
            visible: root.page === ""
            text: "Annuler"
            enabled: root.hist.length > 0 && !root.won
            onClicked: root.undoMove()
        }
        RailButton {
            s: root.s
            text: "Fermer"
            onClicked: root.leave()
        }
    }

    // Full-screen black for a moment on a new deal, so the e-ink does a full
    // refresh and drops the ghosts of the previous one.
    Rectangle {
        anchors.fill: parent
        z: 1000
        visible: root.flashing
        color: "black"
    }

    EdgeClose {
        anchors.fill: parent
        z: 1001
        unit: root.s
        onSwipedUp: root.leave()
    }
}
