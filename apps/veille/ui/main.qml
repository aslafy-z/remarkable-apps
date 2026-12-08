import QtQuick 2.15
import net.asivery.AppLoad 1.0
import "Fmt.js" as Fmt

// Veille: a tech-watch reader for AppLoad. This file owns the state and the
// exchange with the backend; the views only draw it.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and,
// for what the screen waits for, a "req" number that the backend echoes;
// answers to an older request are dropped. Events carry "ev": ready,
// edition, list, doc (a document in slices), image, error, story (one
// story's state changed), status, editionReady, discover, sources and
// source.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    property alias endpoint: appload

    // "une", "section", "saved", "reader", "discover" or "status".
    property string view: "une"
    // List view the reader returns to.
    property string listView: "une"
    // "" or the open panel: "row", "sections", "avis", "candidate",
    // "source", "filter".
    property string panel: ""
    property var panelRow: null
    property var panelItem: null
    property bool confirmRemove: false

    property int requestId: 0
    property bool backendSeen: false
    property int startAttempts: 0
    property string message: ""

    // La Une.
    property var edition: []
    property var counts: ({})
    property string editionDate: ""
    property real syncedAt: 0
    property bool editionOffline: false
    property bool editionLoaded: false
    property bool llm: false
    // Show the next edition as soon as it is ready (first load, or the
    // reader tapped Actualiser).
    property bool wantEdition: false
    property bool editionPending: false

    // A section list, and "À lire".
    property string section: ""
    property var sectionRows: []
    property bool sectionLoading: false
    property var savedRows: []
    property int savedCount: 0

    property var status: ({})

    // Discovery.
    property var candidates: []
    property var followed: []
    property var added: ({})
    property var notes: ({})
    property real minedAt: 0
    property int minedPosts: 0
    property bool mining: false
    property string mineMsg: ""
    property bool discoverLoading: false

    // Story open in the reader.
    property var story: null
    property string readerMode: "article"
    property string docTitle: ""
    property string docSource: ""
    property bool docOffline: false
    property real docSyncedAt: 0
    property bool docBusy: false
    property string docError: ""
    property var pendingBlocks: []
    property bool docReceived: false
    property var imageRows: ({})
    property var imagePaths: ({})
    property bool anyShut: false
    property bool inComments: false
    readonly property int layoutBatch: 30

    readonly property bool offline: !!status.offline || editionOffline
    readonly property string syncText: Fmt.syncLabel(!!status.syncing, offline, status.lastSync || syncedAt)
    readonly property string readinessText: {
        if (status.prefetching)
            return "stockage " + status.preDone + "/" + status.preTotal;
        if (!status.uneTotal)
            return "";
        return "hors ligne prêt · " + status.uneStored + "/" + status.uneTotal;
    }

    anchors.fill: parent
    color: "white"

    function send(payload) {
        requestId += 1;
        payload.req = requestId;
        appload.sendMessage(1, JSON.stringify(payload));
    }

    function sendSide(payload) {
        appload.sendMessage(1, JSON.stringify(payload));
    }

    function say(text) {
        message = text;
    }

    // Entries of La Une: a header per section, then its stories.
    function editionEntries() {
        const out = [];
        for (const sec of Fmt.sectionOrder) {
            const rows = edition.filter(r => r.sec === sec);
            if (rows.length === 0)
                continue;
            out.push({ kind: "header", section: sec, label: Fmt.sectionNames[sec], right: "tout voir · " + (counts[sec] || rows.length) + " ›" });
            for (const r of rows)
                out.push({ kind: "row", row: r });
        }
        return out;
    }

    function rowsEntries(rows) {
        return rows.map(r => ({ kind: "row", row: r }));
    }

    function readCount(rows) {
        return rows.filter(r => r.read).length;
    }

    function loadEdition() {
        editionPending = false;
        send({ op: "edition" });
    }

    function openSection(sec) {
        panel = "";
        section = sec;
        sectionRows = [];
        sectionLoading = true;
        sectionList.page = 0;
        view = "section";
        listView = "section";
        send({ op: "section", section: sec });
    }

    function openSaved() {
        panel = "";
        view = "saved";
        listView = "saved";
        savedList.page = 0;
        send({ op: "saved" });
    }

    function openDiscover() {
        panel = "";
        view = "discover";
        discoverLoading = true;
        send({ op: "discover" });
        sendSide({ op: "sources", req: 0 });
    }

    function openStatus() {
        panel = "";
        view = "status";
        sendSide({ op: "status" });
    }

    function refresh() {
        wantEdition = true;
        sendSide({ op: "refresh" });
        say("Synchro lancée.");
    }

    function goBack() {
        panel = "";
        if (view === "reader") {
            backToList();
            return;
        }
        view = "une";
        listView = "une";
        if (editionPending)
            say("Nouvelle édition prête · Actualiser pour l'afficher.");
    }

    // Applies a story's new state to every list and the reader.
    function updateRow(row) {
        const swap = list => list.map(r => r.id === row.id ? row : r);
        edition = swap(edition);
        sectionRows = swap(sectionRows);
        savedRows = swap(savedRows);
        if (story && story.id === row.id)
            story = row;
    }

    // Reader.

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
        reader.notice = "";
    }

    function openStory(row, mode) {
        if (!row)
            return;
        if (offline && mode === "article" && row.stored !== "ok") {
            say("Article non stocké.");
            return;
        }
        panel = "";
        story = row;
        readerMode = mode;
        resetDoc();
        docTitle = row.t;
        docSource = mode === "hn" ? "Discussion HN" : mode === "lobsters" ? "Discussion Lobsters" : row.src;
        docError = "";
        docBusy = true;
        docOffline = false;
        docSyncedAt = 0;
        if (view !== "reader")
            listView = view;
        view = "reader";
        if (mode === "article")
            send({ op: "article", id: row.id, imgw: reader.imageWidth, imgh: reader.imageHeight });
        else
            send({ op: "discussion", id: row.id, site: mode, imgw: reader.imageWidth, imgh: reader.imageHeight });
    }

    // The best discussion of a row: the one with more comments.
    function openDiscussion(row) {
        if (row.hnId && (!row.lobId || (row.hnCom || 0) >= (row.lobCom || 0)))
            openStory(row, "hn");
        else if (row.lobId)
            openStory(row, "lobsters");
        else
            openStory(row, "article");
    }

    function backToList() {
        view = listView;
        requestId += 1;
        resetDoc();
        docBusy = false;
    }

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

    // Feedback and saving.

    function feedback(row, kind) {
        const next = row.mark === kind ? "" : kind;
        sendSide({ op: "feedback", id: row.id, kind: next });
        if (next === "more")
            say("Noté : plus de ce genre.");
        else if (next === "less")
            say("Noté : moins de ce genre.");
        else if (next === "hide")
            say("Source masquée : " + row.src + ". Annuler depuis le menu.");
        else
            say("Avis retiré.");
        if (view === "reader")
            reader.notice = message;
    }

    function setSaved(row, on) {
        sendSide({ op: "save", id: row.id, on: on });
        say(on ? "Gardé pour plus tard." : "Retiré de « À lire ».");
        if (view === "reader")
            reader.notice = message;
    }

    function setRead(row, on) {
        sendSide({ op: "read", id: row.id, on: on });
    }

    function topicsLabel(row) {
        const t = (row.topics || []).slice(0, 3).join(", ");
        return t !== "" ? t : (Fmt.sectionShort[row.sec] || "");
    }

    function rowMenuEntries(row) {
        if (!row)
            return [];
        return [
            { key: "hide", label: row.mark === "hide" ? "Réafficher la source" : "Masquer la source", value: row.src },
            { key: "less", label: row.mark === "less" ? "Annuler « moins »" : "Moins de ce genre", value: topicsLabel(row) },
            { key: "more", label: row.mark === "more" ? "Annuler « plus »" : "Plus de ce genre", value: topicsLabel(row) },
            { key: "read", label: row.read ? "Marquer non lu" : "Marquer lu" },
            { key: "save", label: row.saved ? "Retirer de « À lire »" : "Garder pour plus tard" },
            { key: "lobsters", label: "Discussion Lobsters", value: row.lobId ? (row.lobCom || 0) + " com." : "", enabled: !!row.lobId },
            { key: "hn", label: "Discussion HN", value: row.hnId ? (row.hnCom || 0) + " com." : "", enabled: !!row.hnId },
            { key: "article", label: "Ouvrir l'article" }
        ];
    }

    function rowMenuPicked(key) {
        const row = panelRow;
        panel = "";
        if (!row)
            return;
        switch (key) {
        case "hide":
        case "less":
        case "more":
            feedback(row, key);
            break;
        case "read":
            setRead(row, !row.read);
            break;
        case "save":
            setSaved(row, !row.saved);
            break;
        default:
            openStory(row, key);
        }
    }

    function avisEntries(row) {
        if (!row)
            return [];
        return [
            { key: "more", label: "Plus de ce genre", value: topicsLabel(row), selected: row.mark === "more" },
            { key: "less", label: "Moins de ce genre", value: topicsLabel(row), selected: row.mark === "less" },
            { key: "hide", label: "Masquer la source", value: row.src, selected: row.mark === "hide" }
        ];
    }

    function sectionEntries(withAll) {
        const out = [];
        if (withAll)
            out.push({ key: "", label: "Toutes", selected: discover.filter === "" });
        for (const sec of Fmt.sectionOrder) {
            const n = withAll ? candidates.filter(c => c.section === sec).length : (counts[sec] || 0);
            out.push({ key: sec, label: Fmt.sectionNames[sec], value: String(n), selected: withAll ? discover.filter === sec : (view === "section" && section === sec) });
        }
        return out;
    }

    function candidateSubtitle(c) {
        if (!c)
            return "";
        const lines = [c.posts + " posts en 12 mois · médiane " + c.medHN + " points HN" + (c.medLob ? ", " + c.medLob + " Lobsters" : "") + " · actif " + c.months + " mois sur 12" + (c.curated ? " · liste " + c.curated : "")];
        lines.push(c.feed ? "flux : " + c.feed : "flux à chercher à l'ajout");
        for (const t of (c.top || []).slice(0, 2))
            lines.push("« " + t.title + " » · " + t.points + (t.where === "Lobsters" ? " Lob" : "") + " · " + t.month);
        return lines.join("\n");
    }

    function sourceEntries(f) {
        if (!f)
            return [];
        const out = [];
        if (f.hidden)
            out.push({ key: "unhide", label: "Réafficher la source" });
        out.push({ key: "remove", label: confirmRemove ? "Confirmer le retrait ?" : "Retirer", selected: confirmRemove });
        out.push({ key: "mute", label: f.muted ? "Réactiver" : "Mettre en sourdine", value: f.muted ? "en sourdine" : "" });
        out.push({ key: "tier3", label: "Niveau 3 · à l'essai", selected: f.tier === 3 });
        out.push({ key: "tier2", label: "Niveau 2 · normal", selected: f.tier === 2 });
        out.push({ key: "tier1", label: "Niveau 1 · toujours", selected: f.tier === 1 });
        return out;
    }

    function sourcePicked(key) {
        const f = panelItem;
        if (!f)
            return;
        if (key === "remove" && !confirmRemove) {
            confirmRemove = true;
            return;
        }
        panel = "";
        switch (key) {
        case "remove":
            sendSide({ op: "sourceSet", req: 0, kind: "remove", feed: f.feed, on: true });
            say("Source retirée : " + f.name);
            break;
        case "mute":
            sendSide({ op: "sourceSet", req: 0, kind: "mute", feed: f.feed, on: !f.muted });
            say(f.muted ? "Source réactivée." : "Source en sourdine : récupérée, jamais en Une.");
            break;
        case "unhide":
            sendSide({ op: "sourceSet", req: 0, kind: "unhide", feed: f.feed });
            break;
        default:
            sendSide({ op: "sourceSet", req: 0, kind: "tier", feed: f.feed, tier: Number(key.slice(4)) });
            say("Niveau " + key.slice(4) + " : " + f.name);
        }
    }

    function handleMessage(type, contents) {
        if (type !== 1)
            return;
        let ev;
        try {
            ev = JSON.parse(contents);
        } catch (e) {
            console.log("[veille] invalid message from the backend: " + e);
            return;
        }
        backendSeen = true;

        switch (ev.ev) {
        case "ready":
            if (!editionLoaded)
                loadEdition();
            sendSide({ op: "saved", req: -1 });
            return;
        case "status":
            status = ev;
            return;
        case "editionReady":
            if (wantEdition || edition.length === 0 || (view !== "une" && view !== "reader")) {
                wantEdition = false;
                loadEdition();
            } else {
                editionPending = true;
                say("Nouvelle édition prête · Actualiser pour l'afficher.");
            }
            return;
        case "story":
            if (ev.row)
                updateRow(ev.row);
            return;
        case "sources":
            followed = ev.sources || [];
            return;
        case "source": {
            const a = Object.assign({}, added);
            const n = Object.assign({}, notes);
            a[ev.site] = !!ev.added;
            n[ev.site] = ev.message || "";
            added = a;
            notes = n;
            say(ev.added ? "Source ajoutée : " + ev.site : (ev.message ? ev.site + " : " + ev.message : "Ajout annulé."));
            sendSide({ op: "sources", req: 0 });
            return;
        }
        case "discover":
            if (ev.req !== 0 && ev.req !== requestId)
                return;
            discoverLoading = false;
            candidates = ev.candidates || [];
            minedAt = ev.minedAt || 0;
            minedPosts = ev.posts || 0;
            mining = !!ev.mining;
            mineMsg = ev.mineMsg || "";
            {
                const a = {};
                for (const site of ev.added || [])
                    a[site] = true;
                added = a;
            }
            return;
        case "list":
            if (ev.section === "saved") {
                savedRows = ev.stories || [];
                savedCount = savedRows.length;
                return;
            }
            if (ev.req !== requestId)
                return;
            sectionLoading = false;
            sectionRows = ev.stories || [];
            return;
        }
        if (ev.req !== requestId)
            return;

        switch (ev.ev) {
        case "edition":
            editionLoaded = true;
            edition = ev.stories || [];
            counts = ev.counts || {};
            editionDate = ev.date || "";
            syncedAt = ev.syncedAt || 0;
            editionOffline = !!ev.offline;
            llm = !!ev.llm;
            if (view === "une")
                message = "";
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
            if (view === "reader") {
                docBusy = false;
                docError = ev.message;
            } else {
                say(ev.message);
            }
            break;
        }
    }

    ListModel {
        id: blocks
    }

    // Closes the application on a swipe from the bottom edge upwards. The
    // handler only watches: buttons and views still get every touch.
    PointHandler {
        id: closeSwipe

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
        id: layoutTimer
        interval: 20
        onTriggered: root.layoutBlocks()
    }

    AppLoad {
        id: appload
        applicationID: "veille"
        onMessageReceived: (type, contents) => root.handleMessage(type, contents)
    }

    // The first request normally leaves when the backend says it is ready;
    // this asks again while the backend stays silent.
    Timer {
        id: watchdog
        interval: 2000
        repeat: true
        running: !root.backendSeen
        onTriggered: {
            root.startAttempts += 1;
            root.loadEdition();
            if (root.startAttempts >= 5)
                root.say("Le programme de l'app ne répond pas. Fermez l'app, puis rouvrez-la.");
        }
    }

    StoryList {
        id: uneList
        objectName: "uneList"
        anchors.fill: parent
        visible: root.view === "une"
        s: root.s
        mode: "une"
        title: "La Une"
        readonly property bool yesterday: root.editionDate !== "" && root.editionDate !== Qt.formatDate(new Date(), "yyyy-MM-dd")
        context: (yesterday ? "édition d'hier · " : "") + Fmt.dateLong(new Date()) + " · " + root.edition.length + " articles · " + root.readCount(root.edition) + (root.readCount(root.edition) > 1 ? " lus" : " lu") + (root.editionLoaded && !root.llm ? " · extraits des flux" : "")
        contextBold: yesterday
        sync: root.syncText
        syncBold: root.offline
        readiness: root.readinessText
        readinessBold: root.offline && root.status.uneStored < root.status.uneTotal
        message: root.message
        entries: root.editionEntries()
        emptyText: !root.editionLoaded || root.status.syncing ? "Chargement de l'édition…" : root.offline ? "Aucune édition stockée." : "Pas encore d'édition."
        emptyDetail: root.offline ? "Activez le Wi-Fi, puis Actualiser." : (root.status.syncing ? "Synchro " + root.status.syncDone + " / " + root.status.syncTotal : "")
        offline: root.offline
        syncing: !!root.status.syncing
        savedCount: root.savedCount
        statusValue: root.status.syncing ? "synchro…" : root.offline ? "hors ligne" : (root.status.failed && root.status.failed.length > 0 ? root.status.failed.length + (root.status.failed.length > 1 ? " échecs" : " échec") : (root.status.uneStored || 0) + "/" + (root.status.uneTotal || 0))
        onOpenStory: row => root.openStory(row, "article")
        onOpenDiscussion: row => root.openDiscussion(row)
        onRowMenu: row => {
            root.panelRow = row;
            root.panel = "row";
        }
        onOpenSection: sec => root.openSection(sec)
        onCloseRequested: root.close()
        onRefreshRequested: {
            if (root.editionPending) {
                root.loadEdition();
                root.say("");
            } else {
                root.refresh();
            }
        }
        onSectionPickerRequested: root.panel = "sections"
        onSavedRequested: root.openSaved()
        onSourcesRequested: root.openDiscover()
        onStatusRequested: root.openStatus()
    }

    StoryList {
        id: sectionList
        objectName: "sectionList"
        anchors.fill: parent
        visible: root.view === "section"
        s: root.s
        mode: "section"
        title: Fmt.sectionNames[root.section] || ""
        context: "3 derniers jours · " + root.sectionRows.length + " articles · " + root.readCount(root.sectionRows) + " lus · tri : score"
        sync: root.syncText
        syncBold: root.offline
        readiness: root.readinessText
        message: root.message
        entries: root.rowsEntries(root.sectionRows)
        emptyText: root.sectionLoading ? "Chargement…" : "Rien dans cette rubrique depuis 3 jours."
        offline: root.offline
        syncing: !!root.status.syncing
        savedCount: root.savedCount
        sectionLabel: Fmt.sectionShort[root.section] || ""
        onOpenStory: row => root.openStory(row, "article")
        onOpenDiscussion: row => root.openDiscussion(row)
        onRowMenu: row => {
            root.panelRow = row;
            root.panel = "row";
        }
        onBackRequested: root.goBack()
        onCloseRequested: root.close()
        onRefreshRequested: root.refresh()
        onSectionPickerRequested: root.panel = "sections"
        onSavedRequested: root.openSaved()
    }

    StoryList {
        id: savedList
        objectName: "savedList"
        anchors.fill: parent
        visible: root.view === "saved"
        s: root.s
        mode: "saved"
        title: "À lire"
        context: root.savedRows.length + " articles · " + root.readCount(root.savedRows) + " lus · tri : récent"
        sync: root.syncText
        syncBold: root.offline
        readiness: root.status.savedTotal ? "hors ligne prêt · " + root.status.savedStored + "/" + root.status.savedTotal : ""
        message: root.message
        entries: root.rowsEntries(root.savedRows)
        emptyText: "Rien à lire."
        emptyDetail: "Appui long sur un article, puis « Garder pour plus tard »."
        offline: root.offline
        syncing: !!root.status.syncing
        onOpenStory: row => root.openStory(row, "article")
        onOpenDiscussion: row => root.openDiscussion(row)
        onRowMenu: row => {
            root.panelRow = row;
            root.panel = "row";
        }
        onBackRequested: root.goBack()
        onCloseRequested: root.close()
        onRefreshRequested: root.refresh()
    }

    Reader {
        id: reader
        objectName: "reader"
        anchors.fill: parent
        visible: root.view === "reader"
        s: root.s
        model: blocks
        title: root.docTitle
        source: root.docSource
        busy: root.docBusy
        error: root.docError
        mode: root.readerMode
        hasHN: !!(root.story && root.story.hnId)
        hnPoints: root.story ? (root.story.hn || 0) : 0
        hnComments: root.story ? (root.story.hnCom || 0) : 0
        hasLobsters: !!(root.story && root.story.lobId)
        lobPoints: root.story ? (root.story.lob || 0) : 0
        lobComments: root.story ? (root.story.lobCom || 0) : 0
        saved: !!(root.story && root.story.saved)
        mark: root.story ? (root.story.mark || "") : ""
        offline: root.docOffline
        syncedAt: root.docSyncedAt
        onBackRequested: root.backToList()
        onCloseRequested: root.close()
        onSaveRequested: on => root.setSaved(root.story, on)
        onModeRequested: mode => root.openStory(root.story, mode)
        onThreadToggled: index => root.toggleThread(index)
        onRetryRequested: root.openStory(root.story, root.readerMode)
        onFeedbackRequested: {
            root.panelRow = root.story;
            root.panel = "avis";
        }
    }

    DiscoverView {
        id: discover
        objectName: "discover"
        anchors.fill: parent
        visible: root.view === "discover"
        s: root.s
        candidates: root.candidates
        followed: root.followed
        added: root.added
        notes: root.notes
        minedAt: root.minedAt
        posts: root.minedPosts
        mining: root.mining || !!root.status.mining
        mineMsg: root.status.mineMsg || root.mineMsg
        loading: root.discoverLoading
        sync: root.syncText
        syncBold: root.offline
        message: root.message
        onAddRequested: (site, on) => {
            const n = Object.assign({}, root.notes);
            n[site] = on ? (root.offline ? "ajout en attente de réseau…" : "recherche du flux…") : "";
            root.notes = n;
            root.sendSide({ op: "addSource", req: 0, site: site, on: on });
        }
        onCandidateOpened: c => {
            root.panelItem = c;
            root.panel = "candidate";
        }
        onSourceOpened: f => {
            root.panelItem = f;
            root.confirmRemove = false;
            root.panel = "source";
        }
        onFilterRequested: root.panel = "filter"
        onMineRequested: {
            root.sendSide({ op: "mine" });
            root.mining = true;
            root.say("Analyse lancée : plusieurs minutes, en arrière-plan.");
        }
        onBackRequested: root.goBack()
        onCloseRequested: root.close()
    }

    StatusView {
        objectName: "statusView"
        anchors.fill: parent
        visible: root.view === "status"
        s: root.s
        status: root.status
        sync: root.syncText
        syncBold: root.offline
        message: root.message
        onRefreshRequested: root.refresh()
        onPrefetchRequested: {
            root.sendSide({ op: "prefetch" });
            root.say("Stockage hors ligne lancé.");
        }
        onSourcesRequested: root.openDiscover()
        onBackRequested: root.goBack()
        onCloseRequested: root.close()
    }

    Panel {
        objectName: "rowMenu"
        anchors.fill: parent
        visible: root.panel === "row"
        s: root.s
        title: root.panelRow ? root.panelRow.t : ""
        subtitle: root.panelRow ? root.panelRow.src + " · " + (Fmt.sectionNames[root.panelRow.sec] || "") + (root.panelRow.why ? "\n" + root.panelRow.why : "") : ""
        entries: root.panel === "row" ? root.rowMenuEntries(root.panelRow) : []
        onPicked: key => root.rowMenuPicked(key)
        onDismissed: root.panel = ""
    }

    Panel {
        objectName: "avisPanel"
        anchors.fill: parent
        visible: root.panel === "avis"
        s: root.s
        title: "Avis sur cet article"
        subtitle: root.panelRow ? root.panelRow.src : ""
        entries: root.panel === "avis" ? root.avisEntries(root.panelRow) : []
        onPicked: key => {
            root.panel = "";
            root.feedback(root.panelRow, key);
        }
        onDismissed: root.panel = ""
    }

    Panel {
        objectName: "sectionPicker"
        anchors.fill: parent
        visible: root.panel === "sections"
        s: root.s
        title: "Rubriques"
        subtitle: "Articles des 3 derniers jours"
        entries: root.panel === "sections" ? root.sectionEntries(false) : []
        onPicked: key => root.openSection(key)
        onDismissed: root.panel = ""
    }

    Panel {
        objectName: "filterPicker"
        anchors.fill: parent
        visible: root.panel === "filter"
        s: root.s
        title: "Rubrique des candidats"
        entries: root.panel === "filter" ? root.sectionEntries(true) : []
        onPicked: key => {
            root.panel = "";
            discover.filter = key;
        }
        onDismissed: root.panel = ""
    }

    Panel {
        objectName: "candidatePanel"
        anchors.fill: parent
        visible: root.panel === "candidate"
        s: root.s
        title: root.panelItem ? (root.panelItem.name || root.panelItem.site) : ""
        subtitle: root.panel === "candidate" ? root.candidateSubtitle(root.panelItem) : ""
        entries: root.panel === "candidate" && root.panelItem ? [
            { key: "dismiss", label: "Ne plus proposer" },
            { key: "add", label: root.added[root.panelItem.site] ? "Annuler l'ajout" : "Ajouter", selected: !!root.added[root.panelItem.site] }
        ] : []
        onPicked: key => {
            const c = root.panelItem;
            root.panel = "";
            if (key === "dismiss") {
                root.sendSide({ op: "sourceSet", req: 0, kind: "dismiss", site: c.site, on: true });
                root.candidates = root.candidates.filter(x => x.site !== c.site);
                root.say("Ne sera plus proposé : " + c.site);
            } else {
                discover.addRequested(c.site, !root.added[c.site]);
            }
        }
        onDismissed: root.panel = ""
    }

    Panel {
        objectName: "sourcePanel"
        anchors.fill: parent
        visible: root.panel === "source"
        s: root.s
        title: root.panelItem ? root.panelItem.name || "" : ""
        subtitle: root.panelItem && root.panel === "source" ? root.panelItem.feed + "\n" + (root.panelItem.error ? "erreur : " + root.panelItem.error : (root.panelItem.last ? "dernier article : " + Fmt.dateLong(new Date(root.panelItem.last * 1000)) : "")) : ""
        entries: root.panel === "source" ? root.sourceEntries(root.panelItem) : []
        onPicked: key => root.sourcePicked(key)
        onDismissed: root.panel = ""
    }
}
