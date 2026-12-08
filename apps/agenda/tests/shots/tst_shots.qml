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

        function answerRange() {
            const r = lastOp("range");
            backend(F.range(r.req, r.from, r.days));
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
            app.now = new Date(2026, 11, 2, 8, 0);
            app.cursor = new Date(2026, 11, 2);

            backend({ ev: "ready" });
            backend({ ev: "state", req: lastOp("state").req, cals: [], syncing: false, pairing: false, gen: 0 });
            backend({ ev: "pair", req: lastOp("pair").req, url: "http://198.51.100.20:8391/p/k3mzq8w2xa" });
            shot("1-pairing");

            backend({ ev: "paired", added: ["Perso", "Travail", "Jours fériés en France"] });
            backend({ ev: "state", req: 0, cals: F.cals(3), syncing: false, pairing: true, gen: 1 });
            answerRange();
            shot("2-month");

            app.setView("week");
            answerRange();
            shot("3-week");

            app.openDay("2026-12-02");
            answerRange();
            shot("4-day");

            app.openDay("2026-12-03");
            backend(F.busyDay(lastOp("range").req, "2026-12-03"));
            shot("4b-busy-day");

            app.setView("list");
            answerRange();
            shot("5-list");

            app.setView("week");
            answerRange();
            app.openEvent("2026-11-30-review");
            backend(F.detail(lastOp("detail").req, "2026-11-30-review"));
            shot("6-detail");

            app.closeDetail();
            app.openCals();
            const cals = F.cals(3);
            cals[2].error = "no network";
            backend({ ev: "state", req: 0, cals: cals, syncing: false, pairing: false, gen: 1 });
            shot("7-calendars");
        }
    }
}
