import QtQuick 2.15
import QtTest 1.2
import "../ui/Dates.js" as D
import "fixtures.js" as F

// Drives the real main.qml against the AppLoad stand-in in tests/mock and
// plays the backend by emitting messageReceived.
Item {
    id: screen

    width: 1404
    height: 1872

    Loader {
        id: loader
        anchors.fill: parent
    }

    TestCase {
        id: tc
        name: "Agenda"
        when: windowShown

        property var app: null
        property bool closed: false

        function backend(event) {
            app.endpoint.messageReceived(1, JSON.stringify(event));
        }

        function lastOp(op) {
            const sent = app.endpoint.sent;
            for (let i = sent.length - 1; i >= 0; i--) {
                if (sent[i].op === op)
                    return sent[i];
            }
            return null;
        }

        function child(name) {
            return findChild(app, name);
        }

        function answerRange() {
            const r = lastOp("range");
            backend(F.range(r.req, r.from, r.days));
            return r;
        }

        function tap(item) {
            mouseClick(item, item.width / 2, item.height / 2);
        }

        function init() {
            loader.source = "";
            loader.source = "../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
            closed = false;
            app.close.connect(() => tc.closed = true);
            app.cursor = new Date(2026, 11, 2);
        }

        function start(n) {
            backend({ ev: "ready" });
            backend({ ev: "state", req: lastOp("state").req, cals: F.cals(n), syncing: false, pairing: false, gen: 1 });
        }

        function test_dates() {
            compare(D.iso(D.weekStart(new Date(2026, 11, 6))), "2026-11-30");
            compare(D.iso(D.monthGridStart(new Date(2026, 11, 15))), "2026-11-30");
            compare(D.weekNumber(new Date(2026, 11, 2)), 49);
            compare(D.weekNumber(new Date(2027, 0, 1)), 53);
            compare(D.iso(D.addMonths(new Date(2026, 0, 31), 1)), "2026-02-28");
            compare(D.title("week", new Date(2026, 11, 2)), "Semaine 49 · 30 nov. – 6 déc. 2026");
            compare(D.title("month", new Date(2026, 11, 2)), "Décembre 2026");
            compare(D.span({ s: "23:00", sm: 1380, em: 1440, a: true }), "dès 23:00");
            const placed = D.layoutDay([
                { k: "a", sm: 540, em: 600 },
                { k: "b", sm: 570, em: 660 },
                { k: "c", sm: 600, em: 630 },
                { k: "d", sm: 720, em: 780 },
                { k: "e", ad: true, sm: 0, em: 1440 }
            ], 30);
            compare(placed.length, 4);
            compare(JSON.stringify(D.hourRange([{ sm: 570, em: 600 }, { sm: 1080, em: 1260 }])), '{"first":9,"last":21}');
            compare(JSON.stringify(D.hourRange([{ sm: 1320, em: 1380 }])), '{"first":14,"last":24}');
            compare(JSON.stringify(D.hourRange([])), '{"first":8,"last":18}');
            compare(placed.map(p => p.it.k + p.col + "/" + p.cols).join(" "), "a0/2 b1/2 c0/2 d0/1");
            const rows = D.listRows(F.range(1, "2026-11-30", 7).days);
            const pages = D.paginate(rows, 8);
            for (const p of pages)
                verify(!p[p.length - 1].head || p.length === 1, "header alone at a page end");
            compare(pages.reduce((n, p) => n + p.length, 0), rows.length);
        }

        function test_first_launch_shows_pairing() {
            start(0);
            compare(app.view, "cals");
            const pair = lastOp("pair");
            verify(pair !== null);
            backend({ ev: "pair", req: pair.req, url: "http://198.51.100.20:8391/p/abcdefghij" });
            const qr = child("pairQR");
            verify(qr.visible);
            verify(qr.width > 400);
            compare(child("pairURL").text.split("\n")[0], "http://198.51.100.20:8391/p/abcdefghij");
            backend({ ev: "paired", added: ["Perso"] });
            compare(app.view, "month");
            compare(app.notice, "Ajouté : Perso");
        }

        function test_month_then_day_and_back() {
            start(3);
            const r = answerRange();
            compare(r.from, "2026-11-30");
            compare(r.days, 42);
            verify(app.current);
            const cell = child("cell-2026-12-09");
            verify(cell !== null);
            compare(cell.items.length, 7);
            tap(cell);
            compare(app.view, "day");
            const r2 = lastOp("range");
            compare(r2.from, "2026-12-09");
            compare(r2.days, 1);
            backend(F.range(r2.req, r2.from, r2.days));
            const box = child("event-2026-12-09-c");
            verify(box !== null && box.visible);
            // Two events overlap at 15:00: they share the width.
            verify(child("event-2026-12-09-d").x > box.x);
            tap(child("backButton"));
            compare(app.view, "month");
            compare(lastOp("range").days, 42);
        }

        function test_header_says_offline() {
            start(3);
            app.now = new Date(2026, 11, 2, 9, 0);
            compare(app.syncLine(), "Synchro 05:12");
            const cals = F.cals(3).map(c => Object.assign(c, { error: "pas de réseau" }));
            backend({ ev: "state", req: 0, cals: cals, syncing: false, pairing: false, gen: 1 });
            compare(app.syncLine(), "Hors ligne · 05:12");
            app.now = new Date(2026, 11, 3, 9, 0);
            compare(app.syncLine(), "Hors ligne · 2 déc. 05:12");
        }

        function test_week_event_detail() {
            start(3);
            tap(child("weekButton"));
            const r = answerRange();
            compare(r.from, "2026-11-30");
            compare(r.days, 7);
            const row = child("event-2026-11-30-review");
            verify(row !== null);
            tap(row);
            const d = lastOp("detail");
            compare(d.k, "2026-11-30-review");
            verify(child("detailPanel").visible);
            backend(F.detail(d.req, d.k));
            compare(app.detail.loc, "Salle Lovelace");
            verify(child("detailText").text.indexOf("Ordre du jour") === 0);
            // Swiping right closes the detail.
            mousePress(app, 400, 1500);
            mouseMove(app, 550, 1505);
            mouseMove(app, 700, 1510);
            mouseRelease(app, 700, 1510);
            verify(!app.detailOpen);
        }

        function test_swipes_turn_periods() {
            start(3);
            answerRange();
            mousePress(app, 900, 900);
            mouseMove(app, 700, 905);
            mouseMove(app, 500, 910);
            mouseRelease(app, 500, 910);
            compare(D.iso(app.cursor), "2027-01-02");
            compare(lastOp("range").from, "2026-12-28");
            tap(child("todayButton"));
            verify(D.sameDay(app.cursor, new Date()));
        }

        function test_list_pages_then_next_period() {
            start(3);
            tap(child("listButton"));
            answerRange();
            verify(app.listPages.length > 1);
            const first = app.listPages.length;
            for (let i = 1; i < first; i++)
                tap(child("nextButton"));
            compare(app.listPage, first - 1);
            const before = app.endpoint.sent.length;
            tap(child("nextButton"));
            compare(app.endpoint.sent.length, before + 1);
            compare(lastOp("range").from, "2026-12-30");
            answerRange();
            compare(app.listPage, 0);
            tap(child("previousButton"));
            answerRange();
            compare(app.listPage, first - 1);
        }

        function test_calendars_toggle_and_remove() {
            start(3);
            answerRange();
            tap(child("calsButton"));
            compare(app.view, "cals");
            // A Column places its rows on the next polish.
            tryVerify(() => child("cal-travail").y > 0);
            mouseClick(child("cal-travail"), 200, 40);
            const h = lastOp("hide");
            compare(h.id, "travail");
            compare(h.hidden, true);
            tap(child("syncButton"));
            verify(lastOp("sync") !== null);
            tap(child("backButton"));
            compare(app.view, "month");
        }

        function test_edge_swipe_closes() {
            start(3);
            mousePress(app, 600, 1860);
            mouseMove(app, 600, 1600);
            mouseMove(app, 600, 1300);
            mouseRelease(app, 600, 1300);
            verify(closed);
            // Stopping the backend from the frontend crashed the UI
            // (2026-12-02): Close only closes the window.
            compare(app.endpoint.terminated, 0);
        }

        function test_close_leaves_the_backend() {
            start(3);
            tap(child("closeButton"));
            verify(closed);
            compare(app.endpoint.terminated, 0);
        }
    }
}
