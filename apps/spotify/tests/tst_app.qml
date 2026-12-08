import QtQuick 2.15
import QtTest 1.2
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
        name: "Spotify"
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

        function count(op) {
            return app.endpoint.sent.filter(m => m.op === op).length;
        }

        function child(name) {
            return findChild(app, name);
        }

        function tap(item) {
            verify(item !== null, "item exists");
            verify(item.visible, (item.objectName || "item") + " visible");
            // Column and Row place their children on the next polish.
            wait(50);
            mouseClick(item, item.width / 2, item.height / 2);
        }

        function row(list, i) {
            const l = child(list);
            tryVerify(() => findChild(l, "row-" + i) !== null && (i === 0 || findChild(l, "row-" + i).y > 0));
            return findChild(l, "row-" + i);
        }

        function init() {
            loader.source = "";
            loader.source = "../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
            closed = false;
            app.close.connect(() => tc.closed = true);
        }

        function start() {
            backend({ ev: "ready" });
            backend({ ev: "hello", req: lastOp("hello").req, paired: true, user: "Zad" });
            backend({ ev: "player", req: lastOp("player").req, p: F.player() });
        }

        function test_watchdog_then_unpaired() {
            compare(app.endpoint.sent.length, 0);
            tryVerify(() => count("hello") > 0, 3000);
            backend({ ev: "hello", req: lastOp("hello").req, paired: false });
            compare(app.view, "pair");
            verify(child("pairScreen").visible);
            verify(!child("lectureButton").visible);
            verify(child("closeButton").visible);
            tap(child("retryButton"));
            backend({ ev: "hello", req: lastOp("hello").req, paired: true });
            compare(app.view, "lecture");
            verify(lastOp("player") !== null);
        }

        function test_lecture_controls() {
            start();
            compare(app.player.title, F.player().title);
            compare(child("progressText").text, "1:23 / 6:09");
            // A new track asks for the queue.
            const q = lastOp("queue");
            verify(q !== null);
            backend({ ev: "queue", req: q.req, rows: F.queue(5) });
            compare(app.queueRows.length, 5);

            tap(child("playButton"));
            compare(lastOp("ctl").act, "pause");
            tap(child("volumeUpButton"));
            compare(lastOp("ctl").act, "volume");
            compare(lastOp("ctl").val, "50");
            tap(child("shuffleButton"));
            compare(lastOp("ctl").val, "true");
            tap(child("repeatButton"));
            compare(lastOp("ctl").act, "repeat");
            compare(lastOp("ctl").val, "track");
            tap(child("nextTrackButton"));
            compare(lastOp("ctl").act, "next");

            // The answer to a command replaces the state; an older poll
            // answer is ignored.
            const ctl = lastOp("ctl");
            backend({ ev: "player", req: ctl.req, p: F.player(false) });
            verify(!app.player.playing);
            compare(child("playButton").text, "Lire");
            backend({ ev: "player", req: ctl.req - 3, p: F.player(true) });
            verify(!app.player.playing);
        }

        function test_poll_redraws_only_on_change() {
            start();
            const before = app.player;
            backend({ ev: "player", req: lastOp("player").req, p: F.player() });
            verify(app.player === before, "same state keeps the same object");
            const sent = count("player");
            wait(5300);
            verify(count("player") > sent, "polled after 5 s");
            tap(child("discoverButton"));
            const after = count("player");
            wait(5300);
            compare(count("player"), after);
        }

        function test_no_device() {
            start();
            backend({ ev: "player", req: app.send({ op: "player" }), p: null });
            verify(child("idleText").visible);
            compare(child("idleText").text, "Rien ne joue : ouvre Spotify sur le téléphone");
            verify(!child("playButton").enabled);
            tap(child("devicesButton"));
            const d = lastOp("devices");
            backend(F.devices(d.req));
            verify(child("menuPanel").visible);
            tap(child("option-dev:d2"));
            compare(lastOp("transfer").id, "d2");
            verify(app.menu === null);
        }

        function test_discover_streams() {
            start();
            tap(child("discoverButton"));
            verify(lastOp("discover") !== null);
            backend(F.discover(true));
            compare(child("refreshButton").enabled, false);
            verify(app.discLine().indexOf("9 / 30") > 0);
            backend(F.discover(false));
            verify(app.pageCount > 1);
            tap(child("nextButton"));
            compare(app.discPage, 1);
            // A tap on an artist opens its page.
            tap(row("discoverList", 0));
            compare(app.view, "page");
            const a = lastOp("artist");
            backend(F.artist(a.req, a.id));
            backend(F.similar(a.req, a.id));
            compare(app.shownList.rows.length, 10);
            tap(child("backButton"));
            compare(app.view, "discover");
            compare(app.discPage, 1);
        }

        function test_library_drill_and_play() {
            start();
            tap(child("libraryButton"));
            const l = lastOp("library");
            compare(l.kind, "playlists");
            backend(F.playlists(l.req));
            // Turning past the loaded rows asks for the next 50.
            let guard = 0;
            while (lastOp("library").offset === undefined && guard++ < 10)
                tap(child("nextButton"));
            compare(lastOp("library").offset, 50);
            const before = app.shownList.page;
            backend(F.morePlaylists(lastOp("library").req));
            compare(app.shownList.rows.length, 73);
            compare(app.shownList.page, before + 1);

            tap(child("albumsButton"));
            compare(lastOp("library").kind, "albums");
            // An album page, then a tap on a track plays it in the album.
            app.openPage("album", "al-ram");
            const al = lastOp("album");
            backend(F.album(al.req, "al-ram"));
            tap(row("listView", 2));
            const p = lastOp("play");
            compare(p.ctx, "spotify:album:al-ram");
            compare(p.uri, "spotify:track:t2");
            tap(child("playContextButton"));
            compare(lastOp("play").ctx, "spotify:album:al-ram");
            verify(lastOp("play").uri === undefined);
        }

        function test_long_press_menu() {
            start();
            app.openPage("album", "al-ram");
            backend(F.album(lastOp("album").req, "al-ram"));
            const r = row("listView", 1);
            mousePress(r, 200, 30);
            wait(1000);
            mouseRelease(r, 200, 30);
            verify(app.menu !== null, "menu open");
            verify(lastOp("play") === null, "a long press does not play");
            verify(!child("playContextButton").visible);
            compare(child("backButton").text, "Annuler");
            tap(child("option-enqueue"));
            compare(lastOp("enqueue").uri, "spotify:track:t1");
            backend({ ev: "done", req: lastOp("enqueue").req, op: "enqueue", message: "Ajouté à la file" });
            compare(app.notice, "Ajouté à la file");

            app.openMenu(app.shownList.rows[3]);
            tap(child("option-save"));
            compare(lastOp("save").uri, "spotify:track:t3");
            app.openMenu(app.shownList.rows[3]);
            tap(child("option-artist"));
            compare(lastOp("artist").id, "ar-dp");
            compare(app.stack.length, 2);
        }

        function test_layout_rule() {
            start();
            // Every rail control shares one column past 85 % of the width.
            for (const name of ["playButton", "devicesButton", "lectureButton", "backButton", "closeButton"]) {
                const b = child(name);
                const p = b.mapToItem(app, 0, 0);
                verify(p.x > app.width * 0.85, name + " at x " + p.x);
            }
            const close = child("closeButton").mapToItem(app, 0, 0);
            verify(close.y > app.height - 200);
        }

        function test_errors() {
            start();
            app.openPage("playlist", "p2");
            const pl = lastOp("playlist");
            backend({ ev: "list", req: pl.req, key: "playlist:p2", ctx: "spotify:playlist:p2", rows: [], offset: 0, total: 0, next: -1, note: "Spotify ne donne les titres que des playlists que tu as créées ou où tu collabores." });
            verify(child("noteText").visible);
            verify(child("playContextButton").enabled);
            backend({ ev: "error", req: 999, op: "ctl", code: "premium", message: "Spotify Premium est nécessaire pour piloter la lecture" });
            compare(app.notice, "Spotify Premium est nécessaire pour piloter la lecture");
            backend({ ev: "error", req: 1000, op: "player", code: "unpaired", message: "x" });
            compare(app.view, "pair");
        }

        function test_edge_swipe_closes() {
            start();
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
            start();
            tap(child("closeButton"));
            verify(closed);
            compare(app.endpoint.terminated, 0);
        }
    }
}
