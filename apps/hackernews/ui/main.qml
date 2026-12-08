import QtQuick 2.15
import net.asivery.AppLoad 1.0

// Hacker News reader for AppLoad. This file owns the state and the exchange
// with the backend; StoryList and Reader only draw it.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and a
// "req" number that the backend echoes, so answers to a request the reader
// has moved on from are dropped. Events carry "ev": ready, stories, doc
// (a document, in several slices), image (a rendered article image) or
// error, each echoing "req"), and, outside of any request, pack (progress
// of the offline pack), story (a story pinned or stored) and meta (the card
// of a story's link).
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2. Every size in
    // the views is multiplied by it, so the app also fits a window.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    readonly property var feeds: [
        { key: "top", label: "Top", note: "Les plus lues en ce moment" },
        { key: "best", label: "Best", note: "Les mieux notées des derniers jours" },
        { key: "new", label: "New", note: "Les plus récentes" },
        { key: "ask", label: "Ask", note: "Questions à la communauté" },
        { key: "show", label: "Show", note: "Projets présentés" },
        { key: "cached", label: "En cache", note: "Tout ce qui se lit hors ligne, articles gardés d'abord" }
    ]

    property alias endpoint: appload

    // "list", "feeds" (the feed picker), "reader" or "share" (the QR code
    // of the story in the reader).
    property string view: "list"
    // Number of the latest request; older answers are ignored.
    property int requestId: 0
    // "stories" or "doc": what the latest request loads.
    property string requestKind: ""
    // A message from the backend has arrived.
    property bool backendSeen: false
    property int startAttempts: 0

    property string feed: "top"
    property int offset: 0
    property int total: 0
    property var stories: []
    property bool listBusy: true
    property bool listLoaded: false
    property string listError: ""
    // When the list on screen was fetched (Unix seconds, 0 before the
    // first answer), and whether it comes from the backend's disk cache.
    property real syncedAt: 0
    property bool offline: false

    // Offline pack, as last reported by the backend: state ("idle",
    // "running", "paused", "cancelled", "done"), progress, and summary of
    // the last complete pack (when, stories without article, bytes stored).
    property string packState: "idle"
    property int packDone: 0
    property int packTotal: 0
    property real packFinishedAt: 0
    property int packNoArticle: 0
    property real packBytes: 0
    property string packError: ""

    // Story open in the reader.
    property var story: null
    property string readerMode: "article"
    property string docTitle: ""
    property string docSource: ""
    // The document on screen came from the tablet's store, fetched then.
    property bool docOffline: false
    property real docSyncedAt: 0
    // True until the whole document is received and laid out.
    property bool docBusy: false
    property string docError: ""
    // Why the last pin was refused, shown in the reader until it closes.
    property string pinNotice: ""
    // Cards received and not yet shown, by story id.
    property var pendingCards: ({})
    // Blocks received and not yet laid out, and whether more will come.
    property var pendingBlocks: []
    property bool docReceived: false
    // Image number to model index, and to path for images rendered before
    // their block is laid out.
    property var imageRows: ({})
    property var imagePaths: ({})
    // A thread is collapsed, so new blocks may have to be hidden.
    property bool anyShut: false
    // A comment header has been laid out: what follows belongs to comments.
    property bool inComments: false

    // Blocks laid out per step. A long discussion is more than a thousand
    // text items; laying them out in one go freezes the screen for seconds.
    readonly property int layoutBatch: 30

    anchors.fill: parent
    color: "white"

    // Sends a request for what the screen shows. It supersedes the
    // previous one, on both sides.
    function send(kind, payload) {
        requestId += 1;
        requestKind = kind;
        payload.req = requestId;
        appload.sendMessage(1, JSON.stringify(payload));
    }

    // Sends a request that runs beside the one on screen (pack, pin).
    function sendSide(payload) {
        appload.sendMessage(1, JSON.stringify(payload));
    }

    function loadStories(refresh) {
        stories = [];
        listError = "";
        listBusy = true;
        // The image box lets the backend start an offline pack on its own.
        send("stories", {
            op: "stories",
            feed: feed,
            offset: offset,
            count: list.perPage,
            refresh: refresh,
            imgw: reader.imageWidth,
            imgh: reader.imageHeight
        });
    }

    function startPack() {
        sendSide({ op: "pack", imgw: reader.imageWidth, imgh: reader.imageHeight });
    }

    function setPinned(on) {
        if (story)
            sendSide({ op: "pin", id: story.id, on: on, imgw: reader.imageWidth, imgh: reader.imageHeight });
    }

    // Applies a change reported for one story to the list and the reader.
    function updateStory(id, off, pinned) {
        const changed = stories.map(st => st.id === id ? Object.assign({}, st, { off: off, pinned: pinned }) : st);
        stories = changed;
        if (story && story.id === id)
            story = Object.assign({}, story, { off: off, pinned: pinned });
    }

    // Asks for the cards of the links on screen, fetched in the background.
    function requestCards() {
        if (!offline && stories.length > 0)
            sendSide({ op: "meta", ids: stories.map(st => st.id) });
    }

    function applyCards() {
        const cards = pendingCards;
        pendingCards = ({});
        stories = stories.map(st => cards[st.id] ? Object.assign({}, st, { card: cards[st.id] }) : st);
    }

    function feedLabel(key) {
        for (const f of feeds) {
            if (f.key === key)
                return f.label;
        }
        return key;
    }

    function selectFeed(key) {
        view = "list";
        feed = key;
        offset = 0;
        total = 0;
        loadStories(false);
    }

    function turnPage(direction) {
        offset = Math.max(0, offset + direction * list.perPage);
        loadStories(false);
    }

    // Opens a story in the reader; mode is "article" or "comments".
    function resetDoc() {
        layoutTimer.stop();
        pendingBlocks = [];
        docReceived = false;
        imageRows = ({});
        imagePaths = ({});
        anyShut = false;
        inComments = false;
        blocks.clear();
        reader.page = 0;
    }

    function openDoc(target, mode) {
        story = target;
        readerMode = mode;
        resetDoc();
        docTitle = target.title;
        docSource = mode === "comments" ? "Comments" : (target.host || "news.ycombinator.com");
        docError = "";
        docBusy = true;
        docOffline = false;
        docSyncedAt = 0;
        view = "reader";
        // A list that came from the store means no network: the stored
        // copy is asked for first instead of waiting for a time-out.
        send("doc", {
            op: mode,
            id: target.id,
            imgw: reader.imageWidth,
            imgh: reader.imageHeight,
            offline: offline
        });
    }

    // Lays out the next batch of received blocks.
    function layoutBlocks() {
        const batch = pendingBlocks.splice(0, layoutBatch);
        for (const b of batch) {
            if (b.k === "img")
                imageRows[b.i] = blocks.count;
            if (b.k === "c")
                inComments = true;
            blocks.append({
                k: b.k,
                d: b.d || 0,
                t: b.t,
                n: b.n || 0,
                w: b.w || 0,
                h: b.h || 0,
                src: b.k === "img" ? (imagePaths[b.i] || "") : "",
                hide: 0,
                shut: false,
                own: inComments
            });
        }
        if (pendingBlocks.length > 0) {
            layoutTimer.start();
            return;
        }
        layoutTimer.stop();
        if (docReceived) {
            docBusy = false;
            if (anyShut)
                applyCollapse();
        }
    }

    // Collapses or expands the thread of the comment that the block at
    // index belongs to, then shows the page of its header: when a comment
    // runs over two pages, what follows it moves up to the header's page.
    function toggleThread(index) {
        let head = index;
        while (head >= 0 && blocks.get(head).k !== "c")
            head -= 1;
        if (head < 0)
            return;
        blocks.setProperty(head, "shut", !blocks.get(head).shut);
        applyCollapse();
        reader.showBlock(head);
    }

    // Recomputes which blocks are hidden. A collapsed header hides what
    // follows it up to the next comment that is not one of its replies.
    function applyCollapse() {
        const shutDepths = [];
        let any = false;
        for (let i = 0; i < blocks.count; i++) {
            const b = blocks.get(i);
            if (b.k === "c") {
                while (shutDepths.length > 0 && shutDepths[shutDepths.length - 1] >= b.d)
                    shutDepths.pop();
            }
            if (b.hide !== shutDepths.length)
                blocks.setProperty(i, "hide", shutDepths.length);
            if (b.k === "c" && b.shut) {
                shutDepths.push(b.d);
                any = true;
            }
        }
        anyShut = any;
    }

    function backToList() {
        view = "list";
        pinNotice = "";
        // Opening a document stopped the card fetches of the list.
        requestCards();
        // Discards what is left of a document still being received.
        requestId += 1;
        resetDoc();
        docBusy = false;
    }

    function handleMessage(type, contents) {
        if (type !== 1)
            return;
        let ev;
        try {
            ev = JSON.parse(contents);
        } catch (e) {
            console.log("[hackernews] invalid message from the backend: " + e);
            return;
        }
        backendSeen = true;

        if (ev.ev === "ready") {
            // A request sent before the backend was connected is lost.
            if (!listLoaded)
                loadStories(false);
            return;
        }
        if (ev.ev === "pack") {
            packState = ev.state;
            packDone = ev.done || 0;
            packTotal = ev.total || 0;
            packFinishedAt = ev.finishedAt || 0;
            packNoArticle = ev.noArticle || 0;
            packBytes = ev.bytes || 0;
            packError = ev.error || "";
            return;
        }
        if (ev.ev === "meta") {
            // Applied in batches: each change of the list redraws it all.
            pendingCards[ev.id] = ev.card;
            if (!cardTimer.running)
                cardTimer.start();
            return;
        }
        if (ev.ev === "story") {
            updateStory(ev.id, ev.off || "", !!ev.pinned);
            if (ev.error)
                pinNotice = ev.error;
            return;
        }
        if (ev.req !== requestId)
            return;

        switch (ev.ev) {
        case "stories":
            listLoaded = true;
            listBusy = false;
            offset = ev.offset;
            total = ev.total;
            stories = ev.items || [];
            syncedAt = ev.syncedAt || 0;
            offline = !!ev.offline;
            requestCards();
            break;
        case "doc":
            if (ev.seq === 0) {
                resetDoc();
                if (ev.title)
                    docTitle = ev.title;
                if (ev.source)
                    docSource = ev.source;
                docOffline = !!ev.offline;
                docSyncedAt = ev.syncedAt || 0;
            }
            for (const b of ev.blocks || [])
                pendingBlocks.push(b);
            if (ev.last)
                docReceived = true;
            // The first page shows at once, the rest follows in steps.
            if (!layoutTimer.running)
                layoutBlocks();
            break;
        case "image": {
            const path = ev.failed ? "-" : ev.path;
            imagePaths[ev.id] = path;
            const row = imageRows[ev.id];
            if (row !== undefined)
                blocks.setProperty(row, "src", path);
            break;
        }
        case "error":
            if (requestKind === "doc") {
                docBusy = false;
                docError = ev.message;
            } else {
                listLoaded = true;
                listBusy = false;
                listError = ev.message;
            }
            break;
        }
    }

    ListModel {
        id: blocks
    }

    // Closes the application on a swipe from the bottom bar upwards. The
    // handler only watches: buttons and views still get every touch. A
    // swipe that starts higher up turns a page instead.
    PointHandler {
        id: closeSwipe

        // Where the swipe has to start, and how far up it has to go.
        readonly property real zone: 110 * root.s
        readonly property real travel: 250 * root.s
        property real startY: -1
        property real lastY: -1

        target: null
        onActiveChanged: {
            if (active) {
                startY = point.pressPosition.y;
                lastY = startY;
                return;
            }
            const fromBar = startY >= root.height - zone;
            const up = startY - lastY;
            startY = -1;
            if (fromBar && up >= travel)
                root.close();
        }
        onPointChanged: {
            if (active)
                lastY = point.position.y;
        }
    }

    Timer {
        id: cardTimer
        interval: 1000
        onTriggered: root.applyCards()
    }

    Timer {
        id: layoutTimer
        interval: 20
        onTriggered: root.layoutBlocks()
    }

    AppLoad {
        id: appload
        applicationID: "hackernews"
        onMessageReceived: (type, contents) => root.handleMessage(type, contents)
    }

    // The first request normally leaves when the backend says it is ready.
    // This asks again for as long as the backend stays silent, which covers
    // a lost message on either side.
    Timer {
        id: watchdog
        interval: 2000
        repeat: true
        running: !root.backendSeen
        onTriggered: {
            root.startAttempts += 1;
            root.loadStories(false);
            if (root.startAttempts >= 5)
                root.listError = "Le programme de l'app ne répond pas. Fermez l'app, puis rouvrez-la.";
        }
    }

    StoryList {
        id: list
        objectName: "storyList"
        anchors.fill: parent
        visible: root.view === "list"
        s: root.s
        feedLabel: root.feedLabel(root.feed)
        stories: root.stories
        busy: root.listBusy
        error: root.listError
        offset: root.offset
        total: root.total
        syncedAt: root.syncedAt
        offline: root.offline
        packState: root.packState
        packDone: root.packDone
        packTotal: root.packTotal
        packFinishedAt: root.packFinishedAt
        packNoArticle: root.packNoArticle
        packBytes: root.packBytes
        packError: root.packError
        onCloseRequested: root.close()
        onFeedPickerRequested: root.view = "feeds"
        onRefreshRequested: root.loadStories(true)
        onPreviousRequested: root.turnPage(-1)
        onNextRequested: root.turnPage(1)
        onPackRequested: root.startPack()
        onPackCancelRequested: root.sendSide({ op: "packCancel" })
        onArticleRequested: story => root.openDoc(story, "article")
        onCommentsRequested: story => root.openDoc(story, "comments")
    }

    FeedPicker {
        objectName: "feedPicker"
        anchors.fill: parent
        visible: root.view === "feeds"
        s: root.s
        feeds: root.feeds
        current: root.feed
        onPicked: key => root.selectFeed(key)
        onBackRequested: root.view = "list"
        onCloseRequested: root.close()
    }

    Reader {
        id: reader
        objectName: "reader"
        anchors.fill: parent
        visible: root.view === "reader"
        s: root.s
        model: blocks
        title: root.docTitle
        source: root.pinNotice !== "" ? root.pinNotice : root.docSource
        busy: root.docBusy
        error: root.docError
        mode: root.readerMode
        commentCount: root.story ? root.story.comments : 0
        pinned: !!(root.story && root.story.pinned)
        offline: root.docOffline
        syncedAt: root.docSyncedAt
        onBackRequested: root.backToList()
        onCloseRequested: root.close()
        onPinRequested: on => {
            root.pinNotice = "";
            root.setPinned(on);
        }
        onModeRequested: mode => root.openDoc(root.story, mode)
        onThreadToggled: index => root.toggleThread(index)
        onRetryRequested: root.openDoc(root.story, root.readerMode)
        onShareRequested: {
            shareView.target = "article";
            root.view = "share";
        }
    }

    ShareView {
        id: shareView
        objectName: "shareView"
        anchors.fill: parent
        visible: root.view === "share"
        s: root.s
        title: root.story ? root.story.title : ""
        articleUrl: root.story && root.story.url ? root.story.url : ""
        hnUrl: root.story ? "https://news.ycombinator.com/item?id=" + root.story.id : ""
        onBackRequested: root.view = "reader"
        onCloseRequested: root.close()
    }
}
