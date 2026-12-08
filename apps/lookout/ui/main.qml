import QtQuick 2.15
import net.asivery.AppLoad 1.0

// Lookout: Kubernetes and Talos for the reMarkable 2. This file owns the
// navigation stack, the exchange with the backend, the gestures and the
// write confirmation; the view files only draw what it holds.
//
// Requests are JSON objects of AppLoad type 1 with "op" and a "req" number
// the backend echoes; an answer is kept only if its number is still the one
// expected for its key, so answers to a view the reader left are dropped.
Rectangle {
    id: root

    signal close

    function unloading() {
        noticeTimer.stop();
        pollTimer.stop();
        startTimer.stop();
    }

    readonly property real s: width > 0 ? Math.max(0.3, width / 1404) : 1
    property alias endpoint: appload
    color: "white"

    // Navigation: the last entry is on screen.
    property var stack: [{ view: "Home", params: {} }]
    readonly property var current: stack[stack.length - 1]
    readonly property string view: current.view
    readonly property var params: current.params
    readonly property string key: keyOf(current)

    // Answers by key (view and parameters), with "busy:" and "error:"
    // entries next to them.
    property var store: ({})
    property int requestId: 0
    // Request number -> {key, poll}.
    property var waiting: ({})
    property bool backendSeen: false

    property string query: ""
    property string notice: ""
    // Write waiting for its confirmation: {action, kind, ns, name, replicas,
    // title, lines}.
    property var confirm: null
    property bool follow: false

    function keyOf(entry) {
        return entry.view + ":" + JSON.stringify(entry.params);
    }

    function put(k, v) {
        const next = Object.assign({}, store);
        next[k] = v;
        store = next;
    }

    function get(k) {
        return store[k];
    }

    function say(text) {
        notice = text;
        noticeTimer.restart();
    }

    function send(fields, k, poll) {
        requestId += 1;
        const msg = Object.assign({ req: requestId }, fields);
        const next = Object.assign({}, waiting);
        // A newer request for the same key replaces the older one.
        for (const r in next) {
            if (next[r].key === k && next[r].poll === !!poll)
                delete next[r];
        }
        next[requestId] = { key: k, poll: !!poll };
        waiting = next;
        if (!poll)
            put("busy:" + k, true);
        appload.sendMessage(1, JSON.stringify(msg));
    }

    // Asks the backend for what the current view shows.
    function load(refresh) {
        const p = params;
        const k = key;
        const ops = {
            Home: { op: "home" },
            Search: { op: "search", query: "" },
            Results: { op: "search", query: p.query || "" },
            ObjectView: { op: "object", kind: p.kind, ns: p.ns || "", name: p.name },
            Logs: { op: "logs", ns: p.ns, name: p.pod, container: p.container || "", previous: !!p.previous, page: p.page === undefined ? -1 : p.page },
            Events: { op: "events", warnings: p.warnings !== false, fold: p.fold !== false, ns: p.ns || "", page: p.page || 0 },
            Explain: { op: "explain", kind: p.kind, ns: p.ns || "", name: p.name },
            Machine: { op: "machine", name: p.name },
            Etcd: { op: "etcd" },
            Sites: { op: "sites" },
            Upgrade: { op: "upgrade" }
        };
        const msg = ops[view];
        if (!msg)
            return;
        // Explain costs money: it runs once per object unless asked again.
        if (view === "Explain" && !refresh && get(k))
            return;
        send(Object.assign({ refresh: !!refresh }, msg), k, false);
    }

    function open(v, p) {
        stack = stack.concat([{ view: v, params: p || {} }]);
        follow = false;
        load(false);
    }

    // Same view, other parameters (a page, a toggle), without a new entry.
    function update(p) {
        const top = { view: view, params: Object.assign({}, params, p) };
        stack = stack.slice(0, -1).concat([top]);
        load(false);
    }

    function back() {
        if (stack.length <= 1)
            return;
        stack = stack.slice(0, -1);
        follow = false;
        if (!get(key))
            load(false);
    }

    function home() {
        stack = [{ view: "Home", params: {} }];
        load(false);
    }

    function openRef(item) {
        if (!item || !item.kind)
            return;
        if (item.kind === "node" && item.talos !== false)
            open("Machine", { name: item.name });
        else
            open("ObjectView", { kind: item.kind, ns: item.ns || "", name: item.name });
    }

    function search(q) {
        query = q;
        if (q.trim() === "")
            return;
        if (view === "Results")
            stack = stack.slice(0, -1);
        open("Results", { query: q.trim() });
    }

    function askConfirm(c) {
        confirm = c;
    }

    function runConfirmed() {
        const c = confirm;
        confirm = null;
        send({ op: "act", action: c.action, kind: c.kind, ns: c.ns || "", name: c.name, replicas: c.replicas || 0 }, "act", false);
        say("Envoyé : " + c.title);
    }

    function receive(contents) {
        let ev;
        try {
            ev = JSON.parse(contents);
        } catch (e) {
            console.warn("lookout: bad message", e);
            return;
        }
        backendSeen = true;
        startTimer.stop();
        if (ev.ev === "ready") {
            load(false);
            return;
        }
        const w = waiting[ev.req];
        if (!w)
            return;
        const next = Object.assign({}, waiting);
        delete next[ev.req];
        waiting = next;
        if (ev.ev === "error") {
            if (w.poll)
                return;
            put("busy:" + w.key, false);
            put("error:" + w.key, ev.message);
            if (w.key === "act" || w.key === "pen")
                say(ev.message);
            return;
        }
        if (ev.ev === "done") {
            put("busy:act", false);
            say(ev.message);
            load(true);
            return;
        }
        if (ev.ev === "pins") {
            put("busy:pins", false);
            say("Épingles mises à jour.");
            return;
        }
        if (w.poll) {
            pollAnswer(w.key, ev);
            return;
        }
        put("error:" + w.key, "");
        put("busy:" + w.key, false);
        put(w.key, ev);
    }

    // Background checks never move what is on screen: events only count the
    // new rows, logs replace the page once a full page has arrived.
    function pollAnswer(k, ev) {
        const shown = get(k);
        if (!shown)
            return;
        if (ev.ev === "events") {
            put(k, Object.assign({}, shown, { newer: ev.newer }));
        } else if (ev.ev === "logs") {
            const old = shown.lines;
            const last = old.length > 0 ? old[old.length - 1] : null;
            let index = -1;
            for (let i = ev.lines.length - 1; i >= 0 && last; i--) {
                if (ev.lines[i].t === last.t && ev.lines[i].text === last.text) {
                    index = i;
                    break;
                }
            }
            const fresh = index < 0 ? ev.lines.length : ev.lines.length - 1 - index;
            if (fresh >= 40 || (index < 0 && last))
                put(k, ev);
            else
                put(k, Object.assign({}, shown, { pending: fresh }));
        }
    }

    function poll() {
        const d = get(key);
        if (view === "Events" && d && d.latest)
            send({ op: "events", warnings: params.warnings !== false, fold: params.fold !== false, ns: params.ns || "", page: params.page || 0, query: d.latest }, key, true);
        else if (view === "Logs" && follow && !params.previous)
            send({ op: "logs", ns: params.ns, name: params.pod, container: params.container || "", previous: false, page: -1, refresh: true }, key, true);
    }

    AppLoad {
        id: appload
        applicationID: "lookout"
        onMessageReceived: (type, contents) => {
            if (type === 1)
                root.receive(contents);
        }
    }

    Component.onCompleted: {
        showView();
        load(false);
    }

    // The backend may come up after the first request; ask again until it
    // has answered once.
    Timer {
        id: startTimer
        interval: 2500
        repeat: true
        running: !root.backendSeen
        onTriggered: root.load(false)
    }

    Timer {
        id: noticeTimer
        interval: 7000
        onTriggered: root.notice = ""
    }

    Timer {
        id: pollTimer
        interval: root.view === "Logs" ? 15000 : 60000
        repeat: true
        running: root.view === "Events" || (root.view === "Logs" && root.follow)
        onTriggered: root.poll()
    }

    Loader {
        id: loader
        anchors.fill: parent
        focus: true
    }

    // The view is rebuilt when the screen changes, never in place, so that
    // each one starts from its top.
    onKeyChanged: showView()
    function showView() {
        loader.setSource(view + ".qml", { app: root });
    }

    Confirm {
        anchors.fill: parent
        visible: root.confirm !== null
        app: root
    }

    Rectangle {
        objectName: "notice"
        visible: root.notice !== ""
        anchors.left: parent.left
        anchors.leftMargin: Math.round(32 * root.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(40 * root.s)
        width: parent.width - Math.round(264 * root.s)
        height: noticeText.implicitHeight + Math.round(32 * root.s)
        radius: Math.round(16 * root.s)
        color: "black"

        Text {
            id: noticeText
            anchors.centerIn: parent
            width: parent.width - Math.round(40 * root.s)
            text: root.notice
            color: "white"
            wrapMode: Text.WordWrap
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * root.s)
        }
    }

    SwipeArea {
        id: swipe
        anchors.fill: parent
        // On the pen page the stylus writes; only the closing swipe and the
        // rail stay active there.
        horizontal: root.view !== "SearchPen" && root.confirm === null
        minTravel: Math.round(150 * root.s)
        minDrag: Math.round(40 * root.s)
        edge: Math.round(120 * root.s)
        closeTravel: root.height / 5
        onSwipedLeft: {
            if (loader.item && loader.item.nextPage)
                loader.item.nextPage();
        }
        onSwipedRight: {
            if (loader.item && loader.item.prevPage && loader.item.prevPage())
                return;
            root.back();
        }
        onDragged: distance => {
            if (root.view !== "SearchPen" && loader.item && loader.item.scrollBy)
                loader.item.scrollBy(distance);
        }
        onSwipedUpFromBottom: root.close()
    }
}
