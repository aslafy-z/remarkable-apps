import QtQuick 2.15
import "Screens.js" as S
import "qrcode.js" as QR

// Streamline admin client. The companion service on the same device holds
// the API key and relays every call, so this file only talks to localhost.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    property string base: "http://127.0.0.1:8377"
    readonly property real u: width / 1404

    // starting: the companion does not answer yet. pairing: no API key.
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
    property bool typing: false
    property int page: 1
    property var rows: []
    property int total: -1
    property string note: ""
    property string error: ""
    property bool loading: false
    // Where the last answer came from: the server just now, or the
    // companion's copy while the server cannot be reached.
    property bool offline: false
    property real syncedAt: 0
    readonly property string syncLabel: syncedAt <= 0 ? ""
        : (offline ? "hors ligne · " : "synchro ") + Qt.formatTime(new Date(syncedAt * 1000), "hh:mm")
    property int gen: 0
    property var homeData: ({})

    property var sheet: null
    property var sheetExtra: []
    property string armed: ""
    property bool busy: false
    property string toast: ""

    readonly property var sectionDef: {
        for (var i = 0; i < S.sections.length; i++)
            if (S.sections[i].id === section) return S.sections[i];
        return S.sections[0];
    }
    readonly property var filters: drill ? [] : S.filtersFor(section, tab)
    readonly property bool searchable: !drill && S.searchable(section, tab)
    readonly property bool serverPaged: total >= 0
    readonly property int pageCount: Math.max(1, Math.ceil((serverPaged ? total : rows.length) / S.PAGE))
    readonly property var pageRows: serverPaged ? rows : rows.slice((page - 1) * S.PAGE, page * S.PAGE)

    function request(method, url, body, cb) {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var data = null, readable = true;
            try { data = xhr.responseText ? JSON.parse(xhr.responseText) : null; } catch (e) { readable = false; }
            if (xhr.status >= 200 && xhr.status < 300) {
                // A server that does not know the route answers with its web page.
                if (readable) cb(null, data, {
                    offline: xhr.getResponseHeader("X-Streamline-Offline") === "true",
                    syncedAt: Number(xhr.getResponseHeader("X-Streamline-Synced-At")) || 0
                });
                else cb({ status: xhr.status, message: "This server does not offer that screen. It may be older than this client.", code: "" }, null);
                return;
            }
            var message = data && data.message ? data.message
                        : xhr.status === 0 ? "The companion service is not answering."
                        : xhr.status === 401 ? "The server refused the tablet's key."
                        : xhr.status === 403 ? "This key is not allowed to do that."
                        : "The server answered " + xhr.status + ".";
            cb({ status: xhr.status, message: message, code: data ? data.code : "" }, null);
        };
        xhr.open(method, url);
        xhr.setRequestHeader("X-Streamline-Rm", "1");
        if (body !== null && body !== undefined) {
            xhr.setRequestHeader("Content-Type", "application/json");
            xhr.send(JSON.stringify(body));
        } else {
            xhr.send();
        }
    }

    function api(method, path, body, cb) {
        request(method, base + "/api/v1" + path, body, function (err, data, meta) {
            if (err && err.code === "not_paired") root.phase = "pairing";
            if (!err && meta && meta.syncedAt > 0) {
                root.offline = meta.offline;
                root.syncedAt = meta.syncedAt;
            }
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
        sheet = null;
        armed = "";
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
        rows = [];
        reload();
    }

    function reload() {
        var mine = ++gen;
        error = "";
        loading = true;
        if (section === "home") {
            S.loadHome(api, function (data) {
                if (mine !== root.gen) return;
                root.loading = false;
                root.homeData = JSON.parse(JSON.stringify(data));
            });
            return;
        }
        S.load(section, tab, { page: page, filter: filter, query: query, drill: drill }, api, function (result) {
            if (mine !== root.gen) return;
            root.loading = false;
            root.error = result.error || "";
            root.note = result.note || "";
            root.total = result.total !== undefined && result.total !== null ? result.total : -1;
            root.rows = result.rows || [];
            if (!root.serverPaged && root.page > root.pageCount) root.page = root.pageCount;
        });
    }

    function turn(delta) {
        var next = Math.max(1, Math.min(pageCount, page + delta));
        if (next === page) return;
        page = next;
        if (serverPaged) reload();
    }

    function openSheet(detail) {
        if (!detail) return;
        armed = "";
        sheetExtra = [];
        sheet = detail;
        if (detail.more) {
            var mine = gen;
            api("GET", detail.more.path, null, function (err, data) {
                if (mine !== root.gen || root.sheet !== detail) return;
                if (err) { root.sheetExtra = [["", err.message]]; return; }
                try { root.sheetExtra = detail.more.build(data); } catch (e) { root.sheetExtra = [["", "Unexpected answer."]]; }
            });
        }
    }

    function run(action) {
        if (busy) return;
        if (action.drill) { enter(action.drill); return; }
        if (action.confirm && armed !== action.label) { armed = action.label; return; }
        armed = "";
        if (action.local === "unpair") { sheet = null; unpair(); return; }
        busy = true;
        api(action.method, action.path, action.body, function (err, data) {
            root.busy = false;
            if (err) { root.say(action.label + " failed. " + err.message); return; }
            root.say(action.label + ": done." + (data && data.message ? " " + data.message : ""));
            root.sheet = null;
            root.reload();
        });
    }

    function closeSheet() {
        sheet = null;
        armed = "";
    }

    // Swipes turn the pages of a list and close a detail.
    function swipe(direction) {
        if (typing) return;
        if (sheet !== null) {
            if (direction === "right") closeSheet();
            return;
        }
        if (section === "home") return;
        if (drill !== null && page === 1 && direction === "right") { leave(); return; }
        turn(direction === "left" || direction === "up" ? 1 : -1);
    }

    function say(text) {
        toast = text;
        toastTimer.restart();
    }

    function unpair() {
        request("POST", base + "/local/unpair", null, function () { root.phase = "pairing"; root.pollLink(); });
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

    Timer {
        interval: 1500
        repeat: true
        running: root.phase !== "ready"
        onTriggered: root.pollLink()
    }
    Timer {
        interval: 45000
        repeat: true
        running: root.phase === "ready" && root.sheet === null
                 && (root.section === "home" || root.section === "torrents" || (root.section === "activity" && root.tab === "queue"))
        onTriggered: root.reload()
    }
    Timer {
        id: toastTimer
        interval: 7000
        onTriggered: root.toast = ""
    }

    // ---- header
    Item {
        id: header
        width: parent.width
        height: 128 * u

        Text {
            id: wordmark
            x: 36 * u
            anchors.verticalCenter: parent.verticalCenter
            text: "Streamline"
            color: "black"
            font.family: "EB Garamond"
            font.italic: true
            font.pixelSize: 68 * u
        }
        Text {
            anchors.left: wordmark.right
            anchors.leftMargin: 26 * u
            anchors.baseline: wordmark.baseline
            anchors.right: syncText.left
            anchors.rightMargin: 20 * u
            elide: Text.ElideRight
            text: root.phase !== "ready" ? "" : root.loading ? "loading…" : S.join([root.link.user, root.link.role])
            color: "#444"
            font.family: "Noto Sans"
            font.pixelSize: 24 * u
        }
        Text {
            id: syncText
            objectName: "syncText"
            anchors.right: headerButtons.left
            anchors.rightMargin: 24 * u
            anchors.baseline: wordmark.baseline
            visible: root.phase === "ready"
            text: root.syncLabel
            color: root.offline ? "black" : "#444"
            font.family: "Noto Sans"
            font.bold: root.offline
            font.pixelSize: 24 * u
        }
        Row {
            id: headerButtons
            anchors.right: parent.right
            anchors.rightMargin: 30 * u
            anchors.verticalCenter: parent.verticalCenter
            spacing: 14 * u
            Btn { objectName: "closeButton"; unit: u; label: "Close"; onTapped: root.close() }
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 4 * u; color: "black" }
    }

    // ---- waiting for the companion
    Item {
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        visible: root.phase === "starting"
        Text {
            anchors.centerIn: parent
            text: "Starting…"
            color: "black"
            font.family: "EB Garamond"
            font.italic: true
            font.pixelSize: 64 * u
        }
    }

    // ---- pairing
    Item {
        id: pairing
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        visible: root.phase === "pairing"
        readonly property string url: root.link.pair_url || ""
        readonly property var code: root.qrRuns(url)
        readonly property real cell: code.n ? Math.floor(720 * u / (code.n + 8)) : 0

        Column {
            anchors.horizontalCenter: parent.horizontalCenter
            y: 90 * u
            width: parent.width - 200 * u
            spacing: 34 * u

            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: "Sign in with your phone"
                color: "black"
                font.family: "EB Garamond"
                font.pixelSize: 84 * u
            }
            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.WordWrap
                text: pairing.url !== ""
                      ? "Scan this code with a phone on the same Wi-Fi. You sign in to Streamline there, single sign-on included, and hand a key to the tablet."
                      : "Connect the tablet to Wi-Fi, the code appears here."
                color: "#222"
                font.family: "Noto Sans"
                font.pixelSize: 32 * u
                lineHeight: 1.25
            }
            Item {
                width: parent.width
                height: 760 * u
                Rectangle {
                    id: qrBox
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
            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: pairing.url
                color: "black"
                font.family: "Noto Mono"
                font.pixelSize: 26 * u
            }
            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: pairing.url !== "" ? "Waiting for the phone…" : ""
                color: "#444"
                font.family: "EB Garamond"
                font.italic: true
                font.pixelSize: 40 * u
            }
        }
    }

    // ---- toast
    Rectangle {
        id: toastBand
        z: 10
        anchors.top: header.bottom
        width: parent.width
        height: visible ? 84 * u : 0
        visible: root.toast !== ""
        color: "black"
        Text {
            anchors.fill: parent
            anchors.leftMargin: 36 * u
            anchors.rightMargin: 36 * u
            verticalAlignment: Text.AlignVCenter
            elide: Text.ElideRight
            text: root.toast
            color: "white"
            font.family: "Noto Sans"
            font.pixelSize: 26 * u
        }
        MouseArea { anchors.fill: parent; onClicked: root.toast = "" }
    }

    // ---- dashboard
    Home {
        anchors.top: header.bottom
        anchors.bottom: bar.top
        width: parent.width
        visible: root.phase === "ready" && root.section === "home"
        u: root.u
        d: root.homeData
        onGo: (s, t) => root.show(s, t)
    }

    // ---- list
    Item {
        id: list
        anchors.top: header.bottom
        anchors.bottom: filterBar.top
        width: parent.width
        visible: root.phase === "ready" && root.section !== "home" && root.sheet === null
        readonly property real rowHeight: height / S.PAGE

        // Swipes that start on the empty part of a page.
        Touch { anchors.fill: parent; unit: u; onSwiped: (direction) => root.swipe(direction) }

        Repeater {
            model: S.PAGE
            Item {
                id: rowItem
                readonly property var row: index < root.pageRows.length ? root.pageRows[index] : null
                visible: row !== null
                y: index * list.rowHeight
                width: list.width
                height: list.rowHeight

                Chip {
                    id: rowChip
                    unit: u
                    anchors.right: parent.right
                    anchors.rightMargin: 36 * u
                    y: 18 * u
                    label: rowItem.row && rowItem.row.chip ? rowItem.row.chip : ""
                    loud: S.isAlarming(label)
                }
                Text {
                    x: 36 * u
                    y: 14 * u
                    width: parent.width - 72 * u - (rowChip.visible ? rowChip.width + 20 * u : 0)
                    text: rowItem.row ? rowItem.row.title || "" : ""
                    elide: Text.ElideRight
                    color: "black"
                    font.family: "Noto Sans"
                    font.pixelSize: 32 * u
                    font.bold: true
                }
                Text {
                    id: rowRight
                    anchors.right: parent.right
                    anchors.rightMargin: 36 * u
                    y: 66 * u
                    text: rowItem.row && rowItem.row.right ? rowItem.row.right : ""
                    color: "black"
                    font.family: "Noto Sans"
                    font.pixelSize: 24 * u
                }
                Text {
                    x: 36 * u
                    y: 64 * u
                    width: parent.width - 72 * u - rowRight.width - 24 * u
                    text: rowItem.row && rowItem.row.sub ? rowItem.row.sub : ""
                    elide: Text.ElideMiddle
                    color: "#444"
                    font.family: "Noto Sans"
                    font.pixelSize: 24 * u
                }
                Meter {
                    unit: u
                    x: 36 * u
                    width: parent.width - 72 * u
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: 8 * u
                    height: 8 * u
                    visible: rowItem.row !== null && rowItem.row.progress !== undefined && rowItem.row.progress >= 0
                    value: visible ? rowItem.row.progress : 0
                }
                Rectangle { anchors.bottom: parent.bottom; x: 36 * u; width: parent.width - 72 * u; height: 1; color: "#999" }
                Touch {
                    anchors.fill: parent
                    unit: u
                    onTapped: if (rowItem.row) root.openSheet(rowItem.row.detail)
                    onSwiped: (direction) => root.swipe(direction)
                }
            }
        }

        Text {
            anchors.centerIn: parent
            width: parent.width - 200 * u
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.WordWrap
            visible: root.pageRows.length === 0
            text: root.loading ? "Loading…" : root.error !== "" ? root.error : "Nothing here."
            color: "black"
            font.family: "EB Garamond"
            font.italic: true
            font.pixelSize: 52 * u
        }
    }

    // ---- detail sheet
    Item {
        id: sheetView
        anchors.top: header.bottom
        anchors.bottom: bar.top
        width: parent.width
        visible: root.phase === "ready" && root.sheet !== null
        readonly property var fields: root.sheet ? (root.sheet.fields || []).concat(root.sheetExtra).filter(function (f) {
            return f[1] !== undefined && f[1] !== null && f[1] !== "";
        }) : []

        Touch { anchors.fill: parent; unit: u; onSwiped: (direction) => root.swipe(direction) }

        Chip {
            id: sheetChip
            unit: u
            anchors.right: parent.right
            anchors.rightMargin: 36 * u
            y: 44 * u
            label: root.sheet && root.sheet.chip ? root.sheet.chip : ""
            loud: S.isAlarming(label)
        }
        Text {
            id: sheetTitle
            x: 36 * u
            y: 22 * u
            width: parent.width - 72 * u - (sheetChip.visible ? sheetChip.width + 24 * u : 0)
            wrapMode: Text.Wrap
            maximumLineCount: 2
            elide: Text.ElideRight
            text: root.sheet ? root.sheet.title || "" : ""
            color: "black"
            font.family: "EB Garamond"
            font.pixelSize: 64 * u
        }
        Item {
            id: sheetTextBox
            x: 36 * u
            anchors.top: sheetTitle.bottom
            width: parent.width - 72 * u
            height: sheetText.text !== "" ? sheetText.contentHeight + 14 * u : 0
            Text {
                id: sheetText
                y: 14 * u
                width: parent.width
                visible: text !== ""
                wrapMode: Text.WordWrap
                maximumLineCount: 5
                elide: Text.ElideRight
                text: root.sheet && root.sheet.text ? root.sheet.text : ""
                color: "#222"
                font.family: "EB Garamond"
                font.pixelSize: 34 * u
                lineHeight: 1.1
            }
        }
        Rectangle { id: sheetRule; x: 36 * u; anchors.top: sheetTextBox.bottom; anchors.topMargin: 20 * u; width: parent.width - 72 * u; height: 3 * u; color: "black" }

        Flickable {
            id: fieldView
            anchors.top: sheetRule.bottom
            anchors.bottom: parent.bottom
            x: 36 * u
            width: parent.width - 72 * u
            clip: true
            contentHeight: Math.max(fieldColumn.height, height)
            boundsBehavior: Flickable.StopAtBounds
            flickableDirection: Flickable.VerticalFlick
            readonly property bool overflowing: fieldColumn.height > height
            function pageBy(direction) {
                contentY = Math.max(0, Math.min(contentHeight - height, contentY + direction * height * 0.85));
            }

            // Sideways swipes over the fields; the Flickable keeps the vertical ones.
            Touch { width: fieldView.width; height: fieldView.contentHeight; unit: u; onSwiped: (direction) => root.swipe(direction) }

            Column {
                id: fieldColumn
                width: fieldView.width
                Repeater {
                    model: sheetView.fields
                    Item {
                        width: fieldColumn.width
                        height: Math.max(62 * u, value.implicitHeight + 26 * u)
                        Text {
                            y: 15 * u
                            width: 380 * u
                            elide: Text.ElideRight
                            text: modelData[0]
                            color: "#555"
                            font.family: "Noto Sans"
                            font.pixelSize: 25 * u
                        }
                        Text {
                            id: value
                            x: 400 * u
                            y: 13 * u
                            width: parent.width - 400 * u
                            wrapMode: Text.WrapAnywhere
                            maximumLineCount: 4
                            elide: Text.ElideRight
                            text: String(modelData[1])
                            color: "black"
                            font.family: "Noto Sans"
                            font.pixelSize: 27 * u
                        }
                        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#bbb" }
                    }
                }
            }
        }
    }

    // Every control sits in one zone at the bottom of the screen, stacked
    // from the most local to the most global: filters and search, the
    // control bar, the section's tabs, the sections.

    // ---- status filters and search
    Item {
        id: filterBar
        anchors.bottom: bar.top
        width: parent.width
        height: visible ? 96 * u : 0
        visible: list.visible && (root.filters.length > 0 || root.searchable)
        Rectangle { width: parent.width; height: 2 * u; color: "black" }
        Row {
            x: 36 * u
            anchors.verticalCenter: parent.verticalCenter
            spacing: 12 * u
            Repeater {
                model: root.filters
                Btn {
                    unit: u
                    size: 24
                    height: 64 * u
                    label: modelData[1]
                    active: root.filter === modelData[0]
                    onTapped: { root.filter = modelData[0]; root.page = 1; root.reload(); }
                }
            }
        }
        Row {
            anchors.right: parent.right
            anchors.rightMargin: 36 * u
            anchors.verticalCenter: parent.verticalCenter
            spacing: 12 * u
            visible: root.searchable
            Btn {
                unit: u
                size: 24
                height: 64 * u
                visible: root.query !== ""
                label: "Clear"
                onTapped: { root.query = ""; root.page = 1; root.reload(); }
            }
            Btn {
                unit: u
                size: 24
                height: 64 * u
                active: root.query !== ""
                label: root.query !== "" ? "Search: " + root.query : "Search"
                onTapped: { keyboard.text = root.query; root.typing = true; }
            }
        }
    }

    // ---- control bar: paging on a list, Back and the actions on a detail
    Item {
        id: bar
        anchors.bottom: tabs.top
        width: parent.width
        height: visible ? 108 * u : 0
        visible: root.phase === "ready"
        Rectangle { width: parent.width; height: 2 * u; color: "black" }

        Row {
            id: sheetButtons
            x: 36 * u
            anchors.verticalCenter: parent.verticalCenter
            spacing: 14 * u
            visible: root.sheet !== null
            Btn { unit: u; label: "Back"; onTapped: root.closeSheet() }
            Repeater {
                model: root.sheet ? root.sheet.actions || [] : []
                Btn {
                    unit: u
                    label: root.armed === modelData.label ? "Tap again: " + modelData.label : modelData.label
                    active: root.armed === modelData.label
                    onTapped: root.run(modelData)
                }
            }
        }
        Text {
            x: 36 * u
            anchors.verticalCenter: parent.verticalCenter
            width: barButtons.x - 60 * u
            visible: root.sheet === null
            elide: Text.ElideRight
            text: root.section === "home"
                  ? (root.homeData.errors || []).slice(0, 1).join("")
                  : S.join([root.drill ? root.drill.title : "", root.pageCount > 1 ? "Page " + root.page + " of " + root.pageCount : "",
                            (root.serverPaged ? root.total : root.rows.length) + " in all", root.note])
            color: "#222"
            font.family: "Noto Sans"
            font.pixelSize: 24 * u
        }
        Row {
            id: barButtons
            anchors.right: parent.right
            anchors.rightMargin: 36 * u
            anchors.verticalCenter: parent.verticalCenter
            spacing: 14 * u
            Btn { unit: u; label: "Up"; visible: root.sheet !== null && fieldView.overflowing; onTapped: fieldView.pageBy(-1) }
            Btn { unit: u; label: "Down"; visible: root.sheet !== null && fieldView.overflowing; onTapped: fieldView.pageBy(1) }
            Btn { unit: u; label: "Back"; visible: root.sheet === null && root.drill !== null; onTapped: root.leave() }
            Btn { unit: u; label: "Refresh"; visible: root.sheet === null; onTapped: root.reload() }
            Btn { unit: u; label: "Previous"; visible: list.visible; dim: root.page <= 1; onTapped: root.turn(-1) }
            Btn { unit: u; label: "Next"; visible: list.visible; dim: root.page >= root.pageCount; onTapped: root.turn(1) }
        }
    }

    // ---- section tabs
    Item {
        id: tabs
        anchors.bottom: nav.top
        width: parent.width
        height: visible ? 92 * u : 0
        visible: root.phase === "ready" && root.sectionDef.tabs.length > 0
        Rectangle { width: parent.width; height: 2 * u; color: "black" }
        Row {
            anchors.fill: parent
            anchors.leftMargin: 20 * u
            anchors.rightMargin: 20 * u
            Repeater {
                model: root.sectionDef.tabs
                Item {
                    width: (tabs.width - 40 * u) / root.sectionDef.tabs.length
                    height: tabs.height
                    readonly property bool on: root.tab === modelData[0]
                    Text {
                        anchors.centerIn: parent
                        text: modelData[1]
                        color: "black"
                        font.family: "Noto Sans"
                        font.pixelSize: 27 * u
                        font.bold: parent.on
                    }
                    Rectangle {
                        visible: parent.on
                        anchors.top: parent.top
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: parent.width - 24 * u
                        height: 8 * u
                        color: "black"
                    }
                    MouseArea { anchors.fill: parent; onClicked: root.show(root.section, modelData[0]) }
                }
            }
        }
    }

    // ---- search keyboard
    SearchKeys {
        id: keyboard
        z: 20
        anchors.bottom: parent.bottom
        width: parent.width
        visible: root.phase === "ready" && root.typing
        unit: u
        prompt: "Search " + root.tab
        onCancelled: root.typing = false
        onAccepted: (text) => { root.typing = false; root.query = text; root.page = 1; root.reload(); }
    }

    // ---- sections
    Item {
        id: nav
        anchors.bottom: parent.bottom
        width: parent.width
        height: visible ? 132 * u : 0
        visible: root.phase === "ready"
        Rectangle { width: parent.width; height: 4 * u; color: "black" }
        Row {
            anchors.fill: parent
            Repeater {
                model: S.sections
                Rectangle {
                    width: nav.width / S.sections.length
                    height: nav.height
                    readonly property bool on: root.section === modelData.id
                    color: on ? "black" : "white"
                    Text {
                        anchors.centerIn: parent
                        text: modelData.label
                        color: parent.on ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: 30 * u
                        font.bold: true
                    }
                    MouseArea { anchors.fill: parent; onClicked: root.show(modelData.id, "") }
                }
            }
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
