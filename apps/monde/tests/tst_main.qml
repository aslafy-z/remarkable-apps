import QtQuick 2.15
import QtTest 1.2
import "../ui"

// Plays the backend through the AppLoad mock and drives Main.qml with
// mouse (the pen on the PC) and touch events (the finger).
Item {
    id: top
    width: 1404
    height: 1872

    Main {
        id: app
        anchors.fill: parent
        settingsFile: "/tmp/monde-test-" + Date.now() + ".ini"
    }

    TestCase {
        id: tc
        name: "Main"
        when: windowShown

        property var backend: null

        function findBackend(item) {
            for (var i = 0; i < item.data.length; i++) {
                var d = item.data[i];
                if (d && d.applicationID === "monde")
                    return d;
            }
            return null;
        }

        function reply(ev) {
            if (ev.n === undefined)
                ev.n = app.lastN;
            backend.messageReceived(1, JSON.stringify(ev));
        }

        function lastSent() {
            return backend.sent[backend.sent.length - 1];
        }

        readonly property var place: ({
            id: "p0_0", titre: "Le ponton", texte: "Un ponton gris.",
            sorties: [{ dir: "n", rumeur: "un phare éteint.", voisin: "", visite: false, cache: false },
                      { dir: "e", rumeur: "une digue.", voisin: "La digue", visite: true, cache: true }],
            objets: [{ id: "o-cloche", nom: "La cloche", desc: "Une cloche.", vu: false }],
            ajouts: []
        })
        readonly property var groups: [
            { id: "d-eau", desc: "L'eau grise.", box: [0, 600, 1000, 200] },
            { id: "o-cloche", nom: "La cloche", desc: "Une cloche.", box: [180, 640, 160, 130] }
        ]

        function sceneEvent(extra) {
            var ev = { ev: "scene", monde: "w1", nom_monde: "L'estuaire", cle: "p0_0", genre: "lieu",
                titre: "Le ponton", texte: "Un ponton gris.", groupes: groups, total: 2,
                stats: { total_ms: 8200 }, cache: false, objet: "", lieu: place,
                budget: { utilises: 3644, limite: 300000, cout_micro: 1429, scenes: 1 }, en_ligne: true };
            for (var k in extra)
                ev[k] = extra[k];
            return ev;
        }

        function streamScene() {
            reply({ ev: "debut", monde: "w1", cle: "p0_0", genre: "lieu", cache: false, base: 0 });
            reply({ ev: "traits", cle: "p0_0", de: 0, traits: [{ p: [0, 700, 1000, 700], w: 3, f: -1, s: 0 }] });
            reply({ ev: "traits", cle: "p0_0", de: 1, traits: [{ p: [180, 640, 340, 640, 340, 770, 180, 770], w: 3, f: -1, s: 0, z: true, g: "o-cloche" }] });
            reply(sceneEvent({}));
        }

        // Screen point of a scene point.
        function scenePoint(sx, sy) {
            return { x: sx * 1.204, y: 168 + sx * 0 + sy * 1.204 };
        }

        function fingerTap(x, y) {
            var t = touchEvent(top);
            t.press(0, top, x, y).commit();
            t.release(0, top, x, y).commit();
        }

        function fingerSwipe(x0, y0, x1, y1) {
            var t = touchEvent(top);
            t.press(0, top, x0, y0).commit();
            t.move(0, top, (x0 + x1) / 2, (y0 + y1) / 2).commit();
            t.move(0, top, x1, y1).commit();
            t.release(0, top, x1, y1).commit();
        }

        function railButton(slot) {
            return { x: 1204 + 18 + 84, y: 1872 - 16 - 92 - (slot - 1) * 104 + 46 };
        }

        function initTestCase() {
            backend = findBackend(app);
            verify(backend !== null);
        }

        function test_1_start_and_world_list() {
            reply({ ev: "ready" });
            compare(lastSent().op, "mondes");
            reply({ ev: "mondes", mondes: [{ id: "w1", nom: "L'estuaire", lieux: 3, ici: "Le ponton", jetons: 9000, octets: 120000, maj: "2026-12-04T10:00:00Z" }],
                    themes: [{ id: "estuaire", nom: "L'estuaire", graine: "Un estuaire." }],
                    budget: { utilises: 3644, limite: 300000, cout_micro: 1429, scenes: 1 }, en_ligne: true });
            compare(app.screen, "mondes");
            compare(app.selectedWorld, "w1");
            var b = railButton(3);
            mouseClick(top, b.x, b.y);
            compare(lastSent().op, "ouvrir");
            compare(lastSent().monde, "w1");
        }

        function test_2_stream_draws_progressively() {
            reply({ ev: "debut", monde: "w1", cle: "p0_0", genre: "lieu", cache: false, base: 0 });
            verify(app.streaming);
            compare(app.status, "Le monde se dessine... 0 s");
            reply({ ev: "tete", cle: "p0_0", titre: "Le ponton" });
            reply({ ev: "traits", cle: "p0_0", de: 0, traits: [{ p: [0, 700, 1000, 700], w: 3, f: -1, s: 0 }] });
            reply({ ev: "traits", cle: "p0_0", de: 1, traits: [{ p: [180, 640, 340, 640], w: 3, f: -1, s: 0, g: "o-cloche" }] });
            reply(sceneEvent({}));
            verify(!app.streaming);
            compare(app.screen, "scene");
            compare(app.status, "Dessiné en 8,2 s.");
            compare(app.lastMs, 8200);
            var sv = findChild(app, "sceneView");
            compare(sv.layerCount, 2);
            compare(sv.itemCount(), 2);
        }

        function test_3_tap_object_looks_closer() {
            var p = scenePoint(260, 700);
            fingerTap(p.x, p.y);
            compare(lastSent().op, "voir");
            compare(lastSent().objet, "o-cloche");
            compare(app.capName, "La cloche");
            // The close-up comes from the cache.
            reply({ ev: "debut", monde: "w1", cle: "p0_0.o-cloche", genre: "detail", cache: true, base: 0 });
            reply(sceneEvent({ cle: "p0_0.o-cloche", genre: "detail", objet: "o-cloche", titre: "La cloche", cache: true, groupes: [] }));
            compare(app.sceneKind, "detail");
            // Swipe down steps back to the place.
            fingerSwipe(600, 500, 600, 1000);
            compare(lastSent().op, "lieu");
            streamScene();
            compare(app.sceneKind, "lieu");
        }

        function test_4_long_press_describes_without_request() {
            var before = backend.sent.length;
            var p = scenePoint(500, 780);
            var t = touchEvent(top);
            t.press(0, top, p.x, p.y).commit();
            wait(800);
            t.release(0, top, p.x, p.y).commit();
            compare(backend.sent.length, before);
            compare(app.capText, "L'eau grise.");
        }

        function test_5_swipes_walk() {
            // Finger moving right walks east.
            fingerSwipe(300, 700, 800, 720);
            compare(lastSent().op, "aller");
            compare(lastSent().dir, "e");
            streamScene();
            // No passage south: nothing sent.
            var before = backend.sent.length;
            fingerSwipe(600, 500, 600, 1000);
            compare(backend.sent.length, before);
            compare(app.status, "Pas de passage vers le sud.");
            // A short swipe does nothing.
            fingerSwipe(600, 700, 700, 700);
            compare(backend.sent.length, before);
        }

        function test_6_cancel_restores() {
            fingerSwipe(600, 1000, 600, 500);
            compare(lastSent().dir, "n");
            reply({ ev: "debut", monde: "w1", cle: "p0_-1", genre: "lieu", cache: false, base: 0 });
            verify(app.streaming);
            var b = railButton(5);
            mouseClick(top, b.x, b.y);
            compare(lastSent().op, "annuler");
            reply({ ev: "erreur", code: "annule", message: "Annulé. Rien n'a changé." });
            compare(lastSent().op, "lieu");
            reply({ ev: "debut", monde: "w1", cle: "p0_0", genre: "lieu", cache: true, base: 0 });
            reply(sceneEvent({ cache: true }));
            compare(app.status, "Annulé. Rien n'a changé.");
        }

        function test_7_pen_adds_to_world() {
            // The mouse is the pen on the PC.
            var p = scenePoint(600, 300);
            mousePress(top, p.x, p.y);
            mouseMove(top, p.x + 40, p.y + 10);
            mouseMove(top, p.x + 80, p.y + 60);
            mouseRelease(top, p.x + 80, p.y + 60);
            verify(app.strokesPending);
            compare(app.status, "Dessin en attente.");
            // A finger right after the pen is a palm: ignored.
            var before = backend.sent.length;
            fingerSwipe(300, 700, 800, 720);
            compare(backend.sent.length, before);
            compare(app.status, "Dessin en attente.");
            // Later, walking is refused while strokes are pending.
            wait(600);
            fingerSwipe(300, 700, 800, 720);
            compare(backend.sent.length, before);
            compare(app.status, "Dessin en attente : Ajouter au monde ou Annuler.");
            var b = railButton(6);
            mouseClick(top, b.x, b.y);
            compare(lastSent().op, "ajouter");
            compare(lastSent().traits.length, 1);
            var stroke = lastSent().traits[0];
            verify(Math.abs(stroke[0] - 600) <= 1 && Math.abs(stroke[1] - 300) <= 1);
            reply({ ev: "debut", monde: "w1", cle: "p0_0", genre: "ajout", cache: false, base: 2 });
            reply({ ev: "traits", cle: "p0_0", de: 2, traits: [{ p: [600, 300, 680, 360], w: 3, f: -1, s: 0, g: "o-porte" }] });
            reply(sceneEvent({ ajout: "une porte basse", base: 2 }));
            verify(!app.strokesPending);
            compare(app.capName, "Ajouté : une porte basse.");
        }

        function test_8_map_and_jump() {
            var b = railButton(3);
            mouseClick(top, b.x, b.y);
            compare(lastSent().op, "carte");
            reply({ ev: "carte", monde: "w1", nom_monde: "L'estuaire", ici: "p0_0",
                    cases: [{ id: "p0_0", x: 0, y: 0, titre: "Le ponton", sorties: ["n", "e"], ici: true, cache: true, visite: true },
                            { id: "p1_0", x: 1, y: 0, titre: "La digue", sorties: ["o"], ici: false, cache: true, visite: true },
                            { id: "p0_-1", x: 0, y: -1, titre: "un phare éteint.", sorties: null, ici: false, cache: false, visite: false }] });
            compare(app.screen, "carte");
            compare(app.status, "2 lieux visités, 1 passage inconnu.");
            // Two by two cells of 240 px, centred in the 1204 square.
            var ox = (1204 - 480) / 2, oy = (1204 - 480) / 2 + 240;
            fingerTap(ox + 240 + 120, 168 + oy + 120);
            compare(lastSent().op, "sauter");
            compare(lastSent().lieu, "p1_0");
        }

        function test_9_budget_out_dims_creation() {
            reply({ ev: "erreur", code: "budget", message: "Budget du jour épuisé.", budget: { utilises: 299000, limite: 300000, cout_micro: 90000, scenes: 80 } });
            verify(app.budgetOut);
            compare(app.capName, "Budget du jour épuisé.");
        }

        function test_layout_rail_in_thumb_column() {
            for (var s = 1; s <= 6; s++) {
                var b = railButton(s);
                verify(b.x > 1404 * 0.85);
            }
        }
    }
}
