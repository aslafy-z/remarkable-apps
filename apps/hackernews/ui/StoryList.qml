pragma ComponentBehavior: Bound
import QtQuick 2.15

// One page of a Hacker News feed. Tapping a story opens the linked page as
// text, tapping its comment count opens the discussion. Swiping anywhere on
// the stories turns the page of the feed. Every control is in the rail on
// the right edge.
Item {
    id: list

    // Layout scale, see main.qml.
    property real s: 1
    // Label of the current feed.
    property string feedLabel: ""
    // Stories of the current page, as sent by the backend.
    property var stories: []
    property bool busy: false
    property string error: ""
    // Rank of the first story of the page, zero-based, and size of the feed.
    property int offset: 0
    property int total: 0
    // Freshness of the stories, see main.qml.
    property real syncedAt: 0
    property bool offline: false
    // Offline pack, see main.qml: state, progress and summary of the last
    // complete pack.
    property string packState: "idle"
    property int packDone: 0
    property int packTotal: 0
    property real packFinishedAt: 0
    property int packNoArticle: 0
    property real packBytes: 0
    property string packError: ""

    readonly property int margin: Math.round(40 * s)
    readonly property int rowHeight: Math.round(172 * s)
    // Stories that fit on one page.
    readonly property int perPage: rows.height > 0 ? Math.max(3, Math.floor(rows.height / rowHeight)) : 10

    readonly property bool canGoBack: !busy && offset > 0
    readonly property bool canGoForward: !busy && offset + perPage < total

    signal closeRequested
    signal feedPickerRequested
    signal refreshRequested
    signal previousRequested
    signal nextRequested
    signal packRequested
    signal packCancelRequested
    signal articleRequested(var story)
    signal commentsRequested(var story)

    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Item {
            id: header
            width: parent.width
            height: Math.round(120 * list.s)

            Text {
                id: feedTitle
                objectName: "feedTitle"
                x: list.margin
                y: Math.round(14 * list.s)
                text: list.feedLabel
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(40 * list.s)
            }

            Text {
                objectName: "listPage"
                anchors.right: parent.right
                anchors.rightMargin: list.margin
                anchors.baseline: feedTitle.baseline
                text: "Page " + (Math.floor(list.offset / list.perPage) + 1) + " / " + Math.max(1, Math.ceil(list.total / list.perPage))
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * list.s)
            }

            Text {
                objectName: "syncStatus"
                x: list.margin
                anchors.bottom: parent.bottom
                anchors.bottomMargin: Math.round(14 * list.s)
                width: parent.width - 2 * list.margin
                elide: Text.ElideRight
                text: list.statusLine()
                font.family: "Noto Sans"
                font.bold: list.offline
                font.pixelSize: Math.round(24 * list.s)
            }

            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.max(1, Math.round(2 * list.s))
                color: "black"
            }
        }

        Item {
            id: rows
            anchors.top: header.bottom
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(20 * list.s)
            width: parent.width
            clip: true

            // Catches swipes that start outside a story, or on one that
            // cannot be opened.
            TapArea {
                objectName: "listSwipeArea"
                anchors.fill: parent
                s: list.s
                onSwiped: direction => list.swipe(direction)
            }

            Column {
                width: parent.width

                Repeater {
                    model: list.stories

                    Item {
                        id: row

                        required property var modelData

                        readonly property string off: modelData.off || ""
                        // Offline, a story that is not stored cannot be
                        // opened: it is drawn grey and takes no tap.
                        readonly property bool unavailable: list.offline && off === ""
                        readonly property color ink: unavailable ? "#666666" : "black"

                        objectName: "story-" + modelData.id
                        width: rows.width
                        height: list.rowHeight

                        // Stored for offline reading.
                        Rectangle {
                            objectName: "offlineBar"
                            visible: row.off !== ""
                            x: Math.round(10 * list.s)
                            y: Math.round(20 * list.s)
                            width: Math.round((row.off === "full" ? 10 : 4) * list.s)
                            height: parent.height - Math.round(40 * list.s)
                            color: "black"
                        }

                        Text {
                            id: rank
                            x: Math.round(20 * list.s)
                            y: summary.y
                            width: Math.round(70 * list.s)
                            horizontalAlignment: Text.AlignRight
                            text: row.modelData.rank + "."
                            color: row.ink
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(30 * list.s)
                            lineHeight: Math.round(44 * list.s)
                            lineHeightMode: Text.FixedHeight
                        }

                        Column {
                            id: summary
                            anchors.left: rank.right
                            anchors.leftMargin: Math.round(18 * list.s)
                            anchors.right: commentsBox.left
                            anchors.rightMargin: Math.round(20 * list.s)
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: Math.round(4 * list.s)

                            Text {
                                width: parent.width
                                text: row.modelData.title
                                textFormat: Text.PlainText
                                wrapMode: Text.Wrap
                                maximumLineCount: 2
                                elide: Text.ElideRight
                                color: row.ink
                                font.family: "Noto Sans"
                                font.pixelSize: Math.round(32 * list.s)
                                lineHeight: Math.round(44 * list.s)
                                lineHeightMode: Text.FixedHeight
                            }

                            // What the link is, when known: one small line.
                            Text {
                                objectName: "cardLine"
                                width: parent.width
                                visible: text !== ""
                                text: row.modelData.card ? row.modelData.card.line : ""
                                textFormat: Text.PlainText
                                elide: Text.ElideRight
                                color: row.ink
                                font.family: "Noto Sans"
                                font.italic: true
                                font.pixelSize: Math.round(22 * list.s)
                            }

                            Text {
                                objectName: "storyMeta"
                                width: parent.width
                                text: list.describe(row.modelData, row.unavailable)
                                textFormat: Text.PlainText
                                elide: Text.ElideRight
                                color: row.ink
                                font.family: "Noto Sans"
                                font.pixelSize: Math.round(24 * list.s)
                            }
                        }

                        TapArea {
                            objectName: "openArticle"
                            anchors.left: parent.left
                            anchors.right: commentsBox.left
                            height: parent.height
                            enabled: !row.unavailable
                            s: list.s
                            // Without a readable article, the comments.
                            onTapped: row.off === "comments" ? list.commentsRequested(row.modelData) : list.articleRequested(row.modelData)
                            onSwiped: direction => list.swipe(direction)
                        }

                        Rectangle {
                            id: commentsBox
                            anchors.right: parent.right
                            anchors.rightMargin: Math.round(24 * list.s)
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.round(150 * list.s)
                            height: list.rowHeight - Math.round(36 * list.s)
                            radius: Math.round(10 * list.s)
                            color: commentsArea.pressed ? "black" : "white"
                            border.color: row.ink
                            border.width: Math.max(1, Math.round(2 * list.s))

                            Column {
                                anchors.centerIn: parent

                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: row.modelData.comments
                                    color: commentsArea.pressed ? "white" : row.ink
                                    font.family: "Noto Sans"
                                    font.bold: true
                                    font.pixelSize: Math.round(32 * list.s)
                                }

                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: "comm."
                                    color: commentsArea.pressed ? "white" : row.ink
                                    font.family: "Noto Sans"
                                    font.pixelSize: Math.round(22 * list.s)
                                }
                            }

                            TapArea {
                                id: commentsArea
                                objectName: "openComments"
                                anchors.fill: parent
                                enabled: !row.unavailable
                                s: list.s
                                onTapped: list.commentsRequested(row.modelData)
                                onSwiped: direction => list.swipe(direction)
                            }
                        }

                        Rectangle {
                            anchors.bottom: parent.bottom
                            x: list.margin
                            width: parent.width - 2 * list.margin
                            height: 1
                            color: "black"
                        }
                    }
                }
            }

            Text {
                id: status
                objectName: "listStatus"
                anchors.centerIn: parent
                width: parent.width - 4 * list.margin
                visible: text !== ""
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: {
                    if (list.error !== "")
                        return list.error;
                    if (list.busy)
                        return "Chargement…";
                    return list.stories.length === 0 ? "Aucune histoire." : "";
                }
                font.family: "Noto Sans"
                font.pixelSize: Math.round(36 * list.s)
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: list.s

        RailButton {
            objectName: "feedButton"
            s: list.s
            caption: "Fil"
            text: list.feedLabel
            onClicked: list.feedPickerRequested()
        }

        RailButton {
            id: packButton
            objectName: "packButton"
            s: list.s
            caption: list.packState === "running" ? "Arrêter" : (list.packState === "paused" ? "Reprendre" : "Hors ligne")
            text: list.packButtonValue()
            // A second tap on a slow screen must not undo the first.
            property real lastTap: 0
            onClicked: {
                const now = Date.now();
                if (now - lastTap < 1500)
                    return;
                lastTap = now;
                if (list.packState === "running")
                    list.packCancelRequested();
                else
                    list.packRequested();
            }
        }

        RailButton {
            objectName: "refreshButton"
            s: list.s
            text: "Actualiser"
            enabled: !list.busy
            onClicked: list.refreshRequested()
        }

        RailButton {
            objectName: "previousPage"
            s: list.s
            text: "Précédent"
            enabled: list.canGoBack
            onClicked: list.previousRequested()
        }

        RailButton {
            objectName: "nextPage"
            s: list.s
            text: "Suivant"
            enabled: list.canGoForward
            onClicked: list.nextRequested()
        }

        // Kept, disabled, so that Suivant and Précédent sit at the same
        // height as in the reader.
        RailButton {
            objectName: "backButton"
            s: list.s
            text: "Retour"
            enabled: false
        }

        RailButton {
            objectName: "closeButton"
            s: list.s
            text: "Fermer"
            onClicked: list.closeRequested()
        }
    }

    // A swipe to the left or upwards pulls the next page in, like turning
    // the page of a book or scrolling a list.
    function swipe(direction) {
        if (direction === "left" || direction === "up") {
            if (canGoForward)
                nextRequested();
        } else if (canGoBack) {
            previousRequested();
        }
    }

    function clock(unix) {
        return Qt.formatTime(new Date(unix * 1000), "hh:mm");
    }

    // Second value of the offline button.
    function packButtonValue() {
        switch (packState) {
        case "running":
        case "paused":
            return packTotal > 0 ? packDone + "/" + packTotal : "…";
        case "done":
            return clock(packFinishedAt);
        }
        return "Télécharger";
    }

    // "synchro HH:MM" for a fresh list, "hors ligne · HH:MM" for one served
    // from the cache, HH:MM being when it was fetched; then the state of
    // the offline pack.
    function statusLine() {
        const parts = [];
        if (syncedAt > 0)
            parts.push((offline ? "hors ligne · " : "synchro ") + clock(syncedAt));
        switch (packState) {
        case "running":
            parts.push("téléchargement " + (packTotal > 0 ? packDone + "/" + packTotal : "…"));
            break;
        case "paused":
            parts.push("téléchargement interrompu" + (packError !== "" ? " : " + packError : ""));
            break;
        case "cancelled":
            parts.push("téléchargement arrêté");
            break;
        }
        if (packFinishedAt > 0 && packState !== "running") {
            let pack = "pack " + clock(packFinishedAt) + " · " + Math.round(packBytes / 1048576) + " Mo";
            if (packNoArticle > 0)
                pack += " · " + packNoArticle + " sans article";
            parts.push(pack);
        }
        return parts.join(" · ");
    }

    // Second line of a story row.
    function describe(story, unavailable) {
        const parts = [];
        if (unavailable)
            parts.push("pas en cache");
        else if (story.off === "comments")
            parts.push("commentaires seuls");
        if (story.pinned)
            parts.push("gardé");
        parts.push(story.points + " points");
        if (story.host)
            parts.push(story.host);
        parts.push(story.age);
        parts.push(story.by);
        return parts.join(" · ");
    }
}
