import QtQuick 2.15
import QtTest 1.2
import "fixtures.js" as F

// Drives the variant's main.qml against the AppLoad stand-in and plays
// the backend by emitting messageReceived.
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
        name: "SpotifyApp"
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

        function visibleChild(name, from) {
            const stack = [from || app];
            while (stack.length > 0) {
                const it = stack.pop();
                if (it.objectName === name && it.visible && isShown(it))
                    return it;
                for (let i = 0; i < it.children.length; i++)
                    stack.push(it.children[i]);
            }
            return null;
        }

        function isShown(it) {
            for (let p = it; p; p = p.parent) {
                if (!p.visible)
                    return false;
            }
            return true;
        }

        function tap(item) {
            verify(item !== null, "item exists");
            wait(50);
            mouseClick(item, item.width / 2, item.height / 2);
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
            backend({ ev: "hello", req: lastOp("hello").req, paired: true, user: "Alex" });
            backend({ ev: "player", req: lastOp("player").req, p: F.player() });
            backend(F.home(lastOp("home").req));
        }

        function test_unpaired_screen() {
            tryVerify(() => count("hello") > 0, 3000);
            backend({ ev: "hello", req: lastOp("hello").req, paired: false });
            verify(child("pairScreen").visible);
            tap(child("retryButton"));
            backend({ ev: "hello", req: lastOp("hello").req, paired: true });
            verify(!child("pairScreen").visible);
            verify(lastOp("home") !== null);
        }

        function test_home_and_images() {
            start();
            compare(child("miniTitle").text, F.player().title);
            // Covers are asked in one batch, then drawn from local files.
            tryVerify(() => count("img") > 0);
            const asked = lastOp("img").items;
            verify(asked.length > 5);
            verify(asked.some(x => x.r === true), "round artist pictures");
            const w = asked[0];
            backend({ ev: "img", u: w.u, z: w.z, h: w.h, r: w.r, path: "/tmp/x.png" });
            tryVerify(() => app.images.paths[w.u + "@" + w.z + "x" + w.h + (w.r ? "r" : "")] === "/tmp/x.png");
            // A shortcut opens its page.
            tap(child("shortcut-0"));
            compare(app.front.kind, "album");
            compare(lastOp("album").id, "al0");
        }

        function test_shelf_swipe_and_back() {
            start();
            const shelf = child("shelf-discover");
            tryVerify(() => shelf.y > 0);
            const p = shelf.mapToItem(app, 600, 300);
            mousePress(app, p.x, p.y);
            mouseMove(app, p.x - 200, p.y + 5);
            mouseMove(app, p.x - 400, p.y + 8);
            mouseRelease(app, p.x - 400, p.y + 8);
            compare(shelf.page, 1);
            // A swipe right on a page goes back.
            app.push("album", "al1", F.album(1));
            backend(F.albumPage(lastOp("album").req, "al1"));
            mousePress(app, 300, 1000);
            mouseMove(app, 500, 1005);
            mouseMove(app, 700, 1010);
            mouseRelease(app, 700, 1010);
            compare(app.stack.length, 0);
        }

        function test_collection_play_and_sheet() {
            start();
            app.push("album", "al-ram", F.album(0));
            backend(F.albumPage(lastOp("album").req, "al-ram"));
            const row = visibleChild("track-2");
            verify(row !== null);
            tap(row);
            compare(lastOp("play").ctx, "spotify:album:al-ram");
            compare(lastOp("play").uri, "spotify:track:t2");
            tap(visibleChild("collectionShuffle"));
            compare(lastOp("play").shuffle, true);
            verify(lastOp("play").uri === undefined);
            // Long press is the "…" sheet.
            const r = visibleChild("track-4");
            mousePress(r, 300, 50);
            wait(1000);
            mouseRelease(r, 300, 50);
            verify(app.sheet !== null);
            compare(app.sheet.title, "Instant Crush");
            tap(visibleChild("option-enqueue"));
            compare(lastOp("enqueue").uri, "spotify:track:t4");
            verify(app.sheet === null);
            app.moreSheet(F.track(5));
            tap(visibleChild("option-artist"));
            compare(app.front.kind, "artist");
            compare(lastOp("artistpage").id, "ar-dp");
        }

        function test_heart_and_now_playing() {
            start();
            tap(child("miniHeart"));
            compare(lastOp("like").uri, "spotify:track:t7");
            compare(lastOp("like").val, "false");
            backend({ ev: "liked", req: lastOp("like").req, uri: "spotify:track:t7", on: false, message: "Retiré des titres likés" });
            verify(!app.player.liked);
            compare(app.notice, "Retiré des titres likés");
            tap(child("miniTitle"));
            verify(app.nowOpen);
            tap(child("nowPlay"));
            compare(lastOp("ctl").act, "pause");
            tap(child("nowRepeat"));
            compare(lastOp("ctl").val, "track");
            tap(child("nowShuffle"));
            compare(lastOp("ctl").val, "true");
            tap(child("nowNext"));
            compare(lastOp("ctl").act, "next");
            tap(child("nowQueue"));
            verify(app.queueOpen);
            tap(visibleChild("headerBack", child("queuePage")));
            verify(!app.queueOpen);
            // A drag down closes Now Playing.
            mousePress(app, 700, 600);
            mouseMove(app, 700, 800);
            mouseMove(app, 700, 1000);
            mouseRelease(app, 700, 1000);
            verify(!app.nowOpen);
        }

        function test_devices_sheet() {
            start();
            tap(child("miniDevices"));
            backend(F.devices(lastOp("devices").req));
            verify(app.sheet !== null);
            tap(visibleChild("volumeUp"));
            compare(lastOp("ctl").act, "volume");
            compare(lastOp("ctl").val, "50");
            tap(visibleChild("option-dev:d2"));
            compare(lastOp("transfer").id, "d2");
            verify(app.sheet === null);
        }

        function test_search_keyboard() {
            start();
            tap(child("tab-search"));
            compare(app.tab, "search");
            tap(visibleChild("searchField"));
            verify(app.keyboard);
            for (const k of ["d", "a", "f", "t", "space", "p"])
                tap(visibleChild("key-" + k));
            compare(app.query, "daft p");
            tap(visibleChild("key-⌫"));
            compare(app.query, "daft ");
            tap(visibleChild("key-p"));
            tap(visibleChild("key-ok"));
            compare(lastOp("search").id, "daft p");
            verify(!app.keyboard);
            backend(F.search(lastOp("search").req, "daft p"));
            verify(app.searchResults !== null);
            // A track found plays in its album.
            app.openRow(F.search(0, "").tracks[1]);
            compare(lastOp("play").ctx, "spotify:album:al-ram");
        }

        function test_library_filters() {
            start();
            tap(child("tab-library"));
            for (const kind of ["playlists", "albums", "artists", "tracks"])
                verify(app.endpoint.sent.some(m => m.op === "library" && m.kind === kind), kind);
            const reqs = app.libReqs;
            backend({ ev: "list", req: reqs.playlists, key: "lib:playlists", rows: F.list(F.playlist, 5), offset: 0, total: 5, next: -1 });
            backend({ ev: "list", req: reqs.albums, key: "lib:albums", rows: F.list(F.album, 3), offset: 0, total: 3, next: -1 });
            backend({ ev: "list", req: reqs.tracks, key: "lib:tracks", rows: F.tracks(3, "spotify:user:u1:collection"), offset: 0, total: 342, next: 50 });
            compare(child("libraryPage").items.length, 9);
            compare(child("libraryPage").items[0].k, "liked");
            tap(visibleChild("chip-albums"));
            compare(child("libraryPage").items.length, 3);
            tap(visibleChild("lib-0"));
            compare(app.front.kind, "album");
            app.back();
            tap(visibleChild("chip-albums"));
            tap(visibleChild("lib-0"));
            compare(app.front.kind, "liked");
            verify(app.topData.rows.length === 3);
        }

        function test_artist_follow() {
            start();
            app.push("artist", "ar-dp", { t: "Daft Punk" });
            const req = lastOp("artistpage").req;
            backend(F.artistPage(req, "ar-dp"));
            backend(F.similar(req, "ar-dp"));
            compare(visibleChild("followButton").text, "Abonné");
            tap(visibleChild("followButton"));
            compare(lastOp("like").uri, "spotify:artist:ar-dp");
            compare(lastOp("like").val, "false");
            backend({ ev: "liked", req: lastOp("like").req, uri: "spotify:artist:ar-dp", on: false, message: "Désabonné" });
            compare(visibleChild("followButton").text, "Suivre");
            tap(visibleChild("artistPlay"));
            compare(lastOp("play").ctx, "spotify:artist:ar-dp");
        }

        function test_edge_swipe_closes_and_tabs_still_tap() {
            start();
            tap(child("tab-library"));
            compare(app.tab, "library");
            mousePress(app, 600, 1860);
            mouseMove(app, 600, 1600);
            mouseMove(app, 600, 1300);
            mouseRelease(app, 600, 1300);
            verify(closed);
            compare(app.endpoint.terminated, 0);
        }

        function test_close_buttons() {
            start();
            tap(visibleChild("headerIcon2"));
            verify(closed);
        }
    }
}
