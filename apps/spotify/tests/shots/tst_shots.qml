import QtQuick 2.15
import QtTest 1.2
import "../fixtures.js" as F

// Renders every view at the rM2 size to build/shots/*.png, to check the
// layout by eye. Run with "mise run shots".
Item {
    id: screen

    width: 1404
    height: 1872

    Loader {
        id: loader
        anchors.fill: parent
    }

    TestCase {
        name: "Shots"
        when: windowShown

        property var app: null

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

        function shot(name) {
            wait(300);
            const image = grabImage(screen);
            image.save(Qt.resolvedUrl("../../build/shots/" + name + ".png").toString().replace("file://", ""));
        }

        function test_shots() {
            loader.source = "../../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;

            backend({ ev: "ready" });
            backend({ ev: "hello", req: lastOp("hello").req, paired: false });
            shot("01-pair");

            app.hello();
            backend({ ev: "hello", req: lastOp("hello").req, paired: true, user: "Zad" });
            const p = F.player();
            p.cover = Qt.resolvedUrl("../../icon.svg").toString();
            backend({ ev: "player", req: lastOp("player").req, p: p });
            backend({ ev: "queue", req: lastOp("queue").req, rows: F.queue(12) });
            shot("02-lecture");

            backend({ ev: "player", req: app.send({ op: "player" }), p: null });
            shot("03-lecture-idle");

            app.askDevices();
            backend(F.devices(lastOp("devices").req));
            shot("04-devices");
            app.back();

            app.setView("discover");
            backend(F.discover(true));
            shot("05-discover-running");
            backend(F.discover(false));
            shot("06-discover");

            app.openPage("artist", "ar-dp");
            backend(F.artist(lastOp("artist").req, "ar-dp"));
            backend(F.similar(lastOp("artist").req, "ar-dp"));
            shot("07-artist");

            app.openPage("album", "al-ram");
            backend(F.album(lastOp("album").req, "al-ram"));
            shot("08-album");

            app.openMenu(app.shownList.rows[4]);
            shot("09-menu");
            app.back();

            app.setView("library");
            backend(F.playlists(lastOp("library").req));
            shot("10-library");

            app.openPage("playlist", "p2");
            backend({ ev: "list", req: lastOp("playlist").req, key: "playlist:p2", title: "Daily Mix 1", sub: "Spotify", ctx: "spotify:playlist:p2", rows: [], offset: 0, total: 0, next: -1, note: "Spotify ne donne les titres que des playlists que tu as créées ou où tu collabores. « Lire » fonctionne quand même." });
            shot("11-locked-playlist");
        }
    }
}
