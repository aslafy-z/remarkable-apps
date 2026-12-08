import QtQuick 2.15
import QtTest 1.2

// Drives the frontend at the rM2 screen size against the AppLoad mock in
// tests/mock, with the test playing the backend. Set WIKI_SHOTS to a
// directory to save a screenshot of every view.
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
        name: "Wiki"
        when: windowShown

        property var app: null
        readonly property string settings: Qt.resolvedUrl("../build/test-frontend.ini").toString().replace("file://", "")

        function init() {
            loader.setSource("../ui/main.qml", { settingsFile: settings });
            tryCompare(loader, "status", Loader.Ready);
            app = loader.item;
            app.stack = [];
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

        // The views all exist at once; look inside the one on screen.
        function child(name) {
            const views = { library: "libraryView", search: "searchView", reader: "readerView", toc: "tocView", history: "visitsView", bookmarks: "visitsView", browse: "browseView", summary: "summaryView" };
            return findChild(findChild(app, views[app.view]), name);
        }

        function lastOp(op) {
            for (let i = sent().length - 1; i >= 0; i--) {
                if (sent()[i].op === op)
                    return sent()[i];
            }
            return null;
        }

        function shot(name) {
            const dir = Qt.application.arguments.indexOf("-shots") >= 0 ? "" : "";
            const target = app.Window.window;
            waitForRendering(app);
            const image = grabImage(app);
            const out = shotDir();
            if (out !== "")
                image.save(out + "/" + name + ".png");
        }

        function shotDir() {
            return Qt.resolvedUrl("../build/shots").toString().replace("file://", "");
        }

        function book(id, title, articles) {
            return { id: id, title: title, short: title, desc: "Description de " + title, lang: "fra", date: "2026-10-07", articles: articles, bytes: 1.4e9, indexed: true };
        }

        function showLibrary() {
            backend({ ev: "ready" });
            backend({
                ev: "library",
                req: lastSent().req,
                battery: 78,
                books: [
                    book("wikipedia_fr_top", "Wikipédia", 52341),
                    book("wikivoyage_fr", "Wikivoyage", 4210),
                    { id: "broken", title: "broken", short: "broken", desc: "", lang: "", date: "", articles: 0, bytes: 100, indexed: false, error: "illisible : not a ZIM file" }
                ]
            });
            tryVerify(() => child("bookRow-wikivoyage_fr") !== null && child("bookRow-wikivoyage_fr").y > 0);
        }

        function block(k, t, extra) {
            const b = { k: k, t: t };
            for (const key in extra)
                b[key] = extra[key];
            return b;
        }

        function paragraphs(n, prefix) {
            const out = [];
            for (let i = 0; i < n; i++)
                out.push(block("p", prefix + " " + i + " : un paragraphe assez long pour occuper plusieurs lignes de la colonne de texte, avec un <a href=\"C%2FLien_" + i + "\">lien interne</a> au milieu."));
            return out;
        }

        // Opens the first book and answers with an article of 60 blocks,
        // headings and an image, in two slices.
        function openArticle() {
            showLibrary();
            mouseClick(child("bookRow-wikipedia_fr_top"));
            sendParis(lastOp("article").req);
            tryVerify(() => !app.docBusy, 5000);
            return lastOp("article").req;
        }

        function sendParis(req, frag) {
            const first = [block("p", "<b>Paris</b> est la <a href=\"C%2FCapitale\">capitale</a> de la <a href=\"C%2FFrance\">France</a>.")];
            first.push(block("img", "Vue de Paris", { i: 1, w: 500, h: 320 }));
            first.push(block("cap", "Vue de Paris depuis la tour Montparnasse"));
            first.push(block("h", "Histoire", { l: 2, a: "Histoire" }));
            backend({ ev: "doc", req: req, seq: 0, last: false, zim: "wikipedia_fr_top", path: "C/Paris", title: "Paris", source: "Wikipédia", frag: frag || "", blocks: first.concat(paragraphs(20, "Histoire")) });
            const second = [block("h", "Géographie", { l: 2, a: "Géographie" }), block("tr", "<b>Pays</b> : France"), block("tr", "<b>Population</b> : 2 100 000"), block("li", "• Un"), block("li", "• Deux"), block("pre", "kubectl get pods")];
            backend({ ev: "doc", req: req, seq: 1, last: true, blocks: second.concat(paragraphs(30, "Géographie")) });
        }

        function swipe(item, x, y, dx, dy) {
            mousePress(item, x, y);
            mouseMove(item, x + dx / 2, y + dy / 2);
            mouseMove(item, x + dx, y + dy);
            mouseRelease(item, x + dx, y + dy);
        }

        function test_libraryRequestedWhenBackendIsReady() {
            backend({ ev: "ready" });
            compare(lastSent().op, "library");
        }

        function test_libraryShowsBooksAndStatus() {
            showLibrary();
            verify(child("bookRow-broken") !== null);
            compare(child("railStatus").text.indexOf("78") >= 0, true);
            shot("01-library");
        }

        function test_railButtonsShareOneColumnAtTheRightEdge() {
            showLibrary();
            const names = ["searchButton", "randomButton", "historyButton", "bookmarksButton", "previousPage", "nextPage", "backButton", "closeButton"];
            let previous = null;
            for (const name of names) {
                const b = child(name);
                verify(b !== null, name);
                const p = b.mapToItem(app, 0, 0);
                verify(p.x > 0.85 * app.width, name + " is not at the right edge");
                if (previous !== null) {
                    verify(Math.abs(p.x - previous.x) < 1, name + " is not in the column");
                    verify(p.y - previous.y < 150, name + " is too far from the one above");
                }
                previous = p;
            }
        }

        function test_searchSendsTheQueryAndOpensAResult() {
            showLibrary();
            mouseClick(child("searchButton"));
            compare(app.view, "search");
            for (const key of ["key-e", "key-t", "key-a", "key-t"])
                mouseClick(child(key));
            tryVerify(() => lastOp("search") !== null && lastOp("search").q === "etat");
            const req = lastOp("search").req;
            backend({ ev: "results", req: req, q: "etat", items: [
                { zim: "wikipedia_fr_top", source: "Wikipédia", title: "État", path: "C/État" },
                { zim: "wikipedia_fr_top", source: "Wikipédia", title: "États-Unis", path: "C/États-Unis" },
                { zim: "wikivoyage_fr", source: "Wikivoyage", title: "État de Washington", path: "C/Washington", to: "Washington (État)" }
            ] });
            tryVerify(() => child("result-2") !== null);
            shot("02-search");
            mouseClick(child("scopeButton"));
            tryVerify(() => lastOp("search").zim === "wikipedia_fr_top");
            backend({ ev: "results", req: lastOp("search").req, q: "etat", items: [{ zim: "wikipedia_fr_top", source: "Wikipédia", title: "État", path: "C/État" }] });
            tryVerify(() => child("result-0") !== null && child("result-0").y >= 0);
            mouseClick(child("result-0"));
            compare(app.view, "reader");
            compare(lastOp("article").path, "C/État");
            compare(lastOp("article").zim, "wikipedia_fr_top");
        }

        function test_readerPagesLinksAndBack() {
            const req = openArticle();
            shot("03-reader");
            const reader = child("readerColumn");
            verify(app.view === "reader");
            const pages = child("nextPage");
            verify(child("headerSubtitle").text.indexOf("p. 1 / ") >= 0);
            mouseClick(pages);
            tryVerify(() => child("headerSubtitle").text.indexOf("p. 2 / ") >= 0);
            mouseClick(child("previousPage"));

            // Tap on the word "capitale" of the first paragraph.
            const first = child("block-0");
            const area = child("pageTapArea");
            const text = first.children[0];
            const word = text.text.indexOf("capitale");
            verify(word > 0);
            let hit = null;
            for (let x = 0; x < text.width && hit === null; x += 8) {
                if (first.linkAt(x, app.s * 23) === "C%2FCapitale")
                    hit = x;
            }
            verify(hit !== null, "no link found on the first line");
            const p = first.mapToItem(area, hit, app.s * 23);
            mouseClick(area, p.x, p.y);
            compare(lastOp("article").link, "C%2FCapitale");
            compare(app.stack.length, 2);
            const req2 = lastOp("article").req;
            backend({ ev: "doc", req: req2, seq: 0, last: true, zim: "wikipedia_fr_top", path: "C/Capitale", title: "Capitale", source: "Wikipédia", blocks: paragraphs(3, "Capitale") });
            tryCompare(app, "docTitle", "Capitale");
            shot("04-link-followed");

            mouseClick(child("backButton"));
            compare(app.stack.length, 1);
            compare(lastOp("article").path, "C/Paris");
            compare(app.view, "reader");
        }

        function test_backOnFirstArticleReturnsToLibrary() {
            openArticle();
            mouseClick(child("backButton"));
            compare(app.view, "library");
            verify(child("resumeRow") !== null);
        }

        function test_anchorLinkTurnsThePage() {
            openArticle();
            app.followLink("#G%C3%A9ographie");
            verify(app.view === "reader");
            const reader = child("headerSubtitle");
            verify(reader.text.indexOf("p. 1 /") < 0, reader.text);
        }

        function test_tableOfContentsJumps() {
            openArticle();
            mouseClick(child("tocButton"));
            compare(app.view, "toc");
            tryVerify(() => child("heading-1") !== null);
            shot("05-toc");
            mouseClick(child("heading-1"));
            compare(app.view, "reader");
            verify(child("headerSubtitle").text.indexOf("p. 1 /") < 0);
        }

        function test_imagesAreRequestedAndShown() {
            const req = openArticle();
            tryVerify(() => lastOp("images") !== null);
            compare(lastOp("images").req, req);
            verify(lastOp("images").ids.indexOf(1) >= 0);
            backend({ ev: "image", req: req, id: 1, failed: true });
            tryVerify(() => {
                for (let i = 0; i < 4; i++) {
                    const b = child("block-" + i);
                    if (b && b.src === "-")
                        return true;
                }
                return false;
            });
        }

        function test_bookmarkToggles() {
            openArticle();
            mouseClick(child("bookmarkButton"));
            const msg = lastOp("bookmark");
            compare(msg.on, true);
            compare(msg.path, "C/Paris");
            backend({ ev: "bookmark", zim: "wikipedia_fr_top", path: "C/Paris", on: true });
            compare(child("bookmarkButton").selected, true);
        }

        function test_historyListsVisits() {
            showLibrary();
            mouseClick(child("historyButton"));
            compare(app.view, "history");
            const now = Math.floor(Date.now() / 1000);
            backend({ ev: "list", req: lastOp("history").req, kind: "history", items: [
                { zim: "wikipedia_fr_top", path: "C/Paris", title: "Paris", source: "Wikipédia", time: now - 60 },
                { zim: "wikivoyage_fr", path: "C/Lyon", title: "Lyon", source: "Wikivoyage", time: now - 90000 }
            ] });
            tryVerify(() => child("visit-1") !== null);
            shot("06-history");
            mouseClick(child("visit-1"));
            compare(app.view, "reader");
            compare(lastOp("article").path, "C/Lyon");
        }

        function test_indexJumpsToALetter() {
            openArticle();
            mouseClick(child("indexButton"));
            compare(app.view, "browse");
            compare(lastOp("browse").zim, "wikipedia_fr_top");
            const items = [];
            for (let i = 0; i < 25; i++)
                items.push({ title: "Mot " + i, path: "C/Mot_" + i });
            backend({ ev: "browse", req: lastOp("browse").req, zim: "wikipedia_fr_top", pos: 0, next: 25, total: 52341, items: items });
            tryVerify(() => child("entry-3") !== null);
            shot("07-index");
            mouseClick(child("letter-M"));
            compare(lastOp("browse").letter, "M");
            mouseClick(child("entry-3"));
            compare(app.view, "reader");
            compare(app.stack.length, 2);
        }

        function test_swipesTurnPagesAndGoBack() {
            openArticle();
            const area = child("pageTapArea");
            swipe(app, 700, 900, -400, 0);
            tryVerify(() => child("headerSubtitle").text.indexOf("p. 2 / ") >= 0);
            swipe(app, 300, 900, 400, 0);
            tryVerify(() => child("headerSubtitle").text.indexOf("p. 1 / ") >= 0);
            const before = sent().length;
            swipe(app, 300, 900, 400, 0);
            compare(app.view, "library");
        }

        function test_swipeUpFromTheBottomCloses() {
            showLibrary();
            closeSpy.target = app;
            swipe(app, 600, app.height - 30, 0, -500);
            compare(closeSpy.count, 1);
        }

        function test_positionIsSavedAndResumed() {
            openArticle();
            mouseClick(child("nextPage"));
            mouseClick(child("nextPage"));
            const page = child("headerSubtitle").text;
            tryVerify(() => app.stack[0].block > 0);
            const saved = app.stack[0].block;
            mouseClick(child("homeButton"));
            compare(app.view, "library");
            // Rows are positioned on the next polish.
            tryVerify(() => child("resumeRow") !== null && child("bookRow-wikipedia_fr_top").y > 0);
            mouseClick(child("resumeRow"));
            compare(app.view, "reader");
            compare(lastOp("article").path, "C/Paris");
            compare(app.restoreBlock, saved);
            sendParis(lastOp("article").req);
            tryVerify(() => !app.docBusy, 5000);
            compare(child("headerSubtitle").text, page);
            compare(app.stack[0].block, saved);
        }

        function test_fragmentOfAnotherArticleIsShown() {
            openArticle();
            app.followLink("C%2FParis#G%C3%A9ographie");
            const req = lastOp("article").req;
            compare(lastOp("article").link, "C%2FParis#G%C3%A9ographie");
            sendParis(req, "Géographie");
            tryVerify(() => !app.docBusy, 5000);
            verify(child("headerSubtitle").text.indexOf("p. 1 /") < 0, child("headerSubtitle").text);
        }

        function test_retryAfterADeadLinkRetriesTheLink() {
            openArticle();
            app.followLink("C%2FAbsent");
            backend({ ev: "error", req: lastOp("article").req, op: "article", message: "Article introuvable dans ce fichier." });
            compare(child("readerStatus").text, "Article introuvable dans ce fichier.");
            app.retryArticle();
            compare(lastOp("article").link, "C%2FAbsent");
            mouseClick(child("backButton"));
            compare(app.stack.length, 1);
            compare(lastOp("article").path, "C/Paris");
        }

        function test_summaryShowsTextOrReason() {
            openArticle();
            mouseClick(child("summaryButton"));
            compare(app.view, "summary");
            const ask = lastOp("summary");
            compare(ask.path, "C/Paris");
            compare(ask.zim, "wikipedia_fr_top");
            verify(child("summaryNote").text.indexOf("en cours") >= 0);
            backend({ ev: "summary", req: ask.req, zim: "wikipedia_fr_top", path: "C/Paris", title: "Paris", text: "Paris est la capitale de la France.\nPoints clés :\n• 2 millions d'habitants", at: Math.floor(Date.now() / 1000), cached: true, left: 58720 });
            compare(child("summaryText").text.indexOf("Paris est la capitale"), 0);
            verify(child("summaryNote").text.indexOf("enregistré") >= 0);
            shot("08-summary");
            mouseClick(child("backButton"));
            compare(app.view, "reader");

            mouseClick(child("summaryButton"));
            backend({ ev: "summary", req: lastOp("summary").req, zim: "wikipedia_fr_top", path: "C/Paris", error: "Hors ligne : le résumé demande une connexion. Ceux déjà faits restent lisibles.", left: 60000 });
            verify(!child("summaryText").visible);
            verify(child("summaryNote").text.indexOf("Hors ligne") === 0);
            // A swipe right leaves it, as any first page.
            swipe(app, 300, 900, 400, 0);
            compare(app.view, "reader");
        }
    }
}
