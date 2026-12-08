pragma ComponentBehavior: Bound
import QtQuick 2.15

// The alerts of the cluster, grouped by severity then alert name, one page
// at a time; or the silences, read-only. A row opens a page with every
// label and annotation of the alert, and the rail of that page opens the
// namespace, pod, node or workload the alert is about.
Item {
    id: view

    // Layout scale, see main.qml.
    property real s: 1
    property string ctx: ""
    property var alerts: []
    property var silences: []
    // Counts of the "alerts" event: firing, critical, pending, silenced.
    property var summary: null
    property string time: ""
    // The alerts are the copy kept on the tablet: the cluster cannot be
    // reached.
    property bool offline: false
    property string source: ""
    property string note: ""
    property bool busy: false
    property string error: ""
    // "alerts" or "silences".
    property string mode: "alerts"
    // The alert or silence open on its own page, or null.
    property var current: null
    property int page: 0
    // Pixels of the open page hidden above the top edge.
    property real scroll: 0

    readonly property int margin: Math.round(40 * s)
    readonly property int gap: Math.round(16 * s)
    readonly property int headerHeight: Math.round(72 * s)
    readonly property int rowHeight: Math.round(112 * s)
    readonly property bool silencesShown: mode === "silences"
    readonly property bool opened: current !== null
    readonly property var entries: silencesShown ? silenceEntries(silences) : alertEntries(alerts)
    readonly property var pages: paginate(entries, body.height)
    readonly property var pageEntries: pages.length > 0 ? pages[Math.min(page, pages.length - 1)] : []
    readonly property real maxScroll: Math.max(0, sheet.height + Math.round(40 * s) - body.height)
    readonly property bool hasPrevious: opened ? scroll > 0 : page > 0
    readonly property bool hasNext: opened ? scroll < maxScroll : page < pages.length - 1

    signal closeRequested
    signal homeRequested
    signal refreshRequested
    signal retryRequested
    signal targetOpened(var target)

    function plural(count, word) {
        return count + " " + word + (count === 1 ? "" : "s");
    }

    function urgent(severity) {
        return ["critical", "page", "error", "high"].indexOf(severity) >= 0;
    }

    // Header rows before each group of alerts sharing a severity and a
    // name, then one row per alert.
    function alertEntries(items) {
        const out = [];
        let i = 0;
        while (i < items.length) {
            let j = i;
            const counts = {};
            while (j < items.length && items[j].severity === items[i].severity && items[j].name === items[i].name) {
                counts[items[j].state] = (counts[items[j].state] || 0) + 1;
                j++;
            }
            const parts = [];
            for (const st of ["firing", "pending", "silenced", "inhibited"]) {
                if (counts[st])
                    parts.push(counts[st] + " " + st);
            }
            const header = { header: true, severity: items[i].severity, name: items[i].name, counts: parts.join(" · ") };
            out.push(header);
            const keys = varyingKeys(items.slice(i, j));
            for (let k = i; k < j; k++)
                out.push({ header: false, item: items[k], group: header, distinct: distinctLabels(items[k], keys) });
            i = j;
        }
        return out;
    }

    function silenceEntries(items) {
        return items.map(sv => ({ header: false, item: sv, group: null, distinct: "" }));
    }

    function labelMap(item) {
        const m = {};
        for (const l of item.labels || []) {
            const at = l.indexOf("=");
            m[l.slice(0, at)] = l.slice(at + 1);
        }
        return m;
    }

    // Label names whose values differ between the alerts of one group:
    // they tell apart rows that would otherwise read the same.
    function varyingKeys(group) {
        if (group.length < 2)
            return [];
        const maps = group.map(labelMap);
        const names = {};
        for (const m of maps) {
            for (const k in m)
                names[k] = true;
        }
        return Object.keys(names).sort().filter(k => maps.some(m => m[k] !== maps[0][k]));
    }

    // Up to two of those labels, leaving out the ones the row title shows.
    function distinctLabels(item, keys) {
        const m = labelMap(item);
        const where = item.where || "";
        return keys.filter(k => m[k] !== undefined && where.indexOf(m[k]) < 0).slice(0, 2).map(k => k + "=" + m[k]).join(" · ");
    }

    // Cuts the entries into pages that fit a height. A page that starts in
    // the middle of a group repeats its header.
    function paginate(list, height) {
        const out = [];
        let current = [];
        let used = 0;
        for (const e of list) {
            const h = e.header ? headerHeight : rowHeight;
            if (current.length > 0 && used + h > height) {
                // A header alone at the bottom of a page moves to the next.
                if (current[current.length - 1].header) {
                    current.pop();
                }
                out.push(current);
                current = [];
                used = 0;
                if (!e.header && e.group !== null) {
                    current.push(e.group);
                    used = headerHeight;
                }
            }
            current.push(e);
            used += h;
        }
        if (current.length > 0)
            out.push(current);
        return out;
    }

    function turn(direction) {
        if (opened) {
            scrollBy((direction > 0 ? 1 : -1) * Math.round(body.height * 0.85));
            return;
        }
        page = Math.max(0, Math.min(pages.length - 1, page + (direction > 0 ? 1 : -1)));
    }

    function scrollBy(distance) {
        scroll = Math.max(0, Math.min(maxScroll, scroll + distance));
    }

    function open(item) {
        scroll = 0;
        current = item;
    }

    function closeItem() {
        current = null;
    }

    function setMode(name) {
        mode = name;
        current = null;
        page = 0;
    }

    function rowTitle(item) {
        if (silencesShown)
            return (item.matchers || []).join(", ");
        return item.where || item.summary || item.name;
    }

    function rowDetail(item, distinct) {
        if (silencesShown) {
            const parts = [(item.state === "active" ? "ends in " : "ends ") + (item.state === "active" ? item.endsIn : item.ends)];
            if (item.createdBy)
                parts.push(item.createdBy);
            if (item.comment)
                parts.push(item.comment);
            return parts.join(" · ");
        }
        const text = item.where && item.summary ? item.summary : (item.description || "");
        return distinct ? distinct + " · " + text : text;
    }

    function headline() {
        if (summary === null)
            return silencesShown ? "Silences" : "Alerts";
        if (silencesShown)
            return plural(silences.length, "silence");
        return summary.firing + " firing · " + summary.pending + " pending";
    }

    function subtitle() {
        if (opened)
            return silencesShown ? "Silence " + current.id : current.severity + " · " + current.state;
        const parts = [];
        if (summary !== null && !silencesShown) {
            if (summary.critical > 0)
                parts.push(summary.critical + " critical");
            parts.push(summary.silenced + " silenced or inhibited");
        }
        if (time !== "")
            parts.push((offline ? "offline · synced " : "synced ") + time);
        if (ctx !== "")
            parts.push(ctx);
        return parts.join(" · ");
    }

    // Label and value pairs of the open alert or silence.
    function facts(item) {
        if (item === null)
            return [];
        const out = [];
        const add = (k, v) => {
            if (v)
                out.push({ k: k, v: v });
        };
        if (silencesShown) {
            add("State", item.state);
            add("Starts", item.starts);
            add("Ends", item.ends + (item.state === "active" ? " (in " + item.endsIn + ")" : ""));
            add("Created by", item.createdBy);
            add("Comment", item.comment);
            add("ID", item.id);
            return out;
        }
        add("State", item.state);
        add("Severity", item.severity);
        add("Since", item.since + (item.age ? " (" + item.age + ")" : ""));
        add("Summary", item.summary);
        add("Runbook", item.runbook);
        add("Silenced by", (item.silencedBy || []).join(", "));
        return out;
    }

    onPagesChanged: page = Math.max(0, Math.min(page, (pages || []).length - 1))

    component Badge: Rectangle {
        id: badge

        property string label: ""
        property bool filled: false
        property bool inverted: false

        width: Math.min(badgeLabel.implicitWidth + Math.round(36 * view.s), Math.round(420 * view.s))
        height: Math.round(44 * view.s)
        radius: height / 2
        visible: label !== ""
        color: filled !== inverted ? "black" : "white"
        border.color: inverted ? "white" : "black"
        border.width: Math.max(1, Math.round(2 * view.s))

        Text {
            id: badgeLabel
            anchors.centerIn: parent
            width: Math.min(implicitWidth, parent.width - Math.round(28 * view.s))
            text: badge.label
            color: badge.filled !== badge.inverted ? "white" : "black"
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: badge.filled
            font.pixelSize: Math.round(22 * view.s)
        }
    }

    Item {
        id: pane
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Item {
            id: statusBar
            width: parent.width
            height: Math.round(120 * view.s)

            Logo {
                id: logo
                x: view.margin
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(72 * view.s)
                height: width
            }

            Column {
                anchors.left: logo.right
                anchors.leftMargin: Math.round(24 * view.s)
                anchors.right: parent.right
                anchors.rightMargin: view.margin
                anchors.verticalCenter: parent.verticalCenter

                Text {
                    objectName: "alertsTitle"
                    width: parent.width
                    text: view.opened ? (view.silencesShown ? (view.current.matchers || []).join(", ") : view.current.name) : view.headline()
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(44 * view.s)
                }

                Text {
                    objectName: "alertsSubtitle"
                    width: parent.width
                    text: view.subtitle()
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(24 * view.s)
                }
            }

            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.max(2, Math.round(3 * view.s))
                color: "black"
            }
        }

        Item {
            id: body
            anchors.top: statusBar.bottom
            anchors.bottom: footer.top
            width: parent.width
            clip: true

            Column {
                width: parent.width
                visible: !view.opened

                Repeater {
                    model: view.pageEntries

                    Item {
                        id: entry
                        required property var modelData
                        required property int index
                        readonly property var item: modelData.header ? null : modelData.item
                        readonly property bool firing: item !== null && (item.state === "firing" || item.state === "active")

                        objectName: (modelData.header ? "alertGroup" : "alertRow") + index
                        width: body.width
                        height: modelData.header ? view.headerHeight : view.rowHeight

                        // Group header: severity badge, alert name, counts.
                        Item {
                            anchors.fill: parent
                            visible: entry.modelData.header

                            Badge {
                                id: severity
                                x: view.margin
                                anchors.verticalCenter: parent.verticalCenter
                                label: entry.modelData.header ? entry.modelData.severity.toUpperCase() : ""
                                filled: entry.modelData.header && view.urgent(entry.modelData.severity)
                            }

                            Text {
                                objectName: "groupName"
                                anchors.left: severity.right
                                anchors.leftMargin: view.gap
                                anchors.right: groupCounts.left
                                anchors.rightMargin: view.gap
                                anchors.verticalCenter: parent.verticalCenter
                                text: entry.modelData.header ? entry.modelData.name : ""
                                elide: Text.ElideRight
                                textFormat: Text.PlainText
                                font.family: "Noto Sans"
                                font.bold: true
                                font.pixelSize: Math.round(32 * view.s)
                            }

                            Text {
                                id: groupCounts
                                anchors.right: parent.right
                                anchors.rightMargin: view.margin
                                anchors.verticalCenter: parent.verticalCenter
                                text: entry.modelData.header ? entry.modelData.counts : ""
                                font.family: "Noto Sans"
                                font.pixelSize: Math.round(24 * view.s)
                            }

                            Rectangle {
                                anchors.bottom: parent.bottom
                                width: parent.width
                                height: Math.max(2, Math.round(3 * view.s))
                                color: "black"
                            }
                        }

                        // An alert or a silence.
                        Item {
                            anchors.fill: parent
                            visible: !entry.modelData.header

                            Rectangle {
                                anchors.fill: parent
                                color: "black"
                                visible: rowArea.armed
                            }

                            Rectangle {
                                x: Math.round(12 * view.s)
                                anchors.verticalCenter: parent.verticalCenter
                                width: Math.round(12 * view.s)
                                height: parent.height - Math.round(28 * view.s)
                                color: rowArea.armed ? "white" : "black"
                                visible: entry.firing
                            }

                            Column {
                                x: view.margin
                                width: parent.width - 2 * view.margin
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: Math.round(6 * view.s)

                                Item {
                                    width: parent.width
                                    height: Math.max(rowTitle.implicitHeight, rowState.height)

                                    Text {
                                        id: rowTitle
                                        objectName: "alertTitle"
                                        anchors.left: parent.left
                                        anchors.right: rowState.left
                                        anchors.rightMargin: view.gap
                                        anchors.verticalCenter: parent.verticalCenter
                                        text: entry.item !== null ? view.rowTitle(entry.item) : ""
                                        color: rowArea.armed ? "white" : "black"
                                        elide: Text.ElideMiddle
                                        textFormat: Text.PlainText
                                        font.family: "Noto Sans"
                                        font.bold: true
                                        font.pixelSize: Math.round(30 * view.s)
                                    }

                                    Badge {
                                        id: rowState
                                        objectName: "alertState"
                                        anchors.right: parent.right
                                        anchors.verticalCenter: parent.verticalCenter
                                        label: entry.item !== null ? entry.item.state : ""
                                        filled: entry.firing
                                        inverted: rowArea.armed
                                    }
                                }

                                Item {
                                    width: parent.width
                                    height: rowAge.implicitHeight

                                    Text {
                                        objectName: "alertDetail"
                                        anchors.left: parent.left
                                        anchors.right: rowAge.left
                                        anchors.rightMargin: view.gap
                                        text: entry.item !== null ? view.rowDetail(entry.item, entry.modelData.distinct) : ""
                                        color: rowArea.armed ? "white" : "black"
                                        elide: Text.ElideRight
                                        maximumLineCount: 1
                                        textFormat: Text.PlainText
                                        font.family: "Noto Sans"
                                        font.pixelSize: Math.round(24 * view.s)
                                    }

                                    Text {
                                        id: rowAge
                                        anchors.right: parent.right
                                        text: entry.item !== null && !view.silencesShown ? (entry.item.age || "") : ""
                                        color: rowArea.armed ? "white" : "black"
                                        font.family: "Noto Sans"
                                        font.pixelSize: Math.round(24 * view.s)
                                    }
                                }
                            }

                            Rectangle {
                                anchors.bottom: parent.bottom
                                x: view.margin
                                width: parent.width - 2 * view.margin
                                height: 1
                                color: "black"
                            }

                            TapArea {
                                id: rowArea
                                anchors.fill: parent
                                enabled: !entry.modelData.header
                                slop: Math.round(40 * view.s)
                                onTapped: view.open(entry.item)
                            }
                        }
                    }
                }
            }

            // The page of one alert or silence; moves by the distance of a
            // drag, like the overview of an object.
            Column {
                id: sheet
                objectName: "alertSheet"
                x: view.margin
                y: Math.round(24 * view.s) - view.scroll
                width: parent.width - 2 * view.margin
                spacing: Math.round(14 * view.s)
                visible: view.opened

                Repeater {
                    model: view.facts(view.current)

                    Item {
                        id: factRow
                        required property var modelData
                        required property int index

                        objectName: "alertFact" + index
                        width: sheet.width
                        height: Math.max(factKey.implicitHeight, factValue.implicitHeight)

                        Text {
                            id: factKey
                            width: Math.round(220 * view.s)
                            text: factRow.modelData.k
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(26 * view.s)
                        }

                        Text {
                            id: factValue
                            objectName: "alertFactValue"
                            anchors.left: factKey.right
                            anchors.leftMargin: view.gap
                            anchors.right: parent.right
                            text: factRow.modelData.v
                            wrapMode: Text.Wrap
                            textFormat: Text.PlainText
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(26 * view.s)
                        }
                    }
                }

                Text {
                    topPadding: Math.round(16 * view.s)
                    text: "Description"
                    visible: description.text !== ""
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(30 * view.s)
                }

                Text {
                    id: description
                    objectName: "alertDescription"
                    width: parent.width
                    text: view.opened && !view.silencesShown ? (view.current.description || "") : ""
                    visible: text !== ""
                    wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(26 * view.s)
                }

                Text {
                    topPadding: Math.round(16 * view.s)
                    text: view.silencesShown ? "Matchers" : "Labels"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(30 * view.s)
                }

                Repeater {
                    model: view.opened ? (view.silencesShown ? view.current.matchers : view.current.labels) || [] : []

                    Text {
                        required property string modelData
                        width: sheet.width
                        text: modelData
                        wrapMode: Text.WrapAnywhere
                        textFormat: Text.PlainText
                        font.family: "Noto Mono"
                        font.pixelSize: Math.round(24 * view.s)
                    }
                }
            }

            Column {
                anchors.centerIn: parent
                width: parent.width - 4 * view.margin
                spacing: Math.round(40 * view.s)
                visible: status.text !== ""

                Text {
                    id: status
                    objectName: "alertsStatus"
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    text: {
                        if (view.error !== "")
                            return view.error;
                        if (view.opened || view.entries.length > 0)
                            return "";
                        if (view.busy)
                            return "Loading…";
                        return view.silencesShown ? "No silences." : "No alerts.";
                    }
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(36 * view.s)
                }

                KButton {
                    objectName: "alertsRetry"
                    anchors.horizontalCenter: parent.horizontalCenter
                    s: view.s
                    text: "Retry"
                    visible: view.error !== ""
                    onClicked: view.retryRequested()
                }
            }
        }

        Item {
            id: footer
            anchors.bottom: parent.bottom
            width: parent.width
            height: Math.round(48 * view.s)

            Text {
                objectName: "alertsNote"
                anchors.left: parent.left
                anchors.leftMargin: view.margin
                anchors.right: pageLabel.left
                anchors.rightMargin: view.gap
                anchors.verticalCenter: parent.verticalCenter
                text: view.note !== "" ? view.note : view.source
                elide: Text.ElideRight
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.pixelSize: Math.round(20 * view.s)
            }

            Text {
                id: pageLabel
                objectName: "alertsPage"
                anchors.right: parent.right
                anchors.rightMargin: view.margin
                anchors.verticalCenter: parent.verticalCenter
                visible: !view.opened
                text: "Page " + (Math.max(0, Math.min(view.page, view.pages.length - 1)) + 1) + " / " + Math.max(1, view.pages.length)
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * view.s)
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: view.s

        RailButton {
            objectName: "alertsHome"
            s: view.s
            text: "Home"
            visible: !view.opened
            onClicked: view.homeRequested()
        }

        Repeater {
            model: view.opened && !view.silencesShown ? (view.current.targets || []) : []

            RailButton {
                required property var modelData
                required property int index

                objectName: "alertTarget" + index
                s: view.s
                caption: modelData.kind.kind
                value: modelData.name
                onClicked: view.targetOpened(modelData)
            }
        }

        RailButton {
            objectName: "silencesButton"
            s: view.s
            text: "Silences"
            visible: !view.opened
            selected: view.silencesShown
            onClicked: view.setMode(view.silencesShown ? "alerts" : "silences")
        }

        RailButton {
            objectName: "alertsRefresh"
            s: view.s
            text: "Refresh"
            onClicked: view.refreshRequested()
        }

        RailButton {
            objectName: "alertsPrevious"
            s: view.s
            textSize: 44
            text: "↑"
            enabled: view.hasPrevious
            onClicked: view.turn(-1)
        }

        RailButton {
            objectName: "alertsNext"
            s: view.s
            textSize: 44
            text: "↓"
            enabled: view.hasNext
            onClicked: view.turn(1)
        }

        RailButton {
            objectName: "alertsBack"
            s: view.s
            text: "← Back"
            visible: view.opened
            onClicked: view.closeItem()
        }

        RailButton {
            objectName: "alertsClose"
            s: view.s
            text: "Close"
            onClicked: view.closeRequested()
        }
    }
}
