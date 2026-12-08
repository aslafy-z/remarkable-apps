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

        function list(items, extra) {
            const req = lastOp("list");
            backend(Object.assign({ ev: "list", req: req.req, list: "explore", page: 1, more: true, total: 0, items: items, syncedAt: F.syncedAt }, extra));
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
            backend({ ev: "auth", state: "none" });
            backend({ ev: "auth", state: "pending", code: "ABCD-1234", uri: "https://github.com/login/device", expiresIn: 900 });
            shot("1-login");

            backend({ ev: "auth", state: "ok", login: "octo" });
            backend({ ev: "bookmarks", keys: ["acme/api#412", "u:octocat", "t:go", "ann/tiny-db", "acme/llm-router"] });
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: F.inboxRows.slice(0, 3), time: "10:00",
                recent: F.historyRows });
            shot("2-home");

            app.openExplore("activity", "", "");
            backend({ ev: "list", req: lastOp("list").req, list: "explore", page: 1, more: true, total: 0, items: [
                { key: "e1", type: "pr", repo: "acme/api", number: 412, title: "Add rate limiting to the public endpoints", meta: "cy reviewed · now" },
                { key: "e2", type: "repo", repo: "acme/lib", number: 0, title: "acme/lib", meta: "ann starred · 2h ago" },
                { key: "e3", type: "release", repo: "acme/cli", number: 0, title: "v2.4.0", meta: "bob released · 1d ago" }
            ] });
            shot("9-activity");
            app.back();

            app.openTile(F.tiles[0]);
            backend({ ev: "list", req: lastOp("list").req, list: "inbox", page: 1, more: true, total: 0, items: F.inboxRows.concat(F.pullRows) });
            shot("3-inbox");

            app.openItem(F.pullRows[0]);
            backend({ ev: "doc", req: lastOp("thread").req, seq: 0, last: true, head: F.prHead, blocks: F.prBlocks });
            shot("4-pr");

            app.reader.toggle(6);
            shot("5-pr-folded");

            app.mergeMenu();
            shot("6-merge");
            app.closeSheet();

            app.composeOpen = true;
            app.endpoint.sent.length = 0;
            shot("7-review");
            app.composeOpen = false;

            app.openDoc({ op: "files", repo: "acme/api", number: 412, thread: "" });
            backend({ ev: "doc", req: lastOp("files").req, seq: 0, last: true, head: F.filesHead, blocks: F.filesBlocks });
            shot("8-files");

            // Offline: pack line, dimmed rows, drafts.
            app.goHome();
            backend(F.packReady);
            backend({ ev: "network", offline: true });
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: F.inboxRows.slice(0, 3), time: "10:00",
                recent: F.historyRows, offline: true, syncedAt: F.syncedAt,
                avail: { n7: true, n8: false, n9: true, "acme/api#412": true, "acme/web": false, "c:devops-tools": true, "acme/api#409": false } });
            backend({ ev: "drafts", req: 0, items: F.drafts });
            shot("10-home-offline");

            backend(F.packRunning);
            shot("11-home-preparing");
            backend(F.packReady);

            app.openTile(F.tiles[0]);
            backend({ ev: "list", req: lastOp("list").req, list: "inbox", page: 1, more: false, total: 0, items: F.inboxRows.concat(F.pullRows),
                offline: true, syncedAt: F.syncedAt, avail: { n7: true, n8: false, n9: true, n10: false, "acme/api#412": true, "acme/api#409": false, "acme/web#90": true } });
            shot("12-inbox-offline");

            app.openDrafts();
            backend({ ev: "drafts", req: lastOp("drafts").req, items: F.drafts });
            shot("13-drafts");

            app.sendDraftMenu(F.drafts[0]);
            shot("14-send-draft");
            app.closeSheet();

            app.openDraftEditor(F.drafts[1]);
            shot("15-draft-editor");
            app.composeOpen = false;

            app.openItem(F.pullRows[0]);
            backend({ ev: "doc", req: lastOp("thread").req, seq: 0, last: true, head: F.prHead, blocks: F.prBlocks, offline: true, syncedAt: F.syncedAt });
            app.composeMode = "write";
            app.composeOpen = true;
            shot("16-review-offline");
            app.composeOpen = false;

            // Discovery, online again.
            backend({ ev: "network", offline: false });
            app.goHome();
            backend({ ev: "home", req: lastOp("home").req, login: "octo", tiles: F.tiles, latest: F.inboxRows.slice(0, 3), time: "10:00",
                recent: F.historyRows, syncedAt: F.syncedAt });
            app.openTile({ list: "explore", filter: "hub" });
            list(F.hubRows, {});
            shot("17-explorer");

            app.filterMenu();
            shot("18-explorer-show");
            app.closeSheet();

            app.openItem(F.hubRows[0]);
            app.setListParams({ query: "go", period: "month" });
            list(F.trendingRows, {});
            shot("19-trending");

            app.languageMenu();
            shot("20-trending-language");
            app.closeSheet();

            app.openItem(F.developerRows[0]);
            list(F.userRows, { note: F.userNote });
            shot("21-user");

            app.openExplore("topic", "go", "Go");
            list(F.trendingRows, { note: F.topicRows[0].meta });
            shot("22-topic");

            app.goHome();
            app.openTile({ list: "explore", filter: "saved" });
            list(F.savedRows, {});
            shot("23-saved");

            app.goHome();
            app.openTile({ list: "explore", filter: "history" });
            list(F.historyRows, {});
            shot("24-history");

            app.openExplore("releases", "", "");
            list(F.releaseRows, {});
            shot("24-releases");

            app.openItem(F.releaseRows[0]);
            backend({ ev: "doc", req: lastOp("release").req, seq: 0, last: true, head: F.releaseHead, blocks: F.releaseBlocks, syncedAt: F.syncedAt });
            shot("25-release");

            app.openDoc({ op: "repo", repo: "acme/cli", number: 0, thread: "" });
            backend({ ev: "doc", req: lastOp("repo").req, seq: 0, last: true, head: F.repoHead, blocks: [{ k: "h", t: "acme/cli" }, { k: "p", t: "The command line client of the Acme platform." }], syncedAt: F.syncedAt });
            shot("26-repo");

            app.topicsMenu();
            shot("27-repo-topics");
            app.closeSheet();

            app.openExplore("", "", "");
            list(F.trendingRows, {});
            app.rowMenu(F.trendingRows[1]);
            shot("28-row-menu");
            app.closeSheet();
        }
    }
}
