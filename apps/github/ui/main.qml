import QtQuick 2.15
import net.asivery.AppLoad 1.0
import "Look.js" as Look

// GitHub client for AppLoad. This file owns the state, the exchange with
// the backend, the navigation and the gestures; the other files draw.
//
// The structure follows GitHub Mobile: a home page with "My work" counts
// and recent items, Explorer (a hub of discovery lists: trending, people,
// topics, collections, star lists, search), bookmarks and history, an
// inbox with its filters, lists of pull requests and issues with GitHub's
// filters, a conversation page with Files, Review and Merge. Controls live in one column on the right edge (Rail.qml), stacked
// from the bottom, with Previous, Next, Back and Close always at the same
// place.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and a
// "req" number that the backend echoes; an answer is used only while its
// number is the latest of its slot. Events carry "ev": ready, auth, home,
// list, doc (in slices), image, done, error, network (the offline switch),
// prep (the offline pack), drafts, draft or bookmarks.
//
// Offline: the backend replays stored answers marked offline, and lists
// carry "avail" marks for the rows whose document is stored. Rows show
// Gardé when their key is among the backend's bookmark keys. The backend
// keeps the bookmarks and the history, and the home page's Recent is its
// newest history entries. Comments and reviews written offline become
// drafts, sent only from the Brouillons view after a confirmation naming
// the target.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
        noticeTimer.stop();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    property alias endpoint: appload
    property alias reader: readerView
    property alias blocks: blockModel
    property alias composerView: composer

    // login, home, list, doc or drafts.
    property string view: "login"
    property int requestId: 0
    property var pending: ({ auth: 0, home: 0, list: 0, doc: 0, act: 0, draft: 0, bookmark: 0 })
    property bool backendSeen: false
    // Views left behind, oldest first, for Back.
    property var trail: []

    // Sign-in.
    property string authState: "none"
    property string userCode: ""
    property string userURI: ""
    property string authMessage: ""
    property bool noClient: false
    property bool authBusy: false
    property string userLogin: ""

    // Home.
    property var tiles: []
    property var latest: []
    // The newest history entries, from the home event.
    property var recent: []
    property string homeSync: ""
    property bool homeBusy: false
    property string homeError: ""

    // List: what is shown and the page of it. Explore lists also carry
    // query, title (the name of what opened a child list) and period
    // (day, week or month, for trending), see sentFilter.
    property var listParams: ({ list: "inbox", filter: "", status: "open", repo: "", query: "", title: "", period: "week" })
    property int listPage: 1
    property var rows: []
    property bool listMore: false
    property int listTotal: 0
    property bool listBusy: false
    property string listError: ""
    property string listSync: ""
    // A line about the list from the backend (a profile, a description).
    property string listNote: ""
    // Bookmarked rows, by the backend's normalized key (see savedKey).
    property var bookmarkKeys: []

    // Document: an issue or pull request (thread), its files, a repo or a
    // release (query is its tag).
    property var docParams: ({ op: "", repo: "", number: 0, thread: "", query: "" })
    property var head: ({})
    property bool docBusy: false
    property string docError: ""
    property string docSync: ""
    // Page to show once the document has loaded: -1 for the last one.
    property int docWantPage: 0

    // Overlays: a sheet (sheetKind names what it answers) and the composer.
    property string sheetKind: ""
    property string sheetTitle: ""
    property string sheetDetail: ""
    property var sheetOptions: []
    property var sheetTarget: null
    property bool sheetBusy: false
    property string sheetError: ""
    property bool composeOpen: false
    // write or search, see Compose.qml.
    property string composeMode: "write"
    property bool composeBusy: false
    property string composeError: ""
    property string notice: ""

    // Offline: the last answer came from the backend's store or GitHub
    // was unreachable; forcedOffline is the "Réseau: Coupé" switch.
    property bool offline: false
    property bool forcedOffline: false
    property var homeAvail: ({})
    property var listAvail: ({})
    // When the document shown was fetched, Unix seconds.
    property int docSyncedAt: 0

    // Offline pack: the last prep event.
    property var prep: ({})
    readonly property bool prepRunning: prep.running === true
    // A run on open is asked once per window.
    property bool autoPrepAsked: false

    // Drafts, newest first, with excerpts; the one being edited in full.
    property var drafts: []
    // The selected draft, by id: the list is re-sorted on every change.
    property string draftSelectedId: ""
    property var editDraft: null
    // Text of an unsent comment, kept while the draft editor uses the
    // composer.
    property string stashedText: ""

    readonly property bool isPR: head.kind === "pr"
    readonly property bool isThread: head.kind === "pr" || head.kind === "issue"
    readonly property bool threadOpen: head.state === "open" || head.state === "draft"
    readonly property bool canMerge: isPR && head.canWrite === true && head.state === "open" && head.mergeable !== "CONFLICTING" && (head.mergeMethods || []).length > 0
    readonly property bool canClose: isThread && (head.canWrite === true || head.isAuthor === true)

    anchors.fill: parent
    color: "white"

    function send(slot, payload) {
        requestId += 1;
        pending[slot] = requestId;
        payload.req = requestId;
        appload.sendMessage(1, JSON.stringify(payload));
    }

    // Header line telling how fresh a home, list or doc event is: fetched
    // now, or read from the backend's cache while GitHub is unreachable.
    function syncLabel(ev) {
        if (!ev.syncedAt)
            return "";
        const at = Qt.formatTime(new Date(ev.syncedAt * 1000), "hh:mm");
        return ev.offline ? "hors ligne · " + at : "synchro " + at;
    }

    function megabytes(bytes) {
        return (bytes / 1048576).toFixed(1).replace(".", ",") + " Mo";
    }

    function stamp(at) {
        const d = new Date(at * 1000);
        return d.toDateString() === new Date().toDateString() ? Qt.formatTime(d, "hh:mm") : Qt.formatDateTime(d, "dd/MM hh:mm");
    }

    // The home page's line about the offline pack.
    function packLine() {
        if (prepRunning)
            return "Préparation hors ligne… " + (prep.done || 0) + " / " + (prep.total || 0) + " · " + megabytes(prep.bytes || 0);
        const ready = prep.at ? "pack du " + stamp(prep.at) + " · " + (prep.items || 0) + " vues · " + megabytes(prep.bytes || 0) : "";
        if (prep.message)
            return prep.message + (ready !== "" ? " Dernier " + ready : "");
        if (ready !== "")
            return "Hors ligne prêt : " + ready + (prep.failed > 0 ? " · " + prep.failed + " manquées" : "");
        return prep.ev ? "Pas encore de pack hors ligne." : "";
    }

    function setOfflineFrom(ev) {
        offline = ev.offline === true || forcedOffline;
    }

    function showNotice(text) {
        notice = text;
        noticeTimer.restart();
    }

    // Navigation.

    function snapshot() {
        if (view === "list")
            return { view: "list", params: listParams, page: listPage, rows: rows, more: listMore, total: listTotal, avail: listAvail, note: listNote };
        if (view === "doc")
            return { view: "doc", params: docParams, page: readerView.page };
        return { view: view };
    }

    function push() {
        trail = trail.concat([snapshot()]);
    }

    function back() {
        if (trail.length === 0) {
            if (view !== "home" && view !== "login")
                goHome();
            return;
        }
        const last = trail[trail.length - 1];
        trail = trail.slice(0, -1);
        if (last.view === "list") {
            listParams = last.params;
            listPage = last.page;
            rows = last.rows;
            listMore = last.more;
            listTotal = last.total;
            listAvail = last.avail || {};
            listNote = last.note || "";
            listError = "";
            // The child's answer, if it is still coming, must not land here.
            pending.list = 0;
            listBusy = false;
            view = "list";
        } else if (last.view === "doc") {
            loadDoc(last.params, last.page);
        } else if (last.view === "drafts") {
            view = "drafts";
        } else {
            view = "home";
        }
    }

    function goHome() {
        trail = [];
        view = "home";
        requestHome();
    }

    // Sign-in.

    function startLogin() {
        authBusy = true;
        authMessage = "";
        send("auth", { op: "login" });
    }

    function onAuth(ev) {
        authBusy = false;
        authState = ev.state;
        userCode = ev.code || "";
        userURI = ev.uri || "";
        noClient = ev.noClient === true;
        if (ev.state === "ok") {
            userLogin = ev.login || "";
            authMessage = "";
            if (view === "login")
                goHome();
            return;
        }
        if (ev.state === "none") {
            authMessage = ev.message || "";
            trail = [];
            view = "login";
            // Signing in starts on its own the first time; after a refusal
            // or an expiry the user asks for a new code.
            if (!noClient && authMessage === "")
                startLogin();
        }
    }

    // Home.

    function requestHome() {
        homeBusy = true;
        homeError = "";
        send("home", { op: "home" });
    }

    function openTile(tile) {
        openList({ list: tile.list, filter: tile.filter || "", status: "open", repo: "" });
    }

    // Explore. A list's filter is its section; trending keeps its period
    // apart and sentFilter joins them.

    // The filter sheet, top to bottom: the most used sit low, near the thumb.
    readonly property var exploreSections: [
        ["search", "Recherche"], ["collections", "Collections"], ["topics", "Sujets"], ["lists", "Mes listes"],
        ["activity", "Activité"], ["releases", "Sorties"], ["developers", "Développeurs"], ["foryou", "Pour toi"], ["", "Tendances"]
    ]
    readonly property var exploreTitles: ({
        "": "Tendances", developers: "Développeurs", foryou: "Pour toi", releases: "Sorties", activity: "Activité",
        topics: "Sujets", collections: "Collections", lists: "Mes listes", saved: "Signets", history: "Historique",
        mostviewed: "Les plus vus", search: "Recherche", hub: "Explorer"
    })
    // Views of a person, switched by Show.
    readonly property var userViews: [["user", "Profil"], ["user-repos", "Dépôts"], ["user-following", "Abonnements"]]
    // Lists opened from a row or a document, titled by what opened them.
    readonly property var childLabels: ({
        user: "Profil", "user-repos": "Dépôts", "user-following": "Abonnements",
        topic: "Sujet", collection: "Collection", starlist: "Liste", "repo-releases": "Sorties"
    })
    readonly property var periods: ({ day: "Jour", week: "Semaine", month: "Mois" })
    readonly property var periodLines: ({ day: "Aujourd'hui", week: "Cette semaine", month: "Ce mois-ci" })
    readonly property var languages: [
        ["-", "Tous"], ["go", "Go"], ["python", "Python"], ["typescript", "TypeScript"], ["javascript", "JavaScript"],
        ["rust", "Rust"], ["shell", "Shell"], ["nix", "Nix"], ["hcl", "HCL"], ["java", "Java"], ["c++", "C++"]
    ]

    readonly property bool exploreList: listParams.list === "explore"
    readonly property bool trendingList: exploreList && (listParams.filter === "" || listParams.filter === "developers")
    readonly property bool userList: exploreList && listParams.filter.indexOf("user") === 0
    readonly property bool childList: exploreList && childLabels[listParams.filter] !== undefined

    // The filter the backend knows: trending repositories are "", day or
    // month, trending developers developers, developers-day or
    // developers-month.
    function sentFilter(p) {
        const f = p.filter || "";
        if (p.list !== "explore" || (f !== "" && f !== "developers"))
            return f;
        const period = p.period || "week";
        if (period === "week")
            return f;
        return f === "" ? period : f + "-" + period;
    }

    // Lists the backend builds from its own store: their offline mark is
    // the offline switch only.
    function localList(p) {
        return p.list === "explore" && ["hub", "saved", "history", "mostviewed"].indexOf(p.filter) >= 0;
    }

    // The other way round, for a section named by its backend filter.
    function splitPeriod(p) {
        const m = /^(developers-)?(day|month)$/.exec(p.filter || "");
        if (p.list !== "explore" || !m)
            return p;
        return Object.assign({}, p, { filter: m[1] ? "developers" : "", period: m[2] });
    }

    function languageLabel(query) {
        for (let i = 0; i < languages.length; i++) {
            if (languages[i][0] === query)
                return languages[i][1];
        }
        return query === "" ? "Tous" : query;
    }

    // Opens a discovery list, as a child of the view shown.
    function openExplore(filter, query, title) {
        openList({ list: "explore", filter: filter, status: "open", repo: "", query: query, title: title, period: "week" });
    }

    // Lists.

    readonly property var filterNames: ({
        inbox: [["", "Unread"], ["participating", "Participating"], ["all", "All"]],
        pulls: [["created", "Created by me"], ["review", "Review requests"], ["assigned", "Assigned to me"], ["mentioned", "Mentioning me"]],
        issues: [["created", "Created by me"], ["assigned", "Assigned to me"], ["mentioned", "Mentioning me"]],
        repos: [["", "My repositories"], ["starred", "Starred"]]
    })

    function filterLabel(params) {
        if (params.repo !== "")
            return params.repo;
        if (params.list === "explore") {
            const f = params.filter || "";
            return exploreTitles[f] !== undefined ? exploreTitles[f] : (childLabels[f] || "");
        }
        const names = filterNames[params.list] || [];
        for (let i = 0; i < names.length; i++) {
            if (names[i][0] === (params.filter || ""))
                return names[i][1];
        }
        return names.length > 0 ? names[0][1] : "";
    }

    function listTitle(params) {
        switch (params.list) {
        case "inbox": return "Inbox";
        case "pulls": return "Pull requests";
        case "issues": return "Issues";
        case "repos": return params.filter === "starred" ? "Starred" : "Repositories";
        case "explore": return childLabels[params.filter] !== undefined ? (params.title || params.query || "") : (exploreTitles[params.filter || ""] || "Explorer");
        }
        return "";
    }

    // The line under a list's title: the backend's note when there is one.
    function listSubtitle(params) {
        if (listNote !== "")
            return listNote;
        if (params.list === "repos")
            return "";
        if (params.list === "explore") {
            if (params.filter === "" || params.filter === "developers")
                return periodLines[params.period || "week"] + " · " + (params.query ? languageLabel(params.query) : "Tous les langages");
            if (params.filter === "search")
                return params.query || "";
            return childLabels[params.filter] || "";
        }
        return filterLabel(params) + (params.list === "pulls" || params.list === "issues" ? " · " + (params.status === "closed" ? "Closed" : "Open") : "");
    }

    function openList(params) {
        push();
        listParams = splitPeriod(Object.assign({ query: "", title: "", period: "week" }, params));
        listNote = "";
        rows = [];
        listTotal = 0;
        listMore = false;
        view = "list";
        requestList(1);
    }

    function requestList(page) {
        listPage = page;
        listBusy = true;
        listError = "";
        send("list", {
            op: "list",
            list: listParams.list,
            filter: sentFilter(listParams),
            state: listParams.status,
            repo: listParams.repo,
            query: listParams.query || "",
            page: page,
            per: listView.rowsFit
        });
    }

    function setListParams(change) {
        const p = Object.assign({}, listParams, change);
        listParams = p;
        listNote = "";
        rows = [];
        requestList(1);
    }

    // Opens a row: a pull request or an issue as a conversation, a
    // release with its tag as that release, a person, topic, collection,
    // star list or Explorer section as its list, anything else as its
    // repository. An unread notification is marked read, as GitHub does
    // when it is opened.
    function openItem(item) {
        // Marking read needs GitHub; offline the row stays unread.
        if (item.thread && item.unread && !offline) {
            send("act", { op: "act", action: "read", thread: item.thread });
            markRow(item.key, { unread: false });
        }
        switch (item.type) {
        case "user":
            openExplore("user", item.login, item.login);
            return;
        case "topic":
            openExplore("topic", item.ref, item.title || item.ref);
            return;
        case "collection":
            openExplore("collection", item.ref, item.title || item.ref);
            return;
        case "starlist":
            openExplore("starlist", item.ref, item.title || item.ref);
            return;
        case "section":
            openExplore(item.ref || "", "", "");
            if (item.ref === "search")
                openSearch();
            return;
        }
        if ((item.type === "pr" || item.type === "issue") && item.number > 0)
            openDoc({ op: "thread", repo: item.repo, number: item.number, thread: item.thread || "" });
        else if (item.type === "release" && item.ref)
            openDoc({ op: "release", repo: item.repo, number: 0, thread: item.thread || "", query: item.ref });
        else
            openDoc({ op: "repo", repo: item.repo, number: 0, thread: item.thread || "" });
    }

    function markRow(key, change) {
        const update = list => list.map(r => r.key === key ? Object.assign({}, r, change) : r);
        rows = update(rows);
        latest = update(latest);
    }

    function dropRow(key) {
        rows = rows.filter(r => r.key !== key);
        latest = latest.filter(r => r.key !== key);
    }

    // Bookmarks.

    // The backend's bookmark key of a row (savedKey in backend/saved.go):
    // repo#number for a pull request or an issue, repo@tag for a release
    // with its tag, a prefixed name for people, topics, collections, star
    // lists and sections, the repository otherwise.
    function savedKey(item) {
        switch (item.type) {
        case "pr":
        case "issue":
            if (item.number > 0)
                return item.repo + "#" + item.number;
            break;
        case "release":
            if (item.ref && item.repo)
                return item.repo + "@" + item.ref;
            break;
        case "user": return "u:" + item.login;
        case "topic": return "t:" + item.ref;
        case "collection": return "c:" + item.ref;
        case "starlist": return "l:" + item.ref;
        case "section": return "s:" + (item.ref || "");
        }
        return item.repo || "";
    }

    function isKept(item) {
        return bookmarkKeys.indexOf(savedKey(item)) >= 0;
    }

    // Gardé marks of these rows, by row key.
    function keptMarks(items, keys) {
        const out = {};
        for (let i = 0; i < items.length; i++) {
            if (keys.indexOf(savedKey(items[i])) >= 0)
                out[items[i].key] = true;
        }
        return out;
    }

    function canKeep(item) {
        return item.type !== "section" && savedKey(item) !== "";
    }

    function setBookmark(item, on) {
        send("bookmark", { op: "bookmark", item: item, on: on });
        // Marks follow at once; the bookmarks event confirms the keys, and
        // an error asks for them again.
        const key = savedKey(item);
        bookmarkKeys = on ? bookmarkKeys.filter(k => k !== key).concat([key]) : bookmarkKeys.filter(k => k !== key);
    }

    // The document shown, as a row to bookmark.
    function docRow() {
        if (head.kind === "pr" || head.kind === "issue")
            return { key: head.repo + "#" + head.number, type: head.kind, repo: head.repo, number: head.number, title: head.title || "", state: head.state || "", meta: head.author ? "opened by " + head.author : "" };
        return { key: head.repo, type: "repo", repo: head.repo, number: 0, title: head.repo, state: "", meta: head.description || "" };
    }

    readonly property bool docKept: (isThread || head.kind === "repo") && bookmarkKeys.indexOf(savedKey(docRow())) >= 0

    // Documents.

    function openDoc(params) {
        push();
        loadDoc(params, 0);
    }

    function loadDoc(params, page) {
        docParams = params;
        docWantPage = page;
        head = {};
        blockModel.clear();
        readerView.page = 0;
        docBusy = true;
        docError = "";
        view = "doc";
        const req = {
            op: params.op,
            repo: params.repo,
            number: params.number,
            imgW: readerView.imageWidth,
            imgH: readerView.imageHeight
        };
        if (params.op === "release")
            req.query = params.query;
        send("doc", req);
    }

    function reloadDoc(page) {
        trail = trail.slice(0);
        loadDoc(docParams, page);
    }

    function appendBlocks(list) {
        for (let i = 0; i < list.length; i++) {
            const b = list[i];
            blockModel.append({
                k: b.k, d: b.d || 0, t: b.t || "", n: b.n || "",
                i: b.i || 0, w: b.w || 0, h: b.h || 0,
                src: "", hide: 0, shut: false, own: -1
            });
        }
    }

    function onDoc(ev) {
        if (ev.seq === 0) {
            head = ev.head || {};
            docSync = syncLabel(ev);
            docSyncedAt = ev.syncedAt || 0;
            setOfflineFrom(ev);
        }
        appendBlocks(ev.blocks || []);
        if (ev.last) {
            docBusy = false;
            readerView.refold();
            if (docWantPage < 0)
                readerView.lastPage();
            else
                readerView.page = Math.min(docWantPage, readerView.pageCount - 1);
        }
    }

    function onImage(ev) {
        for (let i = 0; i < blockModel.count; i++) {
            const b = blockModel.get(i);
            if (b.k === "img" && b.i === ev.id) {
                blockModel.setProperty(i, "src", ev.failed ? "-" : ev.path);
                return;
            }
        }
    }

    // Sheets and actions.

    function openSheet(kind, title, detail, options, target) {
        sheetKind = kind;
        sheetTitle = title;
        sheetDetail = detail;
        sheetOptions = options;
        sheetTarget = target;
        sheetBusy = false;
        sheetError = "";
    }

    function closeSheet() {
        sheetKind = "";
        sheetTarget = null;
    }

    function rowMenu(item) {
        const options = [];
        options.push({ key: "open", label: "Open" });
        if (item.type !== "repo" && item.repo)
            options.push({ key: "repo", label: "Repository" });
        if (item.type === "repo" && item.repo)
            options.push({ key: "author", label: "Auteur" });
        if (item.thread && item.unread)
            options.push({ key: "read", label: "Mark read" });
        if (item.thread)
            options.push({ key: "done", label: "Done" });
        if (canKeep(item))
            options.push(isKept(item) ? { key: "unkeep", label: "Retirer des signets" } : { key: "keep", label: "Garder" });
        const ref = Look.reference(item);
        openSheet("row", item.title, ref !== item.title ? ref : "", options, item);
    }

    function filterMenu() {
        if (listParams.list === "explore") {
            const named = userList ? userViews : exploreSections;
            const options = named.map(n => ({ key: n[0] === "" ? "-" : n[0], label: n[1], selected: listParams.filter === n[0] }));
            openSheet(userList ? "userview" : "filter", "Show", listTitle(listParams), options, null);
            return;
        }
        const names = filterNames[listParams.list] || [];
        const options = names.map(n => ({ key: n[0] === "" ? "-" : n[0], label: n[1], selected: (listParams.filter || "") === n[0] }));
        openSheet("filter", "Show", listTitle(listParams), options, null);
    }

    function languageMenu() {
        const options = languages.map(l => ({ key: l[0], label: l[1], selected: (listParams.query || "-") === l[0] }));
        openSheet("language", "Langage", listTitle(listParams), options, null);
    }

    // Day, week, month, then day again.
    function cyclePeriod() {
        const next = { day: "week", week: "month", month: "day" };
        setListParams({ period: next[listParams.period || "week"] });
    }

    // At most ten: the sheet's buttons share the rail with Cancel.
    function topicsMenu() {
        const topics = (head.topics || []).slice(0, 10);
        openSheet("topics", "Sujets", head.repo, topics.map((t, i) => ({ key: String(i), label: t })), topics);
    }

    function repoOwner() {
        return head.owner || (head.repo || "").split("/")[0];
    }

    function mergeMenu() {
        const labels = { merge: "Merge commit", squash: "Squash", rebase: "Rebase" };
        const options = (head.mergeMethods || []).map(m => ({ key: m, label: labels[m] || m }));
        const facts = [Look.checksLabel(head.checks), Look.reviewLabel(head.review)].filter(x => x !== "");
        openSheet("merge", "Merge #" + head.number + " into " + (head.branches || "").split(" → ")[1] + "?",
            head.title + (facts.length > 0 ? "\n" + facts.join(" · ") : ""), options, null);
    }

    function closeMenu() {
        const reopen = !threadOpen;
        openSheet(reopen ? "reopen" : "close", (reopen ? "Reopen #" : "Close #") + head.number + "?", head.title,
            [{ key: "yes", label: reopen ? "Reopen" : "Close " + (isPR ? "PR" : "issue") }], null);
    }

    function onSheetChosen(key) {
        const target = sheetTarget;
        switch (sheetKind) {
        case "row":
            closeSheet();
            if (key === "open")
                openItem(target);
            else if (key === "repo")
                openDoc({ op: "repo", repo: target.repo, number: 0, thread: "" });
            else if (key === "author")
                openExplore("user", target.repo.split("/")[0], target.repo.split("/")[0]);
            else if (key === "keep" || key === "unkeep")
                setBookmark(target, key === "keep");
            else if (key === "read" || key === "done") {
                send("act", { op: "act", action: key, thread: target.thread });
                if (key === "done")
                    dropRow(target.key);
                else
                    markRow(target.key, { unread: false });
            }
            return;
        case "filter":
            closeSheet();
            if (key === "search") {
                openSearch();
                return;
            }
            // A new section starts afresh: no language, title or period.
            setListParams({ filter: key === "-" ? "" : key, query: "", title: "", period: "week" });
            return;
        case "userview":
            closeSheet();
            setListParams({ filter: key });
            return;
        case "language":
            closeSheet();
            setListParams({ query: key === "-" ? "" : key });
            return;
        case "topics":
            closeSheet();
            openExplore("topic", target[Number(key)], target[Number(key)]);
            return;
        case "readall":
            closeSheet();
            send("act", { op: "act", action: "readall" });
            rows = rows.map(r => Object.assign({}, r, { unread: false }));
            return;
        case "signout":
            closeSheet();
            send("auth", { op: "logout" });
            return;
        case "merge":
            sheetBusy = true;
            send("act", { op: "act", action: "merge", method: key, repo: head.repo, number: head.number });
            return;
        case "close":
        case "reopen":
            sheetBusy = true;
            send("act", { op: "act", action: sheetKind, repo: head.repo, number: head.number });
            return;
        case "sendDraft":
            sheetBusy = true;
            sheetError = "";
            send("act", { op: "sendDraft", id: target.id });
            return;
        case "deleteDraft":
            sheetBusy = true;
            send("act", { op: "deleteDraft", id: target.id });
            return;
        case "cancelPrep":
            closeSheet();
            send("prep", { op: "cancelPrep" });
            return;
        case "linked":
            closeSheet();
            openDoc({ op: "thread", repo: target[Number(key)].repo, number: target[Number(key)].number, thread: "" });
            return;
        }
    }

    // The composer doubles as the search keyboard.
    function openSearch() {
        composeMode = "search";
        composer.draft = listParams.query || "";
        composeError = "";
        composeOpen = true;
    }

    readonly property bool canReviewHead: isPR && head.isAuthor !== true && threadOpen

    function sendCompose(action, body) {
        if (action === "search") {
            composeOpen = false;
            setListParams({ filter: "search", query: body.trim() });
            return;
        }
        if (action === "delete") {
            deleteDraftMenu(editDraft);
            return;
        }
        composeBusy = true;
        composeError = "";
        if (action === "save") {
            send("act", { op: "saveDraft", draft: { id: editDraft.id, action: composer.draftAction, body: body } });
            return;
        }
        // What was read: a review sent later applies to that commit.
        const target = {
            repo: head.repo, number: head.number, kind: head.kind, title: head.title,
            canReview: canReviewHead, commit: head.headOid || "", readAt: docSyncedAt
        };
        // Offline the composer promises a draft: keep that promise even if
        // the network came back unnoticed.
        if (action === "draft" || offline) {
            send("act", { op: "saveDraft", draft: Object.assign({ action: action === "draft" ? "comment" : action, body: body }, target) });
            return;
        }
        send("act", Object.assign({ op: "act", action: action, body: body }, target));
    }

    // Drafts.

    function actionLabel(action) {
        switch (action) {
        case "approve": return "Approbation";
        case "request": return "Changements demandés";
        }
        return "Commentaire";
    }

    function openDrafts() {
        push();
        draftSelectedId = drafts.length > 0 ? drafts[0].id : "";
        draftsView.page = 0;
        view = "drafts";
        send("drafts", { op: "drafts" });
    }

    readonly property int draftSelected: drafts.findIndex(d => d.id === draftSelectedId)
    readonly property var selectedDraft: draftSelected >= 0 ? drafts[draftSelected] : null

    // Selects the first draft of the page shown, so the rail never acts on
    // a draft off screen.
    function selectDraftPage() {
        const first = draftsView.page * draftsView.rowsFit;
        draftSelectedId = first < drafts.length ? drafts[first].id : "";
    }

    function editDraftStart(d) {
        // The list holds excerpts: the editor asks for the whole text.
        send("draft", { op: "draft", id: d.id });
    }

    function openDraftEditor(d) {
        if (composeMode !== "draft")
            stashedText = composer.draft;
        editDraft = d;
        composeMode = "draft";
        composer.draft = d.body;
        composer.draftAction = d.action;
        composeError = "";
        composeBusy = false;
        composeOpen = true;
    }

    // Gives the composer back its unsent comment.
    function leaveDraftEditor() {
        editDraft = null;
        composeMode = "write";
        composer.draft = stashedText;
        composer.draftAction = "comment";
        stashedText = "";
    }

    function sendDraftMenu(d) {
        const lines = [(d.kind === "pr" ? "Pull request : " : "Issue : ") + (d.title || "")];
        let text = d.body.replace(/\n+/g, " ");
        if (text.length > 160)
            text = text.slice(0, 160) + "…";
        lines.push(actionLabel(d.action) + (text !== "" ? " : « " + text + " »" : ""));
        if (d.action !== "comment" && d.readAt)
            lines.push("Relu le " + Qt.formatDateTime(new Date(d.readAt * 1000), "dd/MM à hh:mm") + (d.commit ? ", la revue porte sur le commit " + d.commit.slice(0, 7) : ""));
        if (d.uncertain)
            lines.push("Attention : un envoi précédent est peut-être arrivé. Vérifie la conversation d'abord.");
        openSheet("sendDraft", "Envoyer sur " + d.repo + " #" + d.number + " ?", lines.join("\n"),
            [{ key: "yes", label: d.uncertain ? "Renvoyer" : "Envoyer" }], d);
    }

    function deleteDraftMenu(d) {
        openSheet("deleteDraft", "Supprimer ce brouillon ?", d.repo + " #" + d.number + " · " + actionLabel(d.action),
            [{ key: "yes", label: "Supprimer" }], d);
    }

    function linkedMenu() {
        const linked = head.linked || [];
        if (linked.length === 1) {
            openDoc({ op: "thread", repo: linked[0].repo, number: linked[0].number, thread: "" });
            return;
        }
        openSheet("linked", "Issues liées", linked.map(l => l.repo + " #" + l.number + " " + l.title).join("\n"),
            linked.map((l, i) => ({ key: String(i), label: "#" + l.number })), linked);
    }

    function togglePrep() {
        if (prepRunning) {
            openSheet("cancelPrep", "Arrêter la préparation ?", "Ce qui est déjà pris reste lisible hors ligne ; le pack précédent reste pour le reste.", [{ key: "yes", label: "Arrêter" }], null);
            return;
        }
        prep = Object.assign({}, prep, { running: true, done: 0, total: 0, bytes: 0, message: "" });
        send("prep", { op: "prep", per: listView.rowsFit });
    }

    function toggleNetwork() {
        send("network", { op: "network", offline: !forcedOffline });
    }

    function onDone(ev) {
        if (ev.action === "bookmark") {
            if (ev.req === pending.bookmark)
                showNotice(ev.message);
            return;
        }
        if (ev.req !== pending.act)
            return;
        if (ev.action === "read" || ev.action === "readall")
            return;
        showNotice(ev.message);
        switch (ev.action) {
        case "draft":
            // Kept as a draft: the conversation has not changed.
            composeOpen = false;
            composeBusy = false;
            if (composeMode === "draft") {
                leaveDraftEditor();
            } else {
                composer.draft = "";
            }
            return;
        case "deleteDraft":
            closeSheet();
            if (composeMode === "draft") {
                composeOpen = false;
                leaveDraftEditor();
            }
            return;
        case "sendDraft":
            closeSheet();
            return;
        }
        if (ev.action === "done" && view === "doc") {
            docParams = Object.assign({}, docParams, { thread: "" });
            return;
        }
        if (composeOpen) {
            composeOpen = false;
            composeBusy = false;
            composer.draft = "";
            reloadDoc(-1);
            return;
        }
        if (sheetKind !== "") {
            closeSheet();
            reloadDoc(readerView.page);
        }
    }

    function onError(ev) {
        if (ev.code === "network")
            offline = true;
        if (ev.code === "auth") {
            authState = "none";
            authMessage = ev.message;
            trail = [];
            view = "login";
            return;
        }
        switch (ev.op) {
        case "home":
            if (ev.req === pending.home) {
                homeBusy = false;
                homeError = ev.message;
            }
            break;
        case "list":
            if (ev.req === pending.list) {
                listBusy = false;
                listError = ev.message;
            }
            break;
        case "thread":
        case "files":
        case "repo":
        case "release":
            if (ev.req === pending.doc) {
                docBusy = false;
                docError = ev.message;
            }
            break;
        case "draft":
            showNotice(ev.message);
            break;
        case "bookmark":
            showNotice(ev.message);
            send("bookmarks", { op: "bookmarks" });
            break;
        case "sendDraft":
            // The draft may have changed (marked uncertain): the next try
            // goes through a fresh confirmation.
            if (ev.req === pending.act) {
                closeSheet();
                showNotice(ev.message);
            }
            break;
        case "act":
        case "saveDraft":
        case "deleteDraft":
            if (ev.req !== pending.act)
                break;
            if (composeOpen) {
                composeBusy = false;
                composeError = ev.message;
            } else if (sheetKind !== "") {
                sheetBusy = false;
                sheetError = ev.message;
            } else {
                showNotice(ev.message);
            }
            break;
        case "login":
            authBusy = false;
            authMessage = ev.message;
            break;
        default:
            showNotice(ev.message);
        }
    }

    function handleMessage(type, contents) {
        if (type !== 1)
            return;
        backendSeen = true;
        let ev;
        try {
            ev = JSON.parse(contents);
        } catch (e) {
            return;
        }
        switch (ev.ev) {
        case "ready":
            send("auth", { op: "start" });
            send("drafts", { op: "drafts" });
            send("prep", { op: "prepStatus" });
            send("bookmarks", { op: "bookmarks" });
            break;
        case "bookmarks":
            bookmarkKeys = ev.keys || [];
            break;
        case "network":
            forcedOffline = ev.offline === true;
            if (forcedOffline)
                offline = true;
            if (view === "home")
                requestHome();
            break;
        case "prep":
            prep = ev;
            break;
        case "drafts":
            drafts = ev.items || [];
            if (view === "drafts" && draftSelected < 0)
                selectDraftPage();
            break;
        case "draft":
            if (ev.req === pending.draft)
                openDraftEditor(ev.draft);
            break;
        case "auth":
            onAuth(ev);
            break;
        case "home":
            if (ev.req !== pending.home)
                return;
            homeBusy = false;
            tiles = ev.tiles;
            latest = ev.latest;
            recent = ev.recent || [];
            homeSync = syncLabel(ev);
            homeAvail = ev.avail || {};
            setOfflineFrom(ev);
            // A fresh home page means GitHub answers: refresh the pack if
            // the backend finds it stale.
            if (!ev.offline && !forcedOffline && !autoPrepAsked) {
                autoPrepAsked = true;
                send("prep", { op: "prep", auto: true, per: listView.rowsFit });
            }
            if (ev.login)
                userLogin = ev.login;
            break;
        case "list":
            if (ev.req !== pending.list)
                return;
            listBusy = false;
            rows = ev.items;
            listMore = ev.more;
            listTotal = ev.total;
            listPage = ev.page;
            listSync = syncLabel(ev);
            listAvail = ev.avail || {};
            listNote = ev.note || "";
            // Local lists only know the offline switch, not the network.
            if (!localList(listParams))
                setOfflineFrom(ev);
            break;
        case "doc":
            if (ev.req === pending.doc)
                onDoc(ev);
            break;
        case "image":
            if (ev.req === pending.doc)
                onImage(ev);
            break;
        case "done":
            onDone(ev);
            break;
        case "error":
            onError(ev);
            break;
        }
    }

    // Gestures and page buttons.

    function nextPage() {
        if (view === "list" && listMore && !listBusy)
            requestList(listPage + 1);
        else if (view === "doc")
            readerView.nextPage();
        else if (view === "drafts" && !atLastPage) {
            draftsView.page += 1;
            selectDraftPage();
        }
    }

    function previousPage() {
        if (view === "list" && listPage > 1 && !listBusy)
            requestList(listPage - 1);
        else if (view === "doc")
            readerView.previousPage();
        else if (view === "drafts" && draftsView.page > 0) {
            draftsView.page -= 1;
            selectDraftPage();
        }
    }

    readonly property bool atFirstPage: (view === "list" && listPage <= 1) || (view === "doc" && readerView.page === 0) || (view === "drafts" && draftsView.page === 0) || view === "home" || view === "login"
    readonly property bool atLastPage: (view === "list" && !listMore) || (view === "doc" && readerView.page + 1 >= readerView.pageCount) || (view === "drafts" && draftsView.page + 1 >= draftsView.pageCount) || view === "home" || view === "login"
    readonly property bool overlay: sheetKind !== "" || composeOpen

    AppLoad {
        id: appload
        applicationID: "github"
        onMessageReceived: (type, contents) => root.handleMessage(type, contents)
    }

    // AppLoad drops what the frontend sends before the backend connected:
    // ask again until something comes back.
    Timer {
        id: watchdog
        interval: 2000
        repeat: true
        running: !root.backendSeen
        onTriggered: root.send("auth", { op: "start" })
    }

    Timer {
        id: noticeTimer
        interval: 5000
        onTriggered: root.notice = ""
    }

    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Login {
            anchors.fill: parent
            visible: root.view === "login"
            s: root.s
            state_: root.authState
            code: root.userCode
            uri: root.userURI
            message: root.authMessage
            noClient: root.noClient
            busy: root.authBusy
        }

        Home {
            id: homeView
            anchors.fill: parent
            visible: root.view === "home"
            s: root.s
            login: root.userLogin
            tiles: root.tiles
            latest: root.latest
            recent: root.recent
            kept: root.keptMarks(root.latest.concat(root.recent), root.bookmarkKeys)
            bookmarks: root.bookmarkKeys.length
            sync: root.homeSync
            busy: root.homeBusy
            error: root.homeError
            offline: root.offline
            avail: root.homeAvail
            pack: root.packLine()
            onTileOpened: tile => root.openTile(tile)
            onOpened: item => root.openItem(item)
            onHeld: item => root.rowMenu(item)
        }

        RowList {
            id: listView
            objectName: "listView"
            anchors.fill: parent
            visible: root.view === "list"
            s: root.s
            title: root.listTitle(root.listParams)
            subtitle: root.listSubtitle(root.listParams)
            noted: root.listNote !== ""
            items: root.rows
            page: root.listPage
            more: root.listMore
            total: root.listTotal
            busy: root.listBusy
            error: root.listError
            sync: root.listSync
            offline: root.offline
            avail: root.listAvail
            kept: root.keptMarks(root.rows, root.bookmarkKeys)
            empty: {
                if (root.listParams.list === "inbox")
                    return "Inbox zero.";
                if (root.listParams.filter === "search" && !root.listParams.query)
                    return "Tap Search to look for repositories.";
                return "Nothing here.";
            }
            onOpened: item => root.openItem(item)
            onHeld: item => root.rowMenu(item)
        }

        DraftList {
            id: draftsView
            anchors.fill: parent
            visible: root.view === "drafts"
            s: root.s
            items: root.drafts
            selected: root.draftSelected
            offline: root.offline
            onPicked: index => root.draftSelectedId = root.drafts[index].id
        }

        Item {
            anchors.fill: parent
            visible: root.view === "doc"

            TitleBar {
                id: docBar
                objectName: "docBar"
                width: parent.width
                s: root.s
                title: {
                    if (root.head.kind === "files")
                        return "Files changed";
                    if (root.head.kind === "repo")
                        return root.head.repo;
                    if (root.docParams.op === "release")
                        return root.docParams.repo.split("/")[1] + " " + root.docParams.query;
                    if (root.docParams.number > 0)
                        return root.docParams.repo.split("/")[1] + " #" + root.docParams.number;
                    return root.docParams.repo;
                }
                subtitle: root.docParams.repo
                aside: root.docBusy ? "Loading…" : "Page " + (readerView.page + 1) + " / " + readerView.pageCount
                sync: root.docBusy ? "" : root.docSync
            }

            Reader {
                id: readerView
                anchors.top: docBar.bottom
                anchors.bottom: parent.bottom
                width: parent.width
                s: root.s
                model: blockModel
                head: root.head
                busy: root.docBusy
                error: root.docError
                onRetryRequested: root.reloadDoc(0)
            }
        }

        Rectangle {
            objectName: "notice"
            visible: root.notice !== ""
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(40 * root.s)
            anchors.horizontalCenter: parent.horizontalCenter
            width: Math.min(parent.width - Math.round(80 * root.s), noticeText.implicitWidth + Math.round(64 * root.s))
            height: noticeText.implicitHeight + Math.round(36 * root.s)
            radius: Math.round(20 * root.s)
            color: "black"

            Text {
                id: noticeText
                anchors.centerIn: parent
                width: Math.min(implicitWidth, parent.parent.width - Math.round(140 * root.s))
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: root.notice
                color: "white"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * root.s)
            }
        }
    }

    ListModel {
        id: blockModel
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: root.s

        // Sign-in.
        RailButton {
            objectName: "signIn"
            visible: root.view === "login"
            s: root.s
            selected: true
            text: root.authState === "pending" ? "New code" : "Sign in"
            enabled: !root.noClient && !root.authBusy
            onClicked: root.startLogin()
        }

        // Home.
        RailButton {
            objectName: "signOut"
            visible: root.view === "home"
            s: root.s
            text: "Sign out"
            onClicked: root.openSheet("signout", "Sign out of GitHub?", "The token is removed from the tablet. Revoke it on github.com (Settings, Applications) to end it everywhere.", [{ key: "yes", label: "Sign out" }], null)
        }

        RailButton {
            objectName: "networkButton"
            visible: root.view === "home"
            s: root.s
            caption: "Réseau"
            value: root.forcedOffline ? "Coupé" : "Auto"
            selected: root.forcedOffline
            onClicked: root.toggleNetwork()
        }

        RailButton {
            objectName: "prepButton"
            visible: root.view === "home"
            s: root.s
            caption: "Pack hors ligne"
            value: root.prepRunning ? "Annuler" : "Préparer"
            enabled: root.prepRunning || !root.forcedOffline
            onClicked: root.togglePrep()
        }

        RailButton {
            objectName: "draftsButton"
            visible: root.view === "home"
            s: root.s
            caption: "Brouillons"
            value: String(root.drafts.length)
            onClicked: root.openDrafts()
        }

        // Drafts: high in the rail, away from the confirmation button of
        // the sheet it opens.
        RailButton {
            objectName: "draftSend"
            visible: root.view === "drafts"
            s: root.s
            text: "Envoyer"
            enabled: root.selectedDraft !== null && !root.forcedOffline
            onClicked: root.sendDraftMenu(root.selectedDraft)
        }

        RailButton {
            objectName: "draftEdit"
            visible: root.view === "drafts"
            s: root.s
            text: "Modifier"
            enabled: root.selectedDraft !== null
            onClicked: root.editDraftStart(root.selectedDraft)
        }

        RailButton {
            objectName: "draftRemove"
            visible: root.view === "drafts"
            s: root.s
            text: "Supprimer"
            textSize: 24
            enabled: root.selectedDraft !== null
            onClicked: root.deleteDraftMenu(root.selectedDraft)
        }

        // Lists. An explore list always has Search, Période, Langage and
        // Show, dimmed where they do not apply, so each keeps its place.
        RailButton {
            objectName: "queryButton"
            visible: root.view === "list" && root.exploreList
            s: root.s
            caption: "Search"
            value: root.listParams.filter === "search" ? (root.listParams.query || "") : ""
            enabled: root.listParams.filter === "search"
            onClicked: root.openSearch()
        }

        RailButton {
            objectName: "periodButton"
            visible: root.view === "list" && root.exploreList
            s: root.s
            caption: "Période"
            value: root.trendingList ? root.periods[root.listParams.period || "week"] : ""
            enabled: root.trendingList && !root.offline
            onClicked: root.cyclePeriod()
        }

        RailButton {
            objectName: "languageButton"
            visible: root.view === "list" && root.exploreList
            s: root.s
            caption: "Langage"
            value: root.trendingList ? root.languageLabel(root.listParams.query || "") : ""
            valueSize: 22
            enabled: root.trendingList && !root.offline
            onClicked: root.languageMenu()
        }

        RailButton {
            objectName: "filterButton"
            visible: root.view === "list" && root.listParams.repo === ""
            s: root.s
            caption: "Show"
            value: root.filterLabel(root.listParams)
            // A child list belongs to what opened it; a person has views.
            enabled: !root.childList || root.userList
            onClicked: root.filterMenu()
        }

        RailButton {
            objectName: "statusButton"
            visible: root.view === "list" && (root.listParams.list === "pulls" || root.listParams.list === "issues")
            s: root.s
            caption: "State"
            value: root.listParams.status === "closed" ? "Closed" : "Open"
            onClicked: root.setListParams({ status: root.listParams.status === "closed" ? "open" : "closed" })
        }

        RailButton {
            objectName: "readAll"
            visible: root.view === "list" && root.listParams.list === "inbox"
            s: root.s
            text: "Read all"
            enabled: root.rows.length > 0
            onClicked: root.openSheet("readall", "Mark every notification read?", "Read notifications stay in the inbox under All.", [{ key: "yes", label: "Read all" }], null)
        }

        // Documents: a conversation or a repository can be bookmarked.
        RailButton {
            objectName: "bookmarkButton"
            visible: root.view === "doc" && (root.isThread || root.head.kind === "repo")
            s: root.s
            caption: "Signet"
            value: root.docKept ? "Gardé" : "Garder"
            selected: root.docKept
            onClicked: root.setBookmark(root.docRow(), !root.docKept)
        }

        // Conversation of a pull request or an issue.
        RailButton {
            objectName: "reviewButton"
            visible: root.view === "doc" && root.isThread
            s: root.s
            text: root.isPR && root.head.isAuthor !== true ? "Review" : "Comment"
            enabled: !root.docBusy
            onClicked: {
                root.composeMode = "write";
                root.composeError = "";
                root.composeOpen = true;
            }
        }

        RailButton {
            objectName: "mergeButton"
            visible: root.view === "doc" && root.isPR
            s: root.s
            text: "Merge"
            enabled: root.canMerge && !root.docBusy
            onClicked: root.mergeMenu()
        }

        RailButton {
            objectName: "closeThread"
            visible: root.view === "doc" && root.isThread
            s: root.s
            text: root.threadOpen ? "Close " + (root.isPR ? "PR" : "issue") : "Reopen"
            textSize: 24
            enabled: root.canClose && root.head.state !== "merged" && !root.docBusy
            onClicked: root.closeMenu()
        }

        RailButton {
            objectName: "filesButton"
            visible: root.view === "doc" && root.isPR
            s: root.s
            caption: "Files"
            value: root.head.files !== undefined ? String(root.head.files) : ""
            onClicked: root.openDoc({ op: "files", repo: root.head.repo, number: root.head.number, thread: "" })
        }

        RailButton {
            objectName: "linkedButton"
            visible: root.view === "doc" && root.isPR
            s: root.s
            caption: "Issue liée"
            value: (root.head.linked || []).length > 1 ? (root.head.linked.length + " issues") : ((root.head.linked || []).length === 1 ? "#" + root.head.linked[0].number : "aucune")
            enabled: (root.head.linked || []).length > 0
            onClicked: root.linkedMenu()
        }

        RailButton {
            objectName: "repoButton"
            visible: root.view === "doc" && (root.isThread || root.head.kind === "release")
            s: root.s
            text: "Repository"
            textSize: 24
            onClicked: root.openDoc({ op: "repo", repo: root.head.repo, number: 0, thread: "" })
        }

        RailButton {
            objectName: "doneButton"
            visible: root.view === "doc" && root.isThread && root.docParams.thread !== ""
            s: root.s
            text: "Done"
            onClicked: root.send("act", { op: "act", action: "done", thread: root.docParams.thread })
        }

        // Repository.
        RailButton {
            objectName: "repoTopics"
            visible: root.view === "doc" && root.head.kind === "repo"
            s: root.s
            caption: "Sujets"
            value: String((root.head.topics || []).length)
            enabled: (root.head.topics || []).length > 0
            onClicked: root.topicsMenu()
        }

        RailButton {
            objectName: "repoReleases"
            visible: root.view === "doc" && root.head.kind === "repo"
            s: root.s
            caption: "Sorties"
            value: root.head.releases !== undefined ? String(root.head.releases) : ""
            enabled: root.head.releases !== 0
            onClicked: root.openExplore("repo-releases", root.head.repo, root.head.repo)
        }

        RailButton {
            objectName: "repoAuthor"
            visible: root.view === "doc" && root.head.kind === "repo"
            s: root.s
            caption: "Auteur"
            value: root.repoOwner()
            valueSize: 22
            onClicked: root.openExplore("user", root.repoOwner(), root.repoOwner())
        }

        RailButton {
            objectName: "repoPulls"
            visible: root.view === "doc" && root.head.kind === "repo"
            s: root.s
            caption: "Pull requests"
            value: root.head.pulls !== undefined ? String(root.head.pulls) : ""
            onClicked: root.openList({ list: "pulls", filter: "", status: "open", repo: root.head.repo })
        }

        RailButton {
            objectName: "repoIssues"
            visible: root.view === "doc" && root.head.kind === "repo"
            s: root.s
            caption: "Issues"
            value: root.head.issues !== undefined ? String(root.head.issues) : ""
            onClicked: root.openList({ list: "issues", filter: "", status: "open", repo: root.head.repo })
        }

        RailButton {
            objectName: "foldButton"
            visible: root.view === "doc" && (root.isThread || root.head.kind === "files")
            s: root.s
            text: "Fold all"
            enabled: !root.docBusy
            onClicked: root.reader.foldAll()
        }

        RailButton {
            objectName: "latestButton"
            visible: root.view === "doc" && root.isThread
            s: root.s
            text: "Latest"
            enabled: !root.atLastPage
            onClicked: root.reader.lastPage()
        }

        // Always at the same place.
        RailButton {
            objectName: "refreshButton"
            visible: root.view === "home" || root.view === "list"
            s: root.s
            text: "Refresh"
            onClicked: root.view === "home" ? root.requestHome() : root.requestList(root.listPage)
        }

        RailButton {
            objectName: "previousPage"
            visible: root.view === "list" || root.view === "doc" || root.view === "drafts"
            s: root.s
            text: "Previous"
            enabled: !root.atFirstPage
            onClicked: root.previousPage()
        }

        RailButton {
            objectName: "nextPage"
            visible: root.view === "list" || root.view === "doc" || root.view === "drafts"
            s: root.s
            text: "Next"
            enabled: !root.atLastPage
            onClicked: root.nextPage()
        }

        RailButton {
            objectName: "backButton"
            visible: root.view === "list" || root.view === "doc" || root.view === "drafts"
            s: root.s
            text: "Back"
            onClicked: root.back()
        }

        RailButton {
            objectName: "closeButton"
            s: root.s
            text: "Close"
            onClicked: root.close()
        }
    }

    Compose {
        id: composer
        anchors.fill: parent
        visible: root.composeOpen
        s: root.s
        title: root.composeMode === "draft" && root.editDraft ? root.editDraft.repo + " #" + root.editDraft.number + " · " + (root.editDraft.title || "") : (root.head.title || "")
        mode: root.composeMode
        offline: root.offline
        canReview: root.composeMode === "draft" ? (root.editDraft !== null && root.editDraft.canReview === true) : root.canReviewHead
        busy: root.composeBusy
        error: root.composeError
        onSent: (action, body) => root.sendCompose(action, body)
        onCancelled: {
            root.composeOpen = false;
            if (root.composeMode === "draft")
                root.leaveDraftEditor();
        }
    }

    // Above the composer: the draft editor asks to confirm a deletion.
    Sheet {
        anchors.fill: parent
        visible: root.sheetKind !== ""
        s: root.s
        title: root.sheetTitle
        detail: root.sheetDetail
        options: root.sheetOptions
        busy: root.sheetBusy
        error: root.sheetError
        onChosen: key => root.onSheetChosen(key)
        onCancelled: root.closeSheet()
    }

    SwipeArea {
        anchors.fill: parent
        visible: !root.overlay
        enabled: !root.overlay
        onSwipedLeft: root.nextPage()
        onSwipedRight: {
            if (root.atFirstPage && (root.view === "list" || root.view === "doc" || root.view === "drafts"))
                root.back();
            else
                root.previousPage();
        }
        onDragged: distance => {
            if (Math.abs(distance) < 150)
                return;
            if (distance > 0)
                root.nextPage();
            else
                root.previousPage();
        }
        onSwipedUpFromBottom: root.close()
    }
}
