import QtQuick 2.15
import QtTest 1.2
import "../../ui"

// Renders every screen with a real generated scene and saves PNGs to
// /tmp/monde-shots for a look by eye. Run with QML_XHR_ALLOW_FILE_READ=1.
Item {
    id: top
    width: 1404
    height: 1872

    Main {
        id: app
        anchors.fill: parent
        settingsFile: "/tmp/monde-shots.ini"
    }

    TestCase {
        name: "Shots"
        when: windowShown

        function backend() {
            for (var i = 0; i < app.data.length; i++)
                if (app.data[i] && app.data[i].applicationID === "monde")
                    return app.data[i];
            return null;
        }
        function reply(ev) {
            ev.n = app.lastN;
            backend().messageReceived(1, JSON.stringify(ev));
        }
        function shot(name) {
            wait(100);
            var img = grabImage(top);
            img.save("/tmp/monde-shots/" + name + ".png");
        }
        function load(path) {
            var xhr = new XMLHttpRequest();
            xhr.open("GET", Qt.resolvedUrl(path), false);
            xhr.send();
            return JSON.parse(xhr.responseText);
        }

        function test_shots() {
            var sc = load("../../tests/fixtures/scene.json");
            var budget = { utilises: 41200, limite: 300000, cout_micro: 15300, scenes: 9 };
            reply({ ev: "ready" });
            reply({ ev: "mondes", mondes: [
                { id: "w1", nom: "La forêt d'encre", lieux: 4, ici: sc.titre, jetons: 30000, octets: 240000, maj: "2026-12-04T10:00:00Z" },
                { id: "w2", nom: "Le désert des horloges", lieux: 1, ici: "Le campement", jetons: 8000, octets: 60000, maj: "2026-12-03T10:00:00Z" }],
                themes: [{ id: "a", nom: "L'estuaire des cloches", graine: "Un estuaire brumeux où des cloches de bronze flottent sur l'eau." },
                         { id: "b", nom: "La forêt d'encre", graine: "Une forêt aux arbres très hauts dont l'écorce porte des mots effacés." }],
                budget: budget, en_ligne: true });
            shot("1-mondes");
            var place = { id: "p0_-1", titre: sc.titre, texte: sc.texte,
                sorties: [{ dir: "n", rumeur: "Des cloches au loin.", voisin: "", visite: false },
                          { dir: "s", rumeur: "x", voisin: "La clairière des écorces", visite: true },
                          { dir: "e", rumeur: "Une odeur de résine.", voisin: "", visite: false }],
                objets: [], ajouts: [] };
            var objs = sc.groupes.filter(function (g) { return g.id.indexOf("o-") === 0; });
            for (var i = 0; i < objs.length; i++)
                place.objets.push({ id: objs[i].id, nom: objs[i].nom, desc: objs[i].desc, vu: i === 0 });
            reply({ ev: "debut", monde: "w1", cle: sc.cle, genre: "lieu", cache: false, base: 0 });
            reply({ ev: "traits", cle: sc.cle, de: 0, traits: sc.prims.slice(0, 25) });
            shot("2-streaming");
            reply({ ev: "traits", cle: sc.cle, de: 25, traits: sc.prims.slice(25) });
            reply({ ev: "scene", monde: "w1", nom_monde: "La forêt d'encre", cle: sc.cle, genre: "lieu", titre: sc.titre,
                    texte: sc.texte, groupes: sc.groupes, stats: sc.stats, cache: false, objet: "", lieu: place,
                    budget: budget, en_ligne: true });
            shot("3-scene");
            app.describe(objs[1]);
            shot("4-longpress");
            findChild(app, "sceneView").showHints = true;
            shot("5-indices");
            findChild(app, "sceneView").showHints = false;
            reply({ ev: "carte", monde: "w1", nom_monde: "La forêt d'encre", ici: "p0_-1", cases: [
                { id: "p0_-1", x: 0, y: -1, titre: sc.titre, sorties: ["n", "s", "e"], ici: true, visite: true },
                { id: "p0_0", x: 0, y: 0, titre: "La clairière des écorces", sorties: ["n", "o"], ici: false, visite: true },
                { id: "p-1_0", x: -1, y: 0, titre: "Le puits sec", sorties: ["e"], ici: false, visite: true },
                { id: "p0_-2", x: 0, y: -2, titre: "Des cloches au loin.", ici: false, visite: false },
                { id: "p1_-1", x: 1, y: -1, titre: "Une odeur de résine.", ici: false, visite: false }] });
            shot("6-carte");
            app.screen = "themes";
            shot("7-themes");
            app.screen = "clavier";
            app.seedText = "Une gare où les trains";
            shot("8-clavier");
        }
    }
}
