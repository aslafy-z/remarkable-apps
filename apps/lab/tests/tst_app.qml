import QtQuick 2.15
import QtTest 1.2

// Drives the real Main.qml against the companion in demo mode (started by
// scripts/test-frontend.sh on port 18391), which plays every lab service.
// The tests share that companion, so they run in name order and the later
// ones see the alerts the earlier ones changed.
Item {
    id: top
    width: 1404
    height: 1872

    Loader {
        id: loader
        anchors.fill: parent
        source: "../ui/Main.qml"
        onLoaded: item.base = "http://127.0.0.1:18391"
    }

    SignalSpy { id: closed; target: loader.item; signalName: "close" }

    TestCase {
        name: "App"
        when: windowShown
        readonly property var app: loader.item
        // Geometry of the list at u = 1: strip 96, captions 44, filter bar
        // 84 and paging strip 92.
        readonly property real listTop: 140
        readonly property real rowH: (1872 - 92 - 84 - listTop) / 20

        function settle() {
            tryVerify(function () { return !app.loading && !app.busy; }, 8000);
            wait(50);
        }

        function rowY(i) { return listTop + rowH * (i + 0.5); }

        function swipe(x, y, dx, dy) {
            mousePress(top, x, y);
            mouseMove(top, x + dx / 2, y + dy / 2);
            mouseMove(top, x + dx, y + dy);
            mouseRelease(top, x + dx, y + dy);
        }

        function test_a_home() {
            tryVerify(function () { return app.phase === "ready" && app.cards.length === 6; }, 10000);
            compare(app.cards[0].label, "Alerts");
            verify(String(app.cards[0].synced).indexOf("synchro ") === 0);
            compare(app.badges.argocd, 3);
            // A tap on the ArgoCD block opens its problems.
            mouseClick(findChild(app, "card3"));
            settle();
            compare(app.section, "argocd");
            compare(app.tab, "problems");
            compare(app.rows.length, 3);
        }

        function test_a_z_briefing_opens_the_row() {
            app.show("home", "");
            // The canned model answers in the background; the revision
            // poll then reloads the home page.
            tryVerify(function () { return app.brief !== null && app.brief.state === "ready"; }, 15000);
            compare(app.brief.incidents.length, 2);
            var first = findChild(app, "incident0");
            verify(first !== null);
            mouseClick(first);
            settle();
            compare(app.section, "argocd");
            verify(app.sheet !== null);
            compare(app.sheet.title, "media");
            app.show("home", "");
            settle();
            mouseClick(findChild(app, "incident1"));
            settle();
            compare(app.section, "alerts");
            verify(app.sheet !== null);
        }

        function test_b_drill_and_back() {
            app.show("argocd", "problems");
            settle();
            mouseClick(top, 400, rowY(0));
            verify(app.sheet !== null);
            compare(app.sheet.title, "media");
            app.run(app.sheet.actions[0]);
            settle();
            compare(app.drill.kind, "resources");
            compare(app.rows[0].title, "jellyfin");
            // Swipe right on the first page of a drilled list goes back.
            swipe(300, rowY(4), 400, 0);
            settle();
            compare(app.drill, null);
            compare(app.rows.length, 3);
        }

        function test_c_acknowledge() {
            app.show("alerts", "unacked");
            settle();
            compare(app.rows.length, 2);
            mouseClick(top, 400, rowY(0));
            compare(app.sheet.actions[0].label, "Acknowledge");
            app.run(app.sheet.actions[0]);
            settle();
            tryVerify(function () { return app.rows.length === 1; }, 5000);
            verify(app.toast.indexOf("1 alert updated") >= 0);
        }

        function test_d_close_asks_twice() {
            app.show("alerts", "open");
            settle();
            var n = app.rows.length;
            mouseClick(top, 400, rowY(0));
            var close = app.sheet.actions.filter(function (a) { return a.do === "close"; })[0];
            app.run(close);
            compare(app.armed, "Close");
            compare(app.rows.length, n);
            app.run(close);
            settle();
            tryVerify(function () { return app.rows.length === n - 1; }, 5000);
        }

        function test_e_inbox_and_detail_extra() {
            app.show("ntfy", "urgent");
            settle();
            compare(app.rows.length, 2);
            app.show("status", "incidents");
            settle();
            verify(app.synced.indexOf("synchro ") === 0);
            mouseClick(top, 400, rowY(0));
            tryVerify(function () { return app.sheetExtra.length > 0; }, 5000);
            verify(JSON.stringify(app.sheetExtra).indexOf("Public gateway pods restarted") >= 0);
            // Swipe right on the panel closes it.
            swipe(300, 1500, 400, 0);
            compare(app.sheet, null);
        }

        function test_f_filter_and_pages() {
            app.show("services", "all");
            settle();
            compare(app.count, 6);
            app.search("obs");
            compare(app.count, 3);
            app.search("");
            compare(app.count, 6);
            compare(app.pageCount, 1);
        }

        function test_g_setup_shows_pairing() {
            app.show("setup", "");
            settle();
            verify(app.sheet !== null);
            compare(app.sheet.qr, "pair");
            verify(String(app.link.pair_url).indexOf(":18391/p/") > 0);
        }

        function test_h_edge_swipe_closes() {
            closed.clear();
            swipe(600, 1860, 0, -400);
            compare(closed.count, 1);
            // The same movement started in the list turns a page instead.
            swipe(600, 900, 0, -400);
            compare(closed.count, 1);
        }
    }
}
