import QtQuick 2.15
import QtTest 1.2
import "../ui/scene.js" as S

TestCase {
    name: "SceneLogic"

    readonly property var groups: [
        { id: "d-ciel", desc: "Le ciel.", box: [0, 0, 1000, 400] },
        { id: "o-tour", nom: "La tour", desc: "Une tour.", box: [100, 100, 200, 400] },
        { id: "o-cloche", nom: "La cloche", desc: "Une cloche.", box: [150, 150, 60, 60] },
        { id: "d-pont", desc: "Un pont.", box: [400, 500, 300, 100] }
    ]

    function test_hit_smallest_object_wins() {
        compare(S.hitTest(groups, 170, 170, true).id, "o-cloche");
        compare(S.hitTest(groups, 250, 450, true).id, "o-tour");
    }

    function test_hit_object_beats_scenery() {
        compare(S.hitTest(groups, 120, 120, false).id, "o-tour");
    }

    function test_hit_padding_on_objects_only() {
        // 15 units left of the tower: inside its padded box.
        compare(S.hitTest(groups, 85, 300, true).id, "o-tour");
        // Just outside the bridge: scenery is not padded.
        compare(S.hitTest(groups, 395, 550, false), null);
        compare(S.hitTest(groups, 500, 550, false).id, "d-pont");
        compare(S.hitTest(groups, 500, 550, true), null);
    }

    function test_hit_nothing() {
        compare(S.hitTest(groups, 900, 900, false), null);
    }

    function test_classify() {
        compare(S.classify(10, 5, 200), "tap");
        compare(S.classify(10, 5, 900), "");
        compare(S.classify(120, 0, 200), "");
        compare(S.classify(300, 40, 300), "e");
        compare(S.classify(-300, 40, 300), "o");
        compare(S.classify(20, -300, 300), "n");
        compare(S.classify(20, 300, 300), "s");
        compare(S.classify(250, 250, 300), "");
    }

    function test_exit_texts() {
        var place = { sorties: [{ dir: "n", rumeur: "une odeur de sel.", voisin: "", visite: false },
                                { dir: "e", rumeur: "x", voisin: "Le moulin", visite: true }] };
        compare(S.exitText(place, "n"), "inconnu");
        compare(S.exitText(place, "e"), "Le moulin");
        compare(S.exitText(place, "s"), "pas de passage");
        compare(S.rumourLine(place, "n"), "Vers le nord : une odeur de sel.");
        compare(S.rumourLine(place, "o"), "Pas de passage vers l'ouest.");
    }

    function test_map_layout_centres_small_maps() {
        var cells = [{ id: "a", x: 0, y: 0 }, { id: "b", x: 1, y: 0 }, { id: "c", x: 1, y: -1 }];
        var l = S.mapLayout(cells, "a", 1204, 1204);
        compare(l.cell, 240);
        // Two columns wide, two rows high, centred.
        compare(l.ox, (1204 - 480) / 2);
        compare(l.oy, (1204 - 480) / 2 + 240);
        compare(S.mapHit(cells, l, l.ox + 250, l.oy + 10).id, "b");
        compare(S.mapHit(cells, l, l.ox + 250, l.oy - 10).id, "c");
        compare(S.mapHit(cells, l, l.ox - 10, l.oy), null);
    }

    function test_map_layout_large_maps_follow_here() {
        var cells = [];
        for (var i = 0; i < 20; i++)
            cells.push({ id: "p" + i, x: i, y: 0 });
        var l = S.mapLayout(cells, "p15", 1204, 1204);
        compare(l.cell, 80);
        // The current cell sits in the middle of the view.
        compare(l.ox + 15.5 * 80, 602);
    }

    function test_formatting() {
        compare(S.thousands(41200), "41 200");
        compare(S.thousands(300000), "300 000");
        compare(S.seconds(8240), "8,2 s");
        compare(S.seconds(14600), "15 s");
        compare(S.cents(1429), "0,14 ct");
    }

    function test_prims_box() {
        var b = S.primsBox([{ p: [10, 20, 110, 220], w: 4 }, { p: [50, 50, 60, 60], w: 1 }]);
        compare(b, [6, 16, 108, 208]);
    }
}
