import QtQuick 2.15
import QtTest 1.2
import "../fixtures.js" as F

// Renders every screen at the rM2 size to build/shots-app/*.png, with
// made-up covers from build/fixtures (scripts/shot-fixtures.sh). Run with
// "mise run shots:app".
Item {
    id: screen

    width: 1404
    height: 1872

    Loader {
        id: loader
        anchors.fill: parent
    }

    TestCase {
        name: "AppShots"
        when: windowShown

        property var app: null
        property int answered: 0
        readonly property string fixtures: Qt.resolvedUrl("../../../../build/fixtures/").toString().replace("file://", "")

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

        // Plays the backend's image renderer with the nearest fixture.
        function answerImages() {
            wait(80);
            const sent = app.endpoint.sent;
            for (; answered < sent.length; answered++) {
                const m = sent[answered];
                if (m.op !== "img")
                    continue;
                for (const it of m.items) {
                    const n = Number((it.u.match(/cover(\d+)/) || [0, 1])[1]);
                    let path;
                    if (it.h && it.h !== it.z) {
                        path = fixtures + "cover" + n + "-1404x480.png";
                    } else {
                        const sizes = [96, 112, 180, 320, 560, 1000];
                        const z = sizes.filter(x => x >= it.z)[0] || 1000;
                        path = fixtures + "cover" + n + "-" + z + "x" + z + (it.r ? "r" : "") + ".png";
                    }
                    backend({ ev: "img", u: it.u, z: it.z, h: it.h, r: it.r, path: path });
                }
            }
        }

        function shot(name) {
            answerImages();
            wait(400);
            answerImages();
            wait(400);
            const image = grabImage(screen);
            image.save(Qt.resolvedUrl("../../../../build/shots-app/" + name + ".png").toString().replace("file://", ""));
        }

        function test_shots() {
            loader.source = "../../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
            app.now = new Date(2026, 11, 2, 9, 30);

            backend({ ev: "ready" });
            backend({ ev: "hello", req: lastOp("hello").req, paired: false });
            shot("01-pair");

            app.hello();
            backend({ ev: "hello", req: lastOp("hello").req, paired: true, user: "Alex" });
            backend({ ev: "player", req: lastOp("player").req, p: F.player() });
            backend({ ev: "queue", req: lastOp("queue").req, rows: F.tracks(12) });
            backend(F.home(lastOp("home").req));
            shot("02-home");
            app.currentPage().turn(1);
            shot("03-home-page2");
            app.currentPage().turn(-1);

            app.settingsSheet();
            shot("04-settings-sheet");
            app.sheet = null;

            app.setTab("search");
            shot("05-search-browse");
            app.keyboard = true;
            app.editQuery("daft p");
            shot("06-search-keyboard");
            app.runSearch();
            backend(F.search(lastOp("search").req, "daft p"));
            app.keyboard = false;
            shot("07-search-results");

            app.setTab("library");
            const reqs = app.libReqs;
            backend({ ev: "list", req: reqs.playlists, key: "lib:playlists", rows: F.list(F.playlist, 8), offset: 0, total: 8, next: -1 });
            backend({ ev: "list", req: reqs.albums, key: "lib:albums", rows: F.list(F.album, 6), offset: 0, total: 6, next: -1 });
            backend({ ev: "list", req: reqs.artists, key: "lib:artists", rows: F.list(F.artist, 4), offset: 0, total: 4, next: -1 });
            backend({ ev: "list", req: reqs.tracks, key: "lib:tracks", rows: F.tracks(30, "spotify:user:u1:collection"), offset: 0, total: 342, next: 50 });
            shot("08-library");
            findChild(app, "libraryPage").grid = true;
            shot("09-library-grid");
            findChild(app, "libraryPage").grid = false;

            app.push("album", "al-ram", F.album(0));
            backend(F.albumPage(lastOp("album").req, "al-ram"));
            shot("10-album");
            app.currentPage().turn(1);
            shot("11-album-tracks");

            app.moreSheet(F.track(4));
            shot("12-track-sheet");
            app.sheet = null;

            app.push("artist", "ar-dp", { t: "Daft Punk" });
            const ar = lastOp("artistpage").req;
            backend(F.artistPage(ar, "ar-dp"));
            backend(F.similar(ar, "ar-dp"));
            shot("13-artist");
            app.currentPage().turn(1);
            shot("14-artist-page2");

            app.push("playlist", "p1", F.playlist(1));
            backend(F.playlistPage(lastOp("playlist").req, "p1", true));
            shot("15-playlist-locked");

            app.push("liked", "", null);
            shot("16-liked");

            app.nowOpen = true;
            shot("17-now-playing");

            app.askDevices();
            backend(F.devices(lastOp("devices").req));
            shot("18-devices");
            app.sheet = null;

            app.queueOpen = true;
            shot("19-queue");
            app.queueOpen = false;
            app.nowOpen = false;

            backend({ ev: "player", req: app.send({ op: "player" }), p: null });
            app.setTab("home");
            shot("20-home-idle");
        }
    }
}
