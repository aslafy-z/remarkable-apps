import QtQuick 2.15
import "Screens.js" as S

// Dashboard: library totals, what is downloading, what waits for a
// decision, what comes next and where the disks stand.
Item {
    id: home
    property var d: ({})
    property real u: 1
    signal go(string section, string tab)

    readonly property var media: d.stats && d.stats.library ? d.stats.library.media || [] : []
    readonly property var queue: d.queue || []
    readonly property var upcoming: d.upcoming || []
    readonly property var recent: d.recent || []
    readonly property var funnel: d.stats && d.stats.pipeline ? d.stats.pipeline.funnel || {} : ({})
    readonly property real pad: 36 * u

    function kind(k) {
        for (var i = 0; i < media.length; i++) if (media[i].kind === k) return media[i];
        return null;
    }

    component Heading: Text {
        color: "black"
        font.family: "Noto Sans"
        font.pixelSize: 22 * home.u
        font.bold: true
        font.letterSpacing: 2.4 * home.u
    }

    component Line: Item {
        id: line
        property string title: ""
        property string note: ""
        property real value: -1
        width: parent ? parent.width : 0
        height: 74 * home.u
        Text {
            id: lineNote
            anchors.right: parent.right
            y: 4 * home.u
            text: line.note
            color: "#444"
            font.family: "Noto Sans"
            font.pixelSize: 24 * home.u
        }
        Text {
            anchors.left: parent.left
            anchors.right: lineNote.left
            anchors.rightMargin: 16 * home.u
            y: 0
            text: line.title
            elide: Text.ElideRight
            color: "black"
            font.family: "Noto Sans"
            font.pixelSize: 29 * home.u
        }
        Meter {
            visible: line.value >= 0
            unit: home.u
            value: line.value
            width: parent.width
            y: 48 * home.u
        }
        Rectangle {
            visible: line.value < 0
            width: parent.width
            height: 1
            y: 58 * home.u
            color: "#bbb"
        }
    }

    // ---- library totals
    Row {
        id: tiles
        x: home.pad
        y: 28 * u
        width: parent.width - 2 * home.pad
        height: 236 * u
        spacing: 20 * u
        Repeater {
            model: [["movie", "Movies", "movies"], ["series", "Series", "series"], ["music", "Artists", "music"], ["books", "Books", "books"]]
            Rectangle {
                width: (tiles.width - 3 * tiles.spacing) / 4
                height: tiles.height
                border.width: 3 * home.u
                border.color: "black"
                radius: 10 * home.u
                readonly property var m: home.kind(modelData[0])
                Heading { x: 24 * home.u; y: 22 * home.u; text: modelData[1].toUpperCase() }
                Text {
                    x: 22 * home.u
                    y: 54 * home.u
                    text: parent.m ? parent.m.titles : "–"
                    color: "black"
                    font.family: "EB Garamond"
                    font.pixelSize: 118 * home.u
                }
                Text {
                    x: 24 * home.u
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: 18 * home.u
                    text: parent.m ? S.join([parent.m.wanted ? parent.m.wanted + " wanted" : "all here", S.bytes(parent.m.bytes)]) : ""
                    color: "#333"
                    font.family: "Noto Sans"
                    font.pixelSize: 22 * home.u
                }
                MouseArea { anchors.fill: parent; onClicked: home.go("library", modelData[2]) }
            }
        }
    }

    // ---- downloading / needs you
    Item {
        id: mid
        x: home.pad
        y: tiles.y + tiles.height + 44 * u
        width: parent.width - 2 * home.pad
        height: 392 * u

        Column {
            id: downloading
            width: mid.width * 0.6 - 24 * home.u
            spacing: 14 * home.u
            Heading { text: "DOWNLOADING NOW" + (home.queue.length ? "  ·  " + home.queue.length : "") }
            Repeater {
                model: Math.min(4, home.queue.length)
                Line {
                    readonly property var q: home.queue[index]
                    title: q ? (S.subject(q) || q.title) : ""
                    note: q ? (q.status === "downloading" ? Math.round(q.progress || 0) + " %" : q.status) : ""
                    value: q ? (q.progress || 0) / 100 : 0
                }
            }
            Text {
                visible: home.queue.length === 0
                text: home.d.queue ? "Nothing in the queue." : "…"
                color: "#444"
                font.family: "EB Garamond"
                font.italic: true
                font.pixelSize: 36 * home.u
            }
            Text {
                visible: home.queue.length > 4
                text: "and " + (home.queue.length - 4) + " more"
                color: "#444"
                font.family: "Noto Sans"
                font.pixelSize: 24 * home.u
            }
        }
        MouseArea { anchors.fill: downloading; onClicked: home.go("activity", "queue") }

        Column {
            id: needs
            x: mid.width * 0.6 + 24 * home.u
            width: mid.width * 0.4 - 24 * home.u
            spacing: 14 * home.u
            Heading { text: "NEEDS YOU" }
            Repeater {
                model: [
                    { n: home.d.counts ? home.d.counts.pending : -1, label: "pending requests", s: "requests", t: "pending" },
                    { n: home.d.stats && home.d.stats.pipeline ? home.d.stats.pipeline.held : -1, label: "held imports", s: "activity", t: "queue" },
                    { n: home.d.info ? (home.d.info.library_offline || []).length : -1, label: "library roots offline", s: "system", t: "status" },
                    { n: home.d.stats ? home.failed7 : -1, label: "failed this week", s: "activity", t: "history" }
                ]
                Item {
                    width: needs.width
                    height: 74 * home.u
                    Text {
                        id: num
                        width: 92 * home.u
                        text: modelData.n < 0 ? "–" : modelData.n
                        color: "black"
                        font.family: "EB Garamond"
                        font.pixelSize: 58 * home.u
                        y: -10 * home.u
                    }
                    Text {
                        x: 100 * home.u
                        y: 14 * home.u
                        text: modelData.label
                        color: modelData.n > 0 ? "black" : "#555"
                        font.family: "Noto Sans"
                        font.bold: modelData.n > 0
                        font.pixelSize: 28 * home.u
                    }
                    Rectangle { width: parent.width; height: 1; y: 66 * home.u; color: "#bbb" }
                    MouseArea { anchors.fill: parent; onClicked: home.go(modelData.s, modelData.t) }
                }
            }
        }
    }

    readonly property int failed7: {
        var n = 0, daily = d.stats && d.stats.pipeline ? d.stats.pipeline.daily || [] : [];
        for (var i = 0; i < daily.length; i++) n += daily[i].failed || 0;
        return n;
    }

    // ---- coming up / just landed
    Item {
        id: low
        x: home.pad
        y: mid.y + mid.height + 30 * u
        width: parent.width - 2 * home.pad
        height: 440 * u

        Column {
            width: low.width / 2 - 24 * home.u
            spacing: 14 * home.u
            Heading { text: "COMING UP" }
            Repeater {
                model: Math.min(5, home.upcoming.length)
                Line {
                    readonly property var e: home.upcoming[index]
                    title: e ? e.title : ""
                    note: e ? S.join([e.sub, S.day(e.at)]) : ""
                }
            }
            Text {
                visible: home.upcoming.length === 0
                text: home.d.upcoming ? "Nothing in the next two weeks." : "…"
                color: "#444"
                font.family: "EB Garamond"
                font.italic: true
                font.pixelSize: 36 * home.u
            }
        }
        Column {
            id: landed
            x: low.width / 2 + 24 * home.u
            width: low.width / 2 - 24 * home.u
            spacing: 14 * home.u
            Heading { text: "JUST LANDED" }
            Repeater {
                model: Math.min(5, home.recent.length)
                Line {
                    readonly property var r: home.recent[index]
                    title: r ? S.recentLine(r) : ""
                    note: r ? S.ago(r.at) : ""
                }
            }
            Text {
                visible: home.recent.length === 0
                text: home.d.recent ? "Nothing yet." : "…"
                color: "#444"
                font.family: "EB Garamond"
                font.italic: true
                font.pixelSize: 36 * home.u
            }
        }
        MouseArea { anchors.fill: landed; onClicked: home.go("library", "recent") }
    }

    // ---- storage and the week
    Item {
        id: foot
        x: home.pad
        y: low.y + low.height + 30 * u
        width: parent.width - 2 * home.pad
        height: 260 * u

        Column {
            id: storage
            width: foot.width / 2 - 24 * home.u
            spacing: 14 * home.u
            Heading { text: "STORAGE" }
            Repeater {
                model: home.d.info ? [["Data", home.d.info.data_usage], ["Movies", home.d.info.library_usage], ["Series", home.d.info.series_usage]] : []
                Line {
                    visible: !!modelData[1]
                    title: modelData[0]
                    note: modelData[1] ? modelData[1].free + " free of " + modelData[1].total : ""
                    value: modelData[1] ? modelData[1].pct / 100 : 0
                }
            }
        }
        MouseArea { anchors.fill: storage; onClicked: home.go("system", "status") }

        Column {
            id: week
            x: foot.width / 2 + 24 * home.u
            width: foot.width / 2 - 24 * home.u
            spacing: 14 * home.u
            Heading { text: "THIS WEEK" }
            Row {
                spacing: 36 * home.u
                Repeater {
                    model: [["grabbed", home.funnel.grabbed], ["imported", home.funnel.imported], ["failed", home.d.stats ? home.failed7 : undefined]]
                    Column {
                        Text {
                            text: modelData[1] === undefined ? "–" : modelData[1]
                            color: "black"
                            font.family: "EB Garamond"
                            font.pixelSize: 84 * home.u
                        }
                        Text {
                            text: modelData[0]
                            color: "#333"
                            font.family: "Noto Sans"
                            font.pixelSize: 24 * home.u
                        }
                    }
                }
            }
        }
        MouseArea { anchors.fill: week; onClicked: home.go("system", "stats") }
    }

}
