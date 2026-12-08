import QtQuick 2.15
import QtTest 1.15
import QtCore
import "../ui"
import "../ui/Engine.js" as E
import "../ui/Solver.js" as S

// The app driven by taps, as on the tablet.
Item {
    id: host
    width: 1404
    height: 1872

    property int counter: 0
    function freshFile() {
        counter++;
        return String(StandardPaths.writableLocation(StandardPaths.TempLocation)).replace("file://", "") + "/patience-test-" + Date.now() + "-" + counter + ".ini";
    }

    Component {
        id: appComponent
        Main {}
    }

    TestCase {
        name: "App"
        when: windowShown

        function make(file) {
            const app = createTemporaryObject(appComponent, host, { settingsFile: file || host.freshFile(), rand: E.rng(5) });
            verify(app);
            waitForRendering(app);
            return app;
        }

        function board(app) {
            return findChild(app, "board");
        }

        // Visible rail button by its label (or caption).
        function button(app, label) {
            const stack = [app];
            while (stack.length) {
                const it = stack.pop();
                if (it.visible && (it.text === label || it.caption === label) && it.radius !== undefined && it.clicked !== undefined)
                    return it;
                for (let i = 0; i < it.children.length; i++)
                    stack.push(it.children[i]);
            }
            return null;
        }

        function press(app, label) {
            let b = button(app, label);
            verify(b, "button " + label);
            // The rail column places its buttons on the next polish.
            waitForItemPolished(b.parent);
            b = button(app, label);
            mouseClick(b);
            waitForRendering(app);
        }

        // Taps the index band of card c, or the slot of pile p when empty.
        // Taps closer than 0.4 s to the previous action are ignored by
        // design (e-ink double tap), so each tap waits that long first.
        function tapCard(app, c, soon) {
            if (!soon)
                wait(420);
            const p = app.geo.pos[c];
            mouseClick(board(app), p.x + app.geo.cw / 2, p.y + 20);
        }

        function tapPile(app, p) {
            const pile = app.game.piles[p];
            if (pile.length)
                tapCard(app, pile[pile.length - 1]);
            else {
                wait(420);
                mouseClick(board(app), app.geo.slots[p].x + app.geo.cw / 2, app.geo.slots[p].y + app.geo.ch / 2);
            }
        }

        function firstMove(app, filter) {
            const moves = E.legalMoves(app.game);
            for (const m of moves)
                if (!filter || filter(m))
                    return m;
            return null;
        }

        function test_railIsOneColumnOnTheRightEdge() {
            const app = make();
            const labels = ["Jeu", "Nouvelle", "Rejouer", "Ranger", "Indice", "Rétablir", "Piocher", "Annuler", "Fermer"];
            let x = -1, lastY = -1;
            for (const l of labels) {
                const b = button(app, l);
                verify(b, l);
                const pt = b.mapToItem(app, 0, 0);
                if (x < 0)
                    x = pt.x;
                compare(pt.x, x, l + " in the same column");
                verify(pt.x > app.width * 0.85, l + " on the right edge");
                verify(pt.y > lastY, l + " below the previous one");
                lastY = pt.y;
                verify(b.height >= 56 && b.width >= 56, l + " is large enough");
            }
        }

        function test_tapSelectsThenTapTargetMoves() {
            const app = make();
            app.load("freecell");
            let m = null;
            for (let d = 1; !m && d < 30; d++) {
                app.deal(d);
                m = firstMove(app, mv => app.game.kind[mv[1]] === E.TAB && app.game.piles[mv[1]].length > 0);
            }
            verify(m);
            const pile = app.game.piles[m[0]];
            tapCard(app, pile[pile.length - m[2]]);
            verify(app.sel !== null);
            compare(app.sel.pile, m[0]);
            tapPile(app, m[1]);
            compare(app.sel, null);
            compare(app.hist.length, 1);
            compare(app.game.piles[m[1]].length >= 2, true);
        }

        function test_secondTapSendsToBestPlace() {
            const app = make();
            app.load("freecell");
            app.deal(1);
            // Column 0 of deal 1 ends with the 6 of spades; it goes to a
            // free cell or a column, wherever bestTarget says.
            const from = app.game.tabs[0];
            const c = E.top(app.game, from);
            const to = E.bestTarget(app.game, from, 1);
            verify(to >= 0);
            tapCard(app, c);
            verify(app.sel !== null);
            // Too soon: taken for the same tap (e-ink double tap).
            tapCard(app, c, true);
            compare(app.hist.length, 0);
            verify(app.sel !== null);
            tapCard(app, c);
            compare(app.hist.length, 1);
            compare(E.top(app.game, to), c);
        }

        function test_tapOnAnotherCardChangesTheSelection() {
            const app = make();
            app.load("klondike1");
            app.deal(1);
            const a = E.top(app.game, app.game.tabs[2]);
            const b = E.top(app.game, app.game.tabs[3]);
            tapCard(app, a);
            compare(app.sel.pile, app.game.tabs[2]);
            if (!E.canMove(app.game, app.game.tabs[2], app.game.tabs[3], 1)) {
                tapCard(app, b);
                compare(app.sel.pile, app.game.tabs[3]);
            }
            // A tap outside every pile drops it.
            wait(420);
            mouseClick(board(app), board(app).width - 5, app.geo.tabY - 20);
            compare(app.sel, null);
        }

        function test_stockDrawsAndUndoRedo() {
            const app = make();
            app.load("klondike3");
            app.deal(1);
            tapPile(app, app.game.stock);
            compare(app.game.piles[app.game.waste].length, 3);
            compare(app.hist.length, 1);
            press(app, "Piocher");
            compare(app.game.piles[app.game.waste].length, 6);
            press(app, "Annuler");
            compare(app.game.piles[app.game.waste].length, 3);
            compare(app.redoStack.length, 1);
            press(app, "Rétablir");
            compare(app.game.piles[app.game.waste].length, 6);
            press(app, "Rejouer");
            compare(app.game.piles[app.game.waste].length, 0);
            compare(app.redoStack.length, 2, "Rejouer keeps the moves for Rétablir");
        }

        function test_resumeAfterClosing() {
            const file = host.freshFile();
            let app = make(file);
            app.load("spider2");
            app.deal(77);
            for (let i = 0; i < 6; i++) {
                const st = S.heuristicHint(app.game, app.lastStep());
                if (st[0] < 0)
                    app.stock();
                else
                    app.move(st[0], st[1], st[2]);
            }
            app.undoMove();
            const key = E.positionKey(app.game);
            const moves = app.hist.length;
            app.elapsed = 125;
            app.unloading();
            app.destroy();
            wait(50);
            app = make(file);
            compare(app.vkey, "spider2");
            compare(app.game.seed, 77);
            compare(E.positionKey(app.game), key);
            compare(app.hist.length, moves);
            compare(app.redoStack.length, 1, "redo survives too");
            compare(app.elapsed, 125);
            // Undo still works after the restart.
            app.undoMove();
            compare(app.hist.length, moves - 1);
        }

        function test_abandonNeedsConfirmationAndCountsAsLost() {
            const app = make();
            app.load("freecell");
            app.deal(2);
            const m = firstMove(app);
            app.move(m[0], m[1], m[2]);
            compare(app.stat("freecell").played, 1);
            press(app, "Nouvelle");
            compare(app.page, "confirm");
            press(app, "Continuer");
            compare(app.game.seed, 2);
            press(app, "Nouvelle");
            press(app, "Abandonner");
            compare(app.page, "");
            verify(app.game.seed !== 2 || app.hist.length === 0);
            compare(app.hist.length, 0);
            compare(app.stat("freecell").streak, 0);
            // A deal never touched is replaced without a question.
            press(app, "Nouvelle");
            compare(app.page, "");
        }

        function test_winRecordsStatistics() {
            const app = make();
            app.load("freecell");
            app.deal(3);
            const res = S.solveBest(app.game, 30000, 0, app.autoMove);
            verify(res.path);
            app.elapsed = 300;
            for (const st of res.path)
                app.move(st[0], st[1], st[2]);
            verify(app.won);
            const st = app.stat("freecell");
            compare(st.played, 1);
            compare(st.won, 1);
            compare(st.streak, 1);
            compare(st.best, 300);
            verify(app.message.indexOf("Gagné") === 0);
            verify(button(app, "Nouvelle").selected);
            verify(!button(app, "Annuler").enabled);
        }

        function test_hintShowsAMove() {
            const app = make();
            app.load("klondike1");
            app.deal(1);
            press(app, "Indice");
            compare(app.message, "Recherche…");
            tryVerify(() => app.message.indexOf("Indice") === 0 || app.message === "Aucun coup utile", 5000);
            verify(app.hintStep !== null);
        }

        function test_jeuPageSwitchesVariant() {
            const app = make();
            app.load("klondike1");
            press(app, "Jeu");
            compare(app.page, "jeu");
            const page = findChild(app, "jeu");
            verify(page.visible);
            // Rows are stacked in the order of app.variants; FreeCell is the third.
            const rowY = 24 + 40 + 24 + 2 * (190 + 14) + 95 + 60;
            mouseClick(page, 300, rowY);
            compare(app.page, "");
            compare(app.vkey, "freecell");
            press(app, "Jeu");
            press(app, "Retour");
            compare(app.vkey, "freecell");
        }

        function test_spiderDealNeedsFullColumns() {
            const app = make();
            app.load("spider1");
            app.deal(4);
            const t = app.game.tabs;
            app.game.piles[t[1]] = app.game.piles[t[1]].concat(app.game.piles[t[0]]);
            app.game.piles[t[0]] = [];
            app.refresh();
            tapPile(app, app.game.stock);
            compare(app.hist.length, 0);
            verify(app.message.indexOf("Remplissez") === 0);
        }

        function test_tapUnderTheSelectionDoesNotSend() {
            const app = make();
            app.load("klondike1");
            app.deal(1);
            const p = app.game.tabs[6];
            const pile = app.game.piles[p];
            tapCard(app, pile[pile.length - 1]);
            compare(app.sel.pile, p);
            // A face-down card of the same column.
            tapCard(app, pile[1]);
            compare(app.hist.length, 0);
            compare(app.sel, null);
        }

        function test_confirmBlocksTheTable() {
            const app = make();
            app.load("freecell");
            app.deal(2);
            const m = firstMove(app);
            app.move(m[0], m[1], m[2]);
            press(app, "Nouvelle");
            compare(app.page, "confirm");
            tapCard(app, E.top(app.game, app.game.tabs[0]));
            compare(app.sel, null);
            press(app, "Continuer");
        }

        function test_wonGameReopensOnANewDeal() {
            const file = host.freshFile();
            let app = make(file);
            app.load("freecell");
            app.deal(3);
            const res = S.solveBest(app.game, 30000, 0, app.autoMove);
            for (const st of res.path)
                app.move(st[0], st[1], st[2]);
            verify(app.won);
            app.unloading();
            app.destroy();
            wait(50);
            app = make(file);
            compare(app.vkey, "freecell");
            verify(!app.won);
            compare(app.hist.length, 0);
        }

        function test_freecellTooLongRunIsExplained() {
            const app = make();
            app.load("freecell");
            app.deal(1);
            const g = app.game, t = g.tabs, c = g.cells;
            const card = (r, su) => { for (let i = 0; i < 52; i++) if (g.rank[i] === r && g.suit[i] === su) return i; };
            for (let p = 0; p < g.piles.length; p++)
                g.piles[p] = [];
            g.piles[t[0]] = [card(9, 0), card(8, 1), card(7, 2), card(6, 3)];
            g.piles[t[1]] = [card(10, 1)];
            for (let i = 2; i < 8; i++)
                g.piles[t[i]] = [card(13, i % 4)];
            for (let i = 0; i < 4; i++)
                g.piles[c[i]] = [card(12, i)];
            app.refresh();
            tapCard(app, g.piles[t[0]][0]);
            compare(app.sel.index, 0);
            tapCard(app, g.piles[t[1]][0]);
            compare(app.hist.length, 0);
            compare(app.message, "Une seule carte à la fois ici");
            verify(app.sel !== null && app.sel.pile === t[0], "selection kept");
        }
    }
}
