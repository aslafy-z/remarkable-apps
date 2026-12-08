import QtQuick
import QtTest

// Exercises HomeStrip.qml and HomeGrid.qml against a stand-in for the Loader
// that appload-home.qmd inserts into Navigator.qml.
Item {
    id: root
    width: 1404
    height: 1872

    readonly property var apps: [
        { id: "koreader", name: "KOReader", icon: "" },
        { id: "hackernews", name: "Hacker News", icon: "" },
        { id: "kube", name: "Kube", icon: "" }
    ]

    component Host: Loader {
        property var applications: root.apps
        property bool inMyFiles: true
        property bool inRoot: true
        property bool busy: false
        property var launched: []
        signal logoClicked

        function launch(application) {
            launched = launched.concat([application.id]);
        }

        y: 120
        width: root.width
        height: root.height - y
        onLoaded: item.host = this
    }

    // Stands for explorerLoader, whose top margin the patch rebinds.
    Item {
        id: documents
        anchors.fill: parent
        anchors.topMargin: 120
    }

    Host {
        id: stripHost
        source: "../HomeStrip.qml"
    }

    Binding {
        target: documents
        property: "anchors.topMargin"
        value: 120 + (stripHost.item ? stripHost.item.reservedHeight : 0)
        when: stripHost.status === Loader.Ready && stripHost.item.reservedHeight > 0
    }

    Host {
        id: gridHost
        source: "../HomeGrid.qml"
    }

    Host {
        id: bothHost
        inMyFiles: false
        source: "../HomeBoth.qml"
    }

    TestCase {
        name: "HomeBoth"
        when: windowShown

        function init() {
            stripHost.inMyFiles = false;
            gridHost.inMyFiles = false;
            bothHost.inMyFiles = true;
            bothHost.launched = [];
        }

        function cleanup() {
            bothHost.inMyFiles = false;
        }

        function test_starts_on_the_strip_and_opens_the_grid_from_the_logo() {
            compare(bothHost.status, Loader.Ready);
            const panel = findChild(bothHost.item, "appLoadHomeGrid");
            verify(!panel.visible);
            compare(bothHost.item.reservedHeight, 176);

            mouseClick(findChild(bothHost.item, "appLoadHomeApp-kube"));
            compare(bothHost.launched, ["kube"]);

            bothHost.logoClicked();
            tryVerify(function() { return panel.visible; });
            mouseClick(findChild(bothHost.item, "appLoadHomeFiles"));
            verify(!panel.visible);
            compare(bothHost.item.reservedHeight, 176);
        }
    }

    TestCase {
        name: "HomeStrip"
        when: windowShown

        function init() {
            // Both views share the window: keep the grid out of the way.
            gridHost.inMyFiles = false;
            stripHost.inMyFiles = true;
            stripHost.inRoot = true;
            stripHost.applications = root.apps;
            stripHost.launched = [];
        }

        function test_reserves_space_at_the_root_of_my_files() {
            compare(stripHost.status, Loader.Ready);
            compare(stripHost.item.reservedHeight, 176);
            compare(documents.y, 296);
        }

        function test_gives_the_space_back_inside_a_folder() {
            stripHost.inRoot = false;
            compare(stripHost.item.reservedHeight, 0);
            compare(documents.y, 120);
            stripHost.inRoot = true;
            compare(documents.y, 296);
        }

        function test_hidden_outside_my_files_and_without_applications() {
            stripHost.inMyFiles = false;
            compare(stripHost.item.reservedHeight, 0);
            stripHost.inMyFiles = true;
            stripHost.applications = [];
            compare(stripHost.item.reservedHeight, 0);
        }

        function test_tap_launches_the_application() {
            const tile = findChild(stripHost.item, "appLoadHomeApp-hackernews");
            verify(tile !== null);
            mouseClick(tile);
            compare(stripHost.launched, ["hackernews"]);
        }

        function test_does_not_cover_the_documents() {
            const stripItem = findChild(stripHost.item, "appLoadHomeStrip");
            compare(stripItem.height, 176);
            verify(stripHost.item.childAt(700, 600) === null);
        }
    }

    TestCase {
        name: "HomeGrid"
        when: windowShown

        function init() {
            stripHost.inMyFiles = false;
            gridHost.inMyFiles = true;
            gridHost.busy = false;
            gridHost.launched = [];
            gridHost.item.wanted = true;
            gridHost.item.settled = true;
            gridHost.item.library = null;
            gridHost.item.libraryApps = null;
            gridHost.item.notice = "";
        }

        function panel() {
            return findChild(gridHost.item, "appLoadHomeGrid");
        }

        function test_shown_first_and_leaves_the_layout_alone() {
            compare(gridHost.status, Loader.Ready);
            verify(panel().visible);
            compare(gridHost.item.reservedHeight, 0);
        }

        function test_my_files_tile_reveals_the_documents() {
            mouseClick(findChild(gridHost.item, "appLoadHomeFiles"));
            verify(!panel().visible);
        }

        // Stands for AppLoadLibrary: reloadList() returns the number of
        // applications loaded, 0 when AppLoad refused to reload.
        function fakeLibrary(loaded, apps) {
            return {
                reloads: 0,
                applications: apps,
                reloadList: function() { this.reloads += 1; return loaded; }
            };
        }

        function test_refresh_tile_lists_new_apps() {
            const lib = fakeLibrary(4, root.apps.concat([{ id: "croquis", name: "Croquis", icon: "" }]));
            gridHost.item.libraryFactory = function() { return lib; };
            mouseClick(findChild(gridHost.item, "appLoadHomeRefresh"));
            compare(lib.reloads, 1);
            tryVerify(function() { return findChild(gridHost.item, "appLoadHomeApp-croquis") !== null; });
            mouseClick(findChild(gridHost.item, "appLoadHomeApp-croquis"));
            compare(gridHost.launched, ["croquis"]);
            compare(gridHost.item.notice, "");
        }

        function test_refresh_refused_keeps_the_list() {
            const lib = fakeLibrary(0, []);
            gridHost.item.libraryFactory = function() { return lib; };
            mouseClick(findChild(gridHost.item, "appLoadHomeRefresh"));
            verify(findChild(gridHost.item, "appLoadHomeApp-kube") !== null);
            verify(gridHost.item.notice.indexOf("Close the open apps") === 0);
        }

        function test_logo_brings_the_grid_back() {
            gridHost.item.wanted = false;
            gridHost.logoClicked();
            tryVerify(function() { return panel().visible; });
        }

        function test_logo_from_another_view_ends_on_the_grid() {
            gridHost.inMyFiles = false;
            verify(!panel().visible);
            // Same order as on the tablet: the stock handler switches the
            // view while the signal is being delivered.
            gridHost.logoClicked();
            gridHost.inMyFiles = true;
            tryVerify(function() { return panel().visible; });
        }

        function test_my_files_from_the_sidebar_shows_the_documents() {
            gridHost.inMyFiles = false;
            gridHost.inMyFiles = true;
            wait(50);
            verify(!panel().visible);
        }

        function test_view_changes_during_startup_keep_the_grid() {
            gridHost.item.settled = false;
            gridHost.inMyFiles = false;
            gridHost.inMyFiles = true;
            verify(panel().visible);
        }

        function test_hidden_while_documents_are_selected() {
            gridHost.busy = true;
            verify(!panel().visible);
        }

        function test_tap_launches_the_application() {
            mouseClick(findChild(gridHost.item, "appLoadHomeApp-kube"));
            compare(gridHost.launched, ["kube"]);
        }
    }
}
