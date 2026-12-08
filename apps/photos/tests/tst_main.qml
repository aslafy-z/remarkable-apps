import QtQuick 2.15
import QtTest 1.15
import "../ui" as App

// Navigation logic of the client, without a companion: the months and
// their photos are put in its cache, which it reads before asking.
Item {
    id: top
    width: 1404
    height: 1872

    App.Main {
        id: app
        // Nothing listens there: requests fail and are ignored.
        base: "http://127.0.0.1:9"
    }

    function photos(prefix, n) {
        var out = [];
        for (var i = 0; i < n; i++) out.push({ id: prefix + i, date: "2026-11-01 10:00", video: false });
        return out;
    }

    TestCase {
        name: "Main"
        when: windowShown

        function init() {
            app.phase = "ready";
            app.trail = [];
            app.view = "grid";
            app.coll = { kind: "timeline", id: "", title: "Chronologie" };
            app.pinList = [];
            app.pinsPaused = false;
            app.offline = false;
            app.confirmUnpin = false;
            app.starting = false;
            app.months = [{ key: "2026-11-01", count: 70 }, { key: "2026-10-01", count: 3 }];
            var cache = {};
            cache["2026-11-01"] = top.photos("nov", 70);
            cache["2026-10-01"] = top.photos("oct", 3);
            app.monthItems = cache;
            app.loadMonth(0, 0);
            app.viewing = false;
            app.loading = false;
        }

        function test_pages_cross_months() {
            verify(app.per > 30, "dense grid, " + app.per + " per page");
            compare(app.pageCount, 2);
            app.next();
            compare(app.page, 1);
            app.next();
            compare(app.monthIdx, 1);
            compare(app.page, 0);
            verify(!app.canNext());
            app.prev();
            compare(app.monthIdx, 0);
            compare(app.page, 1, "previous month opens on its last page");
        }

        function test_viewer_crosses_months_and_grid_follows() {
            app.openViewer(69);
            compare(app.current.id, "nov69");
            app.next();
            compare(app.monthIdx, 1);
            compare(app.current.id, "oct0");
            app.prev();
            compare(app.current.id, "nov69");
            app.back();
            verify(!app.viewing);
            compare(app.page, 1, "grid shows the page of the last photo seen");
        }

        function test_zoom_pans_and_stays_inside() {
            app.openViewer(0);
            app.fitW = 1204;
            app.fitH = 903;
            app.setZoom(2);
            compare(app.cx, 0.5);
            app.next();
            verify(app.cx > 0.5, "swipe left pans right when zoomed");
            compare(app.current.id, "nov0", "no photo change while zoomed");
            for (var i = 0; i < 5; i++) app.next();
            compare(app.cx, 1 - app.windowW() / 2);
            app.setZoom(1);
            compare(app.cx, 0.5);
            app.next();
            compare(app.current.id, "nov1");
        }

        function test_back_returns_to_albums() {
            app.view = "albums";
            app.section = "albums";
            app.albums = [{ id: "a1", name: "Garden", count: 3 }];
            app.openCollection({ kind: "album", id: "a1", title: "Garden" }, true);
            compare(app.view, "grid");
            compare(app.trail.length, 1);
            app.back();
            compare(app.view, "albums");
            compare(app.trail.length, 0);
        }

        function test_swipes() {
            app.page = 0;
            // Right to left across the grid: next page, no photo opened.
            mousePress(app, 900, 800);
            mouseMove(app, 700, 805);
            mouseMove(app, 400, 810);
            mouseRelease(app, 400, 810);
            compare(app.page, 1);
            verify(!app.viewing);
            // A tap opens the photo under the finger.
            app.page = 0;
            // The Grid places new cells on its next polish.
            wait(50);
            mouseClick(app, app.margin + 20, app.headerHeight + app.margin + 20);
            verify(app.viewing);
            compare(app.index, 0);
        }

        function test_swipe_up_from_bottom_closes() {
            var closed = 0;
            app.close.connect(function () { closed++; });
            mousePress(app, 600, 1860);
            mouseMove(app, 600, 1500);
            mouseMove(app, 600, 1200);
            mouseRelease(app, 600, 1200);
            compare(closed, 1);
        }

        function test_sync_note() {
            app.synced = "";
            compare(app.syncNote(), "");
            app.synced = "06:40";
            app.offline = false;
            compare(app.syncNote(), "synchro 06:40");
            app.offline = true;
            compare(app.syncNote(), "hors ligne · 06:40");
            app.simulated = true;
            compare(app.syncNote(), "hors ligne simulé · 06:40");
            app.simulated = false;
            app.synced = "";
            app.offline = false;
        }

        function pin(state, done, thumbs) {
            return { key: "album:a1", kind: "album", id: "a1", title: "Garden", cover: "c1", count: 120,
                     done: done, thumbs: thumbs, bytes: 89128960, state: state, error: "", synced: "14:02" };
        }

        function test_pin_status_in_words() {
            app.pinList = [pin("syncing", 0, 40)];
            compare(app.pinStatus(app.pinList[0]), "téléchargement  ·  vignettes 40/120");
            app.pinList = [pin("syncing", 40, 120)];
            compare(app.pinStatus(app.pinList[0]), "téléchargement  ·  40/120 photos");
            app.pinList = [pin("waiting", 40, 120)];
            compare(app.pinStatus(app.pinList[0]), "en attente du réseau  ·  40/120 photos");
            app.pinList = [pin("done", 120, 120)];
            compare(app.pinStatus(app.pinList[0]), "à jour  ·  synchro 14:02");
            app.pinList = [pin("done", 118, 120)];
            compare(app.pinStatus(app.pinList[0]), "118/120 photos (2 illisibles)  ·  synchro 14:02");
            app.pinsPaused = true;
            app.pinList = [pin("queued", 40, 120)];
            compare(app.pinStatus(app.pinList[0]), "en pause  ·  40/120 photos");
            compare(app.sizeLabel(89128960), "85 Mo");
            compare(app.sizeLabel(1610612736), "1,5 Go");
        }

        function test_pin_toggle_and_removal_prompt() {
            app.pinList = [pin("syncing", 40, 120)];
            app.openCollection({ kind: "album", id: "a1", title: "Garden", cover: "c1" }, true);
            verify(app.pinOf(app.coll) !== null);
            verify(!app.pinned("album", "a2"));
            compare(app.pinNote(), "  ·  hors ligne 40/120");
            // Tapping the toggle of a kept album asks first; Back cancels.
            app.togglePin();
            verify(app.confirmUnpin);
            app.back();
            verify(!app.confirmUnpin);
            compare(app.view, "grid", "Back only cancelled the question");
            app.pinList = [pin("done", 120, 120)];
            compare(app.pinNote(), "");
            app.coll = { kind: "timeline", id: "", title: "Chronologie" };
            verify(app.pinOf(app.coll) === null);
        }

        function test_offline_view_pages_and_summary() {
            var list = [];
            for (var i = 0; i < 25; i++) {
                var p = pin(i === 0 ? "syncing" : "done", i === 0 ? 0 : 120, i === 0 ? 0 : 120);
                p.id = "a" + i;
                p.key = "album:a" + i;
                list.push(p);
            }
            app.show("pinned");
            app.pinList = list;
            compare(app.view, "pinned");
            compare(app.title(), "Hors ligne");
            verify(app.pinsPer >= 8, "dense rows, " + app.pinsPer + " per page");
            verify(app.canNext());
            app.next();
            compare(app.listPage, 1);
            verify(app.pinsSummary().indexOf("24 prêts  ·  1 en cours  ·  reste au moins 2 min") === 0, app.pinsSummary());
            app.pinList = [];
            verify(app.emptyText().indexOf("Rien n'est gardé hors ligne") === 0);
        }

        function test_start_without_immich_opens_offline_view() {
            app.pinList = [pin("done", 120, 120)];
            app.starting = true;
            app.show("timeline");
            // The companion is not there either: the request fails.
            tryCompare(app, "view", "pinned", 3000);
            verify(!app.starting);
            app.show("timeline");
            wait(300);
            compare(app.view, "grid", "only the first screen falls back");
        }
    }
}
