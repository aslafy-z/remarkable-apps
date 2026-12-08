import QtQuick 2.15
import net.asivery.AppLoad 1.0

// Kubernetes browser for AppLoad. This file owns the state, the exchange
// with the backend, the navigation and the gestures; the other files only
// draw.
//
// Messages are JSON objects of AppLoad type 1. Requests carry "op" and a
// "req" number that the backend echoes; an answer is used only while its
// number is the latest of its slot (see pending), so answers to a request
// the reader has moved on from are dropped. Events carry "ev": ready,
// contexts, pulse, namespaces, kinds, list, overview, doc (a page of text,
// in slices), alerts (in slices), done or error.
Rectangle {
    id: root

    // AppLoad contract: emitting close() closes the application, and
    // unloading() is called before the frontend is destroyed.
    signal close

    function unloading() {
        watchdog.stop();
        autoTimer.stop();
        followTimer.stop();
        noticeTimer.stop();
    }

    // Layout scale, 1 on the 1404 px wide screen of the rM2. Every size in
    // the views is multiplied by it, so the app also fits a window.
    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1

    readonly property var podsKind: ({ group: "", version: "v1", resource: "pods", kind: "Pod", namespaced: true })
    readonly property var eventsKind: ({ group: "", version: "v1", resource: "events", kind: "Event", namespaced: true })
    // Kinds kept at the head of the kind picker.
    readonly property int maxRecents: 6

    property alias endpoint: appload
    // Milliseconds between two reloads of the list while Auto is on, and of
    // a log while Follow is on.
    property int autoInterval: 20000
    property int followInterval: 5000

    // "home", "list", "detail" or "alerts".
    property string view: "home"
    property int requestId: 0
    // Number of the latest request of each slot: the kubeconfig contexts,
    // the home summary, the list, the page of an object, the content of a
    // picker, an action, the alerts.
    property var pending: ({ ctx: 0, pulse: 0, list: 0, doc: 0, pick: 0, act: 0, alerts: 0 })
    // A message from the backend has arrived.
    property bool backendSeen: false
    property int startAttempts: 0
    // The contexts are known and one is selected.
    property bool started: false

    property var contexts: []
    property string ctx: ""
    // Empty for all namespaces.
    property string ns: ""
    property var kind: podsKind
    // Selectors and label of a list opened from an object.
    property string labels: ""
    property string fields: ""
    property string scopeLabel: ""
    // Part of a name the list is filtered on.
    property string filter: ""
    property var recents: []
    // Lists and objects left behind by drilling down, oldest first.
    property var trail: []

    property var tiles: []
    property var podStates: []
    property var warnings: []
    property string pulseTime: ""
    // The incident briefing of the home page and the objects its incidents
    // open.
    property var brief: null
    property var briefTargets: []
    property bool pulseOffline: false
    property bool pulseBusy: true
    property string pulseError: ""
    // Alert counts of the home page, or null.
    property var pulseAlerts: null

    property var alertItems: []
    property var alertBuffer: []
    property var silences: []
    property var alertSummary: null
    property string alertsTime: ""
    property bool alertsOffline: false
    property string alertsSource: ""
    property string alertsNote: ""
    property bool alertsBusy: false
    property string alertsError: ""

    property var columns: []
    property var rows: []
    property int offset: 0
    property int total: 0
    property int bad: 0
    property string listTime: ""
    property bool listOffline: false
    property bool listBusy: false
    property string listError: ""
    property bool problems: false
    property bool auto: false
    // Outcome of the last action, shown for a while.
    property string notice: ""

    // "" when closed, else "context", "namespace", "kind", "container" or
    // "menu" (the actions of a row).
    property string pickerKind: ""
    property var pickerItems: []
    property var pickerBuffer: []
    property bool pickerBusy: false
    property string pickerError: ""
    // Resource types already fetched, by context.
    property var kindsByContext: ({})

    property bool filterOpen: false
    property string filterDraft: ""

    // Row open in the detail view, or the one a row menu is about.
    property var target: null
    property string tab: "info"
    property var overview: null
    property var docLines: []
    property var docBuffer: []
    property bool docBusy: false
    property string docError: ""
    property var related: []
    property var containers: []
    property string container: ""
    property bool previous: false
    property bool follow: false
    // spec.replicas of the object, -1 when it has none.
    property int replicas: -1

    // "" when closed, else "delete", "restart" or "scale".
    property string confirmAction: ""
    property int scaleTo: 0
    property bool actBusy: false
    property string actError: ""

    readonly property bool isPod: kind.group === "" && kind.resource === "pods"
    readonly property bool canDelete: isPod || (kind.group === "batch" && kind.resource === "jobs")
    readonly property bool canRestart: kind.group === "apps" && ["deployments", "statefulsets", "daemonsets"].indexOf(kind.resource) >= 0
    readonly property bool canScale: kind.group === "apps" && ["deployments", "statefulsets"].indexOf(kind.resource) >= 0 && replicas >= 0

    anchors.fill: parent
    color: "white"

    // Close only closes the window and leaves the backend to AppLoad:
    // terminate() made a backend exit under AppLoad 0.4.2, which then
    // crashed xochitl ("double free or corruption", 2026-12-02 06:51).
    function send(slot, payload) {
        requestId += 1;
        pending[slot] = requestId;
        payload.req = requestId;
        appload.sendMessage(1, JSON.stringify(payload));
    }

    // ---- start and home ----

    function loadContexts() {
        pulseError = "";
        pulseBusy = true;
        send("ctx", { op: "contexts" });
    }

    function loadPulse() {
        pulseError = "";
        pulseBusy = true;
        send("pulse", { op: "pulse", ctx: ctx });
    }

    function refreshHome() {
        if (started)
            loadPulse();
        else
            loadContexts();
    }

    function goHome() {
        view = "home";
        clearScope();
        loadPulse();
    }

    // Opens the list of a kind with nothing narrowing it.
    function openKind(newKind, namespace, onlyProblems) {
        clearScope();
        kind = newKind;
        ns = namespace;
        problems = onlyProblems;
        filter = "";
        offset = 0;
        view = "list";
        noteKind(newKind);
        remember();
        loadList(true, false);
    }

    // ---- alerts ----

    function openAlerts() {
        clearScope();
        view = "alerts";
        loadAlerts();
    }

    function loadAlerts() {
        alertsError = "";
        alertsBusy = true;
        alertBuffer = [];
        send("alerts", { op: "alerts", ctx: ctx });
    }

    // Opens the object an alert is about, keeping the way back to the
    // alert.
    function openAlertTarget(t) {
        trail = trail.concat([{
            alert: true,
            ns: ns,
            kind: kind,
            labels: labels,
            fields: fields,
            scopeLabel: scopeLabel,
            filter: filter,
            problems: problems,
            offset: offset
        }]);
        kind = t.kind;
        ns = t.ns || "";
        labels = "";
        fields = "";
        scopeLabel = "";
        pending.alerts = 0;
        alertsBusy = false;
        openDetail({ name: t.name, ns: t.ns || "" }, "info");
    }

    // Opens the object an incident of the briefing names; Back returns
    // home.
    function openBriefTarget(t) {
        if (!t)
            return;
        clearScope();
        trail = [{ home: true, ns: ns, kind: kind, filter: filter, problems: problems, offset: offset }];
        kind = t.kind;
        ns = t.ns || "";
        filter = "";
        openDetail({ name: t.name, ns: t.ns || "" }, "info");
    }

    // Back from an object: to the alert or the home page it was opened
    // from, else to the list.
    function leaveDetail() {
        const frame = trail.length > 0 ? trail[trail.length - 1] : null;
        if (frame !== null && frame.home) {
            trail = [];
            ns = frame.ns;
            kind = frame.kind;
            filter = frame.filter;
            problems = frame.problems;
            offset = frame.offset;
            follow = false;
            pending.doc = 0;
            docBusy = false;
            view = "home";
            return;
        }
        if (frame === null || !frame.alert) {
            backToList();
            return;
        }
        trail = trail.slice(0, -1);
        ns = frame.ns;
        kind = frame.kind;
        labels = frame.labels;
        fields = frame.fields;
        scopeLabel = frame.scopeLabel;
        filter = frame.filter;
        problems = frame.problems;
        offset = frame.offset;
        follow = false;
        pending.doc = 0;
        docBusy = false;
        view = "alerts";
    }

    function onAlertsSlice(ev) {
        if (ev.seq === 0)
            alertBuffer = [];
        alertBuffer = alertBuffer.concat(ev.items || []);
        if (!ev.last)
            return;
        alertsBusy = false;
        alertItems = alertBuffer;
        alertBuffer = [];
        silences = ev.silences || [];
        alertSummary = ev.summary || null;
        alertsTime = ev.time || "";
        alertsOffline = ev.offline === true;
        alertsSource = ev.source || "";
        alertsNote = ev.note || "";
        pulseAlerts = alertSummary;
    }

    function browse() {
        offset = 0;
        view = "list";
        loadList(true, false);
    }

    // ---- list ----

    // Asks for the current page of the list. refresh reads the cluster
    // again; quiet keeps the rows on screen until the answer replaces them.
    function loadList(refresh, quiet) {
        if (!quiet)
            rows = [];
        listError = "";
        listBusy = true;
        send("list", {
            op: "list",
            ctx: ctx,
            ns: kind.namespaced ? ns : "",
            kind: kind,
            labels: labels,
            fields: fields,
            filter: filter,
            offset: offset,
            count: list.perPage,
            refresh: refresh,
            problems: problems
        });
    }

    function turnPage(direction) {
        offset = Math.max(0, offset + direction * list.perPage);
        loadList(false, false);
    }

    function clearScope() {
        labels = "";
        fields = "";
        scopeLabel = "";
        trail = [];
    }

    function sameKind(a, b) {
        return a.group === b.group && a.resource === b.resource;
    }

    // Puts a kind at the head of the recently used ones.
    function noteKind(used) {
        recents = [used].concat(recents.filter(k => !sameKind(k, used))).slice(0, maxRecents);
    }

    // Stores the view for the next start. The backend does not answer.
    function remember() {
        appload.sendMessage(1, JSON.stringify({ op: "remember", req: 0, ctx: ctx, ns: ns, kind: kind, recents: recents }));
    }

    function applyFilter() {
        filterOpen = false;
        if (filterDraft === filter)
            return;
        filter = filterDraft;
        offset = 0;
        loadList(false, false);
    }

    // ---- pickers ----

    function kindEntries(kinds) {
        const entry = (k, pinned) => ({
            label: k.resource,
            sub: k.group === "" ? "core/" + k.version : k.group + "/" + k.version,
            value: k,
            pinned: pinned,
            current: sameKind(k, kind)
        });
        const known = recents.filter(r => kinds.some(k => sameKind(k, r)));
        const rest = kinds.filter(k => !known.some(r => sameKind(k, r)));
        return known.map(k => entry(k, true)).concat(rest.map(k => entry(k, k.common === true)));
    }

    function openPicker(what) {
        pickerKind = what;
        pickerBuffer = [];
        pickerError = "";
        pickerBusy = false;
        pending.pick = 0;
        switch (what) {
        case "context":
            pickerItems = contexts.map(c => ({ label: c.name, sub: c.cluster, value: c.name, current: c.name === ctx }));
            break;
        case "container":
            pickerItems = containers.map(c => ({ label: c, value: c, current: c === container }));
            break;
        case "namespace":
            pickerItems = [];
            pickerBusy = true;
            send("pick", { op: "namespaces", ctx: ctx });
            break;
        case "kind":
            if (kindsByContext[ctx]) {
                pickerItems = kindEntries(kindsByContext[ctx]);
                break;
            }
            pickerItems = [];
            pickerBusy = true;
            send("pick", { op: "kinds", ctx: ctx });
            break;
        }
    }

    // Offers what can be done with a row without opening it first.
    function openMenu(row) {
        target = row;
        replicas = -1;
        const items = [{ label: "Open", value: "info" }, { label: "YAML", value: "yaml" }];
        if (isPod)
            items.push({ label: "Logs", value: "logs" });
        if (canRestart)
            items.push({ label: "Restart", value: "restart" });
        if (canDelete)
            items.push({ label: "Delete", value: "delete" });
        pickerError = "";
        pickerBusy = false;
        pickerItems = items;
        pickerKind = "menu";
    }

    function closePicker() {
        pickerKind = "";
        pickerItems = [];
        pending.pick = 0;
    }

    function pick(index) {
        const value = pickerItems[index].value;
        const what = pickerKind;
        closePicker();
        switch (what) {
        case "container":
            container = value;
            loadDoc(false);
            return;
        case "menu":
            if (value === "restart" || value === "delete")
                ask(value);
            else
                openDetail(target, value);
            return;
        case "context":
            if (value !== ctx)
                ns = "";
            ctx = value;
            break;
        case "namespace":
            ns = value;
            break;
        case "kind":
            kind = value;
            noteKind(value);
            break;
        }
        clearScope();
        offset = 0;
        remember();
        if (view === "home")
            loadPulse();
        else
            loadList(true, false);
    }

    // ---- detail and drill-down ----

    function openDetail(row, tabName) {
        target = row;
        tab = tabName;
        overview = null;
        related = [];
        containers = [];
        container = "";
        previous = false;
        follow = false;
        replicas = -1;
        view = "detail";
        loadDoc(false);
    }

    // Asks for the current tab of the open object. quiet keeps what is on
    // screen until the answer replaces it.
    function loadDoc(quiet) {
        docBuffer = [];
        docError = "";
        docBusy = true;
        if (!quiet) {
            docLines = [];
            if (tab === "info")
                overview = null;
            detail.showStart();
        }
        send("doc", {
            op: "get",
            view: tab === "info" ? "overview" : tab,
            ctx: ctx,
            ns: target.ns || "",
            name: target.name,
            kind: kind,
            container: container,
            previous: previous,
            cols: detail.cols
        });
    }

    function selectTab(name) {
        tab = name;
        follow = false;
        loadDoc(false);
    }

    function openContainerLogs(name) {
        container = name;
        previous = false;
        selectTab("logs");
    }

    function backToList() {
        view = "list";
        follow = false;
        // Discards what is left of a page still being received.
        pending.doc = 0;
        docBusy = false;
        loadList(false, false);
    }

    // Opens a list reached from the open object, such as its pods, keeping
    // the way back.
    function openRelated(rel) {
        trail = trail.concat([{
            ns: ns,
            kind: kind,
            labels: labels,
            fields: fields,
            scopeLabel: scopeLabel,
            filter: filter,
            problems: problems,
            offset: offset,
            target: target
        }]);
        scopeLabel = overview !== null && overview.title ? overview.title : kind.kind + " " + target.name;
        kind = rel.kind;
        ns = rel.ns || "";
        labels = rel.labels || "";
        fields = rel.fields || "";
        filter = "";
        problems = false;
        offset = 0;
        view = "list";
        pending.doc = 0;
        loadList(true, false);
    }

    // Returns from a drilled-down list to the object it was opened from.
    function popTrail() {
        const frame = trail[trail.length - 1];
        trail = trail.slice(0, -1);
        ns = frame.ns;
        kind = frame.kind;
        labels = frame.labels;
        fields = frame.fields;
        scopeLabel = frame.scopeLabel;
        filter = frame.filter;
        problems = frame.problems;
        offset = frame.offset;
        pending.list = 0;
        listBusy = false;
        openDetail(frame.target, "info");
    }

    // ---- actions ----

    function ask(action) {
        actError = "";
        actBusy = false;
        scaleTo = Math.max(0, replicas);
        confirmAction = action;
    }

    function act() {
        actError = "";
        actBusy = true;
        send("act", {
            op: "act",
            action: confirmAction,
            ctx: ctx,
            ns: target.ns || "",
            name: target.name,
            kind: kind,
            replicas: scaleTo
        });
    }

    function closeConfirm() {
        confirmAction = "";
        actBusy = false;
        pending.act = 0;
    }

    function question() {
        if (target === null)
            return "";
        const what = kind.kind.toLowerCase() + " " + target.name;
        switch (confirmAction) {
        case "delete":
            return "Delete " + what + "?";
        case "restart":
            return "Restart " + what + "?";
        case "scale":
            return "Scale " + what;
        }
        return "";
    }

    function consequence() {
        switch (confirmAction) {
        case "delete":
            return isPod ? "Its controller, if it has one, starts a new pod." : "Its pods are deleted with it.";
        case "restart":
            return "Its pods are replaced one after another.";
        case "scale":
            return "Currently " + replicas + (replicas === 1 ? " replica." : " replicas.");
        }
        return "";
    }

    // ---- gestures ----

    // A swipe or a long drag: one page of whatever is in front, forward
    // when direction is positive.
    function turnGesture(direction) {
        if (confirmAction !== "" || filterOpen)
            return;
        if (pickerKind !== "")
            picker.turn(direction);
        else if (view === "alerts")
            alertsView.turn(direction);
        else if (view === "detail")
            detail.turn(direction);
        else if (view === "list" && (direction > 0 ? list.hasNext : list.hasPrevious))
            turnPage(direction);
    }

    // A vertical drag of some pixels, upwards when distance is positive: an
    // object follows the finger, the paged views turn.
    function dragGesture(distance) {
        if (confirmAction !== "" || filterOpen)
            return;
        if (pickerKind === "" && view === "detail")
            detail.dragBy(distance);
        else if (pickerKind === "" && view === "alerts" && alertsView.opened)
            alertsView.scrollBy(distance);
        else if (Math.abs(distance) >= gestures.minTravel)
            turnGesture(distance > 0 ? 1 : -1);
    }

    // ---- events of the backend ----

    function onContexts(ev) {
        contexts = ev.items || [];
        if (started)
            return;
        const names = contexts.map(c => c.name);
        if (names.length === 0) {
            pulseBusy = false;
            pulseError = "The kubeconfig on the tablet has no context.";
            return;
        }
        if (ev.saved && names.indexOf(ev.saved.ctx) >= 0) {
            ctx = ev.saved.ctx;
            ns = ev.saved.ns || "";
            kind = ev.saved.kind;
            recents = ev.saved.recents || [];
        } else {
            ctx = names.indexOf(ev.current) >= 0 ? ev.current : names[0];
            ns = "";
        }
        started = true;
        loadPulse();
    }

    function onPickerSlice(ev) {
        if (ev.seq === 0)
            pickerBuffer = [];
        pickerBuffer = pickerBuffer.concat(ev.items || []);
        if (!ev.last)
            return;
        pickerBusy = false;
        if (ev.ev === "kinds") {
            kindsByContext[ctx] = pickerBuffer;
            pickerItems = kindEntries(pickerBuffer);
        } else {
            const all = [{ label: "All namespaces", value: "", pinned: true, current: ns === "" }];
            pickerItems = all.concat(pickerBuffer.map(n => ({ label: n, value: n, current: n === ns })));
        }
        pickerBuffer = [];
    }

    function onOverview(ev) {
        docBusy = false;
        overview = ev;
        related = ev.related || [];
        containers = ev.containerNames || [];
        replicas = ev.replicas === undefined ? -1 : ev.replicas;
    }

    function onDocSlice(ev) {
        if (ev.seq === 0) {
            docBuffer = [];
            if (ev.containers)
                containers = ev.containers;
            if (ev.container)
                container = ev.container;
        }
        docBuffer = docBuffer.concat(ev.lines || []);
        if (!ev.last)
            return;
        // A reload that follows a log keeps the reader at the end.
        const stay = docLines.length > 0 && tab !== "logs";
        docLines = docBuffer;
        docBuffer = [];
        docBusy = false;
        if (tab === "logs")
            detail.showEnd();
        else if (!stay)
            detail.showStart();
    }

    function onDone(ev) {
        const action = confirmAction;
        closeConfirm();
        notice = ev.message;
        noticeTimer.restart();
        if (view === "list") {
            loadList(true, false);
        } else if (action === "delete") {
            backToList();
        } else {
            tab = "info";
            loadDoc(false);
        }
    }

    function onError(ev) {
        switch (ev.req) {
        case pending.ctx:
        case pending.pulse:
            pulseBusy = false;
            pulseError = ev.message;
            // The contexts have to be read again once a kubeconfig is there.
            if (ev.code === "nokubeconfig" || ev.code === "nocontext")
                started = false;
            break;
        case pending.list:
            rows = [];
            listBusy = false;
            listError = ev.message;
            break;
        case pending.doc:
            docBusy = false;
            docError = ev.message;
            follow = false;
            break;
        case pending.pick:
            pickerBusy = false;
            pickerError = ev.message;
            break;
        case pending.act:
            actBusy = false;
            actError = ev.message;
            break;
        case pending.alerts:
            alertsBusy = false;
            alertsError = ev.message;
            break;
        }
    }

    function handleMessage(type, contents) {
        if (type !== 1)
            return;
        let ev;
        try {
            ev = JSON.parse(contents);
        } catch (e) {
            console.log("[kube] invalid message from the backend: " + e);
            return;
        }
        backendSeen = true;

        switch (ev.ev) {
        case "ready":
            // A request sent before the backend was connected is lost.
            if (!started)
                loadContexts();
            break;
        case "contexts":
            if (ev.req === pending.ctx)
                onContexts(ev);
            break;
        case "pulse":
            if (ev.req !== pending.pulse)
                break;
            pulseBusy = false;
            tiles = ev.tiles || [];
            podStates = ev.states || [];
            warnings = ev.warnings || [];
            pulseAlerts = ev.alerts || null;
            pulseOffline = ev.offline === true;
            pulseTime = ev.time;
            brief = ev.brief || null;
            briefTargets = ev.targets || [];
            break;
        case "brief":
            brief = ev.brief || null;
            briefTargets = ev.targets || [];
            break;
        case "alerts":
            if (ev.req === pending.alerts)
                onAlertsSlice(ev);
            break;
        case "namespaces":
        case "kinds":
            if (ev.req === pending.pick)
                onPickerSlice(ev);
            break;
        case "list":
            if (ev.req !== pending.list)
                break;
            listBusy = false;
            columns = ev.columns || [];
            offset = ev.offset;
            total = ev.total;
            bad = ev.bad;
            listTime = ev.time;
            listOffline = ev.offline === true;
            rows = ev.items || [];
            break;
        case "overview":
            if (ev.req === pending.doc)
                onOverview(ev);
            break;
        case "doc":
            if (ev.req === pending.doc)
                onDocSlice(ev);
            break;
        case "done":
            if (ev.req === pending.act)
                onDone(ev);
            break;
        case "error":
            if (ev.req > 0)
                onError(ev);
            break;
        }
    }

    AppLoad {
        id: appload
        applicationID: "kube"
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
            root.loadContexts();
            if (root.startAttempts >= 5)
                root.pulseError = "The backend does not answer. Close the app, then open it again.";
        }
    }

    Timer {
        id: autoTimer
        interval: root.autoInterval
        repeat: true
        running: root.auto && root.view === "list" && root.pickerKind === "" && !root.filterOpen
        onTriggered: {
            if (!root.listBusy)
                root.loadList(true, true);
        }
    }

    Timer {
        id: followTimer
        interval: root.followInterval
        repeat: true
        running: root.follow && root.view === "detail" && root.tab === "logs" && root.pickerKind === ""
        onTriggered: {
            if (!root.docBusy)
                root.loadDoc(true);
        }
    }

    Timer {
        id: noticeTimer
        interval: 10000
        onTriggered: root.notice = ""
    }

    Home {
        objectName: "home"
        anchors.fill: parent
        visible: root.view === "home"
        s: root.s
        ctx: root.ctx
        tiles: root.tiles
        podStates: root.podStates
        warnings: root.warnings
        alerts: root.pulseAlerts
        time: root.pulseTime
        offline: root.pulseOffline
        busy: root.pulseBusy
        error: root.pulseError
        brief: root.brief
        briefTargets: root.briefTargets
        onBriefOpened: target => root.openBriefTarget(target)
        onTileOpened: tile => root.openKind(tile.kind, "", false)
        onStateOpened: podState => root.openKind(root.podsKind, "", podState.bad === true)
        onWarningOpened: warning => root.openKind(root.eventsKind, warning.ns || "", false)
        onContextRequested: root.openPicker("context")
        onAlertsRequested: root.openAlerts()
        onBrowseRequested: root.browse()
        onRefreshRequested: root.refreshHome()
        onCloseRequested: root.close()
    }

    ResourceList {
        id: list
        objectName: "resourceList"
        anchors.fill: parent
        visible: root.view === "list"
        s: root.s
        ctx: root.ctx
        ns: root.ns
        kind: root.kind
        columns: root.columns
        rows: root.rows
        offset: root.offset
        total: root.total
        bad: root.bad
        time: root.listTime
        offline: root.listOffline
        busy: root.listBusy
        error: root.listError
        problems: root.problems
        auto: root.auto
        notice: root.notice
        scopeLabel: root.scopeLabel
        filter: root.filter
        canGoBack: root.trail.length > 0
        onCloseRequested: root.close()
        onHomeRequested: root.goHome()
        onBackRequested: root.popTrail()
        onContextRequested: root.openPicker("context")
        onNamespaceRequested: root.openPicker("namespace")
        onKindRequested: root.openPicker("kind")
        onFilterRequested: {
            root.filterDraft = root.filter;
            root.filterOpen = true;
        }
        onRefreshRequested: {
            root.offset = 0;
            root.loadList(true, false);
        }
        onProblemsToggled: {
            root.problems = !root.problems;
            root.offset = 0;
            root.loadList(false, false);
        }
        onAutoToggled: root.auto = !root.auto
        onRetryRequested: root.loadList(true, false)
        onPreviousRequested: root.turnPage(-1)
        onNextRequested: root.turnPage(1)
        onOpened: row => root.openDetail(row, "info")
        onHeld: row => root.openMenu(row)
    }

    Detail {
        id: detail
        objectName: "detail"
        anchors.fill: parent
        visible: root.view === "detail"
        s: root.s
        heading: root.kind.resource + (root.target && root.target.ns ? " · " + root.target.ns : "")
        name: root.target ? root.target.name : ""
        tab: root.tab
        info: root.overview
        lines: root.docLines
        busy: root.docBusy
        error: root.docError
        hasLogs: root.isPod
        canDelete: root.canDelete
        canRestart: root.canRestart
        canScale: root.canScale
        related: root.related
        containers: root.containers
        container: root.container
        previous: root.previous
        follow: root.follow
        notice: root.notice
        onBackRequested: root.leaveDetail()
        onCloseRequested: root.close()
        onTabRequested: name => root.selectTab(name)
        onRefreshRequested: root.loadDoc(false)
        onRetryRequested: root.loadDoc(false)
        onDeleteRequested: root.ask("delete")
        onRestartRequested: root.ask("restart")
        onScaleRequested: root.ask("scale")
        onContainerRequested: root.openPicker("container")
        onPreviousToggled: {
            root.previous = !root.previous;
            root.loadDoc(false);
        }
        onFollowToggled: root.follow = !root.follow
        onRelatedOpened: target => root.openRelated(target)
        onContainerOpened: name => root.openContainerLogs(name)
    }

    Alerts {
        id: alertsView
        objectName: "alerts"
        anchors.fill: parent
        visible: root.view === "alerts"
        s: root.s
        ctx: root.ctx
        alerts: root.alertItems
        silences: root.silences
        summary: root.alertSummary
        time: root.alertsTime
        offline: root.alertsOffline
        source: root.alertsSource
        note: root.alertsNote
        busy: root.alertsBusy
        error: root.alertsError
        onCloseRequested: root.close()
        onHomeRequested: root.goHome()
        onRefreshRequested: root.loadAlerts()
        onRetryRequested: root.loadAlerts()
        onTargetOpened: target => root.openAlertTarget(target)
    }

    Picker {
        id: picker
        objectName: "picker"
        anchors.fill: parent
        visible: root.pickerKind !== ""
        s: root.s
        title: root.pickerKind === "menu" && root.target ? root.target.name : (({ context: "Context", namespace: "Namespace", kind: "Kind", container: "Container" })[root.pickerKind] || "")
        items: root.pickerItems
        busy: root.pickerBusy
        error: root.pickerError
        onPicked: index => root.pick(index)
        onCancelled: root.closePicker()
    }

    Keyboard {
        objectName: "keyboard"
        anchors.fill: parent
        visible: root.filterOpen
        s: root.s
        title: "Show only the names that contain"
        draft: root.filterDraft
        onEdited: draft => root.filterDraft = draft
        onAccepted: root.applyFilter()
        onCancelled: root.filterOpen = false
    }

    Confirm {
        objectName: "confirm"
        anchors.fill: parent
        visible: root.confirmAction !== ""
        s: root.s
        action: root.confirmAction
        question: root.question()
        consequence: root.consequence()
        replicas: root.scaleTo
        busy: root.actBusy
        error: root.actError
        onConfirmed: root.act()
        onCancelled: root.closeConfirm()
        onReplicasPicked: count => root.scaleTo = count
    }

    // Above every view: it only watches, the views still get the touches.
    SwipeArea {
        id: gestures
        anchors.fill: parent
        z: 100
        minTravel: Math.round(150 * root.s)
        minDrag: Math.round(40 * root.s)
        edge: Math.round(120 * root.s)
        closeTravel: root.height / 5
        onSwipedLeft: root.turnGesture(1)
        onSwipedRight: root.turnGesture(-1)
        onDragged: distance => root.dragGesture(distance)
        onSwipedUpFromBottom: root.close()
    }
}
