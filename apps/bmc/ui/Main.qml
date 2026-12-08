import QtQuick 2.15
import "Screens.js" as S
import "qrcode.js" as QR
import "Cols.js" as C

// Client for a Supermicro BMC: navigation in a rail on the right edge, dense
// one-line tables and a detail panel under the list. The companion service
// on the same device holds the BMC credentials and relays every Redfish
// call, so this file only talks to localhost.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    property string base: "http://127.0.0.1:8459"
    readonly property real u: width / 1404
    // Rows on a list page.
    readonly property int per: 20

    // starting: the companion does not answer yet. pairing: no credentials.
    property string phase: "starting"
    property var link: ({})

    property string section: "home"
    property string tab: ""
    property string filter: ""
    property string query: ""
    // The list opened under a row (a series' episodes), and the page to
    // return to.
    property var drill: null
    property int drillPage: 1
    // True while the search keyboard is up.
    property bool typing: false
    property int page: 1
    property var rows: []
    property int total: -1
    property string note: ""
    property string error: ""
    property bool loading: false
    property int gen: 0
    property var homeData: ({})
    // Clock time of the last answer, shown beside the section name.
    property string asOf: ""
    // Unix time of the oldest answer the companion served from its cache
    // during the last load, 0 when every answer was fresh.
    property real offlineAt: 0

    // The open detail, its row on the page (-1 when it is not one of them)
    // and the first row the shortened list shows.
    property var sheet: null
    property int sheetIndex: -1
    property int offset: 0
    property var sheetExtra: []
    property string armed: ""
    property bool busy: false
    property string toast: ""

    readonly property var sectionDef: {
        for (var i = 0; i < S.sections.length; i++)
            if (S.sections[i].id === section) return S.sections[i];
        return S.sections[0];
    }
    readonly property string tabLabel: {
        var tabs = sectionDef.tabs;
        for (var i = 0; i < tabs.length; i++) if (tabs[i][0] === tab) return tabs[i][1];
        return "Overview";
    }
    readonly property var filters: drill ? [] : S.filtersFor(section, tab)
    readonly property bool searchable: !drill && S.searchable(section, tab)
    readonly property bool serverPaged: total >= 0
    readonly property int count: serverPaged ? total : rows.length
    readonly property int pageCount: Math.max(1, Math.ceil(count / per))
    readonly property var pageRows: serverPaged ? rows : rows.slice((page - 1) * per, page * per)

    // The panel hides whole rows: as many as its content asks for.
    readonly property int cover: sheet === null ? 0
        : Math.max(4, Math.min(11, Math.ceil((detail.wanted - tools.height) / list.rowH)))
    readonly property int visibleRows: per - cover
    onVisibleRowsChanged: fit()

    readonly property var cols: drill ? C.forTab("drill", drill.kind) : C.forTab(section, tab)
    readonly property real gapW: 18 * u
    // x and width of the four list columns.
    readonly property var geo: {
        var w = cols.w, sum = 0, n = 0, i;
        for (i = 0; i < 4; i++) { sum += w[i]; if (w[i] > 0) n++; }
        var x = content.pad + 56 * u, room = content.width - content.pad - x - (n - 1) * gapW, out = [];
        for (i = 0; i < 4; i++) {
            var cw = room * w[i] / sum;
            out.push({ x: x, w: cw });
            if (w[i] > 0) x += cw + gapW;
        }
        return out;
    }

    function request(method, url, body, cb) {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var data = null, readable = true;
            try { data = xhr.responseText ? JSON.parse(xhr.responseText) : null; } catch (e) { readable = false; }
            if (xhr.status >= 200 && xhr.status < 300) {
                var cached = Number(xhr.getResponseHeader("X-Bmc-Cached") || 0);
                if (cached > 0 && (root.offlineAt === 0 || cached < root.offlineAt)) root.offlineAt = cached;
                if (readable) cb(null, data);
                else cb({ status: xhr.status, message: "The BMC sent an answer this client cannot read.", code: "" }, null);
                return;
            }
            var message = data && data.message ? data.message
                        : xhr.status === 0 ? "The companion service is not answering."
                        : xhr.status === 401 ? "The BMC refused the stored credentials."
                        : xhr.status === 403 ? "This BMC account is not allowed to do that."
                        : "The BMC answered " + xhr.status + ".";
            cb({ status: xhr.status, message: message, code: data ? data.code : "" }, null);
        };
        xhr.open(method, url);
        xhr.setRequestHeader("X-Bmc-Rm", "1");
        if (body !== null && body !== undefined) {
            xhr.setRequestHeader("Content-Type", "application/json");
            xhr.send(JSON.stringify(body));
        } else {
            xhr.send();
        }
    }

    function api(method, path, body, cb) {
        request(method, base + path, body, function (err, data) {
            if (err && err.code === "not_paired") root.phase = "pairing";
            cb(err, data);
        });
    }

    function pollLink() {
        request("GET", base + "/local/state", null, function (err, data) {
            if (err) { root.phase = "starting"; return; }
            root.link = data;
            if (!data.paired) { root.phase = "pairing"; return; }
            if (root.phase !== "ready") {
                root.phase = "ready";
                root.show("home", "");
            }
        });
    }

    function show(sectionId, tabId) {
        section = sectionId;
        var def = sectionDef;
        tab = tabId !== "" ? tabId : (def.tabs.length ? def.tabs[0][0] : "");
        filter = "";
        query = "";
        typing = false;
        drill = null;
        page = 1;
        closeSheet();
        reload();
    }

    function enter(target) {
        drillPage = page;
        drill = target;
        page = 1;
        closeSheet();
        rows = [];
        reload();
    }

    function leave() {
        drill = null;
        page = drillPage;
        closeSheet();
        rows = [];
        reload();
    }

    function reload() {
        var mine = ++gen;
        offlineAt = 0;
        error = "";
        loading = true;
        if (section === "console") {
            loading = false;
            asOf = clock();
            if (consoleView.shown) consoleView.capture();
            return;
        }
        if (section === "home") {
            pollLink();
            S.loadHome(api, function (data) {
                if (mine !== root.gen) return;
                root.loading = false;
                root.asOf = root.clock();
                root.homeData = JSON.parse(JSON.stringify(data));
            });
            return;
        }
        S.load(section, tab, { page: page, filter: filter, query: query, drill: drill }, api, function (result) {
            if (mine !== root.gen) return;
            root.loading = false;
            root.asOf = root.clock();
            root.error = result.error || "";
            root.note = result.note || "";
            root.total = result.total !== undefined && result.total !== null ? result.total : -1;
            root.rows = result.rows || [];
            if (!root.serverPaged && root.page > root.pageCount) root.page = root.pageCount;
            // A list of one opened from elsewhere (a device) shows its detail at once.
            if (result.open !== undefined && root.sheet === null && root.pageRows[result.open]) {
                root.openSheet(root.pageRows[result.open].detail);
                return;
            }
            // The panel follows its row through a refresh, or closes.
            if (root.sheet !== null) {
                var same = root.sheetIndex >= 0 ? root.pageRows[root.sheetIndex] : null;
                if (same && same.detail && same.detail.title === root.sheet.title) root.openSheet(same.detail);
                else root.closeSheet();
            }
        });
    }

    // Header state: when the shown data was fetched, or that it comes from
    // the tablet's cache because the server could not be reached.
    readonly property string syncText: loading || asOf === "" ? "LOADING"
        : offlineAt > 0 ? "HORS LIGNE  ·  " + (Date.now() / 1000 - offlineAt > 72000 ? S.day(new Date(offlineAt * 1000).toISOString()) : clockAt(new Date(offlineAt * 1000)))
        : "SYNCHRO " + asOf

    function clockAt(d) {
        return (d.getHours() < 10 ? "0" : "") + d.getHours() + ":" + (d.getMinutes() < 10 ? "0" : "") + d.getMinutes();
    }

    function clock() {
        var d = new Date(), h = d.getHours(), m = d.getMinutes();
        return (h < 10 ? "0" : "") + h + ":" + (m < 10 ? "0" : "") + m;
    }

    function turn(delta) {
        var next = Math.max(1, Math.min(pageCount, page + delta));
        if (next === page) return;
        closeSheet();
        page = next;
        if (serverPaged) reload();
    }

    function pick(value) {
        filter = value;
        page = 1;
        closeSheet();
        reload();
    }

    function search(text) {
        typing = false;
        query = text;
        page = 1;
        closeSheet();
        reload();
    }

    function openRow(i) {
        if (i >= 0 && i < pageRows.length) openSheet(pageRows[i].detail);
    }

    function openSheet(detail) {
        if (!detail) return;
        var at = -1;
        for (var i = 0; i < pageRows.length; i++)
            if (pageRows[i].detail === detail) { at = i; break; }
        armed = "";
        sheetExtra = [];
        sheetIndex = at;
        sheet = detail;
        fit();
        if (detail.more) {
            var mine = gen;
            var parts = detail.more.multi || [detail.more];
            var got = [];
            parts.forEach(function (part, i) {
                api("GET", part.path, null, function (err, data) {
                    if (mine !== root.gen || root.sheet !== detail) return;
                    var lines;
                    if (err) lines = [["", err.message]];
                    else { try { lines = part.build(data); } catch (e) { lines = [["", "Unexpected answer."]]; } }
                    got[i] = lines;
                    var all = [];
                    for (var k = 0; k < parts.length; k++) if (got[k]) all = all.concat(got[k]);
                    root.sheetExtra = all;
                });
            });
        }
    }

    function closeSheet() {
        sheet = null;
        sheetIndex = -1;
        offset = 0;
        armed = "";
    }

    // Row with a detail next to the open one, or -1.
    function neighbour(delta) {
        if (sheetIndex < 0) return -1;
        for (var i = sheetIndex + delta; i >= 0 && i < pageRows.length; i += delta)
            if (pageRows[i].detail) return i;
        return -1;
    }

    function stepSheet(delta) {
        var i = neighbour(delta);
        if (i >= 0) openSheet(pageRows[i].detail);
    }

    // Moves the shortened list just enough to keep the open row in view.
    function fit() {
        if (sheet === null || sheetIndex < 0) { offset = 0; return; }
        var o = offset;
        if (sheetIndex < o) o = sheetIndex;
        if (sheetIndex >= o + visibleRows) o = sheetIndex - visibleRows + 1;
        offset = Math.max(0, Math.min(Math.max(0, pageRows.length - visibleRows), o));
    }

    function run(action) {
        if (busy) return;
        if (action.drill) { enter(action.drill); return; }
        if (action.confirm && armed !== action.label) { armed = action.label; return; }
        armed = "";
        if (action.local === "unpair") { closeSheet(); unpair(); return; }
        busy = true;
        api(action.method, action.path, action.body, function (err, data) {
            if (err) { root.busy = false; root.say(action.label + " failed. " + err.message); return; }
            if (action.then) {
                api(action.then.method, action.then.path, action.then.body, function (err2) {
                    root.busy = false;
                    root.say(err2 ? action.label + ": boot set, but " + action.then.label.toLowerCase() + " failed. " + err2.message
                                  : action.label + ": done.");
                    root.closeSheet();
                    root.reload();
                    settleTimer.restart();
                });
                return;
            }
            root.busy = false;
            root.say(action.label + ": sent to the BMC.");
            root.closeSheet();
            root.reload();
            // The BMC reports a new power state a few seconds later.
            if (action.path.indexOf("Reset") >= 0) settleTimer.restart();
        });
    }

    // The overview's power buttons, for the screenshot harness.
    function dashButtons() { return homeData.system ? S.powerButtons(homeData.system) : []; }

    function say(text) {
        toast = text;
        toastTimer.restart();
    }

    function unpair() {
        request("POST", base + "/local/unpair", null, function () { S.reset(); root.phase = "pairing"; root.pollLink(); });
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

    Component.onCompleted: {
        S.setPage(per);
        pollLink();
    }

    Timer {
        interval: 1500
        repeat: true
        running: root.phase !== "ready"
        onTriggered: root.pollLink()
    }
    // Live views refresh on their own while nothing is open on them. The
    // log only on its first page, so that reading older rows is not undone.
    Timer {
        interval: 60000
        repeat: true
        running: root.phase === "ready" && root.sheet === null && !root.typing && !root.busy
                 && S.live(root.section, root.tab) && (root.section === "home" || root.page === 1)
        onTriggered: root.reload()
    }
    Timer {
        id: settleTimer
        interval: 6000
        onTriggered: if (root.phase === "ready" && !root.busy) root.reload()
    }
    // The companion's state carries the console capture's outcome.
    Timer {
        interval: 5000
        repeat: true
        running: root.phase === "ready" && root.section === "console"
        onTriggered: root.pollLink()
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
        ready: root.phase === "ready"
        section: root.section
        tab: root.tab
        link: root.link
        onPick: (s, t) => root.show(s, t)
        onRefresh: root.reload()
        onLeave: root.close()
    }

    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height
        readonly property real pad: 24 * u
        readonly property bool listing: root.phase === "ready" && root.section !== "home" && root.section !== "console"

        // ---- title strip
        Item {
            id: strip
            width: parent.width
            height: 96 * u
            Text {
                x: content.pad
                y: 14 * u
                text: root.phase === "starting" ? "COMPANION"
                    : root.phase === "pairing" ? "PAIRING"
                    : root.sectionDef.label.toUpperCase() + "  ·  " + root.syncText
                color: "#444"
                font.family: "Noto Mono"
                font.pixelSize: 15 * u
                font.letterSpacing: 2 * u
            }
            Text {
                id: stripTitle
                x: content.pad
                y: 34 * u
                text: root.phase === "starting" ? "Starting…"
                    : root.phase === "pairing" ? "Pair with your phone"
                    : root.drill ? root.drill.title
                    : root.section === "home" ? (root.homeData.system && root.homeData.system.HostName ? root.homeData.system.HostName : "Server")
                    : root.section === "console" ? "Screen"
                    : root.tabLabel
                color: "black"
                font.family: "Noto Serif"
                font.bold: true
                font.pixelSize: 36 * u
            }
            Text {
                anchors.right: parent.right
                anchors.rightMargin: content.pad
                anchors.left: stripTitle.right
                anchors.leftMargin: 24 * u
                anchors.baseline: stripTitle.baseline
                horizontalAlignment: Text.AlignRight
                elide: Text.ElideLeft
                visible: root.phase === "ready" && (root.section === "home" || root.section === "console")
                text: S.join([String(root.link.bmc || "").replace(/^https?:\/\//, ""),
                              root.link.route ? "via " + root.link.route : ""])
                color: "#444"
                font.family: "Noto Mono"
                font.pixelSize: 17 * u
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
            visible: root.phase === "pairing"
            readonly property string url: root.link.pair_url || ""
            readonly property var code: root.qrRuns(url)
            readonly property real cell: code.n ? Math.floor(860 * u / (code.n + 8)) : 0

            Column {
                id: pairSteps
                x: content.pad
                y: 12 * u
                width: parent.width - 2 * content.pad
                Entry { label: "Step 1"; value: pairing.url !== "" ? "Scan the code with a phone on the same Wi-Fi." : "Connect the tablet to Wi-Fi, the code appears here." }
                Entry { label: "Step 2"; value: "Enter the BMC's address, user and password on the phone." }
                Entry { label: "Step 3"; value: "The tablet checks them with the BMC. This screen moves on by itself." }
            }
            Column {
                id: pairFacts
                x: content.pad
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 20 * u
                width: parent.width - 2 * content.pad
                Rectangle { width: parent.width; height: 3 * u; color: "black" }
                Entry { label: "Address"; value: pairing.url !== "" ? pairing.url : "none yet"; mono: pairing.url !== "" }
                Entry { label: "BMC"; value: root.link.bmc || "chosen on the phone"; mono: !!root.link.bmc }
                Entry { label: "State"; value: pairing.url !== "" ? "Waiting for the phone…" : "Waiting for Wi-Fi…" }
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

        // ---- dashboard
        Dash {
            anchors.top: strip.bottom
            anchors.bottom: parent.bottom
            width: parent.width
            visible: root.phase === "ready" && root.section === "home"
            u: root.u
            d: root.homeData
            armed: root.armed
            busy: root.busy
            screenUrl: root.link.screen_at ? root.base + "/local/screen.png?k=" + root.link.image_key + "&fresh=0&at=" + root.link.screen_at : ""
            onGo: (s, t) => root.show(s, t)
            onRun: (action) => root.run(action)
        }

        // ---- console capture
        Console {
            id: consoleView
            anchors.top: strip.bottom
            anchors.bottom: parent.bottom
            width: parent.width
            u: root.u
            base: root.base
            key: root.link.image_key || ""
            shown: root.phase === "ready" && root.section === "console"
            visible: shown
            capturedAt: root.link.screen_at || 0
            failure: root.link.screen_error || ""
            onCaptured: root.pollLink()
        }

        // ---- column captions
        Item {
            id: caps
            anchors.top: strip.bottom
            width: parent.width
            height: 44 * u
            visible: content.listing
            Text {
                x: content.pad
                anchors.verticalCenter: parent.verticalCenter
                text: "ROW"
                color: "#333"
                font.family: "Noto Sans"
                font.pixelSize: 14 * u
                font.bold: true
                font.letterSpacing: 1 * u
            }
            Repeater {
                model: 4
                Text {
                    x: root.geo[index].x
                    width: root.geo[index].w
                    anchors.verticalCenter: parent.verticalCenter
                    visible: root.cols.w[index] > 0
                    horizontalAlignment: index === 3 ? Text.AlignRight : Text.AlignLeft
                    elide: Text.ElideRight
                    text: root.cols.heads[index].toUpperCase()
                    color: "#333"
                    font.family: "Noto Sans"
                    font.pixelSize: 14 * u
                    font.bold: true
                    font.letterSpacing: 1 * u
                }
            }
            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 2 * u; color: "black" }
        }

        // ---- list
        Item {
            id: list
            anchors.top: caps.bottom
            anchors.bottom: tools.top
            width: parent.width
            visible: content.listing
            readonly property real rowH: height / root.per
            readonly property real edge: width - content.pad

            Repeater {
                model: root.per
                Item {
                    id: line
                    readonly property int at: index + root.offset
                    readonly property var row: index < root.visibleRows && at < root.pageRows.length ? root.pageRows[at] : null
                    readonly property bool on: row !== null && root.sheet !== null && at === root.sheetIndex
                    readonly property string chip: row && row.chip ? String(row.chip) : ""
                    readonly property bool metered: row !== null && row.progress !== undefined && row.progress >= 0
                    readonly property bool stated: chip !== "" || metered
                    readonly property string sub: row && row.sub ? String(row.sub).replace(/  ·  /g, " · ") : ""
                    // A figure made of two parts is stacked on two lines.
                    readonly property var figure: row && row.right ? String(row.right).split("  ·  ") : []
                    readonly property bool figured: figure.length > 0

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
                    Text {
                        x: root.geo[0].x
                        width: (line.sub !== "" ? root.geo[1].x : line.stated ? root.geo[2].x : line.figured ? root.geo[3].x : list.edge + root.gapW) - root.gapW - x
                        anchors.verticalCenter: parent.verticalCenter
                        elide: Text.ElideRight
                        text: line.row ? line.row.title || "" : ""
                        color: "black"
                        font.family: "Noto Sans"
                        font.pixelSize: 24 * u
                    }
                    Text {
                        x: root.geo[1].x
                        width: (line.stated ? root.geo[2].x : line.figured ? root.geo[3].x : list.edge + root.gapW) - root.gapW - x
                        anchors.verticalCenter: parent.verticalCenter
                        elide: Text.ElideRight
                        text: line.sub
                        color: "#333"
                        font.family: "Noto Sans"
                        font.pixelSize: 20 * u
                    }
                    Tag {
                        unit: u
                        x: root.geo[2].x
                        y: line.metered ? parent.height / 2 - 28 * u : (parent.height - height) / 2
                        width: Math.min(implicitWidth, root.geo[2].w)
                        label: line.chip
                        loud: S.isAlarming(label)
                    }
                    Bar {
                        unit: u
                        x: root.geo[2].x
                        y: line.chip !== "" ? parent.height / 2 + 10 * u : (parent.height - height) / 2
                        width: root.geo[2].w
                        visible: line.metered
                        value: line.metered ? line.row.progress : 0
                    }
                    Text {
                        x: root.geo[3].x
                        width: root.geo[3].w
                        anchors.verticalCenter: parent.verticalCenter
                        horizontalAlignment: Text.AlignRight
                        visible: root.cols.w[3] > 0
                        text: line.figure.length > 1 ? line.figure[0] + "\n" + line.figure.slice(1).join(" ") : line.figure.join("")
                        color: "black"
                        font.family: "Noto Mono"
                        font.pixelSize: (line.figure.length > 1 ? 17 : 19) * u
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
                x: root.geo[0].x
                width: list.edge - x
                height: list.rowH
                verticalAlignment: Text.AlignVCenter
                elide: Text.ElideRight
                visible: root.pageRows.length === 0
                text: root.loading ? "Loading…" : root.error !== "" ? root.error : "Nothing here."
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
                    if (i < root.visibleRows) root.openRow(i + root.offset);
                }
                onSwiped: (direction) => root.turn(direction === "left" || direction === "up" ? 1 : -1)
            }
        }

        // ---- filters and search
        Item {
            id: tools
            anchors.bottom: nav.top
            width: parent.width
            height: content.listing && (root.filters.length > 0 || root.searchable) ? 84 * u : 0
            visible: height > 0 && root.sheet === null
            Rectangle { width: parent.width; height: 2 * u; color: "black" }
            Row {
                anchors.right: parent.right
                anchors.rightMargin: content.pad
                anchors.verticalCenter: parent.verticalCenter
                spacing: 10 * u
                Repeater {
                    model: root.filters
                    Btn {
                        unit: u
                        size: 20
                        height: 60 * u
                        label: modelData[1]
                        active: root.filter === modelData[0]
                        onTapped: root.pick(modelData[0])
                    }
                }
                Item { width: 14 * u; height: 1; visible: root.filters.length > 0 && root.searchable }
                Btn {
                    unit: u
                    size: 20
                    height: 60 * u
                    visible: root.searchable
                    active: root.query !== ""
                    label: root.query === "" ? "Search" : "Search: " + (root.query.length > 16 ? root.query.slice(0, 15) + "…" : root.query)
                    onTapped: { keyboard.text = root.query; root.typing = true; }
                }
                Btn {
                    unit: u
                    size: 20
                    height: 60 * u
                    visible: root.searchable
                    dim: root.query === ""
                    label: "Clear"
                    onTapped: root.search("")
                }
            }
        }

        // ---- paging strip: the same three buttons in the same place for
        // the list and for an open detail, next to Refresh in the rail.
        Item {
            id: nav
            anchors.bottom: parent.bottom
            width: parent.width
            height: 92 * u
            visible: content.listing
            readonly property bool detailed: root.sheet !== null
            Rectangle { width: parent.width; height: 3 * u; color: "black" }
            Text {
                x: content.pad
                anchors.right: navButtons.left
                anchors.rightMargin: 24 * u
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: S.join(["Page " + root.page + " of " + root.pageCount, root.count + " in all", root.note])
                color: "#222"
                font.family: "Noto Mono"
                font.pixelSize: 18 * u
            }
            // Back sits next to the rail, Previous and Next just before it.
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
                    width: 150 * u
                    label: "Previous"
                    dim: nav.detailed ? root.neighbour(-1) < 0 : root.page <= 1
                    onTapped: nav.detailed ? root.stepSheet(-1) : root.turn(-1)
                }
                Btn {
                    unit: u
                    width: 110 * u
                    label: "Next"
                    dim: nav.detailed ? root.neighbour(1) < 0 : root.page >= root.pageCount
                    onTapped: nav.detailed ? root.stepSheet(1) : root.turn(1)
                }
                Btn { unit: u; width: 110 * u; label: "Back"; dim: !nav.detailed && root.drill === null
                      onTapped: nav.detailed ? root.closeSheet() : root.leave() }
            }
        }

        // ---- detail panel
        Detail {
            id: detail
            anchors.bottom: nav.top
            width: parent.width
            height: tools.height + root.cover * list.rowH
            visible: content.listing && root.sheet !== null
            u: root.u
            sheet: root.sheet
            extra: root.sheetExtra
            armed: root.armed
            place: root.sheetIndex < 0 ? "" : "Row " + ((root.page - 1) * root.per + root.sheetIndex + 1) + " of " + root.count
            onRun: (action) => root.run(action)
            onShut: root.closeSheet()
        }

        // ---- search keyboard
        SearchKeys {
            id: keyboard
            z: 20
            anchors.bottom: parent.bottom
            width: parent.width
            visible: content.listing && root.typing
            unit: u
            prompt: "Search " + root.tabLabel.toLowerCase()
            onCancelled: root.typing = false
            onAccepted: (text) => root.search(text)
        }
    }

    // ---- a swipe up from the bottom edge closes the application
    EdgeClose {
        anchors.fill: parent
        z: 100
        unit: root.u
        onSwipedUp: root.close()
    }
}
