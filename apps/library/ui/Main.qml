import QtQuick 2.15
import "qrcode.js" as QR

// Bibliothèque: browse OPDS catalogs and put books in the tablet's library.
// The companion service on the same device keeps the logins, reads the
// catalogs and downloads the files; this file only talks to localhost and,
// for the import itself, to xochitl's own document importer.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    property string base: "http://127.0.0.1:8397"
    readonly property real u: width / 1404
    // Rows on a list page.
    readonly property int per: 20

    // starting: the companion does not answer yet.
    property string phase: "starting"
    property var link: ({})
    // books, authors, downloads or pair.
    property string view: "books"
    property string cat: ""
    // Every book of the catalog, newest first, as one flat list: the app
    // never shows the catalog's own navigation feeds.
    property var books: []
    property var synced: ({ synced: 0, offline: false })
    property bool loaded: false
    property bool loading: false
    property string error: ""
    property string problem: ""
    property int gen: 0
    property bool typing: false
    // recent, author or title.
    property string sortBy: "recent"
    // Filters of the book list: one author, and the search text.
    property string author: ""
    property string query: ""
    property int booksPage: 1
    property int authorsPage: 1
    property var jobs: []
    // Covers ready on disk, by address and size.
    property var covers: ({})
    property var asked: ({})
    // The open book and its row on the page.
    property var sheet: null
    property int sheetIndex: -1
    property string toast: ""
    // Jobs already handed to xochitl's importer.
    property var handed: ({})
    // Set by the shots harness, which has no xochitl.
    property var importer: null
    property bool probed: false

    readonly property var catalogs: link.catalogs || []
    readonly property var catalog: {
        for (var i = 0; i < catalogs.length; i++) if (catalogs[i].id === cat) return catalogs[i];
        return null;
    }
    readonly property bool paired: catalog !== null && catalog.paired === true
    readonly property bool browsing: view === "books" || view === "authors"
    readonly property bool listing: phase === "ready" && ((browsing && paired) || view === "downloads")
    readonly property var shown: filterBooks(books, sortBy, author, query)
    readonly property var authorRows: authorsOf(books)
    readonly property var entries: view === "downloads" ? jobs : view === "authors" ? authorRows : shown
    readonly property int page: view === "downloads" ? jobsPage : view === "authors" ? authorsPage : booksPage
    property int jobsPage: 1
    readonly property int pageCount: Math.max(1, Math.ceil(entries.length / per))
    readonly property bool canNext: page < pageCount
    readonly property bool filtered: author !== "" || query !== ""
    readonly property var pageRows: entries.slice((page - 1) * per, page * per)
    readonly property int activeJobs: {
        var n = 0;
        for (var i = 0; i < jobs.length; i++) if (jobs[i].state !== "done" && jobs[i].state !== "failed") n++;
        return n;
    }
    readonly property int doneJobs: {
        var n = 0;
        for (var i = 0; i < jobs.length; i++) if (jobs[i].state === "done") n++;
        return n;
    }
    // The panel hides the bottom rows of the list.
    readonly property int cover: sheet === null ? 0 : 11
    readonly property int visibleRows: per - cover
    property int offset: 0

    // ---- companion

    function request(method, url, body, cb) {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var data = null;
            try { data = xhr.responseText ? JSON.parse(xhr.responseText) : null; } catch (e) { data = null; }
            if (xhr.status >= 200 && xhr.status < 300) { cb(null, data); return; }
            var message = data && data.message ? data.message
                        : xhr.status === 0 ? "The companion service is not answering."
                        : "The companion answered " + xhr.status + ".";
            cb({ status: xhr.status, message: message, code: data ? data.code : "" }, null);
        };
        xhr.open(method, url);
        xhr.setRequestHeader("X-Library-Rm", "1");
        if (body !== null && body !== undefined) {
            xhr.setRequestHeader("Content-Type", "application/json");
            xhr.send(JSON.stringify(body));
        } else {
            xhr.send();
        }
    }

    function local(method, path, body, cb) { request(method, base + "/local/" + path, body, cb || function () {}); }

    function log(line) { local("POST", "log", { line: line }); }

    function pollLink() {
        local("GET", "state", null, function (err, data) {
            if (err) { if (root.phase !== "ready") root.phase = "starting"; return; }
            root.link = data;
            if (root.phase !== "ready") {
                root.phase = "ready";
                root.probeImporter();
                root.start();
            } else if (root.pairWait) {
                // A pairing finished on the phone: open the books.
                var first = root.firstPaired();
                if (first !== "") { root.pairWait = false; root.choose(first); }
            }
        });
    }

    // Set while the app waits for a login from the phone.
    property bool pairWait: false

    function firstPaired() {
        for (var i = 0; i < catalogs.length; i++) if (catalogs[i].paired) return catalogs[i].id;
        return "";
    }

    function start() {
        var first = firstPaired();
        if (first === "") { view = "pair"; pairWait = true; cat = catalogs.length ? catalogs[0].id : ""; return; }
        choose(first);
    }

    // ---- xochitl's importer

    function nativeImporter() {
        if (importer) return importer;
        try {
            if (typeof documentImporter !== "undefined" && documentImporter && typeof documentImporter.importFromUrls === "function")
                return documentImporter;
        } catch (e) {}
        return null;
    }

    function probeImporter() {
        if (probed) return;
        probed = true;
        var found = "missing";
        try {
            if (typeof documentImporter !== "undefined" && documentImporter) {
                var keys = [];
                for (var k in documentImporter) if (typeof documentImporter[k] === "function") keys.push(k);
                found = "present (" + keys.join(",") + ")";
            }
        } catch (e) { found = "error " + e; }
        log("documentImporter " + found + "; web interface " + (link.web ? "on" : "off"));
    }

    function importJob(job) {
        var imp = nativeImporter();
        if (!imp) {
            local("POST", "jobs/finish", { id: job.id, ok: false, message: "xochitl's importer is not reachable from this app" });
            return;
        }
        var urls = [Qt.resolvedUrl("file://" + job.path)];
        var tried = [];
        // (urls, parentId) on 3.24; the one-argument form is kept as a
        // fallback in case the signature differs on another firmware.
        var forms = [function () { imp.importFromUrls(urls, ""); }, function () { imp.importFromUrls(urls); }];
        for (var i = 0; i < forms.length; i++) {
            try {
                forms[i]();
                log("handed " + job.path + " to xochitl (form " + i + ")");
                local("POST", "jobs/finish", { id: job.id, ok: true });
                return;
            } catch (e) {
                tried.push(String(e));
            }
        }
        log("importFromUrls failed: " + tried.join(" | "));
        local("POST", "jobs/finish", { id: job.id, ok: false, message: "xochitl refused the file: " + tried[0] });
    }

    function pollJobs() {
        local("GET", "jobs", null, function (err, data) {
            if (err || !data) return;
            var before = {};
            for (var i = 0; i < root.jobs.length; i++) before[root.jobs[i].id] = root.jobs[i].state;
            root.jobs = data.jobs || [];
            for (var j = 0; j < root.jobs.length; j++) {
                var job = root.jobs[j];
                if (job.state === "ready" && !root.handed[job.id]) {
                    var h = root.handed;
                    h[job.id] = true;
                    root.handed = h;
                    root.importJob(job);
                }
                if (before[job.id] && before[job.id] !== job.state) {
                    if (job.state === "done") {
                        root.markHave(job.book);
                        if (job.method === "files") root.say("“" + job.title + "” saved. It shows in the library after the next restart of the tablet UI.");
                        else root.say("“" + job.title + "” is in your library.");
                    }
                    if (job.state === "failed") root.say("“" + job.title + "”: " + job.message);
                }
            }
        });
    }

    // ---- browsing

    function choose(id) {
        cat = id;
        view = "books";
        typing = false;
        closeSheet();
        books = [];
        loaded = false;
        author = "";
        query = "";
        booksPage = 1;
        if (paired) load();
    }

    function show(v) {
        typing = false;
        closeSheet();
        view = v;
        if (v === "downloads") { jobsPage = 1; pollJobs(); }
        if (v === "pair") pollLink();
    }

    // Back steps out of the most local thing: the open book, the author
    // list, the search, then the author filter.
    function back() {
        if (sheet !== null) { closeSheet(); return; }
        if (view === "authors" || view === "downloads" || view === "pair") { show("books"); return; }
        if (query !== "") { query = ""; booksPage = 1; return; }
        if (author !== "") { author = ""; booksPage = 1; }
    }

    readonly property bool canBack: sheet !== null || view !== "books" || filtered

    function refresh() {
        if (view === "downloads") { pollJobs(); return; }
        if (view === "pair" || !paired) { pollLink(); return; }
        covers = ({});
        asked = ({});
        closeSheet();
        load();
    }

    // Reads the whole catalog. The list shown so far stays until the answer.
    function load() {
        var mine = ++gen;
        loading = true;
        error = "";
        local("GET", "books?cat=" + enc(cat), null, function (err, data) {
            if (mine !== root.gen) return;
            root.loading = false;
            if (err) {
                root.error = err.message;
                if (err.code === "not_paired") root.pollLink();
                return;
            }
            root.books = data.entries || [];
            root.synced = { synced: data.synced || 0, offline: data.offline === true };
            root.problem = data.problem || "";
            root.loaded = true;
            root.booksPage = Math.min(root.booksPage, Math.max(1, Math.ceil(root.shown.length / root.per)));
        });
    }

    function enc(s) { return encodeURIComponent(s || ""); }

    function turn(delta) {
        closeSheet();
        var next = Math.max(1, Math.min(pageCount, page + delta));
        if (view === "downloads") jobsPage = next;
        else if (view === "authors") authorsPage = next;
        else booksPage = next;
    }

    function setAuthor(name) {
        typing = false;
        closeSheet();
        author = name;
        query = "";
        view = "books";
        booksPage = 1;
    }

    function setQuery(text) {
        query = text;
        view = "books";
        booksPage = 1;
        closeSheet();
    }

    function cycleSort() {
        sortBy = ({ recent: "author", author: "title", title: "recent" })[sortBy];
        booksPage = 1;
        closeSheet();
    }

    // Lower case without accents, so that "emile" finds "Émile".
    function fold(s) {
        s = String(s || "").toLowerCase();
        try { return s.normalize("NFD").replace(/[̀-ͯ]/g, ""); } catch (e) { return s; }
    }

    function lastName(name) {
        var parts = String(name || "").trim().split(/\s+/);
        return fold(parts[parts.length - 1] + " " + name);
    }

    function filterBooks(list, by, who, text) {
        var words = fold(text).split(/\s+/).filter(function (w) { return w !== ""; });
        var out = list.filter(function (b) {
            if (who !== "" && (b.authors || []).indexOf(who) < 0) return false;
            if (!words.length) return true;
            var hay = fold([b.title, (b.authors || []).join(" "), b.series || ""].join(" "));
            for (var i = 0; i < words.length; i++) if (hay.indexOf(words[i]) < 0) return false;
            return true;
        });
        var byTitle = function (a, b) { return fold(a.title).localeCompare(fold(b.title)); };
        if (by === "title") out.sort(byTitle);
        if (by === "author") out.sort(function (a, b) {
            var x = lastName((a.authors || [""])[0]), y = lastName((b.authors || [""])[0]);
            if (x !== y) return x.localeCompare(y);
            if ((a.series || "") !== (b.series || "")) return fold(a.series).localeCompare(fold(b.series));
            if (a.series && a.position !== b.position) return (parseFloat(a.position) || 0) - (parseFloat(b.position) || 0);
            return byTitle(a, b);
        });
        return out;
    }

    // One row per author, with the number of books, by last name.
    function authorsOf(list) {
        var count = {};
        for (var i = 0; i < list.length; i++)
            for (var j = 0; list[i].authors && j < list[i].authors.length; j++)
                count[list[i].authors[j]] = (count[list[i].authors[j]] || 0) + 1;
        var names = Object.keys(count);
        names.sort(function (a, b) { return lastName(a).localeCompare(lastName(b)); });
        return names.map(function (n) { return { id: "author:" + n, kind: "author", title: n, count: count[n] }; });
    }

    function tapRow(i) {
        var at = i + offset;
        if (at < 0 || at >= pageRows.length) return;
        var e = pageRows[at];
        if (view === "downloads") return;
        if (e.kind === "author") { setAuthor(e.title); return; }
        openSheet(at);
    }

    function openSheet(at) {
        sheetIndex = at;
        sheet = pageRows[at];
        offset = Math.max(0, Math.min(at - 2, pageRows.length - visibleRows));
        if (offset < 0) offset = 0;
        if (sheet.cover) askCover(sheet.cover, 300, 450);
    }

    function closeSheet() {
        sheet = null;
        sheetIndex = -1;
        offset = 0;
    }

    function stepSheet(delta) {
        for (var i = sheetIndex + delta; i >= 0 && i < pageRows.length; i += delta) {
            if (pageRows[i].kind === "book") { openSheet(i); return; }
        }
    }

    function neighbour(delta) {
        for (var i = sheetIndex + delta; i >= 0 && i < pageRows.length; i += delta)
            if (pageRows[i].kind === "book") return i;
        return -1;
    }

    function coverKey(url, w, h) { return url + "#" + w + "x" + h; }

    function askCover(url, w, h) {
        var key = coverKey(url, w, h);
        if (!url || asked[key]) return;
        var a = asked;
        a[key] = true;
        asked = a;
        local("GET", "cover?cat=" + enc(cat) + "&w=" + w + "&h=" + h + "&url=" + enc(url), null, function (err, data) {
            if (err || !data) return;
            var c = root.covers;
            c[key] = data.path;
            root.covers = Object.assign({}, c);
        });
    }

    function coverOf(url, w, h) { return url ? (covers[coverKey(url, w, h)] || "") : ""; }

    function download(book, format) {
        local("POST", "download", {
            catalog: cat, book: book.id, title: book.title, authors: book.authors || [],
            href: format.href, type: format.type, native: nativeImporter() !== null
        }, function (err, job) {
            if (err) { root.say(err.message); return; }
            root.say("Downloading “" + book.title + "” (" + format.label + ")…");
            root.pollJobs();
        });
    }

    function markHave(bookId) {
        if (!bookId) return;
        var mark = function (e) { return e.id === bookId ? Object.assign({}, e, { have: true }) : e; };
        books = books.map(mark);
        if (sheet && sheet.id === bookId) sheet = mark(sheet);
    }

    function jobFor(book) {
        if (!book) return null;
        for (var i = 0; i < jobs.length; i++) if (jobs[i].book === book.id) return jobs[i];
        return null;
    }

    function jobLine(job) {
        if (!job) return "";
        if (job.state === "downloading")
            return "Downloading " + job.format + "  " + size(job.received) + (job.size > 0 ? " of " + size(job.size) : "");
        if (job.state === "ready" || job.state === "importing") return "Adding to the library…";
        if (job.state === "done") return job.method === "files" ? "Saved, shows after the next UI restart." : "In your library.";
        if (job.state === "failed") return job.message;
        return "";
    }

    function size(n) {
        if (!n || n < 0) return "0 kB";
        if (n < 1048576) return Math.round(n / 1024) + " kB";
        return (n / 1048576).toFixed(1) + " MB";
    }

    function say(text) {
        toast = text;
        toastTimer.restart();
    }

    // "synchro 06:40", or "hors ligne · 06:40" for a copy kept on the tablet.
    function syncLine(l) {
        if (!l || !l.synced) return "";
        var d = new Date(l.synced * 1000), h = d.getHours(), m = d.getMinutes();
        var hm = (h < 10 ? "0" : "") + h + ":" + (m < 10 ? "0" : "") + m;
        return (l.offline ? "hors ligne · " : "synchro ") + hm;
    }

    function forget() {
        local("POST", "forget?cat=" + enc(cat), null, function () { root.books = []; root.loaded = false; root.pairWait = true; root.pollLink(); });
    }

    // Dark modules merged into horizontal runs so the code needs few rectangles.
    function qrRuns(text) {
        if (!text) return { n: 0, runs: [] };
        var q = QR.qrcode(0, "M");
        q.addData(text);
        q.make();
        var n = q.getModuleCount(), runs = [];
        for (var r = 0; r < n; r++) {
            var c = 0;
            while (c < n) {
                if (!q.isDark(r, c)) { c++; continue; }
                var s = c;
                while (c < n && q.isDark(r, c)) c++;
                runs.push({ r: r, c: s, len: c - s });
            }
        }
        return { n: n, runs: runs };
    }

    Component.onCompleted: pollLink()


    Timer {
        interval: 1500
        repeat: true
        running: root.phase !== "ready" || root.view === "pair" || !root.paired
        onTriggered: root.pollLink()
    }
    Timer {
        interval: root.activeJobs > 0 ? 1000 : 15000
        repeat: true
        running: root.phase === "ready"
        triggeredOnStart: true
        onTriggered: root.pollJobs()
    }
    Timer {
        id: toastTimer
        interval: 7000
        onTriggered: root.toast = ""
    }

    // Captioned line of the starting and pairing screens.
    component Entry: Item {
        property string label: ""
        property string value: ""
        property bool mono: false
        width: parent ? parent.width : 0
        height: 64 * root.u
        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: parent.label.toUpperCase()
            color: "#333"
            font.family: "Noto Mono"
            font.pixelSize: 16 * root.u
            font.letterSpacing: 1 * root.u
        }
        Text {
            x: 150 * root.u
            width: parent.width - x
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideMiddle
            text: parent.value
            color: "black"
            font.family: parent.mono ? "Noto Mono" : "Noto Sans"
            font.pixelSize: (parent.mono ? 21 : 23) * root.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#999" }
    }

    // ---- navigation
    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        u: root.u
        account: root.catalog
        view: root.view
        unfiltered: !root.filtered
        books: root.books.length
        authors: root.authorRows.length
        active: root.activeJobs
        finished: root.doneJobs
        onPick: (v) => {
            // Books from the rail is the whole library again.
            if (v === "books") { root.author = ""; root.query = ""; root.booksPage = 1; }
            root.show(v);
        }
        onRefresh: root.refresh()
        onLeave: root.close()
    }

    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height
        readonly property real pad: 24 * u
        readonly property bool pairing: root.phase === "ready" && (root.view === "pair" || !root.paired)

        // ---- title strip
        Item {
            id: strip
            width: parent.width
            height: 96 * u
            Text {
                x: content.pad
                y: 14 * u
                width: parent.width - 2 * content.pad - syncText.implicitWidth - 20 * u
                elide: Text.ElideLeft
                text: root.phase === "starting" ? "COMPANION"
                    : content.pairing ? "ACCOUNT"
                    : root.view === "downloads" ? "DOWNLOADS"
                    : ((root.catalog ? root.catalog.name : "") + "  ·  " + root.books.length + " books"
                       + (root.sortBy !== "recent" && root.view === "books" ? "  ·  by " + root.sortBy : "")).toUpperCase()
                color: "#444"
                font.family: "Noto Mono"
                font.pixelSize: 15 * u
                font.letterSpacing: 2 * u
            }
            Text {
                x: content.pad
                y: 34 * u
                width: parent.width - 2 * content.pad
                elide: Text.ElideRight
                text: root.phase === "starting" ? "Starting…"
                    : content.pairing ? (root.paired ? (root.catalog.name + " account") : "Connect " + (root.catalog ? root.catalog.name : "the catalog") + " with your phone")
                    : root.view === "downloads" ? "Downloads"
                    : root.view === "authors" ? "Authors"
                    : root.query !== "" ? "Search “" + root.query + "”" + (root.author !== "" ? " by " + root.author : "")
                    : root.author !== "" ? root.author
                    : root.loaded || root.books.length ? "All books" : "Loading…"
                color: "black"
                font.family: "Noto Serif"
                font.bold: true
                font.pixelSize: 36 * u
            }
            Text {
                id: syncText
                anchors.right: parent.right
                anchors.rightMargin: content.pad
                y: 14 * u
                visible: root.browsing && root.paired
                text: visible ? root.syncLine(root.synced) : ""
                color: root.synced.offline ? "black" : "#444"
                font.family: "Noto Mono"
                font.bold: root.synced.offline === true
                font.pixelSize: 15 * u
                font.letterSpacing: 1 * u
            }
            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 3 * u; color: "black" }
        }

        // ---- toast
        Rectangle {
            z: 10
            anchors.fill: strip
            visible: root.toast !== ""
            color: "black"
            Text {
                anchors.fill: parent
                anchors.leftMargin: content.pad
                anchors.rightMargin: content.pad
                verticalAlignment: Text.AlignVCenter
                wrapMode: Text.WordWrap
                maximumLineCount: 2
                elide: Text.ElideRight
                text: root.toast
                color: "white"
                font.family: "Noto Sans"
                font.pixelSize: 23 * u
            }
            MouseArea { anchors.fill: parent; onClicked: root.toast = "" }
        }

        // ---- waiting for the companion
        Column {
            x: content.pad
            anchors.top: strip.bottom
            anchors.topMargin: 12 * u
            width: parent.width - 2 * content.pad
            visible: root.phase === "starting"
            Entry { label: "Service"; value: root.base; mono: true }
            Entry { label: "State"; value: "The companion service on this tablet does not answer yet." }
        }

        // ---- pairing
        Item {
            id: pairing
            anchors.top: strip.bottom
            anchors.bottom: parent.bottom
            width: parent.width
            visible: content.pairing
            readonly property string url: root.link.pair_url ? root.link.pair_url + (root.catalog && !root.catalog.paired ? "?c=" + (root.catalog.name || "").toLowerCase() : "") : ""
            readonly property var code: root.qrRuns(url)
            readonly property real cell: code.n ? Math.floor(760 * u / (code.n + 8)) : 0

            Column {
                id: pairSteps
                x: content.pad
                y: 12 * u
                width: parent.width - 2 * content.pad
                Entry { label: "Step 1"; value: pairing.url !== "" ? "Scan the code with a phone on the same Wi-Fi." : "Connect the tablet to Wi-Fi, the code appears here." }
                Entry { label: "Step 2"; value: "On " + (root.catalog ? root.catalog.name : "the server") + ", create an OPDS token (account page)." }
                Entry { label: "Step 3"; value: "Type it on the phone. This screen moves on by itself." }
            }
            Column {
                id: pairFacts
                x: content.pad
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 20 * u
                width: parent.width - 2 * content.pad
                Rectangle { width: parent.width; height: 3 * u; color: "black" }
                Entry { label: "Address"; value: pairing.url !== "" ? pairing.url : "none yet"; mono: pairing.url !== "" }
                Repeater {
                    model: root.catalogs
                    Entry { label: modelData.name; value: modelData.paired ? "paired as " + modelData.user : "not paired" }
                }
                Item {
                    width: parent.width
                    height: 84 * u
                    visible: root.paired
                    Btn {
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        unit: u
                        label: "Forget " + (root.catalog ? root.catalog.name : "")
                        onTapped: root.forget()
                    }
                }
            }
            Item {
                anchors.top: pairSteps.bottom
                anchors.bottom: pairFacts.top
                width: parent.width
                Rectangle {
                    anchors.centerIn: parent
                    visible: pairing.code.n > 0
                    width: (pairing.code.n + 8) * pairing.cell
                    height: width
                    color: "white"
                    border.width: 3 * u
                    border.color: "black"
                    Repeater {
                        model: pairing.code.runs
                        Rectangle {
                            x: (modelData.c + 4) * pairing.cell
                            y: (modelData.r + 4) * pairing.cell
                            width: modelData.len * pairing.cell
                            height: pairing.cell
                            color: "black"
                        }
                    }
                }
            }
        }

        // ---- list
        Item {
            id: list
            anchors.top: strip.bottom
            anchors.bottom: tools.top
            width: parent.width
            visible: root.listing
            readonly property real rowH: height / root.per
            readonly property real thumbW: Math.round(rowH * 0.62)
            readonly property real textX: content.pad + 56 * u + thumbW + 16 * u
            readonly property real tagW: 210 * u

            Repeater {
                model: root.per
                Item {
                    id: line
                    readonly property int at: index + root.offset
                    readonly property var row: index < root.visibleRows && at < root.pageRows.length ? root.pageRows[at] : null
                    readonly property bool on: row !== null && root.sheet !== null && at === root.sheetIndex
                    readonly property bool job: root.view === "downloads"
                    readonly property bool book: row !== null && (job || row.kind === "book")
                    readonly property string thumbUrl: row && !job && row.cover ? row.cover : ""
                    readonly property string thumb: root.coverOf(thumbUrl, Math.round(list.thumbW), Math.round(list.rowH - 8 * u))
                    onThumbUrlChanged: if (thumbUrl !== "" && visible) root.askCover(thumbUrl, Math.round(list.thumbW), Math.round(list.rowH - 8 * u))
                    onVisibleChanged: if (thumbUrl !== "" && visible) root.askCover(thumbUrl, Math.round(list.thumbW), Math.round(list.rowH - 8 * u))
                    Component.onCompleted: if (thumbUrl !== "" && visible) root.askCover(thumbUrl, Math.round(list.thumbW), Math.round(list.rowH - 8 * u))

                    visible: index < root.visibleRows
                    y: index * list.rowH
                    width: list.width
                    height: list.rowH

                    Rectangle {
                        x: content.pad
                        anchors.verticalCenter: parent.verticalCenter
                        width: 44 * u
                        height: 36 * u
                        visible: line.row !== null
                        color: line.on ? "black" : "white"
                        Text {
                            anchors.centerIn: parent
                            text: (root.page - 1) * root.per + line.at + 1
                            color: line.on ? "white" : "#555"
                            font.family: "Noto Mono"
                            font.pixelSize: 17 * u
                        }
                    }
                    // Cover thumbnail for books, a folder mark for feeds.
                    Rectangle {
                        x: content.pad + 56 * u
                        anchors.verticalCenter: parent.verticalCenter
                        width: list.thumbW
                        height: list.rowH - 8 * u
                        visible: line.row !== null && !line.job
                        color: "white"
                        border.width: line.book ? 1 : 0
                        border.color: "#777"
                        Image {
                            anchors.fill: parent
                            fillMode: Image.PreserveAspectFit
                            asynchronous: true
                            cache: false
                            source: line.thumb !== "" ? "file://" + line.thumb : ""
                        }
                        Column {
                            visible: line.row !== null && !line.book
                            anchors.centerIn: parent
                            spacing: 5 * u
                            Repeater {
                                model: 3
                                Rectangle { width: list.thumbW * 0.7; height: 5 * u; color: "black" }
                            }
                        }
                    }
                    Text {
                        x: line.job ? content.pad + 56 * u : list.textX
                        y: line.book ? parent.height / 2 - 30 * u : 0
                        height: line.book ? 32 * u : parent.height
                        width: list.width - x - list.tagW - content.pad - 16 * u
                        verticalAlignment: Text.AlignVCenter
                        elide: Text.ElideRight
                        text: line.row ? line.row.title || "" : ""
                        color: "black"
                        font.family: "Noto Sans"
                        font.bold: line.book
                        font.pixelSize: 23 * u
                    }
                    Text {
                        x: line.job ? content.pad + 56 * u : list.textX
                        y: parent.height / 2 + 4 * u
                        width: list.width - x - list.tagW - content.pad - 16 * u
                        visible: line.book
                        elide: Text.ElideRight
                        text: !line.row ? ""
                            : line.job ? joinParts([line.row.format, root.jobLine(line.row)])
                            : joinParts([(line.row.authors || []).join(", "), line.row.series ? line.row.series + (line.row.position ? " #" + line.row.position : "") : ""])
                        color: "#333"
                        font.family: "Noto Sans"
                        font.pixelSize: 19 * u
                    }
                    Tag {
                        unit: u
                        anchors.right: parent.right
                        anchors.rightMargin: content.pad
                        y: line.job && line.row && line.row.state === "downloading" ? parent.height / 2 - 30 * u : (parent.height - height) / 2
                        width: Math.min(implicitWidth, list.tagW)
                        label: String((!line.row ? ""
                            : line.job ? (line.row.state === "done" && line.row.method === "files" ? "Saved" : ({ downloading: "Downloading", ready: "Adding", importing: "Adding", done: "In library", failed: "Failed" })[line.row.state] || line.row.state)
                            : line.row.have ? "In library"
                            : line.row.kind === "author" ? (line.row.count > 0 ? String(line.row.count) : "")
                            : root.formatsOf(line.row)) || "")
                        loud: line.row !== null && (line.job ? line.row.state === "failed" : line.row.have === true)
                    }
                    Bar {
                        unit: u
                        anchors.right: parent.right
                        anchors.rightMargin: content.pad
                        y: parent.height / 2 + 10 * u
                        width: list.tagW
                        visible: line.job && line.row !== null && line.row.state === "downloading"
                        value: line.row && line.row.size > 0 ? line.row.received / line.row.size : 0
                    }
                    Rectangle {
                        anchors.bottom: parent.bottom
                        x: content.pad
                        width: parent.width - 2 * content.pad
                        height: line.on ? 3 * u : (index + 1) % 5 === 0 ? 2 * u : 1
                        color: line.on || (index + 1) % 5 === 0 ? "black" : "#999"
                    }
                    Rectangle {
                        visible: line.on
                        x: content.pad
                        width: parent.width - 2 * content.pad
                        height: 3 * u
                        color: "black"
                    }
                }
            }

            Text {
                x: content.pad + 56 * u
                y: 0
                width: list.width - x - content.pad
                height: list.rowH * 2
                verticalAlignment: Text.AlignVCenter
                wrapMode: Text.WordWrap
                visible: root.pageRows.length === 0
                text: root.loading ? "Loading…"
                    : root.error !== "" ? root.error
                    : root.view === "downloads" ? "No download yet. Open a book and tap Get EPUB."
                    : root.filtered ? "No book matches. Back clears the filter."
                    : "Nothing here."
                color: "black"
                font.family: "Noto Serif"
                font.italic: true
                font.pixelSize: 24 * u
            }

            // One surface for the whole list: a tap opens the row under it,
            // a swipe turns the page from anywhere, empty lines included.
            Touch {
                anchors.fill: parent
                unit: u
                onTapped: (px, py) => {
                    var i = Math.floor(py / list.rowH);
                    if (i < root.visibleRows) root.tapRow(i);
                }
                onSwiped: (direction) => {
                    if (direction === "right" && root.page <= 1 && root.canBack) root.back();
                    else root.turn(direction === "left" || direction === "up" ? 1 : -1);
                }
            }
        }

        // ---- search
        Item {
            id: tools
            anchors.bottom: nav.top
            width: parent.width
            height: root.listing && root.browsing ? 84 * u : 0
            visible: height > 0 && root.sheet === null
            Rectangle { width: parent.width; height: 2 * u; color: "black" }
            Text {
                x: content.pad
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - toolButtons.width - 3 * content.pad
                elide: Text.ElideRight
                text: root.loading && root.pageRows.length > 0 ? "Updating…"
                    : root.error !== "" && root.pageRows.length > 0 ? root.error
                    : root.problem !== "" ? "Partly read: " + root.problem
                    : ""
                color: "black"
                font.family: "Noto Sans"
                font.italic: true
                font.pixelSize: 20 * u
            }
            Row {
                id: toolButtons
                anchors.right: parent.right
                anchors.rightMargin: content.pad
                anchors.verticalCenter: parent.verticalCenter
                spacing: 10 * u
                Btn {
                    unit: u
                    size: 20
                    height: 60 * u
                    width: 230 * u
                    label: "Sort: " + ({ recent: "Newest", author: "Author", title: "Title" })[root.sortBy]
                    dim: root.view !== "books"
                    onTapped: root.cycleSort()
                }
                Btn {
                    unit: u
                    size: 20
                    height: 60 * u
                    width: 150 * u
                    label: "Search"
                    active: root.query !== ""
                    onTapped: { keyboard.text = root.query; root.typing = true; }
                }
            }
        }

        // ---- paging strip: the same buttons in the same place for the list
        // and for an open book, next to Refresh in the rail.
        Item {
            id: nav
            anchors.bottom: parent.bottom
            width: parent.width
            height: 92 * u
            visible: root.listing
            readonly property bool detailed: root.sheet !== null
            Rectangle { width: parent.width; height: 3 * u; color: "black" }
            Text {
                x: content.pad
                anchors.right: navButtons.left
                anchors.rightMargin: 24 * u
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: root.view === "downloads" ? "Page " + root.page + " of " + root.pageCount
                    : "Page " + root.page + " of " + root.pageCount + "  ·  " + root.entries.length
                      + (root.view === "authors" ? " authors" : root.filtered ? " of " + root.books.length + " books" : " books")
                color: "#222"
                font.family: "Noto Mono"
                font.pixelSize: 18 * u
            }
            Row {
                id: navButtons
                anchors.right: parent.right
                anchors.rightMargin: content.pad
                anchors.verticalCenter: parent.verticalCenter
                spacing: 10 * u
                Btn { unit: u; label: "Up"; visible: nav.detailed && detail.scrollable; onTapped: detail.scroll(-1) }
                Btn { unit: u; label: "Down"; visible: nav.detailed && detail.scrollable; onTapped: detail.scroll(1) }
                Btn {
                    unit: u
                    width: 110 * u
                    label: "Back"
                    dim: !root.canBack
                    onTapped: root.back()
                }
                // Always the list's pages, also with a book open (which
                // they close); another book opens with a tap on its row.
                Btn {
                    unit: u
                    width: 170 * u
                    label: "Prev. page"
                    dim: root.page <= 1
                    onTapped: root.turn(-1)
                }
                Btn {
                    unit: u
                    width: 170 * u
                    label: "Next page"
                    dim: !root.canNext
                    onTapped: root.turn(1)
                }
            }
        }

        // ---- book panel
        Detail {
            id: detail
            anchors.bottom: nav.top
            width: parent.width
            height: tools.height + root.cover * list.rowH
            visible: root.listing && root.sheet !== null
            u: root.u
            book: root.sheet
            cover: root.sheet ? root.coverOf(root.sheet.cover, 300, 450) : ""
            place: root.sheetIndex < 0 ? "" : "Row " + ((root.page - 1) * root.per + root.sheetIndex + 1) + " of " + root.entries.length
            state_: root.sheet && root.jobFor(root.sheet) ? root.jobLine(root.jobFor(root.sheet))
                  : root.sheet && root.sheet.have ? "In your library." : ""
            onDownload: (format) => root.download(root.sheet, format)
            onByAuthor: (name) => root.setAuthor(name)

            // Swipes on the panel: right closes it, left steps to the next
            // book, up and down scroll the summary. Taps stay on the panel.
            Touch {
                anchors.fill: parent
                unit: u
                z: -1
                onSwiped: (direction) => {
                    if (direction === "right") root.closeSheet();
                    else if (direction === "left") root.stepSheet(1);
                    else if (direction === "up") detail.scroll(1);
                    else detail.scroll(-1);
                }
            }
        }

        // ---- search keyboard
        SearchKeys {
            id: keyboard
            z: 20
            anchors.bottom: parent.bottom
            width: parent.width
            visible: root.listing && root.typing
            unit: u
            prompt: "Search " + (root.catalog ? root.catalog.name : "")
            // The list filters as the letters come; Cancel drops the search.
            onTextChanged: if (root.typing) root.setQuery(text)
            onCancelled: { root.typing = false; root.setQuery(""); }
            onAccepted: (text) => { root.typing = false; root.setQuery(text); }
        }
    }

    function joinParts(parts) {
        var out = [];
        for (var i = 0; i < parts.length; i++) if (parts[i]) out.push(parts[i]);
        return out.join("  ·  ");
    }

    function formatsOf(e) {
        var out = [];
        for (var i = 0; e.formats && i < e.formats.length; i++) {
            var t = e.formats[i].type;
            if (t === "application/epub+zip" && out.indexOf("EPUB") < 0) out.push("EPUB");
            if (t === "application/pdf" && out.indexOf("PDF") < 0) out.push("PDF");
        }
        return out.length ? out.join(" · ") : "No EPUB/PDF";
    }

    // ---- a swipe up from the bottom edge closes the application
    EdgeClose {
        anchors.fill: parent
        z: 100
        unit: root.u
        onSwipedUp: root.close()
    }
}
