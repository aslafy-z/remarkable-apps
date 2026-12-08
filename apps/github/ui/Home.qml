pragma ComponentBehavior: Bound
import QtQuick 2.15

// Home page, after GitHub Mobile's: "My work" tiles with what waits in
// each, Explorer, Pour toi, bookmarks and history, then the latest unread
// notifications and the recently opened items. Every element opens what
// it counts.
Item {
    id: home

    // Layout scale, see main.qml.
    property real s: 1
    property string login: ""
    property var tiles: []
    property var latest: []
    // The newest history entries, as the backend sends them.
    property var recent: []
    // Bookmarked rows, by row key, and how many bookmarks there are.
    property var kept: ({})
    property int bookmarks: 0
    // See TitleBar.sync.
    property string sync: ""
    property bool busy: false
    property string error: ""
    // Offline: which rows open a stored document, by row key.
    property bool offline: false
    property var avail: ({})
    // State of the offline pack, one line.
    property string pack: ""

    readonly property int gap: Math.round(20 * s)

    signal tileOpened(var tile)
    signal opened(var item)
    signal held(var item)

    TitleBar {
        id: bar
        objectName: "homeBar"
        width: parent.width
        s: home.s
        title: "GitHub"
        subtitle: home.login !== "" ? "Signed in as " + home.login : ""
        aside: home.busy ? "Loading…" : ""
        sync: home.busy ? "" : home.sync
    }

    Grid {
        id: grid
        anchors.top: bar.bottom
        anchors.topMargin: home.gap * 2
        x: Math.round(32 * home.s)
        width: parent.width - 2 * x
        columns: 2
        spacing: home.gap

        Repeater {
            model: home.tiles.concat([
                { key: "repos", label: "Repositories", word: "Yours", list: "repos", filter: "", count: -1 },
                { key: "starred", label: "Starred", word: "Stars", list: "repos", filter: "starred", count: -1 },
                { key: "hub", label: "Explorer", word: "Découvrir", list: "explore", filter: "hub", count: -1 },
                { key: "foryou", label: "Pour toi", word: "Suivis", list: "explore", filter: "foryou", count: -1 },
                { key: "saved", label: "Signets", list: "explore", filter: "saved", count: home.bookmarks },
                { key: "history", label: "Historique", word: "Vus", list: "explore", filter: "history", count: -1 }
            ])

            Rectangle {
                id: tileBox
                required property var modelData
                readonly property bool wanted: modelData.count > 0 && (modelData.key === "inbox" || modelData.key === "review")

                objectName: "tile-" + modelData.key
                width: (grid.width - home.gap) / 2
                height: Math.round(124 * home.s)
                radius: Math.round(24 * home.s)
                color: tileArea.armed ? "black" : "white"
                border.color: "black"
                border.width: wanted ? Math.round(6 * home.s) : Math.max(2, Math.round(2 * home.s))

                Column {
                    x: Math.round(28 * home.s)
                    width: parent.width - 2 * x
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Math.round(4 * home.s)

                    Text {
                        text: {
                            if (tileBox.modelData.count < 0)
                                return tileBox.modelData.word;
                            if (tileBox.modelData.error)
                                return "–";
                            return tileBox.modelData.count + (tileBox.modelData.more ? "+" : "");
                        }
                        color: tileArea.armed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round((tileBox.modelData.count < 0 ? 34 : 48) * home.s)
                    }

                    Text {
                        width: parent.width
                        text: tileBox.modelData.error ? tileBox.modelData.label + ": " + tileBox.modelData.error : tileBox.modelData.label
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: tileArea.armed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(26 * home.s)
                    }
                }

                TapArea {
                    id: tileArea
                    anchors.fill: parent
                    slop: Math.round(40 * home.s)
                    onTapped: home.tileOpened(tileBox.modelData)
                }
            }
        }
    }

    Text {
        id: packLine
        objectName: "packLine"
        anchors.top: grid.bottom
        anchors.topMargin: home.gap
        x: Math.round(32 * home.s)
        width: parent.width - 2 * x
        height: text !== "" ? Math.round(36 * home.s) : 0
        text: home.pack
        textFormat: Text.PlainText
        elide: Text.ElideRight
        font.family: "Noto Sans"
        font.pixelSize: Math.round(26 * home.s)
    }

    Text {
        id: latestTitle
        anchors.top: packLine.bottom
        anchors.topMargin: home.gap * 2
        x: Math.round(32 * home.s)
        text: home.latest.length > 0 ? "Latest unread" : (home.busy || home.error !== "" ? "" : "Inbox zero.")
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(30 * home.s)
    }

    Column {
        id: latestRows
        anchors.top: latestTitle.bottom
        anchors.topMargin: Math.round(8 * home.s)
        width: parent.width

        Repeater {
            model: home.latest.slice(0, 3)

            EntryRow {
                required property var modelData
                required property int index
                objectName: "latest-" + index
                width: latestRows.width
                s: home.s
                item: modelData
                missing: home.offline && home.avail !== undefined && home.avail[modelData.key] === false
                kept: home.kept !== undefined && home.kept[modelData.key] === true
                onTapped: home.opened(modelData)
                onHeld: home.held(modelData)
            }
        }
    }

    Text {
        id: recentTitle
        anchors.top: latestRows.bottom
        anchors.topMargin: home.gap * 2
        x: Math.round(32 * home.s)
        visible: home.recent.length > 0
        text: "Recent"
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(30 * home.s)
    }

    Column {
        id: recentRows
        anchors.top: recentTitle.bottom
        anchors.topMargin: Math.round(8 * home.s)
        width: parent.width
        visible: home.recent.length > 0

        Repeater {
            // As many as fit above the bottom edge.
            model: home.recent.slice(0, Math.max(0, Math.floor((home.height - recentRows.y - Math.round(40 * home.s)) / Math.round(112 * home.s))))

            EntryRow {
                required property var modelData
                required property int index
                objectName: "recent-" + index
                width: recentRows.width
                s: home.s
                item: modelData
                missing: home.offline && home.avail !== undefined && home.avail[modelData.key] === false
                kept: home.kept !== undefined && home.kept[modelData.key] === true
                onTapped: home.opened(modelData)
                onHeld: home.held(modelData)
            }
        }
    }

    Text {
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(40 * home.s)
        x: Math.round(32 * home.s)
        width: parent.width - 2 * x
        wrapMode: Text.Wrap
        textFormat: Text.PlainText
        visible: home.error !== ""
        text: home.error
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(30 * home.s)
    }
}
