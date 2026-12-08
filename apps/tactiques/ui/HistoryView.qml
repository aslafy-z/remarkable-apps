pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Logic.js" as Logic

// Played puzzles, newest first, one dense row each, in pages. A tap on a
// row replays that puzzle (never rated). Swipe left or up: next page;
// right or down: previous page; right on the first page: back.
Item {
    id: view

    property var app
    property real s: 1
    property bool onlyFailed: false
    property int page: 0

    readonly property real pad: Math.round(24 * s)
    readonly property real rowH: Math.round(76 * s)
    readonly property real headH: Math.round(120 * s)
    readonly property int perPage: Math.max(1, Math.floor((height - headH - pad) / rowH))
    readonly property var entries: onlyFailed ? Logic.failedQueue(app.history) : app.history
    readonly property int pages: Math.max(1, Math.ceil(entries.length / perPage))
    readonly property int failedCount: Logic.failedQueue(app.history).length
    readonly property var shown: entries.slice(page * perPage, (page + 1) * perPage)

    onOnlyFailedChanged: page = 0
    onPagesChanged: if (page >= pages) page = pages - 1

    function modeName(m) {
        return { e: "entr.", t: "thème", s: "série", r: "rejoué" }[m] || "";
    }

    // Queues every failed puzzle not solved since, and opens the first.
    function replayFailed() {
        var q = Logic.failedQueue(app.history).map(function (h) { return { id: h.id, b: h.b }; });
        if (!q.length) return;
        app.stopStreak();
        if (app.modeKey === "streak") app.setModeQuiet("train");
        app.queue = q.slice(1);
        app.view = "board";
        app.openById(q[0].id, q[0].b);
    }

    Column {
        x: view.pad
        y: Math.round(16 * view.s)
        width: view.width - 2 * view.pad
        Text {
            text: "Historique · " + view.app.history.length + " problème" + (view.app.history.length > 1 ? "s" : "")
                  + " · " + view.failedCount + " à rejouer"
                  + (view.pages > 1 ? " · page " + (view.page + 1) + "/" + view.pages : "")
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(32 * view.s)
        }
        Text {
            text: "Touchez une ligne pour rejouer le problème. Les problèmes rejoués ne changent pas le classement."
            width: parent.width
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * view.s)
            color: "#444444"
        }
    }

    Text {
        visible: view.entries.length === 0
        x: view.pad
        y: view.headH + view.pad
        text: view.onlyFailed ? "Aucun problème raté à rejouer." : "Aucun problème joué pour l'instant."
        font.family: "Noto Sans"
        font.pixelSize: Math.round(30 * view.s)
    }

    Column {
        objectName: "historyRows"
        x: view.pad
        y: view.headH
        width: view.width - 2 * view.pad
        Repeater {
            model: view.shown
            Rectangle {
                id: row
                required property var modelData
                required property int index
                objectName: "historyRow" + index
                width: parent.width
                height: view.rowH
                color: area.armed ? "black" : "white"
                readonly property color ink: area.armed ? "white" : "black"

                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: 1
                    color: "#888888"
                }
                // Failed: a bar on the left edge.
                Rectangle {
                    visible: !row.modelData.ok
                    width: Math.round(8 * view.s)
                    height: parent.height - Math.round(16 * view.s)
                    anchors.verticalCenter: parent.verticalCenter
                    color: row.ink
                }
                Row {
                    x: Math.round(20 * view.s)
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(18 * view.s)
                    Text {
                        width: Math.round(170 * view.s)
                        text: Logic.dateText(row.modelData.t)
                        color: row.ink
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * view.s)
                    }
                    Text {
                        width: Math.round(110 * view.s)
                        text: row.modelData.ok ? "Résolu" : "Raté"
                        color: row.ink
                        font.family: "Noto Sans"
                        font.bold: !row.modelData.ok
                        font.pixelSize: Math.round(26 * view.s)
                    }
                    Text {
                        width: Math.round(80 * view.s)
                        text: String(row.modelData.r)
                        color: row.ink
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(26 * view.s)
                    }
                    Text {
                        width: Math.round(70 * view.s)
                        text: row.modelData.d ? (row.modelData.d > 0 ? "+" : "") + row.modelData.d : ""
                        color: row.ink
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(24 * view.s)
                    }
                    Text {
                        width: Math.round(100 * view.s)
                        text: view.modeName(row.modelData.m)
                        color: row.ink
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * view.s)
                    }
                    Text {
                        width: view.width - 2 * view.pad - Math.round(660 * view.s)
                        text: Logic.themeLabels(row.modelData.c).join(", ")
                        elide: Text.ElideRight
                        color: row.ink
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(22 * view.s)
                    }
                }
                TapArea {
                    id: area
                    anchors.fill: parent
                    slop: Math.round(40 * view.s)
                    onTapped: {
                        view.app.stopStreak();
                        if (view.app.modeKey === "streak") view.app.setModeQuiet("train");
                        view.app.queue = [];
                        view.app.view = "board";
                        view.app.openById(row.modelData.id, row.modelData.b);
                    }
                }
            }
        }
    }

    SwipeArea {
        anchors.fill: parent
        unit: view.s
        onSwipedLeft: if (view.page < view.pages - 1) view.page++
        onSwipedUp: if (view.page < view.pages - 1) view.page++
        onSwipedDown: if (view.page > 0) view.page--
        onSwipedRight: {
            if (view.page > 0) view.page--;
            else view.app.view = "board";
        }
    }
}
