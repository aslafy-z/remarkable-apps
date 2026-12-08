import QtQuick 2.15
import "Screens.js" as S

// Dashboard as a stack of small tables: libraries, queue, pending counts,
// storage, the week's pipeline, upcoming releases and recent additions.
Item {
    id: dash
    property var d: ({})
    property real u: 1
    signal go(string section, string tab)

    readonly property var media: d.stats && d.stats.library ? d.stats.library.media || [] : []
    readonly property var queue: d.queue || []
    readonly property var upcoming: d.upcoming || []
    readonly property var recent: d.recent || []
    readonly property var pipeline: d.stats && d.stats.pipeline ? d.stats.pipeline : ({})
    readonly property var funnel: pipeline.funnel || ({})
    readonly property int failed7: {
        var n = 0, daily = pipeline.daily || [];
        for (var i = 0; i < daily.length; i++) n += daily[i].failed || 0;
        return n;
    }

    readonly property real pad: 24 * u
    readonly property real gap: 20 * u
    readonly property real headH: 46 * u
    readonly property real capH: 36 * u
    // The 21 table rows share what the headings and captions leave.
    readonly property real rowH: Math.max(56 * u, (height - 40 * u - 5 * headH - 5 * capH - 4 * gap) / 21)

    function kind(k) {
        for (var i = 0; i < media.length; i++) if (media[i].kind === k) return media[i];
        return null;
    }

    function sum(key) {
        var n = 0, seen = false;
        for (var i = 0; i < media.length; i++)
            if (media[i][key] !== undefined) { n += media[i][key]; seen = true; }
        return seen ? n : -1;
    }

    function shown(n) { return n === undefined || n === null || n < 0 ? "" : String(n); }

    // Section heading over a heavy rule.
    component Head: Item {
        property string label: ""
        property string note: ""
        width: parent ? parent.width : 0
        height: dash.headH
        Text {
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 9 * dash.u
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
            anchors.bottomMargin: 9 * dash.u
            text: parent.note
            color: "#444"
            font.family: "Noto Mono"
            font.pixelSize: 16 * dash.u
        }
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 3 * dash.u; color: "black" }
    }

    // Caption row and one caption. `at` is the left edge as a share of the
    // row; `edge` is the right edge instead, for figure columns.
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

    // Table row with its rule, a text cell and a right-aligned figure cell.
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
        width: parent.width * (to - at) - 12 * dash.u
        anchors.verticalCenter: parent.verticalCenter
        elide: Text.ElideRight
        color: "black"
        font.family: "Noto Sans"
        font.pixelSize: 22 * dash.u
    }
    component Fig: Text {
        property real edge: 1
        x: parent.width * edge - width
        anchors.verticalCenter: parent.verticalCenter
        color: "black"
        font.family: "Noto Mono"
        font.pixelSize: 21 * dash.u
    }

    Column {
        x: dash.pad
        y: 6 * u
        width: parent.width - 2 * dash.pad
        spacing: dash.gap

        // ---- libraries
        Column {
            width: parent.width
            Head { label: "Libraries" }
            Caps {
                Cap { text: "KIND" }
                Cap { edge: 0.46; text: "TITLES" }
                Cap { edge: 0.64; text: "FILES" }
                Cap { edge: 0.82; text: "WANTED" }
                Cap { edge: 1; text: "SIZE" }
            }
            Repeater {
                model: [["movie", "Movies", "movies"], ["series", "Series", "series"], ["music", "Music", "music"], ["books", "Books", "books"]]
                Line {
                    readonly property var m: dash.kind(modelData[0])
                    heavy: index === 3
                    Lab { to: 0.3; text: modelData[1] }
                    Fig { edge: 0.46; text: m ? dash.shown(m.titles) : "" }
                    Fig { edge: 0.64; text: m ? dash.shown(m.files) : "" }
                    Fig { edge: 0.82; text: m ? dash.shown(m.wanted) : "" }
                    Fig { edge: 1; text: m ? S.bytes(m.bytes) : "" }
                    MouseArea { anchors.fill: parent; onClicked: dash.go("library", modelData[2]) }
                }
            }
            Line {
                Lab { to: 0.3; text: "Total"; font.bold: true }
                Fig { edge: 0.46; text: dash.shown(dash.sum("titles")) }
                Fig { edge: 0.64; text: dash.shown(dash.sum("files")) }
                Fig { edge: 0.82; text: dash.shown(dash.sum("wanted")) }
                Fig { edge: 1; text: dash.sum("bytes") < 0 ? "" : S.bytes(dash.sum("bytes")) }
            }
        }

        // ---- queue
        Item {
            width: parent.width
            height: queueTable.height
            Column {
                id: queueTable
                width: parent.width
                Head {
                    label: "Queue"
                    note: !dash.d.queue ? "" : dash.queue.length > 5 ? "5 of " + dash.queue.length + " shown" : S.plural(dash.queue.length, "item")
                }
                Caps {
                    Cap { text: "ITEM" }
                    Cap { at: 0.37; text: "STATUS" }
                    Cap { at: 0.51; text: "PROGRESS" }
                    Cap { edge: 0.84; text: "SPEED" }
                    Cap { edge: 1; text: "TIME LEFT" }
                }
                Repeater {
                    model: 5
                    Line {
                        readonly property var q: index < dash.queue.length ? dash.queue[index] : null
                        Lab {
                            to: q ? 0.365 : 1
                            text: q ? (S.subject(q) || q.title) : index === 0 && dash.d.queue ? "Nothing in the queue." : ""
                            color: q ? "black" : "#555"
                        }
                        Tag {
                            unit: dash.u
                            x: parent.width * 0.37
                            width: Math.min(implicitWidth, parent.width * 0.13)
                            anchors.verticalCenter: parent.verticalCenter
                            label: q ? q.status : ""
                            loud: S.isAlarming(label)
                        }
                        Bar {
                            unit: dash.u
                            visible: q !== null
                            x: parent.width * 0.51
                            width: parent.width * 0.12
                            anchors.verticalCenter: parent.verticalCenter
                            value: q ? (q.progress || 0) / 100 : 0
                        }
                        Fig { edge: 0.70; text: q ? Math.round(q.progress || 0) + " %" : "" }
                        Fig { edge: 0.84; text: q ? S.speed(q.download_speed) : "" }
                        Fig { edge: 1; text: q && q.eta ? S.duration(q.eta) : "" }
                    }
                }
            }
            MouseArea { anchors.fill: parent; onClicked: dash.go("activity", "queue") }
        }

        // ---- pending counts and storage
        Item {
            width: parent.width
            height: pending.height
            Column {
                id: pending
                width: parent.width * 0.38
                Head { label: "Pending" }
                Caps {
                    Cap { text: "MATTER" }
                    Cap { edge: 1; text: "COUNT" }
                }
                Repeater {
                    model: [
                        { n: dash.d.counts ? dash.d.counts.pending : -1, label: "Requests to decide", s: "requests", t: "pending" },
                        { n: dash.d.stats ? dash.pipeline.held || 0 : -1, label: "Held imports", s: "activity", t: "queue" },
                        { n: dash.d.info ? (dash.d.info.library_offline || []).length : -1, label: "Library roots offline", s: "system", t: "status" },
                        { n: dash.d.stats ? dash.failed7 : -1, label: "Failed, 7 days", s: "activity", t: "history" }
                    ]
                    Line {
                        Lab { to: 0.84; text: modelData.label; font.bold: modelData.n > 0 }
                        Fig { edge: 1; text: dash.shown(modelData.n); font.bold: modelData.n > 0 }
                        MouseArea { anchors.fill: parent; onClicked: dash.go(modelData.s, modelData.t) }
                    }
                }
            }
            Column {
                id: storage
                x: pending.width + 32 * dash.u
                width: parent.width - x
                Head { label: "Storage" }
                Caps {
                    Cap { text: "VOLUME" }
                    Cap { at: 0.22; text: "USED" }
                    Cap { edge: 0.80; text: "FREE" }
                    Cap { edge: 1; text: "TOTAL" }
                }
                Repeater {
                    model: [["Data", dash.d.info ? dash.d.info.data_usage : null, ""],
                            ["Movies", dash.d.info ? dash.d.info.library_usage : null, ""],
                            ["Series", dash.d.info ? dash.d.info.series_usage : null, ""],
                            ["Database", null, dash.d.info ? dash.d.info.db_size || "" : ""]]
                    Line {
                        readonly property var use: modelData[1]
                        Lab { to: 0.22; text: modelData[0] }
                        Bar {
                            unit: dash.u
                            visible: !!use
                            x: parent.width * 0.22
                            width: parent.width * 0.27
                            anchors.verticalCenter: parent.verticalCenter
                            value: use ? use.pct / 100 : 0
                        }
                        Fig { edge: 0.61; text: use ? use.pct + " %" : "" }
                        Fig { edge: 0.80; text: use ? use.free : "" }
                        Fig { edge: 1; text: use ? use.total : modelData[2] }
                    }
                }
            }
            MouseArea { anchors.fill: storage; onClicked: dash.go("system", "status") }
        }

        // ---- the week's pipeline
        Column {
            width: parent.width
            Head { label: "Pipeline, 7 days" }
            Item {
                id: week
                width: parent.width
                height: dash.capH + dash.rowH
                Repeater {
                    model: [["SEARCHED", dash.funnel.searched], ["GRABBED", dash.funnel.grabbed], ["DOWNLOADED", dash.funnel.downloaded],
                            ["IMPORTED", dash.funnel.imported], ["FAILED", dash.d.stats ? dash.failed7 : undefined],
                            ["HELD", dash.d.stats ? dash.pipeline.held || 0 : undefined]]
                    Item {
                        x: index * week.width / 6
                        width: week.width / 6
                        height: week.height
                        Rectangle { visible: index > 0; x: -14 * dash.u; y: 10 * dash.u; width: 1; height: parent.height - 20 * dash.u; color: "#999" }
                        Text {
                            y: 12 * dash.u
                            text: modelData[0]
                            color: "#333"
                            font.family: "Noto Sans"
                            font.pixelSize: 14 * dash.u
                            font.bold: true
                            font.letterSpacing: 1 * dash.u
                        }
                        Text {
                            anchors.bottom: parent.bottom
                            anchors.bottomMargin: 12 * dash.u
                            text: dash.shown(modelData[1])
                            color: "black"
                            font.family: "Noto Mono"
                            font.pixelSize: 30 * dash.u
                        }
                    }
                }
                Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: "#999" }
                MouseArea { anchors.fill: parent; onClicked: dash.go("system", "stats") }
            }
        }

        // ---- upcoming and recent
        Item {
            width: parent.width
            height: coming.height
            Column {
                id: coming
                width: parent.width / 2 - 16 * dash.u
                Head { label: "Upcoming, 14 days" }
                Caps {
                    Cap { text: "DAY" }
                    Cap { at: 0.21; text: "TITLE" }
                    Cap { edge: 1; text: "WHAT" }
                }
                Repeater {
                    model: 6
                    Line {
                        readonly property var e: index < dash.upcoming.length ? dash.upcoming[index] : null
                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            text: e ? S.day(e.at) : ""
                            color: "black"
                            font.family: "Noto Mono"
                            font.pixelSize: 18 * dash.u
                        }
                        Lab {
                            at: e ? 0.21 : 0
                            to: e ? 0.85 : 1
                            text: e ? e.title : index === 0 && dash.d.upcoming ? "Nothing in the next two weeks." : ""
                            color: e ? "black" : "#555"
                        }
                        Text {
                            x: parent.width * 0.84
                            width: parent.width * 0.16
                            anchors.verticalCenter: parent.verticalCenter
                            horizontalAlignment: Text.AlignRight
                            elide: Text.ElideRight
                            text: e && e.sub ? e.sub : ""
                            color: "#333"
                            font.family: "Noto Mono"
                            font.pixelSize: 17 * dash.u
                        }
                    }
                }
            }
            Column {
                id: landed
                x: parent.width / 2 + 16 * dash.u
                width: parent.width / 2 - 16 * dash.u
                Head { label: "Recently added" }
                Caps {
                    Cap { text: "TITLE" }
                    Cap { edge: 1; text: "WHEN" }
                }
                Repeater {
                    model: 6
                    Line {
                        readonly property var r: index < dash.recent.length ? dash.recent[index] : null
                        Lab {
                            to: r ? 0.70 : 1
                            text: r ? S.recentLine(r) : index === 0 && dash.d.recent ? "Nothing yet." : ""
                            color: r ? "black" : "#555"
                        }
                        Fig { edge: 1; text: r ? S.ago(r.at) : ""; font.pixelSize: 17 * dash.u }
                    }
                }
            }
            MouseArea { anchors.fill: landed; onClicked: dash.go("library", "recent") }
        }
    }

    Text {
        x: dash.pad
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 8 * u
        width: parent.width - 2 * dash.pad
        visible: (dash.d.errors || []).length > 0
        text: (dash.d.errors || []).slice(0, 2).join("   ")
        elide: Text.ElideRight
        color: "black"
        font.family: "Noto Sans"
        font.pixelSize: 17 * u
    }
}
