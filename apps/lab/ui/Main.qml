import QtQuick 2.15
import "Look.js" as L

// Lab: homelab operations on the tablet. Dense one-line tables, a detail
// panel under the list, navigation in a rail on the right edge. The
// companion service on the same device holds the tokens, talks to the lab
// and hands over ready-made rows, so this file only talks to localhost.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    property string base: "http://127.0.0.1:8393"
    readonly property real u: width / 1404
    readonly property int per: 20

    // starting: the companion does not answer yet.
    property string phase: "starting"
    property var link: ({})
    property int rev: -1
    // The incident briefing of the home page and, per incident, the row a
    // tap opens (null when the Kube app opens it).
    property var brief: null
    property var briefTargets: []
    // Title of the row to open once the list arrives.
    property string focusTitle: ""

    property string section: "home"
    property string tab: ""
    // Lists opened from a row, innermost last, and the page each left.
    property var drills: []
    property var drillPages: []
    readonly property var drill: drills.length ? drills[drills.length - 1] : null
    property string query: ""
    property bool typing: false
    property int page: 1
    property var rows: []
    property var cols: ({ heads: ["", "", "", ""], w: [40, 30, 14, 16] })
    property string note: ""
    property string error: ""
    property bool loading: false
    property int gen: 0
    property var cards: []
    property var badges: ({})
    property string asOf: ""
    // How fresh the open list is, from the companion ("synchro 06:40",
    // "hors ligne · 06:40").
    property string synced: ""

    property var sheet: null
    property int sheetIndex: -1
    property int offset: 0
    property var sheetExtra: []
    property string armed: ""
    property bool busy: false
    property string toast: ""

    readonly property var sectionDef: L.section(section)
    readonly property string tabLabel: {
        var tabs = sectionDef.tabs;
        for (var i = 0; i < tabs.length; i++) if (tabs[i][0] === tab) return tabs[i][1];
        return sectionDef.label;
    }
    readonly property var shown: {
        var q = query, out = [];
        for (var i = 0; i < rows.length; i++) if (L.matches(rows[i], q)) out.push(rows[i]);
        return out;
    }
    readonly property bool searchable: section !== "home" && section !== "setup"
    readonly property int count: shown.length
    readonly property int pageCount: Math.max(1, Math.ceil(count / per))
    readonly property var pageRows: shown.slice((page - 1) * per, page * per)

    readonly property int cover: sheet === null ? 0
        : Math.max(4, Math.min(14, Math.ceil((detail.wanted - tools.height) / list.rowH)))
    readonly property int visibleRows: per - cover
    onVisibleRowsChanged: fit()

    readonly property real gapW: 18 * u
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

    function request(method, path, body, cb) {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var data = null;
            try { data = xhr.responseText ? JSON.parse(xhr.responseText) : null; } catch (e) { data = null; }
            if (xhr.status >= 200 && xhr.status < 300 && data !== null) { cb(null, data); return; }
            var message = data && data.message ? data.message
                        : xhr.status === 0 ? "The companion service is not answering."
                        : "The companion answered " + xhr.status + ".";
            cb({ status: xhr.status, message: message }, null);
        };
        xhr.open(method, base + path);
        xhr.setRequestHeader("X-Lab-Rm", "1");
        if (body !== null && body !== undefined) {
            xhr.setRequestHeader("Content-Type", "application/json");
            xhr.send(JSON.stringify(body));
        } else {
            xhr.send();
        }
    }

    function pollState() {
        request("GET", "/local/state", null, function (err, data) {
            if (err) { if (root.phase !== "ready") root.phase = "starting"; return; }
            root.link = data;
            var first = root.phase !== "ready";
            var changed = root.rev >= 0 && data.rev !== root.rev;
            root.rev = data.rev;
            if (first) {
                root.phase = "ready";
                root.show("home", "");
            } else if (changed && root.sheet === null && !root.typing && !root.loading
                       && (root.section === "home" || root.section === "ntfy" || root.section === "setup")) {
                root.reload();
            }
        });
    }

    // Opens the row a briefing incident names.
    function showFocused(target) {
        if (!target) return;
        show(target.section, target.tab);
        focusTitle = target.focus;
    }

    function show(sectionId, tabId) {
        focusTitle = "";
        section = sectionId;
        var def = sectionDef;
        tab = tabId !== "" ? tabId : (def.tabs.length ? def.tabs[0][0] : "");
        query = "";
        typing = false;
        synced = "";
        drills = [];
        drillPages = [];
        page = 1;
        closeSheet();
        rows = [];
        reload();
    }

    function enter(target) {
        drillPages = drillPages.concat([page]);
        drills = drills.concat([target]);
        page = 1;
        query = "";
        closeSheet();
        rows = [];
        reload();
    }

    function leave() {
        if (drills.length === 0) return;
        page = drillPages[drillPages.length - 1];
        drills = drills.slice(0, drills.length - 1);
        drillPages = drillPages.slice(0, drillPages.length - 1);
        closeSheet();
        rows = [];
        reload();
    }

    function reload() {
        var mine = ++gen;
        error = "";
        loading = true;
        if (section === "home") {
            request("GET", "/local/home", null, function (err, data) {
                if (mine !== root.gen) return;
                root.loading = false;
                if (err) { root.error = err.message; return; }
                root.asOf = root.clock();
                root.cards = data.cards;
                root.brief = data.brief || null;
                root.briefTargets = data.targets || [];
                var b = {};
                for (var i = 0; i < data.cards.length; i++) {
                    var c = data.cards[i];
                    if (b[c.section] === undefined) b[c.section] = c.badge;
                }
                root.badges = b;
            });
            return;
        }
        var path = "/local/view?section=" + section + "&tab=" + tab;
        if (drill) path += "&drill=" + encodeURIComponent(drill.kind) + "&id=" + encodeURIComponent(drill.id);
        request("GET", path, null, function (err, data) {
            if (mine !== root.gen) return;
            root.loading = false;
            root.asOf = root.clock();
            if (err) { root.error = err.message; root.rows = []; return; }
            root.error = data.error || "";
            root.note = data.note || "";
            root.synced = data.synced || "";
            if (data.cols) root.cols = data.cols;
            var keep = root.sheet;
            root.rows = data.rows || [];
            if (root.page > root.pageCount) root.page = root.pageCount;
            // The panel follows its row through a refresh, or closes.
            if (keep !== null) {
                var at = -1;
                for (var i = 0; i < root.pageRows.length; i++)
                    if (root.pageRows[i].detail && root.pageRows[i].detail.title === keep.title) { at = i; break; }
                if (at >= 0) root.openSheet(root.pageRows[at].detail);
                else root.closeSheet();
            } else if (root.focusTitle !== "") {
                // A briefing incident names this row: turn to its page and
                // open it.
                // By title (an application, a monitor), else by the "#id"
                // in the second column (a GoAlert alert).
                var hit = -1;
                for (var j = 0; j < root.shown.length && hit < 0; j++)
                    if (root.shown[j].title === root.focusTitle) hit = j;
                for (var k = 0; k < root.shown.length && hit < 0; k++)
                    if (String(root.shown[k].sub || "").split("  ·  ").indexOf(root.focusTitle) >= 0) hit = k;
                if (hit >= 0) {
                    root.page = Math.floor(hit / root.per) + 1;
                    root.openSheet(root.shown[hit].detail);
                }
            } else if (data.open >= 0 && data.open < root.pageRows.length) {
                root.openRow(data.open);
            }
            root.focusTitle = "";
        });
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
    }

    function search(text) {
        typing = false;
        query = text;
        page = 1;
        closeSheet();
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
            request("GET", "/local/more?kind=" + encodeURIComponent(detail.more.kind) + "&id=" + encodeURIComponent(detail.more.id), null, function (err, data) {
                if (mine !== root.gen || root.sheet !== detail) return;
                root.sheetExtra = err ? [["", err.message]] : data.fields;
            });
        }
    }

    function closeSheet() {
        sheet = null;
        sheetIndex = -1;
        offset = 0;
        armed = "";
    }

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
        if (action.do === "drill") {
            var d = action.drill;
            enter({ kind: d.kind, id: d.id, title: d.title || action.label });
            return;
        }
        if (action.confirm && armed !== action.label) { armed = action.label; return; }
        armed = "";
        busy = true;
        say(action.label + "…");
        request("POST", "/local/action", action, function (err, data) {
            root.busy = false;
            if (err) { root.say(action.label + " failed. " + err.message); return; }
            root.say(action.label + ": " + data.message + ".");
            root.closeSheet();
            root.reload();
        });
    }

    function say(text) {
        toast = text;
        toastTimer.restart();
    }

    Component.onCompleted: pollState()

    Timer {
        interval: root.phase === "ready" ? 5000 : 1500
        repeat: true
        running: true
        onTriggered: root.pollState()
    }
    Timer {
        interval: 60000
        repeat: true
        running: root.phase === "ready" && root.sheet === null && !root.typing && root.drill === null
                 && (root.section === "home" || root.section === "alerts" || root.section === "argocd" || root.section === "status")
        onTriggered: root.reload()
    }
    Timer {
        id: toastTimer
        interval: 7000
        onTriggered: root.toast = ""
    }

    // ---- navigation
    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        u: root.u
        ready: root.phase === "ready"
        section: root.section
        tab: root.drill ? "" : root.tab
        badges: root.badges
        live: root.link.ntfy || ""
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
        readonly property bool listing: root.phase === "ready" && root.section !== "home"

        // ---- title strip
        Item {
            id: strip
            width: parent.width
            height: 96 * u
            Text {
                textFormat: Text.PlainText
                x: content.pad
                y: 14 * u
                text: root.phase === "starting" ? "COMPANION"
                    : L.join([root.sectionDef.label.toUpperCase() + (root.drill ? " / " + root.tabLabel.toUpperCase() : ""),
                              root.loading || root.asOf === "" ? "LOADING"
                              : root.section !== "home" && root.synced !== "" ? root.synced.toUpperCase()
                              : "AS OF " + root.asOf])
                color: "#444"
                font.family: "Noto Mono"
                font.pixelSize: 15 * u
                font.letterSpacing: 2 * u
            }
            Text {
                textFormat: Text.PlainText
                id: stripTitle
                x: content.pad
                y: 34 * u
                width: parent.width - 2 * content.pad
                elide: Text.ElideRight
                text: root.phase === "starting" ? "Starting…"
                    : root.drill ? root.drill.title
                    : root.section === "home" ? "Lab overview"
                    : root.tabLabel
                color: "black"
                font.family: "Noto Serif"
                font.bold: true
                font.pixelSize: 36 * u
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
                textFormat: Text.PlainText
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
            Touch { anchors.fill: parent; unit: u; onTapped: root.toast = "" }
        }

        Text {
            textFormat: Text.PlainText
            x: content.pad
            anchors.top: strip.bottom
            anchors.topMargin: 24 * u
            width: parent.width - 2 * content.pad
            visible: root.phase === "starting"
            wrapMode: Text.Wrap
            text: "The companion service on this tablet does not answer yet (" + root.base + ")."
            color: "black"
            font.family: "Noto Serif"
            font.italic: true
            font.pixelSize: 24 * u
        }

        // ---- home
        Dash {
            anchors.top: strip.bottom
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 92 * u
            width: parent.width
            visible: root.phase === "ready" && root.section === "home"
            u: root.u
            cards: root.cards
            brief: root.brief
            briefTargets: root.briefTargets
            loading: root.loading
            onGo: (s, t) => root.show(s, t)
            onOpened: target => root.showFocused(target)
        }
        Item {
            anchors.bottom: parent.bottom
            width: parent.width
            height: 92 * u
            visible: root.phase === "ready" && root.section === "home"
            Rectangle { width: parent.width; height: 3 * u; color: "black" }
            Text {
                textFormat: Text.PlainText
                x: content.pad
                width: parent.width - 2 * content.pad
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: root.error !== "" ? root.error : "Tap a block to open it. Swipe up from the bottom edge to close."
                color: "#222"
                font.family: "Noto Mono"
                font.pixelSize: 18 * u
            }
        }

        // ---- column captions
        Item {
            id: caps
            anchors.top: strip.bottom
            width: parent.width
            height: 44 * u
            visible: content.listing
            Text {
                textFormat: Text.PlainText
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
                    textFormat: Text.PlainText
                    x: root.geo[index].x
                    width: root.geo[index].w
                    anchors.verticalCenter: parent.verticalCenter
                    visible: root.cols.w[index] > 0
                    horizontalAlignment: index === 3 ? Text.AlignRight : Text.AlignLeft
                    elide: Text.ElideRight
                    text: String(root.cols.heads[index]).toUpperCase()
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
                    readonly property string sub: row && row.sub ? String(row.sub).replace(/  ·  /g, " · ") : ""
                    // Why the row needs a look; shown in place of the second column.
                    readonly property string diag: row && row.diag ? String(row.diag) : ""
                    readonly property string figure: row && row.right ? String(row.right) : ""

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
                            textFormat: Text.PlainText
                            anchors.centerIn: parent
                            text: (root.page - 1) * root.per + line.at + 1
                            color: line.on ? "white" : "#555"
                            font.family: "Noto Mono"
                            font.pixelSize: 17 * u
                        }
                    }
                    Text {
                        textFormat: Text.PlainText
                        x: root.geo[0].x
                        width: (line.sub !== "" || line.diag !== "" ? root.geo[1].x : line.chip !== "" ? root.geo[2].x : line.figure !== "" ? root.geo[3].x : list.edge + root.gapW) - root.gapW - x
                        anchors.verticalCenter: parent.verticalCenter
                        elide: Text.ElideRight
                        text: line.row ? line.row.title || "" : ""
                        color: "black"
                        font.family: "Noto Sans"
                        font.pixelSize: 24 * u
                    }
                    Text {
                        textFormat: Text.PlainText
                        x: root.geo[1].x
                        width: (line.chip !== "" && root.cols.w[2] > 0 ? root.geo[2].x : line.figure !== "" && root.cols.w[3] > 0 ? root.geo[3].x : list.edge + root.gapW) - root.gapW - x
                        anchors.verticalCenter: parent.verticalCenter
                        visible: root.cols.w[1] > 0
                        elide: Text.ElideRight
                        text: line.diag !== "" ? line.diag : line.sub
                        color: line.diag !== "" ? "black" : "#333"
                        font.family: "Noto Sans"
                        font.italic: line.diag !== ""
                        font.pixelSize: 20 * u
                    }
                    Tag {
                        unit: u
                        x: root.geo[2].x
                        anchors.verticalCenter: parent.verticalCenter
                        visible: root.cols.w[2] > 0
                        width: Math.min(implicitWidth, root.geo[2].w)
                        label: line.chip
                        loud: L.isAlarming(label)
                    }
                    Text {
                        textFormat: Text.PlainText
                        x: root.geo[3].x
                        width: root.geo[3].w
                        anchors.verticalCenter: parent.verticalCenter
                        horizontalAlignment: Text.AlignRight
                        visible: root.cols.w[3] > 0
                        elide: Text.ElideLeft
                        text: line.figure
                        color: "black"
                        font.family: "Noto Mono"
                        font.pixelSize: 18 * u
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
                textFormat: Text.PlainText
                x: root.geo[0].x
                width: list.edge - x
                y: root.pageRows.length > 0 ? root.pageRows.length * list.rowH : 0
                height: list.rowH * 2
                verticalAlignment: Text.AlignVCenter
                wrapMode: Text.Wrap
                maximumLineCount: 2
                elide: Text.ElideRight
                visible: root.pageRows.length === 0 || (root.error !== "" && root.sheet === null && root.pageRows.length < root.visibleRows - 1)
                text: root.error !== "" ? root.error
                    : root.loading ? "Loading…"
                    : root.query !== "" ? "No row matches “" + root.query + "”."
                    : "Nothing here."
                color: "black"
                font.family: "Noto Serif"
                font.italic: true
                font.pixelSize: 24 * u
            }

            // One surface for the whole list: a tap opens the row under it,
            // a swipe turns the page from anywhere; right on a drilled list
            // goes back.
            Touch {
                anchors.fill: parent
                unit: u
                onTapped: (px, py) => {
                    var i = Math.floor(py / list.rowH);
                    if (i < root.visibleRows) root.openRow(i + root.offset);
                }
                onSwiped: (direction) => {
                    if (direction === "right" && root.page === 1 && root.drill !== null) root.leave();
                    else root.turn(direction === "left" || direction === "up" ? 1 : -1);
                }
            }
        }

        // ---- search
        Item {
            id: tools
            anchors.bottom: nav.top
            width: parent.width
            height: content.listing && root.searchable ? 84 * u : 0
            visible: height > 0 && root.sheet === null
            Rectangle { width: parent.width; height: 2 * u; color: "black" }
            Row {
                anchors.right: parent.right
                anchors.rightMargin: content.pad
                anchors.verticalCenter: parent.verticalCenter
                spacing: 10 * u
                Btn {
                    unit: u
                    size: 20
                    height: 60 * u
                    active: root.query !== ""
                    label: root.query === "" ? "Filter" : "Filter: " + (root.query.length > 16 ? root.query.slice(0, 15) + "…" : root.query)
                    onTapped: { keyboard.text = root.query; root.typing = true; }
                }
                Btn {
                    unit: u
                    size: 20
                    height: 60 * u
                    dim: root.query === ""
                    label: "Clear"
                    onTapped: root.search("")
                }
            }
            Text {
                textFormat: Text.PlainText
                x: content.pad
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width / 2
                elide: Text.ElideRight
                text: root.note
                color: "#222"
                font.family: "Noto Mono"
                font.pixelSize: 18 * u
            }
        }

        // ---- paging strip, next to Refresh in the rail: the same buttons
        // in the same place for the list and for an open detail.
        Item {
            id: nav
            anchors.bottom: parent.bottom
            width: parent.width
            height: 92 * u
            visible: content.listing
            readonly property bool detailed: root.sheet !== null
            Rectangle { width: parent.width; height: 3 * u; color: "black" }
            Text {
                textFormat: Text.PlainText
                x: content.pad
                anchors.right: navButtons.left
                anchors.rightMargin: 24 * u
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: L.join(["Page " + root.page + "/" + root.pageCount, root.count + " rows"])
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
                    dim: !nav.detailed && root.drill === null
                    onTapped: nav.detailed ? root.closeSheet() : root.leave()
                }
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
            pairUrl: root.link.pair_url || ""
            place: root.sheetIndex < 0 ? "" : "Row " + ((root.page - 1) * root.per + root.sheetIndex + 1) + " of " + root.count
            onRun: (action) => root.run(action)
            onShut: root.closeSheet()
        }

        // ---- filter keyboard
        SearchKeys {
            id: keyboard
            z: 20
            anchors.bottom: parent.bottom
            width: parent.width
            visible: content.listing && root.typing
            unit: u
            prompt: "Filter " + root.tabLabel.toLowerCase()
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
