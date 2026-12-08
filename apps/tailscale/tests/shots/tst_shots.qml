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
            wait(200);
            const image = grabImage(screen);
            image.save(Qt.resolvedUrl("../../build/shots/" + name + ".png").toString().replace("file://", ""));
        }

        function test_shots() {
            loader.source = "../../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
            backend({ ev: "ready" });
            backend(F.loggedOut(lastOp("status").req));
            shot("1-signed-out");

            app.startLogin();
            backend({ ev: "login", req: lastOp("login").req, state: "url", url: "https://login.tailscale.com/a/1a2b3c4d5e6f" });
            shot("2-login");

            backend({ ev: "login", req: lastOp("login").req, state: "done" });
            const ev = F.running(0);
            ev.exitNode = "nParis";
            ev.exitNodeName = "paris-exit";
            backend(ev);
            shot("3-home");

            app.go("peers");
            shot("4-devices");

            app.openPeer(F.peers()[0]);
            shot("5-device");

            app.trail = [];
            app.view = "home";
            app.go("exit");
            shot("6-exit");

            app.view = "home";
            app.go("settings");
            shot("7-settings");
        }
    }
}
