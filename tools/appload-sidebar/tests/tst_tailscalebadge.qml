import QtQuick
import QtTest

// TailscaleBadge.qml against status files in fixtures/, and its place at the
// end of HomeStrip.qml.
Item {
    id: root
    width: 1404
    height: 400

    QtObject {
        id: host
        property var applications: [
            { id: "kube", name: "Kube", icon: "" },
            { id: "tailscale", name: "Tailscale", icon: "" }
        ]
        property bool inMyFiles: true
        property bool inRoot: true
        property bool busy: false
        property var launched: []
        signal logoClicked

        function launch(application) {
            launched = launched.concat([application.id]);
        }
    }

    Loader {
        id: badgeLoader
        width: 300
        height: 174
        source: "../TailscaleBadge.qml"
        onLoaded: {
            item.host = host;
            item.statusUrl = Qt.resolvedUrl("fixtures/missing.json");
        }
    }

    Loader {
        id: stripLoader
        y: 200
        width: root.width
        height: 200
        source: "../HomeStrip.qml"
        onLoaded: item.host = host
    }

    TestCase {
        name: "TailscaleBadge"
        when: windowShown

        property var badge: badgeLoader.item

        function load(name) {
            badge.statusUrl = Qt.resolvedUrl("fixtures/" + name + ".json");
            badge.refresh();
            tryVerify(() => badge.status !== null || name === "broken" || name === "missing", 2000);
            wait(50);
        }

        function text(name) {
            return findChild(badge, name).text;
        }

        function test_running_with_the_lab() {
            load("running");
            verify(badge.available);
            compare(text("tailscaleBadgeState"), "Connecté");
            compare(text("tailscaleBadgeTailnet"), "home.example");
            compare(text("tailscaleBadgeDetail"), "Labo joignable");
            compare(findChild(badge, "tailscaleBadgeDot").color, Qt.color("black"));
        }

        function test_lab_down() {
            load("lab-down");
            compare(text("tailscaleBadgeState"), "Connecté");
            compare(text("tailscaleBadgeDetail"), "Labo injoignable");
        }

        function test_needs_login() {
            load("needs-login");
            compare(text("tailscaleBadgeState"), "Connexion requise");
            verify(!findChild(badge, "tailscaleBadgeTailnet").visible);
            verify(!findChild(badge, "tailscaleBadgeDetail").visible);
            compare(findChild(badge, "tailscaleBadgeDot").color, Qt.color("white"));
        }

        function test_stale_file() {
            load("stale");
            verify(badge.stale);
            compare(text("tailscaleBadgeDetail"), "État non mis à jour");
            compare(findChild(badge, "tailscaleBadgeDot").color, Qt.color("white"));
        }

        function test_unreadable_file_hides_the_badge() {
            load("running");
            verify(badge.available);
            load("broken");
            tryVerify(() => !badge.available, 2000);
            load("missing");
            tryVerify(() => !badge.available, 2000);
        }

        function test_tap_opens_tailscale() {
            load("running");
            host.launched = [];
            mouseClick(badge);
            compare(host.launched, ["tailscale"]);
        }
    }

    // Fifteen applications, as on the tablet: more than one row holds.
    QtObject {
        id: manyHost
        property var applications: {
            const ids = ["agenda", "flipper", "fost-paris", "github", "hackernews", "kube", "lab",
                         "library", "meteo", "minesweeper", "photos", "streamline",
                         "streamline-ledger", "tailscale", "telltale"];
            return ids.map(id => ({ id: id, name: id, icon: "" }));
        }
        property bool inMyFiles: true
        property bool inRoot: true
        property bool busy: false
        property var launched: []
        signal logoClicked

        function launch(application) {
            launched = launched.concat([application.id]);
        }
    }

    Loader {
        id: manyLoader
        y: 400
        width: root.width
        height: 200
        source: "../HomeStrip.qml"
        onLoaded: item.host = manyHost
    }

    TestCase {
        name: "HomeStripPaging"
        when: windowShown

        // Taps every tile in view, then pages right, until the last page.
        function test_every_application_is_reachable_with_a_badge() {
            const strip = manyLoader.item;
            const badge = findChild(strip, "tailscaleBadge");
            badge.statusUrl = Qt.resolvedUrl("fixtures/running.json");
            badge.refresh();
            tryVerify(() => badge.available, 2000);
            const list = findChild(strip, "appLoadHomeStripList");
            const prev = findChild(strip, "appLoadHomeStripPrev");
            const next = findChild(strip, "appLoadHomeStripNext");
            verify(list.paged);
            verify(prev.visible && next.visible);
            verify(!prev.usable);
            manyHost.launched = [];
            for (let guard = 0; guard < 10; guard++) {
                wait(20);
                for (const app of manyHost.applications) {
                    const tile = findChild(strip, "appLoadHomeApp-" + app.id);
                    if (!tile) {
                        continue;
                    }
                    const p = tile.mapToItem(list, 0, 0);
                    // Fully inside the visible part of the row.
                    if (p.x >= -1 && p.x + tile.width <= list.width + 1
                            && manyHost.launched.indexOf(app.id) < 0) {
                        mouseClick(tile);
                    }
                }
                if (!next.usable) {
                    break;
                }
                mouseClick(next);
            }
            compare(manyHost.launched.slice().sort(), manyHost.applications.map(a => a.id).sort());
            verify(prev.usable);
            mouseClick(prev);
            verify(list.contentX < list.maxX);
        }
    }

    TestCase {
        name: "HomeStripBadge"
        when: windowShown

        function test_strip_keeps_its_width_without_a_status_file() {
            const strip = stripLoader.item;
            const badge = findChild(strip, "tailscaleBadge");
            verify(badge);
            // No /run/appload-home/tailscale.json on the test machine.
            tryVerify(() => !badge.available, 2000);
            compare(badge.width, 0);
            const list = findChild(strip, "appLoadHomeStripList");
            compare(list.x + list.width, root.width - 24);
        }

        function test_strip_makes_room_for_the_badge() {
            const strip = stripLoader.item;
            const badge = findChild(strip, "tailscaleBadge");
            badge.statusUrl = Qt.resolvedUrl("fixtures/running.json");
            badge.refresh();
            tryVerify(() => badge.available, 2000);
            compare(badge.width, 216);
            verify(badge.visible);
            const list = findChild(strip, "appLoadHomeStripList");
            compare(list.x + list.width, root.width - 216 - 24);
        }
    }
}
