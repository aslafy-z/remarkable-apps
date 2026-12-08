import QtQuick 2.15
import "Screens.js" as S

// Dashboard as a stack of small tables: the figures of the last hour, the
// last day hour by hour, the windows side by side, the sites, the nodes,
// then the top domains, blocked domains and devices. Every block opens the
// screen it summarises.
Item {
    id: dash
    property var d: ({})
    property real u: 1
    signal go(string section, string tab)

    readonly property var hour: d.hour || ({})
    readonly property var groups: d.groups || []
    readonly property var pauses: d.blocking || []
    readonly property var nodes: d.cluster && d.cluster.enabled ? d.cluster.nodes || [] : []
    readonly property var bars: S.hourly(d.series, d.hour)
    readonly property real peak: {
        var m = 1;
        for (var i = 0; i < bars.length; i++) m = Math.max(m, bars[i].total);
        return m;
    }
    // Queries per second: the nodes' last minute when the server is a
    // cluster, else the average of the last hour.
    readonly property string qps: {
        if (nodes.length) {
            var n = 0;
            for (var i = 0; i < nodes.length; i++) n += nodes[i].qps || 0;
            return S.num(n);
        }
        return d.hour ? S.num((hour.queries || 0) / 3600) : "";
    }

    readonly property real pad: 24 * u
    readonly property real gap: 18 * u
    readonly property real headH: 44 * u
    readonly property real capH: 34 * u
    readonly property real rowH: 50 * u

    function shown(n) { return n === undefined || n === null ? "" : S.num(n); }
    function pausedText(g) {
        for (var i = 0; i < pauses.length; i++)
            if ((pauses[i].group || "") === g) return "paused, " + S.duration(pauses[i].secondsLeft) + " left";
        return "";
    }

    component Head: Item {
        property string label: ""
        property string note: ""
        width: parent ? parent.width : 0
        height: dash.headH
        Text {
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 8 * dash.u
            text: parent.label.toUpperCase()
            color: "black"
            font.family: "Noto Sans"
            font.pixelSize: 18 * dash.u
            font.bold: true
            font.letterSpacing: 2 * dash.u
        }
        Text {
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 8 * dash.u
            text: parent.note
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 16 * dash.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 3 * dash.u; color: "black" }
    }
    component Caps: Item {
        width: parent ? parent.width : 0
        height: dash.capH
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#555" }
    }
    component Cap: Text {
        property real at: 0
        property real edge: -1
        x: edge >= 0 ? parent.width * edge - width : parent.width * at
        anchors.verticalCenter: parent.verticalCenter
        color: "#333"
        font.family: "Noto Sans"
        font.pixelSize: 14 * dash.u
        font.bold: true
        font.letterSpacing: 1 * dash.u
    }
    component Line: Item {
        property bool heavy: false
        width: parent ? parent.width : 0
        height: dash.rowH
        Rectangle {
            anchors.bottom: parent.bottom
            width: parent.width
            height: parent.heavy ? 2 * dash.u : 1
            color: parent.heavy ? "black" : "#999"
        }
    }
    component Lab: Text {
        property real at: 0
        property real to: 1
        x: parent.width * at
        width: parent.width * (to - at) - 10 * dash.u
        anchors.verticalCenter: parent.verticalCenter
        elide: Text.ElideRight
        color: "black"
        font.family: "Noto Sans"
        font.pixelSize: 21 * dash.u
    }
    component Fig: Text {
        property real edge: 1
        x: parent.width * edge - width
        anchors.verticalCenter: parent.verticalCenter
        color: "black"
        font.family: "Noto Mono"
        font.pixelSize: 20 * dash.u
    }
    // Large figure with its caption.
    component Tile: Item {
        property string value: ""
        property string label: ""
        property string note: ""
        height: 118 * dash.u
        Text {
            y: 6 * dash.u
            text: parent.value === "" ? "–" : parent.value
            color: "black"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: 48 * dash.u
        }
        Text {
            y: 70 * dash.u
            width: parent.width - 8 * dash.u
            elide: Text.ElideRight
            text: parent.label.toUpperCase()
            color: "#333"
            font.family: "Noto Sans"
            font.pixelSize: 14 * dash.u
            font.bold: true
            font.letterSpacing: 1 * dash.u
        }
        Text {
            y: 92 * dash.u
            width: parent.width - 8 * dash.u
            elide: Text.ElideRight
            text: parent.note
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 15 * dash.u
        }
    }
    // Ranked list of one top: key and count.
    component Top: Item {
        id: topList
        property string label: ""
        property var items: []
        property bool loaded: false
        property string section: ""
        property string tab: ""
        height: topCol.height
        Column {
            id: topCol
            width: parent.width
            Head { label: topList.label }
            Repeater {
                model: 6
                Line {
                    readonly property var it: index < topList.items.length ? topList.items[index] : null
                    Lab { to: 0.78; text: it ? (it.name || it.key) : index === 0 && topList.loaded ? "Nothing yet." : ""; color: it ? "black" : "#555" }
                    Fig { edge: 1; text: it ? S.num(it.count) : "" }
                }
            }
        }
        Touch { anchors.fill: parent; unit: dash.u; onTapped: dash.go(topList.section, topList.tab) }
    }

    Column {
        x: dash.pad
        y: 4 * u
        width: parent.width - 2 * dash.pad
        spacing: dash.gap

        // ---- pause banner
        Rectangle {
            width: parent.width
            height: visible ? 64 * u : 0
            visible: dash.pauses.length > 0
            color: "black"
            Text {
                x: 18 * dash.u
                width: parent.width - 36 * dash.u
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: "Blocking paused for " + dash.pauses.map(function (p) {
                    return (p.group ? "site " + p.group : "everyone") + " until " + S.until(p.until);
                }).join(", ")
                color: "white"
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: 22 * dash.u
            }
            Touch { anchors.fill: parent; unit: dash.u; onTapped: dash.go("rules", "pauses") }
        }

        // ---- the last hour in five figures
        Item {
            width: parent.width
            height: tiles.height
            Row {
                id: tiles
                width: parent.width
                readonly property real w: width / 5
                Tile { width: tiles.w; value: dash.qps; label: "Queries / s"; note: dash.nodes.length ? "last minute" : "1 h average" }
                Tile { width: tiles.w; value: dash.d.hour ? S.num(dash.hour.queries) : ""; label: "Queries, 1 h"; note: dash.d.day ? S.num(dash.d.day.queries) + " in 24 h" : "" }
                Tile { width: tiles.w; value: dash.d.hour ? S.pct(dash.hour.blockedPercent) : ""; label: "Blocked"; note: dash.d.hour ? S.num(dash.hour.blocked) + " queries" : "" }
                Tile { width: tiles.w; value: dash.d.hour ? S.pct(dash.hour.cacheHitPercent) : ""; label: "Cache hits"; note: dash.d.hour ? S.num(dash.hour.forwarded) + " forwarded" : "" }
                Tile { width: tiles.w; value: dash.d.hour ? String(dash.hour.activeClients) : ""; label: "Devices"; note: "this hour" }
            }
            Touch { anchors.fill: parent; unit: dash.u; onTapped: dash.go("log", "all") }
        }

        // ---- the last 24 hours, one bar per hour, blocked part in black
        Item {
            width: parent.width
            height: chart.height
            Column {
                id: chart
                width: parent.width
                Head { label: "Last 24 hours"; note: "peak " + S.num(dash.peak) + " / h  ·  black: blocked" }
                Item {
                    id: plot
                    width: parent.width
                    height: 190 * dash.u
                    readonly property real slot: width / 24
                    Repeater {
                        model: dash.bars
                        Item {
                            x: index * plot.slot
                            width: plot.slot
                            height: plot.height
                            readonly property real h: (plot.height - 40 * dash.u) * modelData.total / dash.peak
                            readonly property real hb: (plot.height - 40 * dash.u) * modelData.blocked / dash.peak
                            Rectangle {
                                x: 3 * dash.u
                                width: parent.width - 6 * dash.u
                                y: plot.height - 34 * dash.u - parent.h
                                height: parent.h
                                color: "white"
                                border.width: modelData.total > 0 ? 2 * dash.u : 0
                                border.color: "#555"
                            }
                            Rectangle {
                                x: 3 * dash.u
                                width: parent.width - 6 * dash.u
                                y: plot.height - 34 * dash.u - parent.hb
                                height: parent.hb
                                color: "black"
                            }
                            Text {
                                visible: index % 3 === 0
                                y: plot.height - 28 * dash.u
                                text: S.pad2(new Date(modelData.t * 1000).getHours()) + "h"
                                color: "#333"
                                font.family: "Noto Mono"
                                font.pixelSize: 14 * dash.u
                            }
                        }
                    }
                    Rectangle { y: plot.height - 34 * dash.u; width: parent.width; height: 2 * dash.u; color: "black" }
                }
            }
            Touch { anchors.fill: parent; unit: dash.u; onTapped: dash.go("log", "blocked") }
        }

        // ---- windows
        Column {
            width: parent.width
            Head { label: "Totals" }
            Caps {
                Cap { text: "WINDOW" }
                Cap { edge: 0.30; text: "QUERIES" }
                Cap { edge: 0.45; text: "BLOCKED" }
                Cap { edge: 0.56; text: "SHARE" }
                Cap { edge: 0.69; text: "CACHE" }
                Cap { edge: 0.81; text: "NXDOMAIN" }
                Cap { edge: 0.92; text: "SERVFAIL" }
                Cap { edge: 1; text: "DEVICES" }
            }
            Repeater {
                model: [["Last hour", "hour"], ["Last 24 hours", "day"], ["Last 7 days", "week"]]
                Line {
                    readonly property var w: dash.d[modelData[1]] || null
                    Lab { to: 0.2; text: modelData[0] }
                    Fig { edge: 0.30; text: w ? S.num(w.queries) : "" }
                    Fig { edge: 0.45; text: w ? S.num(w.blocked) : "" }
                    Fig { edge: 0.56; text: w ? S.pct(w.blockedPercent) : "" }
                    Fig { edge: 0.69; text: w ? S.pct(w.cacheHitPercent) : "" }
                    Fig { edge: 0.81; text: w ? S.num(w.nxdomain) : "" }
                    Fig { edge: 0.92; text: w ? S.num(w.servfail) : "" }
                    Fig { edge: 1; text: w ? String(w.activeClients) : "" }
                }
            }
        }

        // ---- sites (groups)
        Item {
            width: parent.width
            height: siteTable.height
            Column {
                id: siteTable
                width: parent.width
                Head { label: "Sites"; note: dash.d.groups ? S.plural(dash.groups.length, "group") : "" }
                Caps {
                    Cap { text: "SITE" }
                    Cap { edge: 0.42; text: "QUERIES 24 H" }
                    Cap { edge: 0.58; text: "BLOCKED" }
                    Cap { edge: 0.72; text: "DEVICES" }
                    Cap { at: 0.76; text: "BLOCKING" }
                }
                Repeater {
                    model: Math.min(6, Math.max(1, dash.groups.length))
                    Line {
                        readonly property var g: index < dash.groups.length ? dash.groups[index] : null
                        readonly property string state: g ? dash.pausedText(g.name) : ""
                        Lab { to: 0.28; text: g ? g.name : dash.d.groups ? "No groups." : ""; color: g ? "black" : "#555" }
                        Fig { edge: 0.42; text: g ? S.num(g.queries24h || 0) : "" }
                        Fig { edge: 0.58; text: g ? S.pct(g.queries24h ? g.blocked24h * 100 / g.queries24h : 0) : "" }
                        Fig { edge: 0.72; text: g ? String(g.devicesThisHour || 0) : "" }
                        Tag {
                            unit: dash.u
                            x: parent.width * 0.76
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.min(implicitWidth, parent.width * 0.24)
                            label: g ? (parent.state !== "" ? parent.state : "on") : ""
                            loud: parent.state !== ""
                        }
                    }
                }
            }
            Touch { anchors.fill: parent; unit: dash.u; onTapped: dash.go("devices", "sites") }
        }

        // ---- nodes
        Item {
            width: parent.width
            height: nodeTable.height
            visible: dash.nodes.length > 0
            Column {
                id: nodeTable
                width: parent.width
                Head { label: "Nodes"; note: dash.d.cluster ? (dash.d.cluster.healthy ? "healthy" : "UNHEALTHY") : "" }
                Caps {
                    Cap { text: "NODE" }
                    Cap { at: 0.36; text: "ROLE" }
                    Cap { at: 0.50; text: "KUBE NODE" }
                    Cap { edge: 0.82; text: "Q/S" }
                    Cap { edge: 1; text: "STATE" }
                }
                Repeater {
                    model: Math.min(5, dash.nodes.length)
                    Line {
                        readonly property var n: dash.nodes[index]
                        Lab { to: 0.36; text: n ? n.nodeId : "" }
                        Lab { at: 0.36; to: 0.50; text: n ? n.role : ""; font.pixelSize: 18 * dash.u }
                        Lab { at: 0.50; to: 0.70; text: n ? n.kubeNode || n.site || "" : ""; font.pixelSize: 18 * dash.u }
                        Fig { edge: 0.82; text: n ? S.num(n.qps) : "" }
                        Fig { edge: 1; text: n ? (!n.up ? "down" : !n.ready ? "starting" : "ok") : "" }
                    }
                }
            }
            Touch { anchors.fill: parent; unit: dash.u; onTapped: dash.go("system", "nodes") }
        }

        // ---- tops
        Row {
            width: parent.width
            spacing: 28 * dash.u
            readonly property real w: (width - 2 * spacing) / 3
            Top { width: parent.w; label: "Top domains, 24 h"; items: dash.d.domains || []; loaded: !!dash.d.domains; section: "log"; tab: "all" }
            Top { width: parent.w; label: "Top blocked, 24 h"; items: dash.d.blocked || []; loaded: !!dash.d.blocked; section: "log"; tab: "blocked" }
            Top { width: parent.w; label: "Top devices, 1 h"; items: dash.d.clients || []; loaded: !!dash.d.clients; section: "devices"; tab: "active" }
        }

        Text {
            width: parent.width
            visible: (dash.d.errors || []).length > 0
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            text: (dash.d.errors || []).join("  ·  ")
            color: "black"
            font.family: "Noto Serif"
            font.italic: true
            font.pixelSize: 20 * dash.u
        }
    }
}
