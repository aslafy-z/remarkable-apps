pragma ComponentBehavior: Bound
import QtQuick 2.15

// Paged reader for an article or its Hacker News and Lobsters threads,
// three modes of the same view.
//
// Every block sits on a grid of fixed-height lines and a page is a whole
// number of lines, so turning a page never cuts a line in half. Pages are
// shown by shifting the text column; nothing scrolls on the e-ink screen.
// Images keep the box the backend reserved for them and are pushed to the
// next page when they would straddle two.
//
// Swiping anywhere on the text turns the page. A tap turns the page of an
// article, and collapses or expands a comment in a discussion.
Item {
    id: reader

    // Layout scale, see main.qml.
    property real s: 1
    // ListModel of blocks. Roles: k (kind), d (indentation depth), t (text),
    // n (replies below a comment header), w and h (box of an image, in
    // pixels), src (path of an image once rendered, "-" if it failed),
    // hide (number of collapsed threads the block belongs to), shut
    // (comment header whose thread is collapsed) and own (the block is part
    // of a comment).
    property var model
    property string title: ""
    property string source: ""
    property bool busy: false
    property string error: ""
    // "article", "hn" or "lobsters".
    property string mode: "article"
    // Discussions of the story: points and comment counts, 0 when absent.
    property int hnPoints: 0
    property int hnComments: 0
    property bool hasHN: false
    property int lobPoints: 0
    property int lobComments: 0
    property bool hasLobsters: false
    // Saved in "À lire", and the feedback given: "", "more", "less", "hide".
    property bool saved: false
    property string mark: ""
    // A line that replaces the source line until the next page turn.
    property string notice: ""
    // The document came from the tablet's store; syncedAt is when it was
    // fetched, in Unix seconds.
    property bool offline: false
    property real syncedAt: 0
    // Current page, zero-based.
    property int page: 0

    readonly property int margin: Math.round(40 * s)
    readonly property int line: Math.max(1, Math.round(52 * s))
    readonly property int pageHeight: Math.max(line, Math.floor(viewport.height / line) * line)
    readonly property int pageCount: Math.max(1, Math.ceil(column.height / pageHeight))
    // Largest box an image may take: the text column by one page.
    readonly property int imageWidth: column.width
    readonly property int imageHeight: pageHeight

    signal backRequested
    signal closeRequested
    signal saveRequested(bool on)
    signal modeRequested(string mode)
    signal retryRequested
    signal feedbackRequested
    // A comment was tapped, on its header or its text; index is the
    // position of the tapped block in the model.
    signal threadToggled(int index)

    // Collapsing a thread can remove the page being shown.
    onPageCountChanged: {
        if (page >= pageCount)
            page = pageCount - 1;
    }

    function nextPage() {
        notice = "";
        if (page + 1 < pageCount)
            page += 1;
    }

    function previousPage() {
        notice = "";
        if (page > 0)
            page -= 1;
    }

    // A swipe to the left or upwards pulls the next page in. Swiping right
    // on the first page leaves the reader, as "previous" of the first page.
    function swipe(direction) {
        if (direction === "left" || direction === "up")
            nextPage();
        else if (direction === "right" && page === 0)
            backRequested();
        else
            previousPage();
    }

    // Turns to the page holding the block at index.
    function showBlock(index) {
        const item = repeater.itemAt(index);
        if (item)
            page = Math.floor(item.y / pageHeight);
    }

    Item {
        id: content
        anchors.left: parent.left
        anchors.right: rail.left
        height: parent.height

        Item {
            id: header
            width: parent.width
            height: Math.round(110 * reader.s)

            Text {
                id: pageLabel
                objectName: "pageLabel"
                anchors.right: parent.right
                anchors.rightMargin: reader.margin
                anchors.verticalCenter: parent.verticalCenter
                text: (reader.page + 1) + " / " + (reader.busy ? "…" : reader.pageCount)
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * reader.s)
            }

            Column {
                anchors.left: parent.left
                anchors.leftMargin: reader.margin
                anchors.right: pageLabel.left
                anchors.rightMargin: reader.margin
                anchors.verticalCenter: parent.verticalCenter

                Text {
                    objectName: "readerTitle"
                    width: parent.width
                    text: reader.title
                    textFormat: Text.PlainText
                    elide: Text.ElideRight
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(30 * reader.s)
                }

                Text {
                    objectName: "readerSource"
                    width: parent.width
                    text: reader.notice !== "" ? reader.notice : reader.source + (reader.offline && reader.syncedAt > 0 ? " · hors ligne · " + Qt.formatTime(new Date(reader.syncedAt * 1000), "hh:mm") : "")
                    font.bold: reader.offline || reader.notice !== ""
                    textFormat: Text.PlainText
                    elide: Text.ElideRight
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(22 * reader.s)
                }
            }

            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: Math.max(1, Math.round(2 * reader.s))
                color: "black"
            }
        }

        Item {
            id: viewport
            anchors.top: header.bottom
            anchors.topMargin: Math.round(30 * reader.s)
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(20 * reader.s)
            anchors.left: parent.left
            anchors.leftMargin: Math.round(70 * reader.s)
            anchors.right: parent.right
            anchors.rightMargin: Math.round(70 * reader.s)

            // Tap the left third to go back a page, the rest to go forward.
            // Comments, drawn above, take their own taps.
            TapArea {
                objectName: "pageTapArea"
                anchors.fill: parent
                s: reader.s
                onTapped: (x, y) => {
                    if (x < width / 3)
                        reader.previousPage();
                    else
                        reader.nextPage();
                }
                onSwiped: direction => reader.swipe(direction)
            }

            Item {
                width: parent.width
                height: reader.pageHeight
                clip: true

                Column {
                    id: column
                    objectName: "readerColumn"
                    width: parent.width
                    y: -reader.page * reader.pageHeight

                    Repeater {
                        id: repeater
                        model: reader.model

                        Item {
                            id: blockItem

                            required property int index
                            required property string k
                            required property int d
                            required property string t
                            required property int n
                            required property int w
                            required property int h
                            required property string src
                            required property int hide
                            required property bool shut
                            required property bool own

                            readonly property bool isImage: k === "img"
                            // The link card at the top of an article.
                            readonly property bool isCard: k === "card"
                            readonly property bool isHeader: k === "c"
                            readonly property int indent: isImage ? 0 : Math.min(d, 8) * Math.round(40 * reader.s)
                            readonly property string nextKind: index + 1 < reader.model.count ? reader.model.get(index + 1).k : ""
                            // Blank line after the block. Comment headers,
                            // headings and consecutive list items stay attached
                            // to what follows; a collapsed header stands alone.
                            readonly property int gap: ((isHeader && !shut) || k === "h" || (k === "li" && nextKind === "li") || (k === "tr" && nextKind === "tr")) ? 0 : reader.line
                            // Height of the content, rounded up to whole lines.
                            readonly property int contentHeight: Math.max(1, Math.ceil((isImage ? h : (isCard ? cardBox.height : body.implicitHeight)) / reader.line)) * reader.line
                            // Space left on the page above an image that does
                            // not fit in what remains of it.
                            readonly property int pagePad: {
                                if (!isImage)
                                    return 0;
                                const used = y % reader.pageHeight;
                                return used + contentHeight > reader.pageHeight ? reader.pageHeight - used : 0;
                            }
                            // Within a page of the one on screen. Images are
                            // only kept in memory there.
                            readonly property bool near: Math.abs(Math.floor((y + pagePad) / reader.pageHeight) - reader.page) <= 1

                            objectName: "block-" + index
                            visible: hide === 0
                            width: column.width
                            height: pagePad + contentHeight + gap

                            // Small text in a box: what the link is, from
                            // public APIs or the page's metadata.
                            Rectangle {
                                id: cardBox
                                objectName: "linkCard"
                                visible: blockItem.isCard
                                width: parent.width
                                height: blockItem.isCard ? cardColumn.implicitHeight + 2 * cardColumn.y : 0
                                radius: Math.round(10 * reader.s)
                                border.color: "black"
                                border.width: Math.max(1, Math.round(2 * reader.s))

                                Column {
                                    id: cardColumn
                                    x: Math.round(24 * reader.s)
                                    y: Math.round(18 * reader.s)
                                    width: parent.width - 2 * x
                                    spacing: Math.round(6 * reader.s)

                                    Text {
                                        width: parent.width
                                        text: blockItem.isCard ? blockItem.t.split("\n")[0] : ""
                                        textFormat: Text.PlainText
                                        wrapMode: Text.Wrap
                                        font.family: "Noto Sans"
                                        font.bold: true
                                        font.pixelSize: Math.round(28 * reader.s)
                                    }

                                    Text {
                                        width: parent.width
                                        visible: text !== ""
                                        text: blockItem.isCard ? blockItem.t.split("\n").slice(1).join("\n") : ""
                                        textFormat: Text.PlainText
                                        wrapMode: Text.Wrap
                                        lineHeight: 1.15
                                        font.family: "Noto Sans"
                                        font.pixelSize: Math.round(24 * reader.s)
                                    }
                                }
                            }

                            Text {
                                id: body
                                visible: !blockItem.isImage && !blockItem.isCard
                                x: blockItem.indent
                                width: parent.width - blockItem.indent
                                text: {
                                    if (!blockItem.isHeader)
                                        return blockItem.t;
                                    if (!blockItem.shut)
                                        return "[–] " + blockItem.t;
                                    const replies = blockItem.n === 1 ? "1 réponse" : blockItem.n + " réponses";
                                    return "[+] " + blockItem.t + (blockItem.n > 0 ? " · " + replies : "");
                                }
                                textFormat: Text.PlainText
                                wrapMode: Text.Wrap
                                lineHeight: reader.line
                                lineHeightMode: Text.FixedHeight
                                color: "black"
                                font.family: blockItem.k === "pre" || blockItem.k === "tr" ? "Noto Mono" : (blockItem.isHeader || blockItem.k === "meta" ? "Noto Sans" : "Noto Serif")
                                font.bold: blockItem.k === "h" || blockItem.isHeader
                                font.italic: blockItem.k === "meta"
                                font.pixelSize: Math.round((blockItem.k === "pre" || blockItem.k === "tr" ? 26 : (blockItem.isHeader || blockItem.k === "meta" ? 30 : 34)) * reader.s)
                            }

                            // A tap anywhere on a comment collapses or expands
                            // its thread. On a header the area reaches into the
                            // blank line above it, for a target a finger can hit.
                            TapArea {
                                objectName: "threadToggle"
                                enabled: blockItem.own && reader.mode !== "article"
                                y: blockItem.isHeader ? -reader.line / 2 : 0
                                width: parent.width
                                height: blockItem.isHeader ? reader.line * 1.5 : parent.height
                                s: reader.s
                                onTapped: reader.threadToggled(blockItem.index)
                                onSwiped: direction => reader.swipe(direction)
                            }

                            Loader {
                                active: blockItem.isImage
                                y: blockItem.pagePad
                                width: parent.width
                                height: blockItem.contentHeight

                                sourceComponent: Item {
                                    Rectangle {
                                        anchors.centerIn: parent
                                        width: blockItem.w
                                        height: blockItem.h
                                        visible: picture.status !== Image.Ready
                                        color: "white"
                                        border.color: "black"
                                        border.width: 1

                                        Text {
                                            anchors.centerIn: parent
                                            width: parent.width - Math.round(40 * reader.s)
                                            horizontalAlignment: Text.AlignHCenter
                                            wrapMode: Text.Wrap
                                            maximumLineCount: 3
                                            elide: Text.ElideRight
                                            textFormat: Text.PlainText
                                            text: (blockItem.src === "-" ? "Image indisponible" : "Chargement de l'image…") + (blockItem.t !== "" ? "\n" + blockItem.t : "")
                                            font.family: "Noto Sans"
                                            font.italic: true
                                            font.pixelSize: Math.round(26 * reader.s)
                                        }
                                    }

                                    Image {
                                        id: picture
                                        objectName: "picture"
                                        anchors.centerIn: parent
                                        width: blockItem.w
                                        height: blockItem.h
                                        fillMode: Image.PreserveAspectFit
                                        asynchronous: true
                                        cache: false
                                        source: blockItem.near && blockItem.src !== "" && blockItem.src !== "-" ? "file://" + blockItem.src : ""
                                    }
                                }
                            }
                        }
                    }
                }
            }

            Text {
                id: status
                objectName: "readerStatus"
                anchors.centerIn: parent
                width: parent.width
                visible: text !== ""
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: {
                    if (reader.error !== "")
                        return reader.error;
                    return reader.busy && reader.model.count === 0 ? "Chargement…" : "";
                }
                font.family: "Noto Sans"
                font.pixelSize: Math.round(36 * reader.s)
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: reader.s

        // Only shown after an error, at the top of the stack, so that the
        // other buttons keep their place.
        RailButton {
            objectName: "retryButton"
            s: reader.s
            visible: reader.error !== ""
            text: "Réessayer"
            onClicked: reader.retryRequested()
        }

        RailButton {
            objectName: "feedbackButton"
            s: reader.s
            caption: "Avis"
            text: reader.mark === "more" ? "plus" : reader.mark === "less" ? "moins" : reader.mark === "hide" ? "masquée" : "aucun"
            selected: reader.mark !== ""
            onClicked: reader.feedbackRequested()
        }

        RailButton {
            objectName: "saveButton"
            s: reader.s
            caption: "À lire"
            text: reader.saved ? "Gardé" : "Garder"
            selected: reader.saved
            onClicked: reader.saveRequested(!reader.saved)
        }

        RailButton {
            objectName: "lobstersButton"
            s: reader.s
            caption: reader.hasLobsters ? "Lobsters · " + reader.lobPoints : "Lobsters"
            text: reader.hasLobsters ? reader.lobComments + " com." : "aucune"
            enabled: reader.hasLobsters
            selected: reader.mode === "lobsters"
            onClicked: reader.modeRequested("lobsters")
        }

        RailButton {
            objectName: "hnButton"
            s: reader.s
            caption: reader.hasHN ? "HN · " + reader.hnPoints : "HN"
            text: reader.hasHN ? reader.hnComments + " com." : "aucune"
            enabled: reader.hasHN
            selected: reader.mode === "hn"
            onClicked: reader.modeRequested("hn")
        }

        RailButton {
            objectName: "articleButton"
            s: reader.s
            text: "Article"
            selected: reader.mode === "article"
            onClicked: reader.modeRequested("article")
        }

        RailButton {
            objectName: "previousPage"
            s: reader.s
            text: "Précédent"
            enabled: reader.page > 0
            onClicked: reader.previousPage()
        }

        RailButton {
            objectName: "nextPage"
            s: reader.s
            text: "Suivant"
            enabled: reader.page + 1 < reader.pageCount
            onClicked: reader.nextPage()
        }

        RailButton {
            objectName: "backButton"
            s: reader.s
            text: "Retour"
            onClicked: reader.backRequested()
        }

        RailButton {
            objectName: "closeButton"
            s: reader.s
            text: "Fermer"
            onClicked: reader.closeRequested()
        }
    }
}
