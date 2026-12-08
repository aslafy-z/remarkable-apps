import QtQuick 2.15
import QtTest 1.2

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
        name: "HackerNews"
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

        function story(id, rank) {
            return {
                id: id,
                rank: rank,
                title: "Story " + id,
                host: "example.test",
                points: 42,
                comments: 7,
                by: "alice",
                age: "3h"
            };
        }

        // Brings the app to a loaded first page of two stories.
        function showStories() {
            backend({ ev: "ready" });
            backend({
                ev: "stories",
                req: lastSent().req,
                feed: "top",
                offset: 0,
                total: 500,
                items: [story(101, 1), story(102, 2)]
            });
            // Rows are positioned on the next polish; taps need them in place.
            tryVerify(() => findChild(app, "story-102").y > 0);
        }

        function paragraphs(count) {
            const blocks = [];
            for (let i = 0; i < count; i++)
                blocks.push({ k: "p", t: "Paragraph " + i + ". " + "Lorem ipsum dolor sit amet. ".repeat(12) });
            return blocks;
        }

        function test_requestsStoriesWhenBackendIsReady() {
            compare(sent().length, 0);
            backend({ ev: "ready" });
            compare(sent().length, 1);
            compare(lastSent().op, "stories");
            compare(lastSent().feed, "top");
            compare(lastSent().offset, 0);
            compare(lastSent().count, findChild(app, "storyList").perPage);
            verify(lastSent().imgw > 0 && lastSent().imgh > 0);
            compare(findChild(app, "listStatus").text, "Chargement…");
        }

        function test_asksAgainWhileBackendIsSilent() {
            tryVerify(() => sent().length >= 1, 4000);
            compare(lastSent().op, "stories");
            // The request above was sent to a backend that was not listening.
            backend({ ev: "ready" });
            compare(sent().length, 2);
            const count = sent().length;
            wait(2500);
            compare(sent().length, count);
        }

        function test_showsStories() {
            showStories();
            verify(findChild(app, "story-101"));
            verify(findChild(app, "story-102"));
            compare(findChild(app, "listStatus").text, "");
            verify(!findChild(app, "previousPage").enabled);
        }

        function test_turnsListPages() {
            showStories();
            mouseClick(findChild(findChild(app, "storyList"), "nextPage"));
            compare(lastSent().op, "stories");
            compare(lastSent().offset, findChild(app, "storyList").perPage);
            verify(!findChild(app, "story-101"));
        }

        function test_selectsFeedAndIgnoresStaleAnswers() {
            showStories();
            const stale = lastSent().req;
            mouseClick(findChild(app, "feedButton"));
            compare(app.view, "feeds");
            const pick = findChild(app, "pick-new");
            tryVerify(() => pick.y > 0);
            mouseClick(pick);
            compare(app.view, "list");
            compare(lastSent().feed, "new");
            compare(lastSent().offset, 0);
            backend({ ev: "stories", req: stale, feed: "top", offset: 0, total: 500, items: [story(101, 1)] });
            verify(!findChild(app, "story-101"));
            backend({ ev: "stories", req: lastSent().req, feed: "new", offset: 0, total: 9, items: [story(201, 1)] });
            verify(findChild(app, "story-201"));
        }

        function test_reportsListErrors() {
            backend({ ev: "ready" });
            backend({ ev: "error", req: lastSent().req, message: "No network." });
            compare(findChild(app, "listStatus").text, "No network.");
        }

        function test_readsArticleInPages() {
            showStories();
            mouseClick(findChild(findChild(app, "story-102"), "openArticle"));
            compare(app.view, "reader");
            compare(lastSent().op, "article");
            compare(lastSent().id, 102);
            compare(findChild(app, "readerStatus").text, "Chargement…");

            const reader = findChild(app, "reader");
            const column = findChild(app, "readerColumn");
            const req = lastSent().req;
            backend({ ev: "doc", req: req, seq: 0, last: false, title: "Real title", source: "example.test", blocks: paragraphs(30) });
            backend({ ev: "doc", req: req, seq: 1, last: true, blocks: paragraphs(30) });
            compare(findChild(app, "readerTitle").text, "Real title");
            compare(findChild(app, "readerStatus").text, "");

            // The text sits on the line grid and a page is a whole number of lines.
            tryVerify(() => reader.pageCount > 2);
            compare(column.height % reader.line, 0);
            compare(reader.pageHeight % reader.line, 0);

            mouseClick(findChild(reader, "nextPage"));
            compare(reader.page, 1);
            compare(column.y, -reader.pageHeight);
            const tapArea = findChild(reader, "pageTapArea");
            mouseClick(tapArea, tapArea.width - 10, 100);
            compare(reader.page, 2);
            mouseClick(tapArea, 10, 100);
            compare(reader.page, 1);
        }

        function test_switchesBetweenArticleAndComments() {
            showStories();
            mouseClick(findChild(findChild(app, "story-101"), "openComments"));
            compare(lastSent().op, "comments");
            compare(lastSent().id, 101);
            const modeButton = findChild(app, "modeButton");
            compare(modeButton.text, "Article");
            mouseClick(modeButton);
            compare(lastSent().op, "article");
            compare(modeButton.caption, "Commentaires");
            compare(modeButton.text, "7");
        }

        function test_backDropsTheRestOfADocument() {
            showStories();
            mouseClick(findChild(findChild(app, "story-101"), "openArticle"));
            const req = lastSent().req;
            backend({ ev: "doc", req: req, seq: 0, last: false, blocks: paragraphs(2) });
            mouseClick(findChild(app, "backButton"));
            compare(app.view, "list");
            verify(findChild(app, "story-101"));
            backend({ ev: "error", req: req, message: "late failure" });
            compare(findChild(app, "listStatus").text, "");
        }

        function test_reportsReaderErrors() {
            showStories();
            mouseClick(findChild(findChild(app, "story-101"), "openArticle"));
            backend({ ev: "error", req: lastSent().req, message: "The request timed out." });
            compare(findChild(app, "readerStatus").text, "The request timed out.");
        }

        // Opens the reader on story 101 and returns the request number.
        function openReader(area) {
            showStories();
            mouseClick(findChild(findChild(app, "story-101"), area));
            return lastSent().req;
        }

        function thread() {
            return [
                { k: "meta", t: "42 points" },
                { k: "c", d: 0, n: 2, t: "alice · 3h" },
                { k: "p", d: 0, t: "Top-level comment." },
                { k: "c", d: 1, n: 1, t: "bob · 2h" },
                { k: "p", d: 1, t: "A reply." },
                { k: "c", d: 2, n: 0, t: "carol · 1h" },
                { k: "p", d: 2, t: "A reply to the reply." },
                { k: "c", d: 0, n: 0, t: "dave · 1h" },
                { k: "p", d: 0, t: "Another top-level comment." }
            ];
        }

        function hidden(reader) {
            const flags = [];
            for (let i = 0; i < reader.model.count; i++)
                flags.push(reader.model.get(i).hide > 0 ? 1 : 0);
            return flags.join("");
        }

        function test_laysOutLongDocumentsInSteps() {
            const req = openReader("openComments");
            const reader = findChild(app, "reader");
            backend({ ev: "doc", req: req, seq: 0, last: true, title: "T", source: "Comments", blocks: paragraphs(100) });
            // The first batch is on screen at once, the rest follows.
            verify(reader.model.count > 0);
            verify(reader.model.count < 100);
            verify(reader.busy);
            compare(findChild(reader, "pageLabel").text, "1 / …");
            tryCompare(reader.model, "count", 100);
            tryCompare(reader, "busy", false);
            compare(findChild(reader, "pageLabel").text, "1 / " + reader.pageCount);
        }

        // Taps the header of the comment at the given model index. Blocks
        // are positioned on the next polish, so the layout settles first.
        function toggle(reader, index) {
            wait(50);
            mouseClick(findChild(findChild(reader, "block-" + index), "threadToggle"));
        }

        function test_collapsesAndExpandsThreads() {
            const req = openReader("openComments");
            const reader = findChild(app, "reader");
            const column = findChild(app, "readerColumn");
            backend({ ev: "doc", req: req, seq: 0, last: true, blocks: thread() });
            tryCompare(reader, "busy", false);
            compare(lastSent().imgw, reader.imageWidth);
            verify(lastSent().imgh > 0);
            tryVerify(() => findChild(reader, "block-8").y > 0);
            const expanded = column.height;

            // Collapsing alice hides her text and both replies, not dave.
            toggle(reader, 1);
            compare(hidden(reader), "001111100");
            tryVerify(() => column.height < expanded);
            compare(column.height % reader.line, 0);

            // Expanding gives everything back.
            toggle(reader, 1);
            compare(hidden(reader), "000000000");
            tryCompare(column, "height", expanded);

            // A reply collapsed inside a thread stays collapsed when the
            // thread is collapsed and expanded again.
            toggle(reader, 3);
            compare(hidden(reader), "000011100");
            toggle(reader, 1);
            compare(hidden(reader), "001111100");
            toggle(reader, 1);
            compare(hidden(reader), "000011100");
        }

        function test_tapOnCommentTextCollapsesIt() {
            const req = openReader("openComments");
            const reader = findChild(app, "reader");
            backend({ ev: "doc", req: req, seq: 0, last: true, blocks: thread() });
            tryCompare(reader, "busy", false);
            tryVerify(() => findChild(reader, "block-8").y > 0);

            // On the text of bob's reply: bob and carol go, alice stays.
            const text = findChild(reader, "block-4");
            mouseClick(text, text.width - 20, text.height / 2);
            compare(hidden(reader), "000011100");
            verify(reader.model.get(3).shut);
            compare(reader.page, 0);

            // The story line above the first comment is not part of one.
            wait(50);
            mouseClick(findChild(reader, "block-0"), 20, 10);
            compare(hidden(reader), "000011100");
        }

        function test_collapsingShowsThePageOfTheHeader() {
            const req = openReader("openComments");
            const reader = findChild(app, "reader");
            // One comment long enough to run over several pages, then one more.
            const blocks = [{ k: "c", d: 0, n: 0, t: "alice · 3h" }];
            for (const p of paragraphs(40))
                blocks.push({ k: "p", d: 0, t: p.t });
            blocks.push({ k: "c", d: 0, n: 0, t: "dave · 1h" });
            blocks.push({ k: "p", d: 0, t: "Short." });
            backend({ ev: "doc", req: req, seq: 0, last: true, blocks: blocks });
            tryCompare(reader, "busy", false);
            tryVerify(() => reader.pageCount > 2);

            // Collapsed from its second page, the reader is taken back to
            // the header, where the next comment now starts.
            reader.nextPage();
            wait(50);
            const tapArea = findChild(reader, "pageTapArea");
            mouseClick(tapArea, tapArea.width - 20, tapArea.height / 2);
            verify(reader.model.get(0).shut);
            compare(reader.page, 0);
            tryCompare(reader, "pageCount", 1);
        }

        function test_showsArticleImages() {
            const req = openReader("openArticle");
            const reader = findChild(app, "reader");
            const blocks = paragraphs(2);
            blocks.push({ k: "img", i: 1, w: 600, h: 310, t: "A photo" });
            blocks.push({ k: "img", i: 2, w: 600, h: 300, t: "" });
            backend({ ev: "doc", req: req, seq: 0, last: true, blocks: blocks.concat(paragraphs(2)) });
            tryCompare(reader, "busy", false);

            // The box is reserved before the image exists, on the line grid.
            const box = findChild(reader, "block-2");
            compare(box.height, Math.ceil(310 / reader.line) * reader.line + reader.line);
            const picture = findChild(box, "picture");
            compare(picture.width, 600);
            compare(picture.height, 310);
            compare(String(picture.source), "");

            const height = findChild(app, "readerColumn").height;
            backend({ ev: "image", req: req, id: 1, path: "/tmp/hn-test/1.jpg" });
            backend({ ev: "image", req: req, id: 2, failed: true });
            compare(String(picture.source), "file:///tmp/hn-test/1.jpg");
            compare(reader.model.get(3).src, "-");
            compare(String(findChild(findChild(reader, "block-3"), "picture").source), "");
            // Nothing moves when an image arrives.
            compare(findChild(app, "readerColumn").height, height);
        }

        function test_imageArrivingBeforeItsBlockIsKept() {
            const req = openReader("openArticle");
            const reader = findChild(app, "reader");
            const blocks = paragraphs(40);
            blocks.push({ k: "img", i: 1, w: 600, h: 300, t: "" });
            backend({ ev: "doc", req: req, seq: 0, last: true, blocks: blocks });
            verify(reader.model.count < 41);
            backend({ ev: "image", req: req, id: 1, path: "/tmp/hn-test/1.jpg" });
            tryCompare(reader, "busy", false);
            compare(reader.model.get(40).src, "/tmp/hn-test/1.jpg");
        }

        function test_imagesAreNotCutByAPageBreak() {
            const req = openReader("openArticle");
            const reader = findChild(app, "reader");
            const tall = reader.pageHeight - 2 * reader.line;
            backend({ ev: "doc", req: req, seq: 0, last: true, blocks: [
                { k: "p", t: "One.\nTwo.\nThree.\nFour." },
                { k: "img", i: 1, w: 400, h: tall, t: "" },
                { k: "p", t: "After." }
            ] });
            tryCompare(reader, "busy", false);
            const box = findChild(reader, "block-1");
            // Five lines are taken above it, so it moves to the second page.
            tryCompare(box, "pagePad", reader.pageHeight - 5 * reader.line);
            compare((box.y + box.pagePad) % reader.pageHeight, 0);
        }

        // Drags a finger across an item, from (x, y) by (dx, dy).
        function swipe(item, x, y, dx, dy) {
            wait(50);
            mousePress(item, x, y);
            mouseMove(item, x + dx / 2, y + dy / 2);
            mouseMove(item, x + dx, y + dy);
            mouseRelease(item, x + dx, y + dy);
        }

        function test_swipingTheListTurnsItsPages() {
            showStories();
            const row = findChild(findChild(app, "story-101"), "openArticle");
            // Leftwards on a story: next page, and the story is not opened.
            swipe(row, 600, 80, -300, 10);
            compare(app.view, "list");
            compare(lastSent().op, "stories");
            compare(lastSent().offset, findChild(app, "storyList").perPage);
            backend({ ev: "stories", req: lastSent().req, feed: "top", offset: 10, total: 500, items: [story(111, 11)] });
            // Downwards in the empty part of the list: previous page.
            swipe(findChild(app, "listSwipeArea"), 700, 900, 0, 300);
            compare(lastSent().offset, 0);
        }

        function test_swipingBackOnTheFirstListPageDoesNothing() {
            showStories();
            const count = sent().length;
            swipe(findChild(app, "listSwipeArea"), 700, 900, 300, 0);
            compare(sent().length, count);
        }

        function test_smallMovementIsStillATap() {
            showStories();
            const row = findChild(findChild(app, "story-102"), "openArticle");
            swipe(row, 600, 80, 25, 15);
            compare(app.view, "reader");
            compare(lastSent().id, 102);
        }

        function test_swipingTheReaderTurnsItsPages() {
            const req = openReader("openComments");
            const reader = findChild(app, "reader");
            backend({ ev: "doc", req: req, seq: 0, last: true, blocks: thread().concat(paragraphs(60)) });
            tryCompare(reader, "busy", false);
            tryVerify(() => reader.pageCount > 2);

            // On a comment: the page turns and the comment stays open.
            const text = findChild(reader, "block-2");
            swipe(text, 800, 20, -300, 0);
            compare(reader.page, 1);
            compare(hidden(reader).indexOf("1"), -1);
            swipe(findChild(reader, "pageTapArea"), 700, 800, 0, -300);
            compare(reader.page, 2);
            swipe(findChild(reader, "pageTapArea"), 700, 800, 0, 300);
            compare(reader.page, 1);
            swipe(findChild(reader, "pageTapArea"), 700, 800, 300, 0);
            compare(reader.page, 0);
            compare(app.view, "reader");
            // Swiping right again, on the first page, returns to the list.
            swipe(findChild(reader, "pageTapArea"), 700, 800, 300, 0);
            compare(app.view, "list");
        }

        function test_swipeUpFromTheBottomBarCloses() {
            showStories();
            closeSpy.target = app;
            // From the content: a page turn, not a close.
            swipe(app, 700, 1200, 0, -400);
            compare(closeSpy.count, 0);
            // Too short.
            swipe(app, 700, 1850, 0, -100);
            compare(closeSpy.count, 0);
            // From the very bottom, under the rail's last button.
            swipe(app, 1300, 1855, 0, -400);
            compare(closeSpy.count, 1);
            compare(app.endpoint.terminateCount, 0);
        }

        function test_sharesAStoryAsQrCodes() {
            backend({ ev: "ready" });
            const linked = story(101, 1);
            linked.url = "https://example.test/a/long/path?with=query";
            backend({ ev: "stories", req: lastSent().req, feed: "top", offset: 0, total: 2, items: [linked, story(102, 2)] });
            tryVerify(() => findChild(app, "story-102").y > 0);

            mouseClick(findChild(findChild(app, "story-101"), "openArticle"));
            mouseClick(findChild(app, "shareButton"));
            compare(app.view, "share");
            const share = findChild(app, "shareView");
            compare(findChild(share, "shareTitle").text, "Story 101");
            compare(findChild(share, "shareUrl").text, linked.url);
            verify(share.code.n >= 21);
            verify(share.code.runs.length > 50);
            const box = findChild(share, "shareCode");
            verify(box.width > 600 && box.width <= 1000);

            mouseClick(findChild(share, "shareHn"));
            compare(findChild(share, "shareUrl").text, "https://news.ycombinator.com/item?id=101");
            mouseClick(findChild(share, "shareBack"));
            compare(app.view, "reader");

            // A post without a link only has its Hacker News page.
            mouseClick(findChild(app, "backButton"));
            wait(50);
            mouseClick(findChild(findChild(app, "story-102"), "openArticle"));
            mouseClick(findChild(app, "shareButton"));
            compare(findChild(share, "shareUrl").text, "https://news.ycombinator.com/item?id=102");
            verify(!findChild(share, "shareArticle").enabled);
        }

        function test_closeButtonCloses() {
            closeSpy.target = app;
            mouseClick(findChild(app, "closeButton"));
            compare(closeSpy.count, 1);
            compare(app.endpoint.terminateCount, 0);
            app.unloading();
        }

        function test_headerShowsSyncTime() {
            const status = findChild(app, "syncStatus");
            compare(status.text, "");
            backend({ ev: "ready" });
            const fetched = 1800000000;
            const time = Qt.formatTime(new Date(fetched * 1000), "hh:mm");
            backend({
                ev: "stories", req: lastSent().req, feed: "top", offset: 0, total: 500,
                items: [story(101, 1)], offline: false, syncedAt: fetched
            });
            compare(status.text, "synchro " + time);
            verify(!status.truncated);

            mouseClick(findChild(app, "refreshButton"));
            backend({
                ev: "stories", req: lastSent().req, feed: "top", offset: 0, total: 500,
                items: [story(101, 1)], offline: true, syncedAt: fetched
            });
            compare(status.text, "hors ligne · " + time);
            verify(!status.truncated);
            verify(findChild(app, "story-101"));
        }

        function packEvent(fields) {
            backend(Object.assign({ ev: "pack", state: "idle", done: 0, total: 0, noArticle: 0, bytes: 0 }, fields));
        }

        function test_railButtonsShareOneColumnOnTheRightEdge() {
            showStories();
            const names = ["feedButton", "packButton", "refreshButton", "previousPage", "nextPage", "backButton", "closeButton"];
            const list = findChild(app, "storyList");
            const xs = names.map(n => findChild(list, n).mapToItem(app, 0, 0).x);
            for (const x of xs) {
                compare(x, xs[0]);
                verify(x > app.width * 0.85);
            }
            // The page buttons, Retour and Fermer have the same place in the
            // list and in the reader.
            const listY = ["previousPage", "nextPage", "backButton", "closeButton"].map(n => findChild(list, n).mapToItem(app, 0, 0).y);
            mouseClick(findChild(findChild(app, "story-101"), "openArticle"));
            const reader = findChild(app, "reader");
            const readerY = ["previousPage", "nextPage", "backButton", "closeButton"].map(n => findChild(reader, n).mapToItem(app, 0, 0).y);
            compare(readerY, listY);
        }

        function test_packButtonStartsShowsProgressAndCancels() {
            showStories();
            const button = findChild(app, "packButton");
            compare(button.caption, "Hors ligne");
            compare(button.text, "Télécharger");
            const req = app.requestId;
            mouseClick(button);
            compare(lastSent().op, "pack");
            verify(lastSent().imgw > 0);
            // A side request leaves the request on screen alone.
            compare(app.requestId, req);

            packEvent({ state: "running", done: 12, total: 90 });
            compare(button.caption, "Arrêter");
            compare(button.text, "12/90");
            verify(findChild(app, "syncStatus").text.indexOf("téléchargement 12/90") >= 0);
            // A second tap right away is ignored, a later one cancels.
            mouseClick(button);
            compare(lastSent().op, "pack");
            button.lastTap = 0;
            mouseClick(button);
            compare(lastSent().op, "packCancel");

            packEvent({ state: "done", done: 90, total: 90, finishedAt: 1800000000, noArticle: 4, bytes: 212 * 1048576 });
            compare(button.caption, "Hors ligne");
            verify(findChild(app, "syncStatus").text.indexOf("212 Mo · 4 sans article") >= 0);
        }

        function test_packEventsAreNotDroppedAsStale() {
            showStories();
            mouseClick(findChild(findChild(app, "story-101"), "openArticle"));
            packEvent({ state: "running", done: 3, total: 90 });
            compare(app.packDone, 3);
            compare(app.view, "reader");
        }

        function test_offlineListDimsStoriesThatAreNotStored() {
            backend({ ev: "ready" });
            const stored = story(101, 1);
            stored.off = "full";
            const commentsOnly = story(102, 2);
            commentsOnly.off = "comments";
            commentsOnly.pinned = true;
            backend({ ev: "stories", req: lastSent().req, feed: "top", offset: 0, total: 3, offline: true, syncedAt: 1800000000,
                items: [stored, commentsOnly, story(103, 3)] });
            tryVerify(() => findChild(app, "story-103").y > 0);

            verify(findChild(findChild(app, "story-101"), "offlineBar").visible);
            verify(!findChild(findChild(app, "story-103"), "offlineBar").visible);
            verify(findChild(findChild(app, "story-103"), "storyMeta").text.startsWith("pas en cache"));
            verify(findChild(findChild(app, "story-102"), "storyMeta").text.startsWith("commentaires seuls · gardé"));

            // Not stored: a tap does nothing.
            const count = sent().length;
            mouseClick(findChild(findChild(app, "story-103"), "openArticle"));
            compare(sent().length, count);
            compare(app.view, "list");
            // Comments only: a tap on the row opens them, from the store first.
            mouseClick(findChild(findChild(app, "story-102"), "openArticle"));
            compare(lastSent().op, "comments");
            compare(lastSent().offline, true);
        }

        function test_readerPinsTheStory() {
            const req = openReader("openArticle");
            const pin = findChild(app, "pinButton");
            compare(pin.text, "Garder");
            mouseClick(pin);
            compare(lastSent().op, "pin");
            compare(lastSent().id, 101);
            compare(lastSent().on, true);
            compare(app.requestId, req);
            backend({ ev: "story", id: 101, off: "full", pinned: true });
            compare(pin.text, "Gardé");
            verify(pin.selected);
            // The list row follows.
            mouseClick(findChild(findChild(app, "reader"), "backButton"));
            compare(app.view, "list");
            verify(findChild(findChild(app, "story-101"), "storyMeta").text.indexOf("gardé") >= 0);
        }

        function test_offlineDocumentSaysSo() {
            const req = openReader("openArticle");
            backend({ ev: "doc", req: req, seq: 0, last: true, title: "T", source: "example.test", offline: true, syncedAt: 1800000000, blocks: paragraphs(2) });
            verify(findChild(app, "readerSource").text.indexOf("hors ligne") >= 0);
        }

        function test_listShowsLinkCards() {
            backend({ ev: "ready" });
            const repo = story(101, 1);
            repo.card = { kind: "github", line: "GitHub · 12 k étoiles · Go" };
            backend({ ev: "stories", req: lastSent().req, feed: "top", offset: 0, total: 2, items: [repo, story(102, 2)] });
            tryVerify(() => findChild(app, "story-102").y > 0);
            compare(findChild(findChild(app, "story-101"), "cardLine").text, "GitHub · 12 k étoiles · Go");
            verify(!findChild(findChild(app, "story-102"), "cardLine").visible);
            // The cards of the stories on screen are asked for beside the list.
            compare(lastSent().op, "meta");
            compare(lastSent().ids, [101, 102]);
            const req = app.requestId;
            backend({ ev: "meta", id: 102, card: { kind: "arxiv", line: "arXiv 2412.01234 · cs.LG" } });
            // The rows are made again when the batch is applied.
            tryVerify(() => {
                const row = findChild(app, "story-102");
                return row && findChild(row, "cardLine").text === "arXiv 2412.01234 · cs.LG";
            }, 3000);
            compare(app.requestId, req);
        }

        function test_offlineListAsksNoCards() {
            backend({ ev: "ready" });
            backend({ ev: "stories", req: lastSent().req, feed: "top", offset: 0, total: 1, offline: true, items: [story(101, 1)] });
            compare(lastSent().op, "stories");
        }

        function test_readerShowsTheCardInABox() {
            const req = openReader("openArticle");
            backend({ ev: "doc", req: req, seq: 0, last: true, title: "T", source: "github.com",
                blocks: [{ k: "card", t: "acme/rocket\n12 k étoiles · Go · MIT\nA fast rocket." }].concat(paragraphs(3)) });
            const reader = findChild(app, "reader");
            tryCompare(reader, "busy", false);
            const box = findChild(findChild(reader, "block-0"), "linkCard");
            verify(box.visible);
            verify(box.height > 0);
            tryVerify(() => findChild(reader, "block-1").y >= box.height);
        }

        function test_backToTheListAsksForCardsAgain() {
            openReader("openArticle");
            mouseClick(findChild(findChild(app, "reader"), "backButton"));
            compare(lastSent().op, "meta");
        }
    }
}
