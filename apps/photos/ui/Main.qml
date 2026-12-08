import QtQuick 2.15
import "qrcode.js" as QR

// Immich photo viewer for AppLoad. The companion service on the same
// device holds the API key, talks to Immich and turns every image into a
// dithered grey PNG of the exact size drawn here, so this file only talks
// to localhost and never scales an image.
//
// Views: the timeline, an album or a person as a grid paged by month, the
// album list, the people grid, search, the month index, the account sheet,
// the collections kept offline, and the photo viewer on top of a grid. Every control sits in the rail
// along the right edge; swipes turn pages, move between photos and pan a
// zoomed photo.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    property string base: "http://127.0.0.1:8395"
    readonly property real u: width > 0 ? width / 1404 : 1
    readonly property real railWidth: Math.round(200 * u)
    readonly property real contentWidth: width - railWidth
    readonly property real headerHeight: Math.round(84 * u)
    readonly property real margin: Math.round(12 * u)

    // starting: the companion does not answer. pairing: no API key.
    property string phase: "starting"
    property var link: ({})

    // timeline, albums, people, search, pinned: the section the rail
    // highlights.
    property string section: "timeline"
    // grid, albums, people, months, keys, account or pinned.
    property string view: "grid"
    // Views left by drilling down, most recent last, for Back.
    property var trail: []

    // What the grid shows: kind is timeline, album, person or search.
    property var coll: ({ kind: "timeline", id: "", title: "Chronologie" })
    property var months: []
    property int total: 0
    property int monthIdx: 0
    // Assets of the loaded months, by month key.
    property var monthItems: ({})
    property var items: []
    property int page: 0
    property string query: ""
    property int searchPage: 1
    property bool searchMore: false

    property var albums: []
    property var people: []
    property int listPage: 0
    property int monthsPage: 0

    property bool loading: false
    property string error: ""
    property string notice: ""
    // When the data on screen came from Immich, and whether it is the copy
    // kept on the tablet because Immich is unreachable.
    property string synced: ""
    property bool offline: false
    // Incremented by every navigation, so that late answers are dropped.
    property int gen: 0

    // Albums and people kept on the tablet for use without a network,
    // as the companion reports them, and the storage they use.
    property var pinList: []
    property real pinTotal: 0
    property real pinCap: 0
    property bool pinsPaused: false
    // Immich calls fail on purpose (a debug flag on the tablet).
    property bool simulated: false
    // Asked before removing the open collection from the offline copy.
    property bool confirmUnpin: false
    // Until the first screen: open the offline copies if Immich is away.
    property bool starting: true

    // Viewer.
    property bool viewing: false
    property int index: 0
    property bool showInfo: false
    property var info: null
    property real zoom: 1
    property real cx: 0.5
    property real cy: 0.5
    // Size of the fitted image, to map taps and pans when zoomed.
    property real fitW: 0
    property real fitH: 0
    property bool confirmSleep: false
    property bool busySleep: false

    // Grid geometry: dense, six columns of square cells.
    readonly property int cols: 6
    readonly property real gap: Math.round(6 * u)
    readonly property real cell: Math.floor((contentWidth - 2 * margin - (cols - 1) * gap) / cols)
    readonly property int rowsPerPage: Math.max(1, Math.floor((height - headerHeight - margin + gap) / (cell + gap)))
    readonly property int per: cols * rowsPerPage
    // People: a name line under each face.
    readonly property real nameHeight: Math.round(40 * u)
    readonly property int peopleRows: Math.max(1, Math.floor((height - headerHeight - margin + gap) / (cell + nameHeight + gap)))
    readonly property int peoplePer: cols * peopleRows
    // Albums: two columns of rows with a cover.
    readonly property real albumRow: Math.round(150 * u)
    readonly property int albumRowsPerCol: Math.max(1, Math.floor((height - headerHeight - margin) / albumRow))
    readonly property int albumsPer: 2 * albumRowsPerCol
    // Offline collections: one full-width row each, under a status block.
    readonly property real pinRow: Math.round(150 * u)
    readonly property real pinTop: Math.round(110 * u)
    readonly property int pinsPer: Math.max(1, Math.floor((height - headerHeight - pinTop - margin) / pinRow))
    readonly property real coverSize: albumRow - Math.round(20 * u)
    // Month index: three columns of one-line rows.
    readonly property real monthRow: Math.round(64 * u)
    readonly property int monthsPer: 3 * Math.max(1, Math.floor((height - headerHeight - margin) / monthRow))

    readonly property bool timelineLike: coll.kind !== "search"
    readonly property var month: months.length > monthIdx ? months[monthIdx] : null
    readonly property int pageCount: Math.max(1, Math.ceil(items.length / per))
    readonly property var current: viewing && index < items.length ? items[index] : null
    readonly property real viewWidth: Math.round(contentWidth)
    readonly property real viewHeight: Math.round(height - headerHeight)

    // ---- Companion ----------------------------------------------------

    function request(method, path, body, cb) {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var data = null;
            try { data = xhr.responseText ? JSON.parse(xhr.responseText) : null; } catch (e) { data = null; }
            if (xhr.status >= 200 && xhr.status < 300) { cb(null, data); return; }
            var message = data && data.message ? data.message
                        : xhr.status === 0 ? "Le service compagnon ne répond pas."
                        : "Le compagnon a répondu " + xhr.status + ".";
            var code = data ? data.code : "";
            if (code === "not_paired") root.phase = "pairing";
            cb({ status: xhr.status, message: message, code: code }, null);
        };
        xhr.open(method, base + path);
        xhr.setRequestHeader("X-Photos-Rm", "1");
        if (body !== null && body !== undefined) {
            xhr.setRequestHeader("Content-Type", "application/json");
            xhr.send(JSON.stringify(body));
        } else {
            xhr.send();
        }
    }

    // Runs cb only if no navigation happened since the request left.
    function fetch(path, cb) {
        var mine = ++gen;
        loading = true;
        error = "";
        request("GET", path, null, function (err, data) {
            if (mine !== gen) return;
            loading = false;
            var first = root.starting;
            root.starting = false;
            // Immich away at start (an error, or only the copy kept on the
            // tablet): when something is pinned, that is what works.
            var away = err ? err.code !== "not_paired" : data && data.offline === true;
            if (first && away && root.pinList.length > 0) { root.show("pinned"); return; }
            if (err) { error = err.message; return; }
            if (data && data.synced !== undefined) { root.synced = data.synced; root.offline = data.offline === true; }
            cb(data);
        });
    }

    function pollLink() {
        request("GET", "/local/state", null, function (err, data) {
            if (err) { if (root.phase !== "ready") root.phase = "starting"; return; }
            root.link = data;
            if (!data.paired) { root.phase = "pairing"; return; }
            if (root.phase !== "ready") {
                root.phase = "ready";
                // The pins first, so that a start without Immich can open
                // the offline copies.
                root.request("GET", "/local/pins", null, function (err, pins) {
                    if (!err) root.applyPins(pins);
                    root.show("timeline");
                });
            }
        });
    }

    function img(kind, id, w, h, extra) {
        return base + "/img/" + kind + "/" + id + "?w=" + Math.round(w) + "&h=" + Math.round(h) + (extra || "");
    }

    // ---- Navigation ---------------------------------------------------

    function snapshot() {
        return { section: section, view: view, coll: coll, months: months, total: total, monthIdx: monthIdx,
                 monthItems: monthItems, items: items, page: page, query: query, searchPage: searchPage,
                 searchMore: searchMore, listPage: listPage, monthsPage: monthsPage };
    }

    function restore(s) {
        gen++;
        loading = false;
        error = "";
        section = s.section; view = s.view; coll = s.coll; months = s.months; total = s.total;
        monthIdx = s.monthIdx; monthItems = s.monthItems; items = s.items; page = s.page; query = s.query;
        searchPage = s.searchPage; searchMore = s.searchMore; listPage = s.listPage; monthsPage = s.monthsPage;
        if (view === "albums" && albums.length === 0) loadAlbums();
        if (view === "people" && people.length === 0) loadPeople();
        confirmUnpin = false;
        refreshPins();
    }

    function push() {
        var t = trail.slice();
        t.push(snapshot());
        trail = t;
    }

    function back() {
        if (confirmSleep) { confirmSleep = false; return; }
        if (confirmUnpin) { confirmUnpin = false; return; }
        if (viewing) { closeViewer(); return; }
        if (trail.length === 0) return;
        var t = trail.slice();
        var s = t.pop();
        trail = t;
        restore(s);
    }

    // Opens a section from the rail, dropping the trail.
    function show(name) {
        closeViewer();
        trail = [];
        section = name;
        error = "";
        notice = "";
        confirmUnpin = false;
        refreshPins();
        if (name === "timeline") openCollection({ kind: "timeline", id: "", title: "Chronologie" }, false);
        else if (name === "albums") { view = "albums"; listPage = 0; loadAlbums(); }
        else if (name === "people") { view = "people"; listPage = 0; loadPeople(); }
        else if (name === "search") { view = "keys"; gen++; loading = false; }
        else if (name === "account") { view = "account"; gen++; loading = false; refreshLink(); }
        else if (name === "pinned") { view = "pinned"; listPage = 0; gen++; loading = false; synced = ""; }
    }

    function refreshLink() {
        request("GET", "/local/state", null, function (err, data) { if (!err) root.link = data; });
    }

    function scopeQuery(c) {
        if (c.kind === "album") return "album=" + c.id;
        if (c.kind === "person") return "person=" + c.id;
        return "";
    }

    function openCollection(c, keepTrail) {
        if (keepTrail) push();
        coll = c;
        view = "grid";
        months = [];
        total = 0;
        monthIdx = 0;
        monthItems = ({});
        items = [];
        page = 0;
        fetch("/local/months?" + scopeQuery(c), function (data) {
            root.months = data.months;
            root.total = data.total;
            if (data.months.length > 0) root.loadMonth(0, 0);
            // A pinned collection opened online is checked for new and
            // deleted photos.
            if (!data.offline && root.pinOf(c)) root.pinRequest({ action: "sync", kind: c.kind, id: c.id, sizes: root.pinSizes() });
        });
    }

    // Shows month i at page p; p < 0 counts from the end.
    function loadMonth(i, p) {
        var m = months[i];
        var apply = function (list) {
            root.monthIdx = i;
            root.items = list;
            var n = Math.max(1, Math.ceil(list.length / root.per));
            root.page = p < 0 ? n + p : Math.min(p, n - 1);
        };
        if (monthItems[m.key]) { gen++; loading = false; error = ""; apply(monthItems[m.key]); return; }
        fetch("/local/bucket?b=" + encodeURIComponent(m.key) + "&" + scopeQuery(coll), function (data) {
            var cache = root.monthItems;
            cache[m.key] = data.items;
            root.monthItems = cache;
            apply(data.items);
        });
    }

    function runSearch(q) {
        if (q === "") { back(); return; }
        query = q;
        coll = { kind: "search", id: "", title: "Recherche" };
        view = "grid";
        items = [];
        page = 0;
        searchPage = 1;
        searchMore = false;
        fetch("/local/search?q=" + encodeURIComponent(q) + "&page=1", function (data) {
            root.items = data.items;
            root.searchMore = data.more;
        });
    }

    // Loads the next page of search results, then calls then().
    function searchNext(then) {
        var next = searchPage + 1;
        fetch("/local/search?q=" + encodeURIComponent(query) + "&page=" + next, function (data) {
            root.searchPage = next;
            root.searchMore = data.more && data.items.length > 0;
            root.items = root.items.concat(data.items);
            if (then) then();
        });
    }

    function loadAlbums() {
        fetch("/local/albums", function (data) { root.albums = data.albums; });
    }

    function loadPeople() {
        fetch("/local/people", function (data) { root.people = data.people; });
    }

    function reload() {
        if (view === "pinned") { pinRequest({ action: "sync_all" }); return; }
        // Also reads the simulated-offline flag again for the header.
        refreshPins();
        if (view === "albums") { albums = []; loadAlbums(); }
        else if (view === "people") { people = []; loadPeople(); }
        else if (view === "grid" && coll.kind !== "search") openCollection(coll, false);
        else if (view === "grid") runSearch(query);
    }

    function canNext() {
        if (loading) return false;
        if (viewing) return zoom > 1 || index + 1 < items.length || (timelineLike ? monthIdx + 1 < months.length : searchMore);
        if (view === "grid") return page + 1 < pageCount || (timelineLike ? monthIdx + 1 < months.length : searchMore);
        if (view === "albums") return (listPage + 1) * albumsPer < albums.length;
        if (view === "people") return (listPage + 1) * peoplePer < people.length;
        if (view === "months") return (monthsPage + 1) * monthsPer < months.length;
        if (view === "pinned") return (listPage + 1) * pinsPer < pinList.length;
        return false;
    }

    function canPrev() {
        if (loading) return false;
        if (viewing) return zoom > 1 || index > 0 || (timelineLike && monthIdx > 0);
        if (view === "grid") return page > 0 || (timelineLike && monthIdx > 0);
        if (view === "albums" || view === "people" || view === "pinned") return listPage > 0;
        if (view === "months") return monthsPage > 0;
        return false;
    }

    function next() {
        if (!canNext()) return;
        if (viewing) { nextPhoto(); return; }
        if (view === "grid") {
            if (page + 1 < pageCount) page++;
            else if (timelineLike) loadMonth(monthIdx + 1, 0);
            else searchNext(function () { root.page++; });
        } else if (view === "albums" || view === "people" || view === "pinned") listPage++;
        else if (view === "months") monthsPage++;
    }

    function prev() {
        if (!canPrev()) return;
        if (viewing) { prevPhoto(); return; }
        if (view === "grid") {
            if (page > 0) page--;
            else loadMonth(monthIdx - 1, -1);
        } else if (view === "albums" || view === "people" || view === "pinned") listPage--;
        else if (view === "months") monthsPage--;
    }

    function openMonths() {
        if (view === "months") { back(); return; }
        push();
        view = "months";
        monthsPage = Math.floor(monthIdx / monthsPer);
    }

    function pickMonth(i) {
        var t = trail.slice();
        t.pop();
        trail = t;
        view = "grid";
        loadMonth(i, 0);
    }

    function monthLabel(key) {
        var names = ["Janvier", "Février", "Mars", "Avril", "Mai", "Juin", "Juillet", "Août",
                     "Septembre", "Octobre", "Novembre", "Décembre"];
        var y = parseInt(key.slice(0, 4)), m = parseInt(key.slice(5, 7));
        return isNaN(m) ? key : names[m - 1] + " " + y;
    }

    // ---- Offline copies -----------------------------------------------

    function pinSizes() {
        return { cell: Math.round(cell), view_w: viewWidth, view_h: viewHeight, cover: Math.round(coverSize) };
    }

    function applyPins(data) {
        pinList = data.pins || [];
        pinTotal = data.total || 0;
        pinCap = data.cap || 0;
        pinsPaused = data.paused === true;
        simulated = data.simulated === true;
    }

    function refreshPins() {
        request("GET", "/local/pins", null, function (err, data) { if (!err) root.applyPins(data); });
    }

    function pinRequest(body, then) {
        request("POST", "/local/pins", body, function (err, data) {
            if (err) { root.notice = err.message; return; }
            root.applyPins(data);
            if (then) then();
        });
    }

    // The pin of a collection, or null.
    function pinOf(c) {
        if (!c || (c.kind !== "album" && c.kind !== "person")) return null;
        for (var i = 0; i < pinList.length; i++)
            if (pinList[i].kind === c.kind && pinList[i].id === c.id) return pinList[i];
        return null;
    }

    function pinned(kind, id) { return pinOf({ kind: kind, id: id }) !== null; }

    // Pins the open collection, or asks before removing it.
    function togglePin() {
        if (pinOf(coll)) { confirmUnpin = true; return; }
        var c = coll;
        pinRequest({ action: "pin", kind: c.kind, id: c.id, title: c.title, cover: c.cover || "", sizes: pinSizes() }, function () {
            root.notice = "« " + c.title + " » se télécharge en arrière-plan. Suivi dans Hors ligne.";
        });
    }

    function unpin() {
        var c = coll;
        confirmUnpin = false;
        pinRequest({ action: "remove", kind: c.kind, id: c.id }, function () {
            root.notice = "« " + c.title + " » n'est plus gardé hors ligne.";
        });
    }

    function busyPins() {
        for (var i = 0; i < pinList.length; i++) {
            var st = pinList[i].state;
            if (st === "queued" || st === "syncing" || st === "waiting") return true;
        }
        return false;
    }

    function sizeLabel(n) {
        if (n >= 1073741824) return (n / 1073741824).toFixed(1).replace(".", ",") + " Go";
        return Math.round(n / 1048576) + " Mo";
    }

    // Progress of a pin in words: what is stored and what it is doing.
    function pinStatus(p) {
        var photos = p.done + "/" + p.count + " photos";
        if (pinsPaused && p.state !== "done") return "en pause  ·  " + photos;
        if (p.state === "syncing") return p.thumbs < p.count ? "téléchargement  ·  vignettes " + p.thumbs + "/" + p.count : "téléchargement  ·  " + photos;
        if (p.state === "queued") return "en file d'attente  ·  " + photos;
        if (p.state === "waiting") return "en attente du réseau  ·  " + photos;
        if (p.state === "full") return (p.error || "plus de place") + "  ·  " + photos;
        if (p.state === "error") return p.error + "  ·  " + photos;
        return (p.done < p.count ? photos + " (" + (p.count - p.done) + " illisibles)" : "à jour") + (p.synced ? "  ·  synchro " + p.synced : "");
    }

    // One line on the whole offline copy: what is ready, what is left.
    function pinsSummary() {
        if (pinList.length === 0) return "";
        var ready = 0, left = 0, stuck = 0, secs = 0;
        for (var i = 0; i < pinList.length; i++) {
            var p = pinList[i];
            if (p.state === "done") ready++;
            else if (p.state === "error" || p.state === "full") stuck++;
            else {
                left++;
                // About 0.3 s a thumbnail and 0.9 s a photo on the tablet,
                // more on a slow network.
                secs += 0.3 * (p.count - p.thumbs) + 0.9 * (p.count - p.done);
            }
        }
        var parts = [ready + (ready > 1 ? " prêts" : " prêt")];
        if (stuck > 0) parts.push(stuck + " arrêté" + (stuck > 1 ? "s" : ""));
        if (left > 0) {
            parts.push(left + " en cours");
            if (!pinsPaused) parts.push("reste au moins " + Math.max(1, Math.round(secs / 60)) + " min, gardez la tablette allumée");
            else parts.push("en pause");
        }
        return parts.join("  ·  ");
    }

    // Header addition in a pinned collection that is not complete yet.
    function pinNote() {
        var p = pinOf(coll);
        if (!p || (p.state === "done" && p.done >= p.count)) return "";
        return p.count === 0 ? "  ·  hors ligne : préparation" : "  ·  hors ligne " + p.done + "/" + p.count;
    }

    // ---- Viewer -------------------------------------------------------

    function openViewer(i) {
        confirmUnpin = false;
        index = i;
        resetZoom();
        viewing = true;
        info = null;
        if (showInfo) loadInfo();
    }

    function closeViewer() {
        viewing = false;
        confirmSleep = false;
        resetZoom();
        // The grid follows the viewer, so Back lands on the last photo seen.
        page = Math.floor(index / per);
    }

    function resetZoom() {
        zoom = 1;
        cx = 0.5;
        cy = 0.5;
    }

    function moved() {
        resetZoom();
        info = null;
        confirmSleep = false;
        if (showInfo) loadInfo();
    }

    function nextPhoto() {
        if (zoom > 1) { pan(1, 0); return; }
        if (index + 1 < items.length) { index++; moved(); return; }
        if (timelineLike && monthIdx + 1 < months.length) {
            crossMonth(monthIdx + 1, false);
        } else if (searchMore) {
            var at = index + 1;
            searchNext(function () { if (at < root.items.length) { root.index = at; root.moved(); } });
        }
    }

    function prevPhoto() {
        if (zoom > 1) { pan(-1, 0); return; }
        if (index > 0) { index--; moved(); return; }
        if (timelineLike && monthIdx > 0) crossMonth(monthIdx - 1, true);
    }

    // Moves the viewer to the first or last photo of month i. A month not
    // loaded yet empties the viewer until it arrives.
    function crossMonth(i, toLast) {
        var key = months[i].key;
        var land = function () {
            root.index = toLast ? Math.max(0, root.items.length - 1) : 0;
            root.moved();
        };
        if (monthItems[key]) { loadMonth(i, toLast ? -1 : 0); land(); return; }
        items = [];
        index = 0;
        loadMonth(i, toLast ? -1 : 0);
        waitMonth.target = key;
        waitMonth.mine = gen;
        waitMonth.land = land;
        waitMonth.start();
    }

    Timer {
        id: waitMonth
        property string target: ""
        property int mine: 0
        property var land: null
        interval: 50
        repeat: true
        onTriggered: {
            if (root.gen !== mine && !root.monthItems[target]) { stop(); return; }
            if (root.monthItems[target]) { stop(); land(); }
        }
    }

    // Visible part of the photo, as fractions of the whole, at this zoom.
    function windowW() { return fitW > 0 ? Math.min(1, viewWidth / (fitW * zoom)) : 1; }
    function windowH() { return fitH > 0 ? Math.min(1, viewHeight / (fitH * zoom)) : 1; }

    function clampCentre() {
        var hw = windowW() / 2, hh = windowH() / 2;
        cx = Math.max(hw, Math.min(1 - hw, cx));
        cy = Math.max(hh, Math.min(1 - hh, cy));
    }

    function setZoom(z) {
        zoom = Math.max(1, Math.min(4, z));
        if (zoom === 1) { cx = 0.5; cy = 0.5; } else clampCentre();
    }

    // Moves a zoomed view by half its width or height.
    function pan(dx, dy) {
        cx += dx * windowW() / 2;
        cy += dy * windowH() / 2;
        clampCentre();
    }

    // A tap on a zoomed photo centres the view on that point.
    function centreOn(px, py, w, h) {
        var x0 = cx - windowW() / 2, y0 = cy - windowH() / 2;
        cx = x0 + (px / w) * windowW();
        cy = y0 + (py / h) * windowH();
        clampCentre();
    }

    function loadInfo() {
        var id = current ? current.id : "";
        if (!id) return;
        request("GET", "/local/info?id=" + id, null, function (err, data) {
            if (!root.current || root.current.id !== id) return;
            root.info = err ? { rows: [{ k: "Erreur", v: err.message }] } : data;
        });
    }

    function toggleInfo() {
        showInfo = !showInfo;
        if (showInfo && !info) loadInfo();
    }

    function setSleep() {
        var it = current;
        busySleep = true;
        request("POST", "/local/sleep", { action: "set", id: it.id, date: it.date || "" }, function (err, data) {
            root.busySleep = false;
            root.confirmSleep = false;
            root.notice = err ? err.message : "Écran de veille changé. L'original se remet depuis Compte.";
            root.refreshLink();
        });
    }

    function restoreSleep() {
        busySleep = true;
        request("POST", "/local/sleep", { action: "restore" }, function (err, data) {
            root.busySleep = false;
            root.notice = err ? err.message : "Écran de veille d'origine remis.";
            root.refreshLink();
        });
    }

    function unpair() {
        request("POST", "/local/unpair", null, function (err) {
            if (!err) { root.phase = "pairing"; root.pollLink(); }
        });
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
                var start = c;
                while (c < n && q.isDark(r, c)) c++;
                runs.push({ r: r, c: start, len: c - start });
            }
        }
        return { n: n, runs: runs };
    }

    Component.onCompleted: pollLink()

    // Progress of the offline copies, while something is downloading.
    Timer {
        interval: 5000
        repeat: true
        running: root.phase === "ready" && root.visible && root.busyPins()
        onTriggered: root.refreshPins()
    }

    Timer {
        interval: 1500
        repeat: true
        running: root.phase !== "ready"
        onTriggered: root.pollLink()
    }
    Timer {
        interval: 6000
        running: root.notice !== ""
        onTriggered: root.notice = ""
    }

    // ---- Content ------------------------------------------------------

    Item {
        id: content
        width: root.contentWidth
        height: parent.height
        clip: true

        // Header: what is shown and where in it.
        Item {
            id: header
            width: parent.width
            height: root.headerHeight
            visible: root.phase === "ready"
            Text {
                id: headerTitle
                x: root.margin
                width: Math.min(implicitWidth, parent.width * 0.5)
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: root.title()
                color: "black"
                font.family: "Noto Serif"
                font.bold: true
                font.pixelSize: Math.round(34 * root.u)
            }
            Text {
                anchors.right: parent.right
                anchors.rightMargin: root.margin
                anchors.verticalCenter: parent.verticalCenter
                // What the title leaves.
                width: parent.width - headerTitle.width - 3 * root.margin
                horizontalAlignment: Text.AlignRight
                elide: Text.ElideLeft
                text: root.loading ? "Chargement..." : [root.where(), root.syncNote()].filter(function (t) { return t !== ""; }).join("  ·  ")
                font.bold: root.offline
                color: "#333"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * root.u)
            }
            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: Math.max(2, Math.round(3 * root.u)); color: "black" }
        }

        // Grid of an album, a person, a month of the timeline or a search.
        Grid {
            id: grid
            visible: root.phase === "ready" && root.view === "grid" && !root.viewing
            x: root.margin
            y: root.headerHeight + root.margin
            columns: root.cols
            spacing: root.gap
            Repeater {
                model: grid.visible ? Math.max(0, Math.min(root.per, root.items.length - root.page * root.per)) : 0
                Item {
                    id: tile
                    readonly property int at: root.page * root.per + index
                    readonly property var item: root.items[at]
                    width: root.cell
                    height: root.cell
                    Rectangle { anchors.fill: parent; color: "#eee"; visible: thumb.status !== Image.Ready }
                    Image {
                        id: thumb
                        source: tile.item ? root.img("thumb", tile.item.id, root.cell, root.cell) : ""
                        asynchronous: true
                        smooth: false
                    }
                    Rectangle {
                        visible: tile.item && tile.item.video === true
                        x: Math.round(6 * root.u)
                        y: parent.height - height - Math.round(6 * root.u)
                        width: vtext.implicitWidth + Math.round(12 * root.u)
                        height: Math.round(28 * root.u)
                        color: "black"
                        Text {
                            id: vtext
                            anchors.centerIn: parent
                            text: tile.item && tile.item.length ? "VIDEO " + tile.item.length : "VIDEO"
                            color: "white"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(15 * root.u)
                        }
                    }
                    TapArea {
                        anchors.fill: parent
                        slop: 40 * root.u
                        onTapped: root.openViewer(tile.at)
                    }
                }
            }
        }

        // Album list: two columns of rows with the cover on the left.
        Item {
            id: albumList
            visible: root.phase === "ready" && root.view === "albums" && !root.viewing
            x: root.margin
            y: root.headerHeight + root.margin / 2
            width: parent.width - 2 * root.margin
            Repeater {
                model: albumList.visible ? Math.max(0, Math.min(root.albumsPer, root.albums.length - root.listPage * root.albumsPer)) : 0
                Item {
                    id: arow
                    readonly property var album: root.albums[root.listPage * root.albumsPer + index]
                    readonly property real cover: root.coverSize
                    readonly property bool kept: !!album && root.pinned("album", album.id)
                    // Offline, an album that was not kept may not open.
                    opacity: root.offline && !kept ? 0.4 : 1
                    x: index < root.albumRowsPerCol ? 0 : albumList.width / 2 + root.gap
                    y: (index % root.albumRowsPerCol) * root.albumRow
                    width: albumList.width / 2 - root.gap
                    height: root.albumRow
                    Rectangle { x: 0; y: Math.round(10 * root.u); width: arow.cover; height: arow.cover; color: "#eee" }
                    Image {
                        y: Math.round(10 * root.u)
                        source: arow.album && arow.album.thumb ? root.img("thumb", arow.album.thumb, arow.cover, arow.cover) : ""
                        asynchronous: true
                        smooth: false
                    }
                    Column {
                        x: arow.cover + Math.round(18 * root.u)
                        width: parent.width - x
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(4 * root.u)
                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: arow.album ? arow.album.name : ""
                            textFormat: Text.PlainText
                            color: "black"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(26 * root.u)
                        }
                        Row {
                            width: parent.width
                            spacing: Math.round(10 * root.u)
                            Rectangle {
                                visible: arow.kept
                                width: keptText.implicitWidth + Math.round(12 * root.u)
                                height: keptText.implicitHeight + Math.round(2 * root.u)
                                color: "black"
                                Text {
                                    id: keptText
                                    anchors.centerIn: parent
                                    text: "HORS LIGNE"
                                    color: "white"
                                    font.family: "Noto Sans"
                                    font.bold: true
                                    font.pixelSize: Math.round(15 * root.u)
                                }
                            }
                            Text {
                                width: parent.width - (arow.kept ? keptText.implicitWidth + Math.round(22 * root.u) : 0)
                                elide: Text.ElideRight
                                text: arow.album ? arow.album.count + " éléments" + (arow.album.shared ? "  ·  partagé" : "")
                                      + (root.offline && !arow.kept ? "  ·  pas en cache" : "") : ""
                                color: "#333"
                                font.family: "Noto Sans"
                                font.bold: root.offline && !arow.kept
                                font.pixelSize: Math.round(20 * root.u)
                            }
                        }
                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: !arow.album || !arow.album.start ? "" : arow.album.start === arow.album.end ? arow.album.start : arow.album.start + " au " + arow.album.end
                            color: "#555"
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(19 * root.u)
                        }
                    }
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#bbb" }
                    TapArea {
                        anchors.fill: parent
                        slop: 40 * root.u
                        onTapped: root.openCollection({ kind: "album", id: arow.album.id, title: arow.album.name, cover: arow.album.thumb || "" }, true)
                    }
                }
            }
        }

        // People: faces with their names.
        Grid {
            id: peopleGrid
            visible: root.phase === "ready" && root.view === "people" && !root.viewing
            x: root.margin
            y: root.headerHeight + root.margin
            columns: root.cols
            spacing: root.gap
            Repeater {
                model: peopleGrid.visible ? Math.max(0, Math.min(root.peoplePer, root.people.length - root.listPage * root.peoplePer)) : 0
                Item {
                    id: face
                    readonly property var person: root.people[root.listPage * root.peoplePer + index]
                    opacity: root.offline && !(person && root.pinned("person", person.id)) ? 0.4 : 1
                    width: root.cell
                    height: root.cell + root.nameHeight
                    Rectangle { width: root.cell; height: root.cell; color: "#eee" }
                    Image {
                        source: face.person ? root.img("person", face.person.id, root.cell, root.cell) : ""
                        asynchronous: true
                        smooth: false
                    }
                    Text {
                        y: root.cell + Math.round(4 * root.u)
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        elide: Text.ElideRight
                        text: face.person && face.person.name ? face.person.name : "Sans nom"
                        textFormat: Text.PlainText
                        color: face.person && face.person.name ? "black" : "#777"
                        font.family: "Noto Sans"
                        font.bold: !!(face.person && face.person.name)
                        font.pixelSize: Math.round(21 * root.u)
                    }
                    TapArea {
                        anchors.fill: parent
                        slop: 40 * root.u
                        onTapped: root.openCollection({ kind: "person", id: face.person.id, title: face.person.name || "Personne sans nom" }, true)
                    }
                }
            }
        }

        // Month index of the open collection.
        Item {
            id: monthList
            visible: root.phase === "ready" && root.view === "months" && !root.viewing
            x: root.margin
            y: root.headerHeight + root.margin / 2
            width: parent.width - 2 * root.margin
            // Columns are balanced on the last page.
            readonly property int perCol: Math.min(root.monthsPer / 3, Math.ceil(Math.min(root.monthsPer, root.months.length - root.monthsPage * root.monthsPer) / 3))
            Repeater {
                model: monthList.visible ? Math.max(0, Math.min(root.monthsPer, root.months.length - root.monthsPage * root.monthsPer)) : 0
                Rectangle {
                    id: mrow
                    readonly property int at: root.monthsPage * root.monthsPer + index
                    readonly property var m: root.months[at]
                    readonly property bool on: at === root.monthIdx
                    x: Math.floor(index / monthList.perCol) * (monthList.width / 3)
                    y: (index % monthList.perCol) * root.monthRow
                    width: monthList.width / 3 - root.gap
                    height: root.monthRow
                    color: on ? "black" : "white"
                    Text {
                        x: Math.round(14 * root.u)
                        anchors.verticalCenter: parent.verticalCenter
                        text: mrow.m ? root.monthLabel(mrow.m.key) : ""
                        color: mrow.on ? "white" : "black"
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(24 * root.u)
                    }
                    Text {
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(14 * root.u)
                        anchors.verticalCenter: parent.verticalCenter
                        text: mrow.m ? mrow.m.count : ""
                        color: mrow.on ? "white" : "#444"
                        font.family: "Noto Mono"
                        font.pixelSize: Math.round(22 * root.u)
                    }
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#bbb" }
                    TapArea {
                        anchors.fill: parent
                        slop: 40 * root.u
                        onTapped: root.pickMonth(mrow.at)
                    }
                }
            }
        }

        // Offline copies: a status block, then one row per kept collection.
        Item {
            id: pinView
            visible: root.phase === "ready" && root.view === "pinned" && !root.viewing
            x: root.margin
            y: root.headerHeight
            width: parent.width - 2 * root.margin
            height: parent.height - y
            Column {
                y: Math.round(14 * root.u)
                width: parent.width
                spacing: Math.round(10 * root.u)
                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: root.pinList.length === 0 ? "" : root.pinsSummary()
                    color: "black"
                    font.family: "Noto Sans"
                    font.bold: root.busyPins()
                    font.pixelSize: Math.round(22 * root.u)
                }
                // Storage used against the cap, in twentieths.
                Rectangle {
                    visible: root.pinCap > 0
                    width: parent.width
                    height: Math.round(16 * root.u)
                    border.width: Math.max(1, Math.round(2 * root.u))
                    border.color: "black"
                    Rectangle {
                        height: parent.height
                        width: parent.width * Math.min(1, Math.ceil(20 * root.pinTotal / Math.max(1, root.pinCap)) / 20)
                        color: "#555"
                    }
                }
            }
            Repeater {
                model: pinView.visible ? Math.max(0, Math.min(root.pinsPer, root.pinList.length - root.listPage * root.pinsPer)) : 0
                Item {
                    id: prow
                    readonly property var p: root.pinList[root.listPage * root.pinsPer + index]
                    y: root.pinTop + index * root.pinRow
                    width: pinView.width
                    height: root.pinRow
                    Rectangle { x: 0; y: Math.round(10 * root.u); width: root.coverSize; height: root.coverSize; color: "#eee" }
                    Image {
                        y: Math.round(10 * root.u)
                        source: !prow.p ? "" : prow.p.kind === "person" ? root.img("person", prow.p.id, root.coverSize, root.coverSize)
                                : prow.p.cover ? root.img("thumb", prow.p.cover, root.coverSize, root.coverSize) : ""
                        asynchronous: true
                        smooth: false
                    }
                    Column {
                        x: root.coverSize + Math.round(18 * root.u)
                        width: parent.width - x
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(6 * root.u)
                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: prow.p ? prow.p.title || (prow.p.kind === "person" ? "Personne sans nom" : "Album") : ""
                            textFormat: Text.PlainText
                            color: "black"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(26 * root.u)
                        }
                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: prow.p ? (prow.p.kind === "person" ? "personne" : "album") + "  ·  " + prow.p.count + " éléments  ·  " + root.sizeLabel(prow.p.bytes) : ""
                            color: "#333"
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(20 * root.u)
                        }
                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: prow.p ? root.pinStatus(prow.p) : ""
                            textFormat: Text.PlainText
                            color: "black"
                            font.family: "Noto Sans"
                            font.bold: !!prow.p && prow.p.state !== "done"
                            font.pixelSize: Math.round(20 * root.u)
                        }
                        // Photos complete, in twentieths, so that the bar
                        // redraws rarely.
                        Rectangle {
                            visible: !!prow.p && prow.p.count > 0 && prow.p.done < prow.p.count
                            width: parent.width
                            height: Math.round(10 * root.u)
                            border.width: 1
                            border.color: "black"
                            Rectangle {
                                height: parent.height
                                width: prow.p && prow.p.count > 0 ? parent.width * Math.floor(20 * prow.p.done / prow.p.count) / 20 : 0
                                color: "black"
                            }
                        }
                    }
                    Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#bbb" }
                    TapArea {
                        anchors.fill: parent
                        slop: 40 * root.u
                        onTapped: root.openCollection({ kind: prow.p.kind, id: prow.p.id, title: prow.p.title, cover: prow.p.cover }, true)
                    }
                }
            }
        }

        // Asked before removing the open collection from the offline copy;
        // the answers are in the rail.
        Rectangle {
            visible: root.phase === "ready" && root.confirmUnpin && !root.viewing
            anchors.centerIn: parent
            width: parent.width - Math.round(120 * root.u)
            height: unpinCol.implicitHeight + Math.round(60 * root.u)
            color: "white"
            border.width: Math.max(2, Math.round(3 * root.u))
            border.color: "black"
            MouseArea { anchors.fill: parent }
            Column {
                id: unpinCol
                x: Math.round(30 * root.u)
                y: Math.round(30 * root.u)
                width: parent.width - 2 * x
                spacing: Math.round(18 * root.u)
                readonly property var p: root.confirmUnpin ? root.pinOf(root.coll) : null
                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: "Retirer « " + root.coll.title + " » du hors ligne ?"
                    textFormat: Text.PlainText
                    color: "black"
                    font.family: "Noto Serif"
                    font.bold: true
                    font.pixelSize: Math.round(30 * root.u)
                }
                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: (unpinCol.p ? "Libère environ " + root.sizeLabel(unpinCol.p.bytes) + " sur la tablette. " : "")
                          + "Rien ne change dans Immich. Répondez avec Retirer ou Annuler, dans la barre de droite."
                    color: "#333"
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(22 * root.u)
                }
            }
        }

        // Account: who the tablet is paired as, and the sleep screen.
        Column {
            visible: root.phase === "ready" && root.view === "account" && !root.viewing
            x: Math.round(40 * root.u)
            y: root.headerHeight + Math.round(40 * root.u)
            width: parent.width - 2 * x
            spacing: Math.round(18 * root.u)
            Text {
                width: parent.width
                wrapMode: Text.Wrap
                text: "Connectée à " + (root.link.server || "") + " en tant que " + (root.link.user || "?") + (root.link.email ? " (" + root.link.email + ")" : "") + "."
                textFormat: Text.PlainText
                color: "black"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * root.u)
            }
            Text {
                width: parent.width
                wrapMode: Text.Wrap
                text: "La tablette ne fait que lire dans Immich. Pour lui retirer l'accès, supprimez sa clé d'API dans Immich (Paramètres du compte, Clés d'API) ou désappairez-la ici. Désappairer efface aussi tout ce qui est gardé hors ligne."
                color: "#333"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * root.u)
            }
            Btn { unit: root.u; label: "Désappairer cette tablette"; onTapped: root.unpair() }
            Item { width: 1; height: Math.round(30 * root.u) }
            Text {
                text: "Écran de veille"
                color: "black"
                font.family: "Noto Serif"
                font.bold: true
                font.pixelSize: Math.round(30 * root.u)
            }
            Text {
                width: parent.width
                wrapMode: Text.Wrap
                readonly property var sl: root.link.sleep || ({})
                text: sl.custom ? "Une photo" + (sl.date ? " du " + sl.date : "") + " sert d'écran de veille. L'original est gardé et peut être remis."
                    : sl.backup ? "L'écran de veille d'origine est en place."
                    : "L'écran de veille d'origine est en place. Ouvrez une photo et touchez Veille pour la mettre à sa place ; l'original est gardé avant."
                color: "#333"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * root.u)
            }
            Btn {
                unit: root.u
                label: root.busySleep ? "En cours..." : "Remettre l'écran de veille d'origine"
                dim: root.busySleep || !(root.link.sleep && root.link.sleep.custom)
                onTapped: root.restoreSleep()
            }
        }

        // Search keyboard.
        Keyboard {
            id: keys
            visible: root.phase === "ready" && root.view === "keys" && !root.viewing
            unit: root.u
            width: parent.width
            anchors.bottom: parent.bottom
            prompt: "Recherche"
            onAccepted: (text) => root.runSearch(text)
            onCancelled: root.show("timeline")
            onVisibleChanged: if (visible) text = root.query
        }
        Text {
            visible: keys.visible
            x: Math.round(40 * root.u)
            y: root.headerHeight + Math.round(40 * root.u)
            width: parent.width - 2 * x
            wrapMode: Text.Wrap
            text: "La recherche intelligente trouve les photos par ce qu'elles montrent : « plage au coucher du soleil », « voiture rouge », « gâteau d'anniversaire ». Elle lit aussi le texte dans les photos. Elle demande le réseau."
            color: "#333"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * root.u)
        }

        // Empty and error states.
        Text {
            visible: root.phase === "ready" && !root.viewing && !root.loading && (root.error !== "" || root.emptyText() !== "")
            x: Math.round(40 * root.u)
            y: root.headerHeight + Math.round(60 * root.u)
            width: parent.width - 2 * x
            wrapMode: Text.Wrap
            text: root.error !== "" ? root.error : root.emptyText()
            textFormat: Text.PlainText
            color: "black"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * root.u)
        }

        // Viewer: the photo fitted under the header, or a zoomed part of it.
        Item {
            id: viewer
            visible: root.phase === "ready" && root.viewing
            y: root.headerHeight
            width: root.viewWidth
            height: root.viewHeight
            Image {
                id: photo
                anchors.centerIn: parent
                asynchronous: true
                smooth: false
                cache: false
                source: root.current ? root.img("view", root.current.id, root.viewWidth, root.viewHeight,
                        root.zoom > 1 ? "&z=" + root.zoom + "&cx=" + root.cx.toFixed(3) + "&cy=" + root.cy.toFixed(3) : "") : ""
                onStatusChanged: {
                    if (status === Image.Ready && root.zoom === 1) {
                        root.fitW = implicitWidth;
                        root.fitH = implicitHeight;
                    }
                }
            }
            Text {
                anchors.centerIn: parent
                visible: photo.status !== Image.Ready
                text: photo.status !== Image.Error ? "Chargement..."
                    : root.offline ? "Cette photo n'est pas sur la tablette." : "Impossible de charger cette photo."
                color: "#555"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * root.u)
            }
            // Neighbours rendered ahead, so that the next swipe is quick.
            Image {
                visible: false
                asynchronous: true
                cache: false
                source: root.viewing && root.zoom === 1 && root.index + 1 < root.items.length
                        ? root.img("view", root.items[root.index + 1].id, root.viewWidth, root.viewHeight) : ""
            }
            Image {
                visible: false
                asynchronous: true
                cache: false
                source: root.viewing && root.zoom === 1 && root.index > 0
                        ? root.img("view", root.items[root.index - 1].id, root.viewWidth, root.viewHeight) : ""
            }
            TapArea {
                anchors.fill: parent
                slop: 40 * root.u
                onTapped: {
                    if (root.zoom > 1) {
                        var p = mapToItem(photo, mouseX, mouseY);
                        if (p.x >= 0 && p.y >= 0 && p.x <= photo.width && p.y <= photo.height)
                            root.centreOn(p.x, p.y, photo.width, photo.height);
                    } else {
                        root.toggleInfo();
                    }
                }
            }

            // Metadata, over the bottom of the photo.
            Rectangle {
                visible: root.showInfo
                anchors.bottom: parent.bottom
                width: parent.width
                height: infoCol.implicitHeight + Math.round(36 * root.u)
                color: "white"
                Rectangle { width: parent.width; height: Math.max(2, Math.round(3 * root.u)); color: "black" }
                Column {
                    id: infoCol
                    x: Math.round(24 * root.u)
                    y: Math.round(20 * root.u)
                    width: parent.width - 2 * x
                    spacing: Math.round(6 * root.u)
                    Text {
                        visible: !root.info
                        text: "Chargement des détails..."
                        color: "#555"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * root.u)
                    }
                    Repeater {
                        model: root.info ? root.info.rows : []
                        Row {
                            width: infoCol.width
                            Text {
                                width: Math.round(170 * root.u)
                                text: modelData.k
                                color: "#444"
                                font.family: "Noto Sans"
                                font.pixelSize: Math.round(22 * root.u)
                            }
                            Text {
                                width: parent.width - Math.round(170 * root.u)
                                wrapMode: Text.Wrap
                                maximumLineCount: 4
                                elide: Text.ElideRight
                                text: modelData.v
                                textFormat: Text.PlainText
                                color: "black"
                                font.family: "Noto Sans"
                                font.bold: true
                                font.pixelSize: Math.round(22 * root.u)
                            }
                        }
                    }
                }
            }

            // Confirmation before replacing the sleep screen.
            Rectangle {
                visible: root.confirmSleep
                anchors.centerIn: parent
                width: parent.width - Math.round(120 * root.u)
                height: sleepCol.implicitHeight + Math.round(60 * root.u)
                color: "white"
                border.width: Math.max(2, Math.round(3 * root.u))
                border.color: "black"
                MouseArea { anchors.fill: parent }
                Column {
                    id: sleepCol
                    x: Math.round(30 * root.u)
                    y: Math.round(30 * root.u)
                    width: parent.width - 2 * x
                    spacing: Math.round(18 * root.u)
                    Text {
                        width: parent.width
                        wrapMode: Text.Wrap
                        text: "Mettre cette photo en écran de veille ?"
                        color: "black"
                        font.family: "Noto Serif"
                        font.bold: true
                        font.pixelSize: Math.round(30 * root.u)
                    }
                    Text {
                        width: parent.width
                        wrapMode: Text.Wrap
                        text: "Elle remplit l'écran, recadrée sur son centre. L'écran de veille d'origine est gardé sur la tablette et se remet depuis Compte."
                        color: "#333"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * root.u)
                    }
                    Row {
                        spacing: Math.round(16 * root.u)
                        Btn { unit: root.u; label: "Annuler"; dim: root.busySleep; onTapped: root.confirmSleep = false }
                        Btn { unit: root.u; active: true; label: root.busySleep ? "En cours..." : "Mettre en veille"; dim: root.busySleep; onTapped: root.setSleep() }
                    }
                }
            }
        }

        // Notices, over the bottom of whatever is shown.
        Rectangle {
            visible: root.notice !== ""
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * root.u)
            anchors.horizontalCenter: parent.horizontalCenter
            width: Math.min(parent.width - Math.round(80 * root.u), noticeText.implicitWidth + Math.round(48 * root.u))
            height: noticeText.implicitHeight + Math.round(28 * root.u)
            color: "black"
            Text {
                id: noticeText
                anchors.centerIn: parent
                width: Math.min(implicitWidth, parent.width - Math.round(48 * root.u))
                wrapMode: Text.Wrap
                text: root.notice
                textFormat: Text.PlainText
                color: "white"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * root.u)
            }
        }

        // Starting and pairing.
        Column {
            id: pairing
            visible: root.phase !== "ready"
            x: Math.round(60 * root.u)
            y: Math.round(80 * root.u)
            width: parent.width - 2 * x
            spacing: Math.round(24 * root.u)
            readonly property var code: root.phase === "pairing" ? root.qrRuns(root.link.pair_url || "") : ({ n: 0, runs: [] })
            readonly property real cell: code.n ? Math.floor(760 * root.u / (code.n + 8)) : 0
            Text {
                text: "Immich"
                color: "black"
                font.family: "Noto Serif"
                font.bold: true
                font.pixelSize: Math.round(56 * root.u)
            }
            Text {
                width: parent.width
                wrapMode: Text.Wrap
                text: root.phase === "starting" ? "Démarrage du service compagnon..."
                    : root.link.pair_url ? "Scannez ce code avec votre téléphone, sur le même Wi-Fi que la tablette. La page ouverte explique comment créer une clé d'API Immich en lecture seule et l'envoyer à la tablette."
                    : "La tablette n'a pas d'adresse Wi-Fi. Connectez-la au même réseau que votre téléphone pour l'appairer."
                color: "black"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * root.u)
            }
            Rectangle {
                visible: pairing.code.n > 0
                width: (pairing.code.n + 8) * pairing.cell
                height: width
                color: "white"
                border.width: 1
                border.color: "#ccc"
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
            Text {
                visible: !!root.link.pair_url && root.phase === "pairing"
                width: parent.width
                wrapMode: Text.WrapAnywhere
                text: root.link.pair_url || ""
                color: "#333"
                font.family: "Noto Mono"
                font.pixelSize: Math.round(22 * root.u)
            }
        }
    }

    function title() {
        if (viewing) return coll.kind === "search" ? "« " + query + " »" : coll.title + (month ? " · " + monthLabel(month.key) : "");
        if (view === "albums") return "Albums";
        if (view === "pinned") return "Hors ligne";
        if (view === "people") return "Personnes";
        if (view === "keys") return "Recherche";
        if (view === "account") return "Compte";
        if (view === "months") return coll.title + " · mois";
        if (coll.kind === "search") return "« " + query + " »";
        return coll.title + (month ? " · " + monthLabel(month.key) : "");
    }

    function where() {
        if (viewing) {
            var it = current;
            var z = zoom > 1 ? "  ·  zoom x" + zoom : "";
            return (it && it.date ? it.date + "  ·  " : "") + (index + 1) + " / " + items.length + z;
        }
        if (view === "albums") return albums.length + " albums  ·  page " + (listPage + 1) + "/" + Math.max(1, Math.ceil(albums.length / albumsPer));
        if (view === "people") return people.length + " personnes  ·  page " + (listPage + 1) + "/" + Math.max(1, Math.ceil(people.length / peoplePer));
        if (view === "pinned") return sizeLabel(pinTotal) + " sur " + sizeLabel(pinCap) + "  ·  page " + (listPage + 1) + "/" + Math.max(1, Math.ceil(pinList.length / pinsPer));
        if (view === "months") return months.length + " mois  ·  " + total + " éléments";
        if (view === "grid" && coll.kind === "search") return items.length + (searchMore ? "+" : "") + " résultats  ·  page " + (page + 1) + "/" + pageCount;
        if (view === "grid") return items.length + " éléments  ·  page " + (page + 1) + "/" + pageCount + pinNote();
        return "";
    }

    function syncNote() {
        if (synced === "") return "";
        return offline ? (simulated ? "hors ligne simulé · " : "hors ligne · ") + synced : "synchro " + synced;
    }

    function emptyText() {
        if (loading) return "";
        if (view === "grid" && coll.kind === "search" && items.length === 0 && query !== "") return "Rien trouvé pour « " + query + " ».";
        if (view === "grid" && coll.kind !== "search" && months.length === 0) return "Pas encore de photos ici.";
        if (view === "albums" && albums.length === 0) return "Aucun album.";
        if (view === "pinned" && pinList.length === 0) return "Rien n'est gardé hors ligne. Ouvrez un album ou une personne et touchez Télécharger dans la barre de droite : ses photos se téléchargent en arrière-plan et s'ouvrent ensuite sans réseau.";
        if (view === "people" && people.length === 0) return "Personne. Immich trouve les visages une fois ses tâches d'apprentissage automatique passées.";
        return "";
    }

    // ---- Rail ---------------------------------------------------------

    Rectangle {
        id: rail
        x: root.contentWidth
        width: root.railWidth
        height: parent.height
        color: "white"
        Rectangle { width: Math.max(2, Math.round(3 * root.u)); height: parent.height; color: "black" }

        readonly property bool ready: root.phase === "ready"
        // Four action slots whose labels follow the view; an empty slot
        // keeps its place so that the buttons below never move.
        // Zoom and the sleep screen need the full image from Immich.
        readonly property bool online: !root.offline
        readonly property bool pinnable: root.coll.kind === "album" || root.coll.kind === "person"
        readonly property var actions: !ready ? []
            : root.viewing ? [["Infos", root.showInfo, true], ["Agrandir", false, root.zoom < 4 && online], ["Réduire", false, root.zoom > 1], ["Veille", root.confirmSleep, !root.busySleep && online]]
            // Remove sits where the toggle was not, so a double tap cancels.
            : root.confirmUnpin ? [["Retirer", true, true], null, ["Annuler", false, true]]
            : root.view === "grid" && pinnable ? [["Mois", false, root.months.length > 0], ["Actualiser", false, !root.loading],
                                                   root.pinOf(root.coll) ? ["Téléchargé", true, true] : ["Télécharger", false, root.months.length > 0 && online]]
            : root.view === "grid" && root.coll.kind !== "search" ? [["Mois", false, root.months.length > 0], ["Actualiser", false, !root.loading]]
            : root.view === "grid" ? [["Nouvelle", false, true], ["Actualiser", false, !root.loading]]
            : root.view === "months" ? [["Mois", true, true]]
            : root.view === "albums" || root.view === "people" ? [["Actualiser", false, !root.loading]]
            : root.view === "pinned" ? [["Actualiser", false, root.pinList.length > 0], [root.pinsPaused ? "Reprendre" : "Pause", root.pinsPaused, root.pinList.length > 0]]
            : []

        function act(label) {
            if (label === "Infos") root.toggleInfo();
            else if (label === "Agrandir") root.setZoom(root.zoom + 1);
            else if (label === "Réduire") root.setZoom(root.zoom - 1);
            else if (label === "Veille") root.confirmSleep = !root.confirmSleep;
            else if (label === "Mois") root.openMonths();
            else if (label === "Actualiser") root.reload();
            else if (label === "Nouvelle") { root.push(); root.view = "keys"; }
            else if (label === "Télécharger" || label === "Téléchargé") root.togglePin();
            else if (label === "Retirer") root.unpin();
            else if (label === "Annuler") root.confirmUnpin = false;
            else if (label === "Pause" || label === "Reprendre") root.pinRequest({ action: label === "Pause" ? "pause" : "resume" });
        }

        RailButton {
            visible: rail.ready
            anchors.horizontalCenter: parent.horizontalCenter
            y: Math.round(24 * root.u)
            s: root.u
            text: "Compte"
            selected: root.section === "account"
            onClicked: root.show("account")
        }

        Column {
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(28 * root.u)
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: Math.round(10 * root.u)

            Repeater {
                model: rail.ready ? [["timeline", "Chronologie"], ["albums", "Albums"], ["people", "Personnes"], ["search", "Recherche"], ["pinned", "Hors ligne"]] : []
                RailButton {
                    s: root.u
                    textSize: 24
                    text: modelData[1]
                    selected: root.section === modelData[0]
                    onClicked: { root.starting = false; root.show(modelData[0]); }
                }
            }
            Item { width: 1; height: Math.round(14 * root.u); visible: rail.ready }
            Repeater {
                model: rail.ready ? 4 : 0
                RailButton {
                    readonly property var a: index < rail.actions.length ? rail.actions[index] : null
                    s: root.u
                    opacity: a ? (a[2] ? 1 : 0.3) : 0
                    text: a ? a[0] : ""
                    textSize: 24
                    selected: !!(a && a[1])
                    onClicked: if (a && a[2]) rail.act(a[0])
                }
            }
            Item { width: 1; height: Math.round(14 * root.u); visible: rail.ready }
            RailButton { visible: rail.ready; s: root.u; text: "Précédent"; enabled: root.canPrev(); onClicked: root.prev() }
            RailButton { visible: rail.ready; s: root.u; text: "Suivant"; enabled: root.canNext(); onClicked: root.next() }
            RailButton { visible: rail.ready; s: root.u; text: "Retour"; enabled: root.viewing || root.trail.length > 0 || root.confirmSleep || root.confirmUnpin; onClicked: root.back() }
            RailButton { s: root.u; text: "Fermer"; onClicked: root.close() }
        }
    }

    // ---- Gestures -----------------------------------------------------

    SwipeArea {
        anchors.fill: parent
        minTravel: 150 * root.u
        minDrag: 60 * root.u
        edge: 120 * root.u
        closeTravel: 400 * root.u
        onSwipedLeft: root.next()
        onSwipedRight: {
            if (root.canPrev()) root.prev();
            else root.back();
        }
        onDragged: (distance) => {
            if (root.viewing && root.zoom > 1) root.pan(0, distance > 0 ? 1 : -1);
            else if (root.viewing) return;
            else if (distance > 0) root.next();
            else root.prev();
        }
        onSwipedUpFromBottom: root.close()
    }
}
