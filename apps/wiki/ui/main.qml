pragma ComponentBehavior: Bound
import QtQuick 2.15
import Qt.labs.settings 1.0
import net.asivery.AppLoad 1.0
import "util.js" as Util

// Offline reader of Kiwix ZIM files for AppLoad. This file owns the state
// and the exchange with the backend; the views only draw it.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and a
// "req" number that the backend echoes, so answers to a request the view
// has moved on from are dropped. Events carry "ev": ready, library, doc
// (an article, in several slices), image, results, browse, list, bookmark
// and error.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
        saveStack();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1
    // Where the reading position is kept; tests point it elsewhere.
    property string settingsFile: "/home/root/.config/wiki-rm/frontend.ini"
    property alias endpoint: appload

    // "library", "search", "reader", "toc", "history", "bookmarks" or
    // "browse"; viewStack holds the views Retour goes back to.
    property string view: "library"
    property var viewStack: []

    property int requestId: 0
    property bool backendSeen: false
    property int startAttempts: 0
    property int battery: -1
    property string status: ""

    property var books: []
    property bool libraryBusy: true
    property string libraryError: ""

    // Articles opened from one another, the last one on screen:
    // {zim, path, title, source, block}, block being the first block of
    // the page shown when the article was left.
    property var stack: []
    property int docReq: 0
    property string docTitle: ""
    property string docSource: ""
    property bool docBusy: false
    property bool docReceived: false
    property string docError: ""
    property bool bookmarked: false
    property var pendingBlocks: []
    // Image number to model row, and to path for images rendered before
    // their block is laid out.
    property var imageRows: ({})
    property var imagePaths: ({})
    property var requestedImages: ({})
    // Where to put the reader once the article is laid out: a block index,
    // or an anchor name.
    property int restoreBlock: -1
    // When the article on screen was asked for and when the app started,
    // in milliseconds, for the timings written to the log.
    property real docAskedAt: 0
    property real startedAt: Date.now()
    property bool firstPageLogged: false
    property string restoreAnchor: ""

    property string query: ""
    // Book searched, "" for all.
    property string scope: ""
    property var results: []
    property int searchReq: 0
    property bool searchBusy: false
    property string searchError: ""

    property string summaryTitle: ""
    property string summaryText: ""
    property string summaryError: ""
    property bool summaryBusy: false
    property bool summaryCached: false
    property real summaryAt: 0
    property int summaryLeft: -1
    property int summaryReq: 0

    property string visitsKind: "history"
    property var visits: []
    property int visitsReq: 0
    property bool visitsBusy: false

    property string browseBook: ""
    property var browseItems: []
    property int browsePos: 0
    property int browseNext: 0
    property int browseTotal: 0
    property int browseReq: 0
    property bool browseBusy: false

    // Blocks laid out per step: a long article is more than a thousand
    // text items, laid out in one go it would freeze the screen.
    readonly property int layoutBatch: 25

    anchors.fill: parent
    color: "white"

    function send(payload) {
        requestId += 1;
        payload.req = requestId;
        appload.sendMessage(1, JSON.stringify(payload));
        return requestId;
    }

    function refreshStatus() {
        status = Util.status(new Date(), battery);
    }

    function bookById(id) {
        for (const b of books) {
            if (b.id === id)
                return b;
        }
        return null;
    }

    function scopeLabel() {
        const b = bookById(scope);
        return b ? b.short : "Tout";
    }

    // --- Views

    function show(next) {
        if (next === view)
            return;
        viewStack = viewStack.concat([view]);
        view = next;
        refreshStatus();
    }

    function back() {
        if (view === "reader" && stack.length > 1) {
            const kept = stack.slice(0, -1);
            stack = kept;
            const top = kept[kept.length - 1];
            loadArticle({ zim: top.zim, path: top.path }, top.block, "");
            return;
        }
        if (viewStack.length === 0) {
            view = "library";
            return;
        }
        const previous = viewStack[viewStack.length - 1];
        viewStack = viewStack.slice(0, -1);
        view = previous;
        if (previous === "library")
            loadLibrary();
        refreshStatus();
    }

    function home() {
        saveStack();
        viewStack = [];
        view = "library";
        loadLibrary();
    }

    function currentView() {
        switch (view) {
        case "search":
            return search;
        case "reader":
            return reader;
        case "toc":
            return toc;
        case "history":
        case "bookmarks":
            return visitsView;
        case "browse":
            return browse;
        case "summary":
            return summary;
        }
        return library;
    }

    // Swipes: left or up for the next page, right or down for the
    // previous one; right on the first page goes back.
    function swipe(forward) {
        const v = currentView();
        if (forward) {
            v.nextPage();
        } else if (view === "browse" ? v.pos === 0 : v.page === 0) {
            if (view !== "library")
                back();
        } else {
            v.previousPage();
        }
        refreshStatus();
    }

    // --- Library

    function loadLibrary() {
        libraryBusy = true;
        libraryError = "";
        send({ op: "library" });
    }

    function resumeInfo() {
        if (stack.length === 0)
            return null;
        const top = stack[stack.length - 1];
        return { title: top.title || top.path, source: top.source || "", depth: stack.length };
    }

    // --- Reader

    // Opens an article from a list: it starts a new chain of articles,
    // unless the list was opened from the reader, where it continues the
    // chain so that Retour comes back to the article being read.
    function openArticle(target) {
        const fromReader = viewStack.indexOf("reader") >= 0 || view === "reader";
        if (fromReader) {
            saveStack();
            stack = stack.concat([{ zim: target.zim, path: target.path || "", title: target.title || "", source: "", block: 0 }]);
            const i = viewStack.lastIndexOf("reader");
            if (view !== "reader") {
                viewStack = viewStack.slice(0, Math.max(0, i));
                view = "reader";
            }
        } else {
            stack = [{ zim: target.zim, path: target.path || "", title: target.title || "", source: "", block: 0 }];
            show("reader");
        }
        loadArticle(target, -1, "");
    }

    // A link tapped in the article: an anchor of the same article turns
    // the page; another article is pushed on the chain.
    function followLink(link) {
        if (link.charAt(0) === "#") {
            const row = reader.blockOfAnchor(decodeURIComponent(link.slice(1)));
            if (row >= 0)
                reader.showBlock(row);
            return;
        }
        const zim = stack[stack.length - 1].zim;
        saveStack();
        stack = stack.concat([{ zim: zim, path: "", link: link, title: "", source: "", block: 0 }]);
        loadArticle({ zim: zim, link: link }, -1, "");
    }

    function openRandom(zim) {
        const fromReader = view === "reader";
        if (fromReader) {
            saveStack();
            stack = stack.concat([{ zim: zim, path: "", title: "", source: "", block: 0 }]);
        } else {
            stack = [{ zim: zim, path: "", title: "", source: "", block: 0 }];
            show("reader");
        }
        startDoc(-1, "");
        docAskedAt = Date.now();
        docReq = send({ op: "random", zim: zim, imgw: reader.imageWidth, imgh: reader.imageHeight });
    }

    function resume() {
        const top = stack[stack.length - 1];
        show("reader");
        loadArticle({ zim: top.zim, path: top.path }, top.block, "");
    }

    function startDoc(block, anchor) {
        blocks.clear();
        layoutTimer.stop();
        pendingBlocks = [];
        imageRows = {};
        imagePaths = {};
        requestedImages = {};
        docReceived = false;
        docBusy = true;
        docError = "";
        bookmarked = false;
        reader.page = 0;
        firstPageLogged = false;
        restoreBlock = block;
        restoreAnchor = anchor;
    }

    function loadArticle(target, block, anchor) {
        startDoc(block, anchor);
        docAskedAt = Date.now();
        const payload = { op: "article", zim: target.zim, imgw: reader.imageWidth, imgh: reader.imageHeight };
        if (target.link)
            payload.link = target.link;
        else
            payload.path = target.path || "";
        docReq = send(payload);
    }

    function retryArticle() {
        const top = stack[stack.length - 1];
        if (!top)
            return;
        if (top.path === "" && top.link)
            loadArticle({ zim: top.zim, link: top.link }, -1, "");
        else
            loadArticle({ zim: top.zim, path: top.path }, top.block, "");
    }

    // Keeps the reading position: the first block of the page on screen.
    function saveStack() {
        if (stack.length > 0 && view === "reader" && blocks.count > 0 && restoreBlock < 0) {
            const top = stack[stack.length - 1];
            top.block = reader.firstBlockOnPage();
        }
        // An article that never opened (a dead link) is not worth resuming.
        store.stackJson = JSON.stringify(stack.filter(e => e.path !== "" || e.title !== ""));
    }

    function layoutBlocks() {
        const batch = pendingBlocks.splice(0, layoutBatch);
        for (const b of batch) {
            if (b.k === "img")
                imageRows[b.i] = blocks.count;
            if (blocks.count > 0) {
                const prev = blocks.get(blocks.count - 1).k;
                if ((prev === "li" && b.k === "li") || (prev === "tr" && b.k === "tr") || (prev === "img" && b.k === "cap"))
                    blocks.setProperty(blocks.count - 1, "g", true);
            }
            blocks.append({
                k: b.k,
                d: b.d || 0,
                t: b.t || "",
                l: b.l || 0,
                a: b.a || "",
                i: b.i || 0,
                w: b.w || 0,
                h: b.h || 0,
                src: b.k === "img" ? (imagePaths[b.i] || "") : "",
                g: false
            });
        }
        if (pendingBlocks.length > 0)
            layoutTimer.start();
        else
            layoutTimer.stop();
        // Positions are final once the column has been laid out.
        Qt.callLater(afterLayout);
    }

    function afterLayout() {
        // Forcing the layout of a long column costs; only a pending restore
        // needs the positions now.
        if (restoreBlock >= 0 || restoreAnchor !== "")
            reader.settle();
        const done = docReceived && pendingBlocks.length === 0;
        if (restoreAnchor !== "") {
            const row = reader.blockOfAnchor(restoreAnchor);
            if (row >= 0) {
                reader.showBlock(row);
                restoreAnchor = "";
            } else if (done) {
                restoreAnchor = "";
            }
        } else if (restoreBlock >= 0 && (blocks.count > restoreBlock || done)) {
            reader.showBlock(Math.min(restoreBlock, blocks.count - 1));
            restoreBlock = -1;
        }
        if (!firstPageLogged) {
            firstPageLogged = true;
            console.warn("wiki timing: first page of", docTitle, "on screen", Date.now() - docAskedAt, "ms after the request");
        }
        if (done) {
            docBusy = false;
            saveStack();
            console.warn("wiki timing:", blocks.count, "blocks laid out", Date.now() - docAskedAt, "ms after the request");
        }
        // Positions of new blocks are final after the next polish.
        imageTimer.restart();
    }

    // Asks for the images within a page of the one on screen.
    function requestImages() {
        if (view !== "reader")
            return;
        const ids = reader.nearImages(imageRows).filter(id => !requestedImages[id]);
        if (ids.length === 0)
            return;
        for (const id of ids)
            requestedImages[id] = true;
        appload.sendMessage(1, JSON.stringify({ op: "images", req: docReq, ids: ids }));
    }

    function toggleBookmark() {
        const top = stack[stack.length - 1];
        if (!top)
            return;
        appload.sendMessage(1, JSON.stringify({
            op: "bookmark", zim: top.zim, path: top.path, title: docTitle, source: docSource, on: !bookmarked
        }));
    }

    // Asks for the summary of the article on screen: the stored one, or a
    // new one when the tablet is online.
    function showSummary() {
        const top = stack[stack.length - 1];
        if (!top || top.path === "")
            return;
        summaryTitle = docTitle;
        summaryText = "";
        summaryError = "";
        summaryCached = false;
        summaryBusy = true;
        show("summary");
        summaryReq = send({ op: "summary", zim: top.zim, path: top.path });
    }

    // --- Search, lists, index

    function startSearch(fromBook) {
        scope = fromBook;
        results = [];
        searchError = "";
        show("search");
        if (query.trim() !== "")
            searchTimer.restart();
    }

    function editQuery(text) {
        query = text;
        searchTimer.restart();
    }

    function runSearch() {
        searchError = "";
        if (query.trim() === "") {
            results = [];
            searchBusy = false;
            return;
        }
        searchBusy = true;
        searchReq = send({ op: "search", q: query, zim: scope, limit: 60 });
    }

    function cycleScope() {
        const ids = [""].concat(books.filter(b => !b.error).map(b => b.id));
        scope = ids[(ids.indexOf(scope) + 1) % ids.length];
        runSearch();
    }

    function showVisits(kind) {
        visitsKind = kind;
        visits = [];
        visitsBusy = true;
        show(kind);
        visitsReq = send({ op: kind });
    }

    function showIndex(zim) {
        browseBook = zim;
        browseItems = [];
        browsePos = 0;
        browseNext = 0;
        browseTotal = 0;
        show("browse");
        loadBrowse(0, "");
    }

    function loadBrowse(pos, letter) {
        browseBusy = true;
        const payload = { op: "browse", zim: browseBook, pos: pos, limit: browse.perPage };
        if (letter !== "")
            payload.letter = letter;
        browseReq = send(payload);
    }

    // --- Messages

    function handleMessage(type, contents) {
        let ev;
        try {
            ev = JSON.parse(contents);
        } catch (e) {
            console.warn("wiki: unreadable message", contents);
            return;
        }
        if (!backendSeen) {
            backendSeen = true;
            if (ev.ev !== "ready" && ev.ev !== "library")
                loadLibrary();
        }
        switch (ev.ev) {
        case "ready":
            loadLibrary();
            break;
        case "library":
            if (libraryBusy && books.length === 0)
                console.warn("wiki timing: library on screen", Date.now() - startedAt, "ms after the frontend started");
            books = ev.books || [];
            battery = ev.battery;
            libraryBusy = false;
            refreshStatus();
            break;
        case "doc":
            if (ev.req !== docReq)
                return;
            if (ev.seq === 0) {
                docTitle = ev.title || "";
                docSource = ev.source || "";
                bookmarked = !!ev.bookmarked;
                if (ev.battery !== undefined && ev.battery >= 0)
                    battery = ev.battery;
                if (ev.frag) {
                    restoreAnchor = ev.frag;
                    restoreBlock = -1;
                }
                const top = stack[stack.length - 1];
                if (top) {
                    top.zim = ev.zim;
                    top.path = ev.path;
                    top.link = "";
                    top.title = docTitle;
                    top.source = docSource;
                }
                refreshStatus();
            }
            pendingBlocks = pendingBlocks.concat(ev.blocks || []);
            if (ev.last)
                docReceived = true;
            if (!layoutTimer.running)
                layoutBlocks();
            break;
        case "image": {
            if (ev.req !== docReq)
                return;
            const path = ev.failed ? "-" : ev.path;
            imagePaths[ev.id] = path;
            if (imageRows[ev.id] !== undefined)
                blocks.setProperty(imageRows[ev.id], "src", path);
            break;
        }
        case "results":
            if (ev.req !== searchReq)
                return;
            results = ev.items || [];
            searchBusy = false;
            break;
        case "list":
            if (ev.req !== visitsReq)
                return;
            visits = ev.items || [];
            visitsBusy = false;
            break;
        case "bookmark": {
            const top = stack[stack.length - 1];
            if (top && ev.zim === top.zim && ev.path === top.path)
                bookmarked = ev.on;
            break;
        }
        case "browse":
            if (ev.req !== browseReq)
                return;
            browseItems = ev.items || [];
            browsePos = ev.pos;
            browseNext = ev.next;
            browseTotal = ev.total;
            browseBusy = false;
            break;
        case "summary":
            if (ev.req !== summaryReq)
                return;
            summaryBusy = false;
            summaryText = ev.text || "";
            summaryError = ev.error || "";
            summaryCached = !!ev.cached;
            summaryAt = ev.at || 0;
            summaryLeft = ev.left;
            break;
        case "error":
            if (ev.req === summaryReq) {
                summaryError = ev.message;
                summaryBusy = false;
            } else if (ev.req === docReq) {
                docError = ev.message;
                docBusy = false;
            } else if (ev.req === searchReq) {
                searchError = ev.message;
                searchBusy = false;
            } else if (ev.op === "library") {
                libraryError = ev.message;
                libraryBusy = false;
            } else if (ev.req === browseReq) {
                browseBusy = false;
            } else if (ev.req === visitsReq) {
                visitsBusy = false;
            }
            break;
        }
    }

    Component.onCompleted: {
        try {
            const saved = JSON.parse(store.stackJson || "[]");
            if (Array.isArray(saved))
                stack = saved.filter(e => e && e.zim);
        } catch (e) {
            stack = [];
        }
        refreshStatus();
    }

    Settings {
        id: store
        fileName: root.settingsFile
        category: "wiki"
        property string stackJson: "[]"
    }

    ListModel {
        id: blocks
    }

    Timer {
        id: layoutTimer
        interval: 20
        onTriggered: root.layoutBlocks()
    }

    Timer {
        id: imageTimer
        interval: 150
        onTriggered: root.requestImages()
    }

    Timer {
        id: searchTimer
        interval: 250
        onTriggered: root.runSearch()
    }

    AppLoad {
        id: appload
        applicationID: "wiki"
        onMessageReceived: (type, contents) => root.handleMessage(type, contents)
    }

    // The first request normally leaves when the backend says it is ready.
    // Until something arrives, it is sent again, in case the backend
    // connected before this frontend registered.
    Timer {
        id: watchdog
        interval: 2000
        repeat: true
        running: !root.backendSeen
        onTriggered: {
            root.startAttempts += 1;
            root.loadLibrary();
            if (root.startAttempts >= 6) {
                root.libraryError = "Le programme de l'app ne répond pas. Fermez l'app, puis rouvrez-la.";
                root.libraryBusy = false;
            }
        }
    }

    LibraryView {
        id: library
        objectName: "libraryView"
        anchors.fill: parent
        visible: root.view === "library"
        s: root.s
        books: root.books
        resume: root.view === "library" ? root.resumeInfo() : null
        busy: root.libraryBusy
        error: root.libraryError
        status: root.status
        onOpenBook: id => root.openArticle({ zim: id, path: "" })
        onSearchBook: id => root.startSearch(id)
        onResumeRequested: root.resume()
        onSearchRequested: root.startSearch("")
        onRandomRequested: root.openRandom("")
        onHistoryRequested: root.showVisits("history")
        onBookmarksRequested: root.showVisits("bookmarks")
        onCloseRequested: root.close()
    }

    SearchView {
        id: search
        objectName: "searchView"
        anchors.fill: parent
        visible: root.view === "search"
        s: root.s
        query: root.query
        scope: root.scope
        scopeLabel: root.books.length >= 0 ? root.scopeLabel() : ""
        results: root.results
        busy: root.searchBusy
        error: root.searchError
        status: root.status
        onEdited: text => root.editQuery(text)
        onOpenResult: r => root.openArticle({ zim: r.zim, path: r.path, title: r.title })
        onScopeRequested: root.cycleScope()
        onBackRequested: root.back()
        onCloseRequested: root.close()
    }

    Reader {
        id: reader
        objectName: "readerView"
        anchors.fill: parent
        visible: root.view === "reader"
        s: root.s
        model: blocks
        title: root.docTitle
        source: root.docSource
        busy: root.docBusy
        error: root.docError
        bookmarked: root.bookmarked
        canBack: true
        status: root.status
        onPageChanged: {
            root.refreshStatus();
            if (root.restoreBlock < 0 && root.restoreAnchor === "")
                root.saveStack();
            root.requestImages();
        }
        onLinkActivated: link => root.followLink(link)
        onBackRequested: root.back()
        onCloseRequested: root.close()
        onHomeRequested: root.home()
        onSearchRequested: {
            const top = root.stack[root.stack.length - 1];
            root.startSearch(root.scope === "" ? "" : (top ? top.zim : ""));
        }
        onIndexRequested: {
            const top = root.stack[root.stack.length - 1];
            if (top)
                root.showIndex(top.zim);
        }
        onSummaryRequested: root.showSummary()
        onTocRequested: {
            toc.headings = reader.headings();
            root.show("toc");
        }
        onBookmarkToggled: root.toggleBookmark()
        onRetryRequested: root.retryArticle()
    }

    TocView {
        id: toc
        objectName: "tocView"
        anchors.fill: parent
        visible: root.view === "toc"
        s: root.s
        title: root.docTitle
        currentPage: reader.page
        status: root.status
        onPageChosen: p => {
            root.back();
            reader.page = p;
        }
        onBackRequested: root.back()
        onCloseRequested: root.close()
    }

    SummaryView {
        id: summary
        objectName: "summaryView"
        anchors.fill: parent
        visible: root.view === "summary"
        s: root.s
        title: root.summaryTitle
        text: root.summaryText
        error: root.summaryError
        busy: root.summaryBusy
        cached: root.summaryCached
        at: root.summaryAt
        tokensLeft: root.summaryLeft
        status: root.status
        onBackRequested: root.back()
        onCloseRequested: root.close()
    }

    VisitsView {
        id: visitsView
        objectName: "visitsView"
        anchors.fill: parent
        visible: root.view === "history" || root.view === "bookmarks"
        s: root.s
        kind: root.visitsKind
        items: root.visits
        busy: root.visitsBusy
        status: root.status
        onOpenVisit: v => root.openArticle({ zim: v.zim, path: v.path, title: v.title })
        onBackRequested: root.back()
        onCloseRequested: root.close()
    }

    BrowseView {
        id: browse
        objectName: "browseView"
        anchors.fill: parent
        visible: root.view === "browse"
        s: root.s
        bookTitle: {
            const b = root.bookById(root.browseBook);
            return b ? b.title : "";
        }
        items: root.browseItems
        pos: root.browsePos
        next: root.browseNext
        total: root.browseTotal
        busy: root.browseBusy
        status: root.status
        onOpenItem: item => root.openArticle({ zim: root.browseBook, path: item.path, title: item.title })
        onPositionRequested: p => root.loadBrowse(p, "")
        onLetterRequested: l => root.loadBrowse(0, l)
        onBackRequested: root.back()
        onCloseRequested: root.close()
    }

    // Page swipes anywhere, and the closing swipe from the bottom edge.
    // The detector only watches: buttons and rows still get every touch.
    SwipeArea {
        anchors.fill: parent
        minTravel: 150 * root.s
        minDrag: 150 * root.s
        edge: 110 * root.s
        closeTravel: 300 * root.s
        onSwipedLeft: root.swipe(true)
        onSwipedRight: root.swipe(false)
        onDragged: distance => root.swipe(distance > 0)
        onSwipedUpFromBottom: root.close()
    }
}
