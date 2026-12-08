import QtQuick 2.15
import QtQuick.Window 2.15
import QtTest 1.2
import "fixtures.js" as F

// Drives the frontend at the rM2 screen size against the AppLoad mock in
// tests/mock, with the test playing the backend.
Item {
    id: screen

    width: 1404
    height: 1872

    Loader {
        id: loader
        anchors.fill: parent
    }

    SignalSpy {
        id: closeSpy
        signalName: "close"
    }

    TestCase {
        name: "GitHub"
        when: windowShown

        property var app: null

        function init() {
            loader.source = "../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
            app.recent = [];
        }

        function cleanup() {
            closeSpy.target = null;
            closeSpy.clear();
            app = null;
            loader.source = "";
        }

        function backend(event) {
            app.endpoint.messageReceived(1, JSON.stringify(event));
        }

        function sent() {
            return app.endpoint.sent;
        }

        function lastOp(op) {
            for (let i = sent().length - 1; i >= 0; i--) {
                if (sent()[i].op === op)
                    return sent()[i];
            }
            return null;
        }

        function settle() {
            const win = screen.Window.window;
            if (isPolishScheduled(win))
                verify(waitForPolish(win), "the layout did not settle");
        }

        function find(name) {
            settle();
            const item = findChild(app, name);
            verify(item !== null, "no item " + name);
            return item;
        }

        function tap(name) {
            const item = find(name);
            verify(item.visible, name + " is hidden");
            mouseClick(item);
        }

        function hold(name) {
            const row = find(name);
            mousePress(row);
            wait(1000);
            mouseRelease(row);
        }

        // Answers the last list request with these rows.
        function answerList(items, extra) {
            const req = lastOp("list");
            backend(Object.assign({ ev: "list", req: req.req, list: req.list, page: req.page, more: false, total: 0, items: items }, extra || {}));
        }

        function listText(name) {
            return findChild(find("listView"), name).text;
        }

        function sheetKeys() {
            return app.sheetOptions.map(o => o.key).join(",");
        }

        function signedIn() {
            backend({ ev: "ready" });
            backend({ ev: "auth", state: "ok", login: "octo" });
            const home = lastOp("home");
            backend({ ev: "home", req: home.req, login: "octo", tiles: F.tiles, latest: F.inboxRows.slice(0, 2), time: "10:00" });
        }

        function openPR() {
            signedIn();
            app.openItem(F.inboxRows[0]);
            const doc = lastOp("thread");
            backend({ ev: "doc", req: doc.req, seq: 0, last: true, head: F.prHead, blocks: F.prBlocks });
            return doc;
        }

        function test_asks_for_state_once_backend_is_ready() {
            backend({ ev: "ready" });
            compare(lastOp("start").op, "start");
        }

        function test_starts_device_login_when_signed_out() {
            backend({ ev: "ready" });
            backend({ ev: "auth", state: "none" });
            compare(app.view, "login");
            verify(lastOp("login") !== null, "login not started");
            backend({ ev: "auth", state: "pending", code: "ABCD-1234", uri: "https://github.com/login/device", expiresIn: 900 });
            compare(find("userCode").text, "ABCD-1234");
            backend({ ev: "auth", state: "ok", login: "octo" });
            compare(app.view, "home");
            verify(lastOp("home") !== null);
        }

        function test_refused_login_waits_for_a_tap() {
            backend({ ev: "ready" });
            backend({ ev: "auth", state: "none", message: "Sign-in was refused on GitHub." });
            compare(lastOp("login"), null);
            tap("signIn");
            verify(lastOp("login") !== null);
        }

        function test_tile_opens_filtered_list() {
            signedIn();
            tap("tile-review");
            const list = lastOp("list");
            compare(list.list, "pulls");
            compare(list.filter, "review");
            verify(list.per >= 12, "page size " + list.per);
            backend({ ev: "list", req: list.req, list: "pulls", page: 1, more: true, total: 30, items: F.pullRows });
            compare(find("filterButton").value, "Review requests");
            tap("statusButton");
            compare(lastOp("list").state, "closed");
        }

        function test_filter_sheet_changes_list() {
            signedIn();
            tap("tile-inbox");
            tap("filterButton");
            tap("option-participating");
            compare(lastOp("list").filter, "participating");
            compare(app.sheetKind, "");
        }

        function test_opening_unread_notification_marks_it_read() {
            signedIn();
            tap("latest-0");
            const act = lastOp("act");
            compare(act.action, "read");
            compare(act.thread, "7");
            compare(lastOp("thread").number, 412);
            compare(app.latest[0].unread, false);
        }

        function test_long_press_offers_done() {
            signedIn();
            const row = find("latest-1");
            mousePress(row);
            wait(1000);
            mouseRelease(row);
            compare(app.sheetKind, "row");
            tap("option-done");
            compare(lastOp("act").action, "done");
            compare(app.latest.length, 1);
        }

        function test_pr_rail_and_fold() {
            openPR();
            verify(find("mergeButton").enabled);
            compare(find("reviewButton").text, "Review");
            compare(find("filesButton").value, "6");
            const before = app.reader.pageCount;
            app.reader.toggle(0);
            compare(app.blocks.get(1).hide, 1);
            compare(app.blocks.get(6).hide, 0);
            tap("foldButton");
            compare(app.blocks.get(7).hide, 1);
            verify(app.reader.pageCount <= before);
        }

        function test_merge_asks_for_a_method() {
            openPR();
            tap("mergeButton");
            compare(app.sheetKind, "merge");
            tap("option-squash");
            const act = lastOp("act");
            compare(act.action, "merge");
            compare(act.method, "squash");
            backend({ ev: "done", req: act.req, action: "merge", message: "Merged." });
            compare(app.sheetKind, "");
            compare(app.notice, "Merged.");
            compare(lastOp("thread").number, 412);
        }

        function test_review_approves_with_quick_reply() {
            openPR();
            tap("reviewButton");
            verify(app.composeOpen);
            tap("key-l");
            tap("keyShift");
            tap("key-g");
            compare(find("draftText").text, "lG|");
            tap("keyBackspace");
            tap("keyBackspace");
            tap("sendApprove");
            const act = lastOp("act");
            compare(act.action, "approve");
            compare(act.number, 412);
            backend({ ev: "done", req: act.req, action: "approve", message: "Approved." });
            verify(!app.composeOpen);
            compare(app.docWantPage, -1);
        }

        function test_request_changes_needs_text() {
            openPR();
            tap("reviewButton");
            verify(!find("sendRequest").enabled);
            tap("key-a");
            verify(find("sendRequest").enabled);
        }

        function test_files_then_back_returns_to_conversation() {
            openPR();
            tap("filesButton");
            const files = lastOp("files");
            backend({ ev: "doc", req: files.req, seq: 0, last: true, head: F.filesHead, blocks: F.filesBlocks });
            compare(app.head.kind, "files");
            tap("backButton");
            compare(lastOp("thread").req > files.req, true);
            compare(app.docParams.op, "thread");
        }

        function test_auth_error_returns_to_login() {
            signedIn();
            tap("tile-inbox");
            backend({ ev: "error", req: lastOp("list").req, op: "list", code: "auth", message: "GitHub refused the sign-in. Sign in again." });
            compare(app.view, "login");
        }

        function test_swipes_turn_pages_and_go_back() {
            signedIn();
            tap("tile-inbox");
            const list = lastOp("list");
            backend({ ev: "list", req: list.req, list: "inbox", page: 1, more: true, total: 0, items: F.inboxRows });
            mousePress(app, 700, 900);
            mouseMove(app, 500, 905);
            mouseMove(app, 300, 910);
            mouseRelease(app, 300, 910);
            compare(lastOp("list").page, 2);
        }

        function test_bottom_swipe_closes() {
            signedIn();
            closeSpy.target = app;
            mousePress(app, 600, 1840);
            mouseMove(app, 600, 1500);
            mouseMove(app, 600, 1200);
            mouseRelease(app, 600, 1200);
            compare(closeSpy.count, 1);
            compare(app.endpoint.terminated, 0);
        }

        function test_close_button_closes_without_terminate() {
            signedIn();
            closeSpy.target = app;
            tap("closeButton");
            compare(closeSpy.count, 1);
            compare(app.endpoint.terminated, 0);
        }

        function test_header_shows_sync_time() {
            backend({ ev: "ready" });
            backend({ ev: "auth", state: "ok", login: "octo" });
            const at = F.syncedAt;
            const hhmm = Qt.formatTime(new Date(at * 1000), "hh:mm");
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: [], offline: false, syncedAt: at });
            const sync = findChild(find("homeBar"), "syncText");
            verify(sync.visible, "sync line hidden");
            compare(sync.text, "synchro " + hhmm);
            tap("refreshButton");
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: [], offline: true, syncedAt: at });
            compare(sync.text, "hors ligne · " + hhmm);
        }

        function test_list_and_doc_headers_show_offline() {
            signedIn();
            tap("tile-inbox");
            backend({ ev: "list", req: lastOp("list").req, list: "inbox", page: 1, more: false, total: 0, items: F.inboxRows, offline: true, syncedAt: F.syncedAt });
            compare(app.listSync, "hors ligne · " + Qt.formatTime(new Date(F.syncedAt * 1000), "hh:mm"));
            app.openItem(F.inboxRows[2]);
            backend({ ev: "doc", req: lastOp("repo").req, seq: 0, last: true, head: { kind: "repo", repo: "acme/cli" }, blocks: [], offline: false, syncedAt: F.syncedAt });
            compare(app.docSync, "synchro " + Qt.formatTime(new Date(F.syncedAt * 1000), "hh:mm"));
        }

        function test_home_tiles_open_discovery_lists() {
            signedIn();
            verify(findChild(app, "tile-explore") === null, "the Explore tile is gone");
            verify(findChild(app, "tile-activity") === null, "the Activity tile is gone");
            const tiles = { "tile-hub": "hub", "tile-foryou": "foryou", "tile-saved": "saved", "tile-history": "history" };
            for (const name in tiles) {
                app.goHome();
                tap(name);
                const list = lastOp("list");
                compare(list.list, "explore", name);
                compare(list.filter, tiles[name], name);
                compare(list.query, "", name);
            }
            // Signets counts the bookmarks.
            backend({ ev: "bookmarks", keys: ["acme/api#412", "u:octocat"] });
            app.goHome();
            compare(find("tile-saved").modelData.count, 2);
        }

        function test_hub_rows_open_sections_and_back_returns() {
            signedIn();
            tap("tile-hub");
            answerList(F.hubRows);
            compare(listText("titleText"), "Explorer");
            compare(findChild(find("row-0"), "typeBadge").label, "Section");
            tap("row-2");
            compare(lastOp("list").filter, "developers");
            compare(app.listTitle(app.listParams), "Développeurs");
            answerList(F.developerRows);
            tap("backButton");
            compare(app.listParams.filter, "hub");
            compare(app.rows.length, F.hubRows.length);
            tap("row-9");
            compare(lastOp("list").filter, "search");
            verify(app.composeOpen, "Recherche opens the keyboard");
            compare(app.composeMode, "search");
            // Tendances has no ref: it asks for trending, filter "".
            app.composeOpen = false;
            tap("backButton");
            tap("row-0");
            compare(lastOp("list").filter, "");
            compare(app.listTitle(app.listParams), "Tendances");
        }

        function test_back_before_the_answer_keeps_the_parent() {
            signedIn();
            tap("tile-hub");
            answerList(F.hubRows);
            tap("row-2");
            verify(app.listBusy);
            tap("backButton");
            verify(!app.listBusy, "the parent is not loading");
            // The section's late answer is dropped.
            answerList(F.developerRows);
            compare(listText("titleText"), "Explorer");
            compare(app.rows.length, F.hubRows.length);
            compare(find("row-0").item.title, "Tendances");
        }

        function test_filter_sheet_lists_sections_most_used_at_the_bottom() {
            signedIn();
            tap("tile-hub");
            answerList(F.hubRows);
            tap("filterButton");
            compare(app.sheetKind, "filter");
            compare(sheetKeys(), "search,collections,topics,lists,activity,releases,developers,foryou,-");
            tap("option-topics");
            compare(lastOp("list").filter, "topics");
            compare(app.sheetKind, "");
            // A section resets the language, the title and the period.
            app.setListParams({ filter: "", query: "go", period: "month", title: "x" });
            tap("filterButton");
            tap("option-developers");
            const list = lastOp("list");
            compare(list.filter, "developers");
            compare(list.query, "");
            compare(app.listParams.title, "");
            compare(app.listParams.period, "week");
        }

        function test_period_and_language_send_filter_and_query() {
            signedIn();
            app.openExplore("", "", "");
            answerList(F.trendingRows);
            compare(find("periodButton").value, "Semaine");
            tap("periodButton");
            compare(lastOp("list").filter, "month");
            compare(find("periodButton").value, "Mois");
            tap("periodButton");
            compare(lastOp("list").filter, "day");
            tap("periodButton");
            compare(lastOp("list").filter, "");
            tap("languageButton");
            compare(app.sheetKind, "language");
            compare(sheetKeys(), "-,go,python,typescript,javascript,rust,shell,nix,hcl,java,c++");
            tap("option-go");
            let list = lastOp("list");
            compare(list.filter, "");
            compare(list.query, "go");
            compare(find("languageButton").value, "Go");
            // Developers share the period, as a filter suffix.
            tap("filterButton");
            tap("option-developers");
            tap("periodButton");
            list = lastOp("list");
            compare(list.filter, "developers-month");
            tap("periodButton");
            compare(lastOp("list").filter, "developers-day");
            tap("languageButton");
            tap("option-c++");
            list = lastOp("list");
            compare(list.filter, "developers-day");
            compare(list.query, "c++");
            tap("languageButton");
            tap("option--");
            compare(lastOp("list").query, "");
        }

        // Bottom-up: Close, Back, Next, Previous, Refresh, Show, Langage,
        // Période, Search, in every explore list, dimmed when idle.
        function test_explore_rail_is_fixed_and_dims() {
            signedIn();
            app.openExplore("", "", "");
            answerList(F.trendingRows);
            settle();
            const names = ["closeButton", "backButton", "nextPage", "previousPage", "refreshButton", "filterButton", "languageButton", "periodButton", "queryButton"];
            function ys() {
                return names.map(n => find(n).mapToItem(app, 0, 0).y);
            }
            const trending = ys();
            for (let i = 0; i < names.length; i++) {
                verify(find(names[i]).visible, names[i] + " hidden");
                if (i > 0)
                    verify(trending[i] < trending[i - 1], names[i] + " is not above " + names[i - 1]);
            }
            verify(find("periodButton").enabled);
            verify(find("languageButton").enabled);
            verify(!find("queryButton").enabled, "Search is dimmed outside search");
            // A child list keeps the same places, Show dimmed.
            app.openExplore("topic", "go", "Go");
            answerList(F.trendingRows);
            compare(JSON.stringify(ys()), JSON.stringify(trending));
            verify(!find("filterButton").enabled);
            verify(!find("periodButton").enabled);
            verify(!find("languageButton").enabled);
            // Offline, trending cannot change its period or language.
            app.back();
            backend({ ev: "network", offline: true });
            verify(!find("periodButton").enabled);
            verify(!find("languageButton").enabled);
            verify(find("filterButton").enabled);
        }

        function test_rows_open_what_they_name() {
            signedIn();
            app.openExplore("developers", "", "");
            answerList(F.developerRows);
            tap("row-0");
            let list = lastOp("list");
            compare(list.filter, "user");
            compare(list.query, "octocat");
            compare(app.listTitle(app.listParams), "octocat");
            answerList(F.userRows, { note: F.userNote });
            compare(listText("titleText"), "octocat");
            compare(listText("subtitleText"), F.userNote);
            tap("backButton");
            compare(app.listParams.filter, "developers");
            const cases = [
                [F.topicRows[0], "topic", "go", "Go"],
                [F.collectionRows[0], "collection", "devops-tools", "DevOps tools"],
                [F.starlistRows[0], "starlist", "UL_kwDOA", "To read"]
            ];
            for (const c of cases) {
                app.openItem(c[0]);
                list = lastOp("list");
                compare(list.list, "explore");
                compare(list.filter, c[1]);
                compare(list.query, c[2]);
                compare(list.state, "open");
                compare(app.listTitle(app.listParams), c[3]);
                app.back();
            }
            // A release with its tag opens the release, one without its repo.
            app.openItem(F.releaseRows[0]);
            const rel = lastOp("release");
            compare(rel.repo, "acme/cli");
            compare(rel.query, "v2.4.0");
            app.openItem(F.inboxRows[2]);
            compare(lastOp("repo").repo, "acme/cli");
        }

        function test_user_list_show_switches_views() {
            signedIn();
            app.openItem(F.developerRows[0]);
            answerList(F.userRows, { note: F.userNote });
            verify(find("filterButton").enabled, "a person has views");
            compare(find("filterButton").value, "Profil");
            tap("filterButton");
            compare(app.sheetKind, "userview");
            compare(sheetKeys(), "user,user-repos,user-following");
            tap("option-user-repos");
            let list = lastOp("list");
            compare(list.filter, "user-repos");
            compare(list.query, "octocat");
            compare(app.listTitle(app.listParams), "octocat");
            compare(app.listNote, "");
            tap("filterButton");
            tap("option-user-following");
            compare(lastOp("list").filter, "user-following");
            answerList(F.developerRows.slice(1));
            tap("row-0");
            compare(lastOp("list").filter, "user");
            compare(lastOp("list").query, "ann");
        }

        function test_bookmarks_from_row_menu_and_doc_rail() {
            signedIn();
            compare(lastOp("bookmarks").op, "bookmarks");
            app.openExplore("", "", "");
            answerList(F.trendingRows);
            hold("row-1");
            compare(app.sheetKind, "row");
            tap("option-keep");
            let bm = lastOp("bookmark");
            compare(bm.on, true);
            compare(bm.item.repo, "ann/tiny-db");
            verify(find("row-1").kept, "the row is marked at once");
            backend({ ev: "bookmarks", keys: ["ann/tiny-db"] });
            backend({ ev: "done", req: bm.req, action: "bookmark", message: "Ajouté aux signets." });
            compare(app.notice, "Ajouté aux signets.");
            hold("row-1");
            compare(find("option-unkeep").text, "Retirer des signets");
            tap("option-unkeep");
            compare(lastOp("bookmark").on, false);
            verify(!find("row-1").kept);
            // The conversation's rail.
            app.openItem(F.pullRows[0]);
            backend({ ev: "doc", req: lastOp("thread").req, seq: 0, last: true, head: F.prHead, blocks: F.prBlocks });
            compare(find("bookmarkButton").value, "Garder");
            tap("bookmarkButton");
            bm = lastOp("bookmark");
            compare(bm.on, true);
            compare(bm.item.type, "pr");
            compare(bm.item.repo, "acme/api");
            compare(bm.item.number, 412);
            backend({ ev: "bookmarks", keys: ["acme/api#412"] });
            compare(find("bookmarkButton").value, "Gardé");
            verify(find("bookmarkButton").selected);
        }

        function test_kept_rows_show_a_filled_badge() {
            signedIn();
            tap("tile-saved");
            backend({ ev: "bookmarks", keys: ["acme/api#412", "u:octocat", "t:go", "ann/tiny-db"] });
            answerList(F.savedRows);
            const badge = findChild(find("row-0"), "keptBadge");
            verify(badge.visible);
            compare(badge.label, "Gardé");
            verify(badge.filled);
            compare(listText("titleText"), "Signets");
            // A row of another type says what it is.
            compare(app.rows[1].type, "user");
        }

        function test_home_recent_comes_from_the_home_event() {
            backend({ ev: "ready" });
            backend({ ev: "auth", state: "ok", login: "octo" });
            const home = lastOp("home");
            verify(home.refs === undefined, "the home request carries no refs");
            backend({ ev: "bookmarks", keys: ["acme/api#412"] });
            backend({ ev: "home", req: home.req, login: "octo", tiles: F.tiles, latest: F.inboxRows.slice(0, 2),
                recent: F.historyRows.slice(0, 3) });
            compare(app.recent.length, 3);
            compare(find("recent-1").item.title, "acme/web");
            verify(find("recent-0").kept);
            verify(!find("recent-1").kept);
            tap("recent-2");
            compare(lastOp("list").filter, "collection");
            compare(lastOp("list").query, "devops-tools");
        }

        function test_history_and_saved_dim_offline() {
            signedIn();
            // The network is down, the switch is not: the backend marks the
            // local lists online all the same.
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: F.inboxRows.slice(0, 2), offline: true, syncedAt: F.syncedAt });
            verify(app.offline);
            tap("tile-history");
            answerList(F.historyRows, { offline: false, avail: { "acme/api#412": true, "acme/web": false, "c:devops-tools": true, "acme/api#409": false } });
            verify(app.offline, "a local list does not end the offline state");
            verify(!find("row-0").missing);
            verify(find("row-1").missing);
            verify(find("row-3").missing);
            // The switch.
            backend({ ev: "network", offline: true });
            app.goHome();
            tap("tile-saved");
            answerList(F.savedRows, { offline: true, avail: { "u:octocat": false } });
            verify(find("row-1").missing);
        }

        function test_unkept_row_loses_its_mark_after_back() {
            signedIn();
            backend({ ev: "bookmarks", keys: ["acme/api#412"] });
            tap("tile-history");
            answerList(F.historyRows);
            verify(find("row-0").kept);
            tap("row-2");
            answerList(F.pullRows);
            tap("row-0");
            backend({ ev: "doc", req: lastOp("thread").req, seq: 0, last: true, head: F.prHead, blocks: F.prBlocks });
            compare(find("bookmarkButton").value, "Gardé");
            tap("bookmarkButton");
            compare(lastOp("bookmark").on, false);
            tap("backButton");
            tap("backButton");
            compare(listText("titleText"), "Historique");
            verify(!find("row-0").kept, "Back shows the bookmarks as they are");
            hold("row-0");
            compare(find("option-keep").text, "Garder");
        }

        function test_refused_bookmark_asks_for_the_keys_again() {
            signedIn();
            backend({ ev: "bookmarks", keys: [] });
            app.openExplore("", "", "");
            answerList(F.trendingRows);
            hold("row-1");
            tap("option-keep");
            const bm = lastOp("bookmark");
            verify(find("row-1").kept, "the row is marked at once");
            backend({ ev: "error", req: bm.req, op: "bookmark", code: "api", message: "signets pleins (200) : retires-en d'abord" });
            compare(app.notice, "signets pleins (200) : retires-en d'abord");
            verify(lastOp("bookmarks").req > bm.req, "the keys are asked again");
            backend({ ev: "bookmarks", keys: [] });
            verify(!find("row-1").kept);
        }

        function test_release_doc_renders_its_head() {
            signedIn();
            app.openExplore("releases", "", "");
            answerList(F.releaseRows);
            tap("row-0");
            const doc = lastOp("release");
            compare(doc.query, "v2.4.0");
            backend({ ev: "doc", req: doc.req, seq: 0, last: true, head: F.releaseHead, blocks: F.releaseBlocks });
            compare(findChild(find("docBar"), "titleText").text, "cli v2.4.0");
            compare(findChild(app, "tagBadge").label, "v2.4.0");
            verify(findChild(app, "headLine").text.indexOf("acme/cli · bob · 1d ago") >= 0, findChild(app, "headLine").text);
            tap("repoButton");
            compare(lastOp("repo").repo, "acme/cli");
            backend({ ev: "error", req: lastOp("repo").req, op: "repo", message: "Not found." });
            tap("backButton");
            compare(lastOp("release").req > doc.req, true);
        }

        function test_repo_rail_opens_author_topics_and_releases() {
            signedIn();
            app.openDoc({ op: "repo", repo: "acme/cli", number: 0, thread: "" });
            backend({ ev: "doc", req: lastOp("repo").req, seq: 0, last: true, head: F.repoHead, blocks: [] });
            compare(find("repoAuthor").value, "acme");
            compare(find("repoReleases").value, "41");
            compare(find("repoTopics").value, "4");
            tap("repoAuthor");
            compare(lastOp("list").filter, "user");
            compare(lastOp("list").query, "acme");
            tap("backButton");
            backend({ ev: "doc", req: lastOp("repo").req, seq: 0, last: true, head: F.repoHead, blocks: [] });
            tap("repoTopics");
            compare(app.sheetKind, "topics");
            tap("option-1");
            compare(lastOp("list").filter, "topic");
            compare(lastOp("list").query, "go");
            tap("backButton");
            backend({ ev: "doc", req: lastOp("repo").req, seq: 0, last: true, head: F.repoHead, blocks: [] });
            tap("repoReleases");
            compare(lastOp("list").filter, "repo-releases");
            compare(lastOp("list").query, "acme/cli");
            compare(app.listTitle(app.listParams), "acme/cli");
            compare(app.listSubtitle(app.listParams), "Sorties");
        }

        function test_row_menu_offers_the_author_of_a_repo() {
            signedIn();
            app.openExplore("", "", "");
            answerList(F.trendingRows);
            hold("row-0");
            tap("option-author");
            compare(lastOp("list").filter, "user");
            compare(lastOp("list").query, "acme");
        }

        function test_note_subtitle_elides_at_its_end() {
            signedIn();
            app.openItem(F.developerRows[0]);
            answerList(F.userRows, { note: F.userNote });
            compare(findChild(find("listView"), "subtitleText").elide, Text.ElideRight);
            tap("filterButton");
            tap("option-user-repos");
            compare(findChild(find("listView"), "subtitleText").elide, Text.ElideMiddle);
            compare(listText("subtitleText"), "Dépôts");
        }

        // The offline pack reuses the browsing cache's keys: each request
        // must carry exactly the fields of tests/keys.json, which the Go
        // tests check against the pack.
        function test_requests_match_the_pack_keys() {
            const xhr = new XMLHttpRequest();
            xhr.open("GET", Qt.resolvedUrl("keys.json"), false);
            xhr.send();
            const keys = JSON.parse(xhr.responseText);
            function check(name, sentReq, repo, number) {
                const want = Object.assign({}, keys[name]);
                if (repo !== undefined) {
                    want.repo = repo;
                    want.number = number;
                }
                const got = {};
                for (const k in sentReq) {
                    if (k !== "req" && k !== "imgW" && k !== "imgH")
                        got[k] = sentReq[k];
                }
                // Key order differs between the file and the request.
                const sorted = o => JSON.stringify(Object.keys(o).sort().map(k => [k, o[k]]));
                compare(sorted(got), sorted(want), name);
            }
            signedIn();
            const tiles = { inbox: "tile-inbox", review: "tile-review", mine: "tile-mine", assigned: "tile-assigned", repos: "tile-repos" };
            for (const name in tiles) {
                app.goHome();
                tap(tiles[name]);
                check(name, lastOp("list"));
            }
            app.openItem(F.pullRows[0]);
            check("thread", lastOp("thread"), "acme/api", 412);
            backend({ ev: "doc", req: lastOp("thread").req, seq: 0, last: true, head: F.prHead, blocks: F.prBlocks });
            tap("filesButton");
            check("files", lastOp("files"), "acme/api", 412);
            app.openDoc({ op: "repo", repo: "acme/api", number: 0, thread: "" });
            check("repo", lastOp("repo"), "acme/api", 0);
            // Every other entry is reached the way a user reaches it.
            const done = ["inbox", "review", "mine", "assigned", "repos", "thread", "files", "repo"];
            for (const name in keys) {
                if (done.indexOf(name) < 0)
                    check(name, reach(keys[name], name));
            }
        }

        // Tiles first, then Explorer's rows, the rail and the sheets; child
        // lists and releases through a row naming them.
        function reach(want, name) {
            const tiles = { hub: "tile-hub", foryou: "tile-foryou", saved: "tile-saved", history: "tile-history" };
            app.goHome();
            if (want.op === "list" && want.list === "explore" && tiles[want.filter] !== undefined && want.query === "") {
                tap(tiles[want.filter]);
                return lastOp("list");
            }
            const section = ref => {
                app.goHome();
                tap("tile-hub");
                answerList(F.hubRows);
                const i = F.hubRows.findIndex(r => (r.ref || "") === ref);
                verify(i >= 0, "no section " + ref);
                tap("row-" + i);
            };
            const throughRow = (ref, row) => {
                section(ref);
                answerList([row]);
                tap("row-0");
            };
            if (want.op === "release") {
                throughRow("releases", { key: "x", type: "release", repo: want.repo, ref: want.query, title: want.query, meta: "" });
                return lastOp("release");
            }
            verify(want.op === "list" && want.list === "explore", name + ": no path through the interface");
            const m = /^(developers)?-?(day|month)?$/.exec(want.filter);
            if (m) {
                section(m[1] || "");
                while (lastOp("list").filter !== want.filter)
                    tap("periodButton");
                if (want.query !== "") {
                    tap("languageButton");
                    tap("option-" + want.query);
                }
                return lastOp("list");
            }
            switch (want.filter) {
            case "search":
                section("search");
                app.sendCompose("search", want.query);
                return lastOp("list");
            case "user":
            case "user-repos":
            case "user-following":
                throughRow("developers", { key: "u:" + want.query, type: "user", repo: "", login: want.query, title: want.query, meta: "" });
                if (want.filter !== "user") {
                    tap("filterButton");
                    tap("option-" + want.filter);
                }
                return lastOp("list");
            case "topic":
                throughRow("topics", { key: "t", type: "topic", repo: "", ref: want.query, title: want.query, meta: "" });
                return lastOp("list");
            case "collection":
                throughRow("collections", { key: "c", type: "collection", repo: "", ref: want.query, title: want.query, meta: "" });
                return lastOp("list");
            case "starlist":
                throughRow("lists", { key: "l", type: "starlist", repo: "", ref: want.query, title: want.query, meta: "" });
                return lastOp("list");
            case "repo-releases":
                throughRow("", { key: want.query, type: "repo", repo: want.query, title: want.query, meta: "" });
                backend({ ev: "doc", req: lastOp("repo").req, seq: 0, last: true, head: Object.assign({}, F.repoHead, { repo: want.query }), blocks: [] });
                tap("repoReleases");
                return lastOp("list");
            }
            if (want.query === "" && F.hubRows.some(r => r.ref === want.filter)) {
                section(want.filter);
                return lastOp("list");
            }
            verify(false, name + ": no path through the interface");
            return null;
        }

        function test_draft_selection_follows_the_draft_not_its_place() {
            signedIn();
            backend({ ev: "drafts", req: 0, items: F.drafts });
            tap("draftsButton");
            tap("draft-1");
            compare(app.selectedDraft.id, "d2");
            // Saved again, d2 moves to the top.
            backend({ ev: "drafts", req: 0, items: [F.drafts[1], F.drafts[0]] });
            compare(app.selectedDraft.id, "d2");
            compare(app.draftSelected, 0);
        }

        function test_draft_text_never_leaks_into_another_composer() {
            openPR();
            tap("reviewButton");
            tap("key-z");
            tap("composeCancel");
            backend({ ev: "drafts", req: 0, items: F.drafts });
            app.openDraftEditor(F.drafts[1]);
            compare(app.composerView.draft, F.drafts[1].body);
            tap("composeCancel");
            compare(app.composeMode, "write");
            compare(app.composerView.draft, "z");
        }

        function test_offline_rows_without_a_copy_are_dimmed() {
            signedIn();
            tap("tile-inbox");
            backend({ ev: "list", req: lastOp("list").req, list: "inbox", page: 1, more: false, total: 0, items: F.inboxRows,
                offline: true, syncedAt: F.syncedAt, avail: { n7: true, n8: false, n9: true, n10: false } });
            verify(!find("row-0").missing);
            verify(find("row-1").missing);
            // Online, nothing is dimmed whatever the marks say.
            tap("refreshButton");
            backend({ ev: "list", req: lastOp("list").req, list: "inbox", page: 1, more: false, total: 0, items: F.inboxRows,
                offline: false, syncedAt: F.syncedAt, avail: { n7: true, n8: false } });
            verify(!find("row-1").missing);
        }

        function test_offline_open_does_not_mark_read() {
            signedIn();
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: F.inboxRows.slice(0, 2), offline: true, syncedAt: F.syncedAt, avail: { n7: true } });
            tap("latest-0");
            compare(lastOp("act"), null);
            compare(lastOp("thread").number, 412);
        }

        function test_auto_prep_once_per_window_and_only_online() {
            backend({ ev: "ready" });
            verify(lastOp("prepStatus") !== null, "no prep status asked");
            verify(lastOp("drafts") !== null, "no drafts asked");
            backend({ ev: "auth", state: "ok", login: "octo" });
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: [], offline: true, syncedAt: F.syncedAt });
            compare(lastOp("prep"), null);
            tap("refreshButton");
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: [], offline: false, syncedAt: F.syncedAt });
            const prep = lastOp("prep");
            compare(prep.auto, true);
            compare(prep.per, 15);
            const count = sent().filter(m => m.op === "prep").length;
            tap("refreshButton");
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: [], offline: false, syncedAt: F.syncedAt });
            compare(sent().filter(m => m.op === "prep").length, count);
        }

        function test_prep_button_runs_and_cancel_asks_first() {
            signedIn();
            backend(F.packReady);
            verify(find("packLine").text.indexOf("131 vues") >= 0, find("packLine").text);
            compare(find("prepButton").value, "Préparer");
            tap("prepButton");
            const prep = lastOp("prep");
            verify(prep.auto !== true);
            backend(F.packRunning);
            compare(find("prepButton").value, "Annuler");
            verify(find("packLine").text.indexOf("34 / 120") >= 0, find("packLine").text);
            tap("prepButton");
            compare(app.sheetKind, "cancelPrep");
            compare(lastOp("cancelPrep"), null);
            tap("option-yes");
            verify(lastOp("cancelPrep") !== null);
        }

        function test_network_switch() {
            signedIn();
            tap("networkButton");
            compare(lastOp("network").offline, true);
            backend({ ev: "network", offline: true });
            compare(find("networkButton").value, "Coupé");
            verify(app.offline);
            verify(!find("prepButton").enabled);
        }

        function test_offline_review_becomes_a_draft_without_reload() {
            openPR();
            backend({ ev: "network", offline: true });
            app.view = "doc";
            tap("reviewButton");
            compare(find("titleText", app).text !== "", true);
            tap("key-o");
            tap("key-k");
            tap("sendApprove");
            // Offline, nothing goes out as an action: the review is saved.
            compare(sent().filter(m => m.op === "act" && m.action === "approve").length, 0);
            const save = lastOp("saveDraft");
            compare(save.draft.action, "approve");
            compare(save.draft.kind, "pr");
            compare(save.draft.commit, "0123456789abcdef");
            compare(save.draft.canReview, true);
            const threads = sent().filter(m => m.op === "thread").length;
            backend({ ev: "done", req: save.req, action: "draft", message: "Brouillon enregistré." });
            verify(!app.composeOpen);
            compare(sent().filter(m => m.op === "thread").length, threads);
        }

        function test_keep_as_draft_button() {
            openPR();
            tap("reviewButton");
            tap("key-a");
            tap("keepDraft");
            const save = lastOp("saveDraft");
            compare(save.draft.repo, "acme/api");
            compare(save.draft.number, 412);
            compare(save.draft.action, "comment");
            compare(save.draft.title, F.prHead.title);
            compare(save.draft.body, "a");
        }

        function test_drafts_send_only_after_confirmation() {
            signedIn();
            backend({ ev: "drafts", req: 0, items: F.drafts });
            compare(find("draftsButton").value, "2");
            tap("draftsButton");
            compare(app.view, "drafts");
            tap("draft-1");
            compare(app.draftSelected, 1);
            tap("draftSend");
            compare(app.sheetKind, "sendDraft");
            compare(find("sheetTitle").text, "Envoyer sur acme/web #88 ?");
            compare(lastOp("sendDraft"), null);
            compare(find("option-yes").text, "Renvoyer");
            tap("option-yes");
            const sendOp = lastOp("sendDraft");
            compare(sendOp.id, "d2");
            verify(sendOp.repo === undefined, "the target must come from the stored draft");
            backend({ ev: "error", req: sendOp.req, op: "sendDraft", code: "network", message: "No network." });
            compare(app.sheetKind, "");
            compare(app.notice, "No network.");
            tap("draftSend");
            tap("option-yes");
            backend({ ev: "drafts", req: lastOp("sendDraft").req, items: F.drafts.slice(0, 1) });
            backend({ ev: "done", req: lastOp("sendDraft").req, action: "sendDraft", message: "Comment posted." });
            compare(app.sheetKind, "");
            compare(app.draftSelected, 0);
        }

        function test_review_draft_confirmation_names_the_commit() {
            signedIn();
            backend({ ev: "drafts", req: 0, items: F.drafts });
            tap("draftsButton");
            tap("draftSend");
            verify(app.sheetDetail.indexOf("0123456") >= 0, app.sheetDetail);
            verify(app.sheetDetail.indexOf("Approbation") >= 0, app.sheetDetail);
        }

        function test_edit_draft_changes_text_and_verdict_only() {
            signedIn();
            backend({ ev: "drafts", req: 0, items: F.drafts });
            tap("draftsButton");
            tap("draftEdit");
            const ask = lastOp("draft");
            compare(ask.id, "d1");
            backend({ ev: "draft", req: ask.req, draft: F.drafts[0] });
            verify(app.composeOpen);
            compare(app.composeMode, "draft");
            verify(find("draftType").enabled);
            compare(find("draftType").value, "Approuver");
            tap("draftType");
            compare(find("draftType").value, "Changements");
            tap("draftSave");
            const save = lastOp("saveDraft");
            compare(save.draft.id, "d1");
            compare(save.draft.action, "request");
            verify(save.draft.repo === undefined);
            backend({ ev: "done", req: save.req, action: "draft", message: "Brouillon enregistré." });
            verify(!app.composeOpen);
            compare(app.view, "drafts");
        }

        function test_delete_draft_from_the_editor_asks_above_it() {
            signedIn();
            backend({ ev: "drafts", req: 0, items: F.drafts });
            tap("draftsButton");
            tap("draftEdit");
            backend({ ev: "draft", req: lastOp("draft").req, draft: F.drafts[0] });
            tap("draftDelete");
            compare(app.sheetKind, "deleteDraft");
            tap("option-yes");
            const del = lastOp("deleteDraft");
            compare(del.id, "d1");
            backend({ ev: "done", req: del.req, action: "deleteDraft", message: "Brouillon supprimé." });
            verify(!app.composeOpen);
            compare(app.sheetKind, "");
        }

        function test_linked_issue_opens() {
            openPR();
            compare(find("linkedButton").value, "#401");
            tap("linkedButton");
            const doc = lastOp("thread");
            compare(doc.number, 401);
        }

        // Must give the same keys as savedKey in backend/saved.go.
        function test_bookmark_keys_match_the_backend() {
            compare(app.savedKey({ type: "pr", repo: "o/r", number: 12 }), "o/r#12");
            compare(app.savedKey({ type: "release", repo: "o/r", ref: "v1.0" }), "o/r@v1.0");
            compare(app.savedKey({ type: "release", repo: "o/r" }), "o/r");
            compare(app.savedKey({ type: "repo", repo: "o/r" }), "o/r");
            compare(app.savedKey({ type: "user", login: "ann" }), "u:ann");
            compare(app.savedKey({ type: "topic", ref: "go" }), "t:go");
            compare(app.savedKey({ type: "section", ref: "foryou" }), "s:foryou");
        }

        // The rule the user set for every tablet app: controls in one
        // column on the right edge, close together, Close at the bottom.
        function test_controls_share_one_column_on_the_right() {
            openPR();
            settle();
            const names = ["bookmarkButton", "reviewButton", "mergeButton", "closeThread", "filesButton", "linkedButton", "repoButton", "doneButton", "foldButton", "latestButton", "previousPage", "nextPage", "backButton", "closeButton"];
            let lastY = -1;
            let x = -1;
            for (const name of names) {
                const item = find(name);
                verify(item.visible, name + " hidden");
                const p = item.mapToItem(app, 0, 0);
                if (x < 0)
                    x = p.x;
                compare(p.x, x, name + " leaves the column");
                verify(p.x > app.width * 0.85, name + " too far left");
                if (lastY >= 0)
                    verify(p.y - lastY < 150, name + " too far from the previous button");
                lastY = p.y;
            }
            verify(lastY + find("closeButton").height <= app.height, "Close is off screen");
        }
    }
}
