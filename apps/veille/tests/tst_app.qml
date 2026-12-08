import QtQuick 2.15
import QtTest 1.2

// Drives the frontend at the rM2 screen size against the AppLoad mock in
// tests/mock, with the test playing the backend. Screenshots of the main
// views go to build/shots/ for a look by eye.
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
        name: "Veille"
        when: windowShown

        property var app: null

        function init() {
            loader.source = "../ui/main.qml";
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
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

        function lastSent() {
            return sent()[sent().length - 1];
        }

        function lastOp(op) {
            const list = sent().filter(m => m.op === op);
            return list.length > 0 ? list[list.length - 1] : null;
        }

        function shot(name) {
            waitForRendering(app);
            grabImage(app).save("build/shots/" + name + ".png");
        }

        function row(id, sec, extra) {
            return Object.assign({
                id: id,
                t: "Story " + id + " with a fairly long title that should be elided at the end of the line",
                u: "https://example.test/" + id,
                src: "example.test",
                sec: sec,
                why: "Pourquoi ça compte pour " + id,
                hn: 412,
                lob: 58,
                n: 3,
                hnId: "9" + id,
                hnCom: 187,
                lobId: "l" + id,
                lobCom: 23,
                pub: Date.now() / 1000 - 3600,
                topics: ["kubernetes", "sidecars"],
                stored: "ok"
            }, extra || {});
        }

        function edition() {
            const rows = [];
            const secs = ["infra", "linux", "secu", "dev", "ia", "hard", "sci", "oss"];
            for (let i = 0; i < 25; i++)
                rows.push(row("s" + i, secs[Math.floor(i / 3.2)], i === 2 ? { read: true } : i === 4 ? { saved: true, why: "", ex: "Extrait du flux, sans résumé" } : {}));
            return rows;
        }

        // Brings the app to La Une.
        function showUne() {
            backend({ ev: "ready" });
            const req = lastOp("edition").req;
            backend({ ev: "status", syncing: false, lastSync: Date.now() / 1000 - 600, sources: 260, sourcesOk: 255,
                failed: [{ name: "Broken", feed: "x", error: "HTTP 404", since: Date.now() / 1000 - 86400 }],
                uneStored: 25, uneTotal: 25, llm: true, llmIn: 12000, llmInMax: 250000, llmOut: 3000, llmOutMax: 40000, llmNotes: 25 });
            backend({ ev: "edition", req: req, date: Qt.formatDate(new Date(), "yyyy-MM-dd"), syncedAt: Date.now() / 1000,
                offline: false, llm: true, stories: edition(), counts: { infra: 14, secu: 17 } });
            tryVerify(() => findChild(app, "row-s1") && findChild(app, "row-s1").mapToItem(app, 0, 0).y > 200);
        }

        function test_startAndRail() {
            backend({ ev: "ready" });
            verify(lastOp("edition") !== null, "edition asked on ready");
            showUne();
            shot("une-1");
            // Every rail button of La Une sits in one column at the right edge.
            const names = ["statusButton", "sourcesButton", "refreshButton", "sectionButton", "savedButton", "previousPage", "nextPage", "backButton", "closeButton"];
            const list = findChild(app, "uneList");
            let x = -1;
            for (const n of names) {
                const b = findChild(list, n);
                verify(b !== null, n);
                const p = b.mapToItem(app, 0, 0);
                if (x < 0)
                    x = p.x;
                compare(p.x, x, n + " shares the column");
                verify(p.x > app.width * 0.85, n + " is at the right edge");
            }
            // 25 stories in sections take two pages.
            compare(list.pageCount, 2);
            mouseClick(findChild(list, "nextPage"));
            compare(list.page, 1);
            shot("une-2");
        }

        function test_openArticleAndDiscussions() {
            showUne();
            const r = findChild(app, "row-s1");
            mouseClick(r, 300, 40);
            const req = lastOp("article");
            compare(req.id, "s1");
            verify(req.imgw > 0 && req.imgh > 0);
            compare(app.view, "reader");
            backend({ ev: "doc", req: req.req, seq: 0, last: true, mode: "article", title: "Story s1", source: "example.test",
                blocks: [{ k: "meta", t: "example.test · 3 déc." }, { k: "h", t: "Heading" }, { k: "p", t: "Paragraph ".repeat(80) },
                    { k: "img", i: 1, w: 800, h: 500, t: "" }, { k: "p", t: "After the image." }] });
            backend({ ev: "image", req: req.req, id: 1, failed: true });
            tryCompare(app, "docBusy", false);
            shot("reader-article");
            mouseClick(findChild(findChild(app, "reader"), "hnButton"));
            const d = lastOp("discussion");
            compare(d.site, "hn");
            backend({ ev: "doc", req: d.req, seq: 0, last: true, mode: "hn", title: "Story s1", source: "Discussion HN",
                blocks: [{ k: "meta", t: "Discussion Hacker News · 412 points · 2 commentaires" }, { k: "c", d: 0, t: "alice · 3 h", n: 1 },
                    { k: "p", d: 0, t: "Top comment." }, { k: "c", d: 1, t: "bob · 2 h", n: 0 }, { k: "p", d: 1, t: "Reply." }] });
            tryCompare(app, "docBusy", false);
            shot("reader-hn");
            // Back returns to La Une.
            mouseClick(findChild(findChild(app, "reader"), "backButton"));
            compare(app.view, "une");
        }

        function test_rowMenuFeedback() {
            showUne();
            const r = findChild(app, "row-s3");
            mousePress(r, 300, 40);
            wait(700);
            mouseRelease(r, 300, 40);
            compare(app.panel, "row");
            shot("row-menu");
            mouseClick(findChild(app, "panel-more"));
            const f = lastOp("feedback");
            compare(f.id, "s3");
            compare(f.kind, "more");
            compare(app.panel, "");
            // The backend answers with the row marked.
            backend({ ev: "story", id: "s3", row: row("s3", "infra", { mark: "more" }) });
            tryVerify(() => findChild(app, "row-s3").entry.mark === "more");
            // A swipe on a row turns the page and opens nothing.
            const sentBefore = sent().length;
            mouseDrag(findChild(app, "row-s1"), 900, 40, -500, 0);
            compare(findChild(app, "uneList").page, 1);
            compare(sent().length, sentBefore);
        }

        function test_sectionSavedStatus() {
            showUne();
            mouseClick(findChild(findChild(app, "uneList"), "sectionButton"));
            compare(app.panel, "sections");
            shot("section-picker");
            mouseClick(findChild(app, "panel-secu"));
            const req = lastOp("section");
            compare(req.section, "secu");
            const rows = [];
            for (let i = 0; i < 30; i++)
                rows.push(row("x" + i, "secu", { pub: Date.now() / 1000 - i * 7200, read: i % 4 === 0 }));
            backend({ ev: "list", req: req.req, section: "secu", stories: rows });
            tryVerify(() => findChild(app, "row-x1") && findChild(app, "row-x1").mapToItem(app, 0, 0).y > 150);
            compare(findChild(app, "sectionList").pageCount, 2);
            shot("section");
            mouseClick(findChild(findChild(app, "sectionList"), "savedButton"));
            compare(app.view, "saved");
            backend({ ev: "list", req: -1, section: "saved", stories: [row("s4", "infra", { saved: true, savedAt: Date.now() / 1000, stored: "ok" }),
                row("s9", "dev", { saved: true, savedAt: Date.now() / 1000 - 90000, stored: "" })] });
            tryVerify(() => findChild(app, "row-s9") !== null);
            shot("saved");
            mouseClick(findChild(findChild(app, "savedList"), "backButton"));
            compare(app.view, "une");
            mouseClick(findChild(findChild(app, "uneList"), "statusButton"));
            compare(app.view, "status");
            shot("status");
        }

        function test_discover() {
            showUne();
            mouseClick(findChild(findChild(app, "uneList"), "sourcesButton"));
            compare(app.view, "discover");
            const req = lastOp("discover");
            const cands = [];
            for (let i = 0; i < 20; i++)
                cands.push({ site: "blog" + i + ".example", name: i % 2 ? "Blog " + i : "blog" + i + ".example", kind: "blog", section: ["infra", "secu", "dev", "ia"][i % 4],
                    posts: 20 - i, hnPosts: 18 - i, lobPosts: 2, medHN: 300 - i * 10, medLob: 12, months: 12 - (i % 6), score: 90 - i,
                    feed: i % 3 ? "https://blog" + i + ".example/feed" : "", top: [{ title: "Best post of blog " + i, url: "u", points: 900 - i, where: "HN", month: "2026-05" }] });
            backend({ ev: "discover", req: req.req, minedAt: Date.now() / 1000, posts: 40000, candidates: cands, added: [] });
            backend({ ev: "sources", req: 0, sources: [{ name: "LWN.net", feed: "https://lwn.net/headlines/rss", section: "linux", tier: 1, items: 30, origin: "base" },
                { name: "Broken", feed: "x", section: "dev", tier: 2, items: 0, error: "HTTP 404", origin: "base" }] });
            tryVerify(() => findChild(app, "cand-blog1.example") !== null);
            shot("discover");
            mouseClick(findChild(findChild(app, "cand-blog1.example"), "addButton"));
            const add = lastOp("addSource");
            compare(add.site, "blog1.example");
            compare(add.on, true);
            backend({ ev: "source", req: 0, site: "blog1.example", added: true, feed: "https://blog1.example/feed" });
            tryVerify(() => app.added["blog1.example"] === true);
            shot("discover-added");
            mouseClick(findChild(findChild(app, "discover"), "followedTab"));
            shot("discover-followed");
        }

        function test_offlineAndClose() {
            backend({ ev: "ready" });
            backend({ ev: "status", offline: true, lastSync: Date.now() / 1000 - 7200, uneStored: 20, uneTotal: 25 });
            backend({ ev: "edition", req: lastOp("edition").req, date: Qt.formatDate(new Date(), "yyyy-MM-dd"), offline: true, llm: false,
                syncedAt: Date.now() / 1000 - 7200, stories: edition().map((r, i) => i % 5 === 0 ? Object.assign(r, { stored: "", why: "", ex: "Extrait" }) : r) });
            tryVerify(() => findChild(app, "row-s0") !== null);
            shot("une-offline");
            // A row not stored does not open offline.
            mouseClick(findChild(app, "row-s0"), 300, 40);
            compare(app.view, "une");
            compare(app.message, "Article non stocké.");
            closeSpy.target = app;
            mouseClick(findChild(findChild(app, "uneList"), "closeButton"));
            compare(closeSpy.count, 1);
        }
    }
}
