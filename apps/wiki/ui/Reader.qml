pragma ComponentBehavior: Bound
import QtQuick 2.15

// Paged article reader.
//
// Every block sits on a grid of fixed-height lines and a page is a whole
// number of lines, so turning a page never cuts a line in half. Pages are
// shown by shifting the text column; nothing scrolls on the e-ink screen.
// Images keep the box the backend reserved for them and move to the next
// page when they would straddle two.
//
// A tap on a link opens it; elsewhere a tap on the left third goes back a
// page and the rest goes forward. Swipes are handled by main.qml.
Item {
    id: reader

    // Layout scale, see main.qml.
    property real s: 1
    // ListModel of blocks. Roles: k (kind), d (indentation depth), t (text,
    // StyledText except for code), l (heading level), a (anchors), i, w
    // and h (number and box of an image), src (path of an image once
    // rendered, "-" if it failed), g (no blank line before the next block:
    // runs of list items or table rows, an image and its caption).
    property var model
    property string title: ""
    property string source: ""
    property bool busy: false
    property string error: ""
    property bool bookmarked: false
    property bool canBack: false
    property string status: ""
    // Current page, zero-based.
    property int page: 0

    readonly property int line: Math.max(1, Math.round(46 * s))
    readonly property int pageHeight: Math.max(line, Math.floor(viewport.height / line) * line)
    readonly property int pageCount: Math.max(1, Math.ceil(column.height / pageHeight))
    // Largest box an image may take: the text column by one page.
    readonly property int imageWidth: Math.round(viewport.width)
    readonly property int imageHeight: pageHeight - line

    signal linkActivated(string link)
    signal backRequested
    signal closeRequested
    signal homeRequested
    signal searchRequested
    signal indexRequested
    signal tocRequested
    signal summaryRequested
    signal bookmarkToggled
    signal retryRequested

    onPageCountChanged: {
        if (page >= pageCount && !busy)
            page = pageCount - 1;
    }

    function nextPage() {
        if (page + 1 < pageCount)
            page += 1;
    }

    function previousPage() {
        if (page > 0)
            page -= 1;
    }

    // Positions blocks appended since the last polish, so that their y is
    // final before it is read.
    function settle() {
        column.forceLayout();
    }

    function pageOf(index) {
        const item = repeater.itemAt(index);
        return item ? Math.floor((item.y + item.pagePad) / pageHeight) : -1;
    }

    // Turns to the page holding the block at index.
    function showBlock(index) {
        const p = pageOf(index);
        if (p >= 0)
            page = p;
    }

    // Index of the first block shown on the current page.
    function firstBlockOnPage() {
        const top = page * pageHeight;
        for (let i = 0; i < repeater.count; i++) {
            const item = repeater.itemAt(i);
            if (item && item.y + item.height > top)
                return i;
        }
        return 0;
    }

    // Index of the block carrying an HTML anchor, -1 when none.
    function blockOfAnchor(name) {
        for (let i = 0; i < model.count; i++) {
            const a = model.get(i).a;
            if (a !== "" && (" " + a + " ").indexOf(" " + name + " ") >= 0)
                return i;
        }
        return -1;
    }

    // Headings of the article with their page: {index, text, level, page}.
    function headings() {
        const out = [];
        for (let i = 0; i < model.count; i++) {
            const b = model.get(i);
            if (b.k === "h")
                out.push({ index: i, text: b.t, level: b.l, page: pageOf(i) });
        }
        return out;
    }

    // Image numbers of the blocks within a page of the current one, those
    // of the current page last (they are rendered first).
    function nearImages(rows) {
        const around = [];
        const here = [];
        for (const id in rows) {
            const p = pageOf(rows[id]);
            if (p < 0 || p < page - 1 || p > page + 2)
                continue;
            if (p === page)
                here.push(Number(id));
            else
                around.push(Number(id));
        }
        return around.concat(here);
    }

    // The link under a point of the viewport, looking a little around it
    // so that a finger slightly off a word still hits it.
    function linkAt(x, y) {
        const offsets = [[0, 0], [0, -14], [0, 14], [-16, 0], [16, 0], [0, -24], [0, 24]];
        for (const [ox, oy] of offsets) {
            const cx = x + ox * s;
            const cy = y + oy * s + page * pageHeight;
            if (cy < page * pageHeight || cy >= (page + 1) * pageHeight)
                continue;
            for (let i = 0; i < repeater.count; i++) {
                const item = repeater.itemAt(i);
                if (!item || cy < item.y || cy >= item.y + item.height)
                    continue;
                const link = item.linkAt(cx, cy - item.y); // qmllint disable missing-property
                if (link !== "")
                    return link;
                break;
            }
        }
        return "";
    }

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        s: reader.s
        title: reader.title
        subtitle: reader.source + " · p. " + (reader.page + 1) + " / " + (reader.busy ? "…" : reader.pageCount)
    }

    Item {
        id: viewport
        anchors.top: header.bottom
        anchors.topMargin: Math.round(24 * reader.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(24 * reader.s)
        anchors.left: parent.left
        anchors.leftMargin: Math.round(56 * reader.s)
        anchors.right: rail.left
        anchors.rightMargin: Math.round(44 * reader.s)

        TapArea {
            objectName: "pageTapArea"
            anchors.fill: parent
            slop: Math.round(40 * reader.s)
            onTapped: {
                const link = reader.linkAt(downX, downY);
                if (link !== "")
                    reader.linkActivated(link);
                else if (downX < width / 3)
                    reader.previousPage();
                else
                    reader.nextPage();
            }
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
                        required property int l
                        required property int w
                        required property int h
                        required property string src
                        required property bool g

                        readonly property bool isImage: k === "img"
                        readonly property int indent: isImage ? 0 : Math.min(d, 6) * Math.round(36 * reader.s)
                        // Blank line after the block. Headings stay with what
                        // follows, and so do the blocks marked glued.
                        readonly property int gap: (k === "h" || g) ? 0 : reader.line
                        // Height of the content, rounded up to whole lines.
                        readonly property int contentHeight: Math.max(1, Math.ceil((isImage ? h : body.implicitHeight) / reader.line)) * reader.line
                        // Space left at the bottom of a page by an image that
                        // does not fit in it.
                        readonly property int pagePad: {
                            if (!isImage)
                                return 0;
                            const used = y % reader.pageHeight;
                            return used + contentHeight > reader.pageHeight ? reader.pageHeight - used : 0;
                        }
                        // Within a page of the one on screen. Images are
                        // only kept in memory there.
                        readonly property bool near: Math.abs(Math.floor((y + pagePad) / reader.pageHeight) - reader.page) <= 1

                        function linkAt(x, y) {
                            if (isImage)
                                return "";
                            return body.linkAt(x - body.x, y - body.y);
                        }

                        objectName: "block-" + index
                        width: column.width
                        height: pagePad + contentHeight + gap

                        Text {
                            id: body
                            visible: !blockItem.isImage
                            x: blockItem.indent
                            width: parent.width - blockItem.indent
                            text: blockItem.isImage ? "" : blockItem.t
                            textFormat: blockItem.k === "pre" ? Text.PlainText : Text.StyledText
                            wrapMode: blockItem.k === "pre" ? Text.WrapAnywhere : Text.Wrap
                            lineHeight: reader.line
                            lineHeightMode: Text.FixedHeight
                            color: "black"
                            linkColor: "black"
                            horizontalAlignment: blockItem.k === "cap" ? Text.AlignHCenter : Text.AlignLeft
                            font.family: {
                                switch (blockItem.k) {
                                case "pre":
                                    return "Noto Mono";
                                case "p":
                                case "li":
                                    return "Noto Serif";
                                }
                                return "Noto Sans";
                            }
                            font.bold: blockItem.k === "h"
                            font.italic: blockItem.k === "meta" || blockItem.k === "cap"
                            font.pixelSize: {
                                let size = 30;
                                switch (blockItem.k) {
                                case "h":
                                    size = blockItem.l <= 2 ? 38 : (blockItem.l === 3 ? 34 : 31);
                                    break;
                                case "pre":
                                    size = 24;
                                    break;
                                case "tr":
                                case "cap":
                                case "meta":
                                    size = 26;
                                    break;
                                }
                                return Math.round(size * reader.s);
                            }
                        }

                        // A rule under level 2 headings, as in Wikipedia.
                        Rectangle {
                            visible: blockItem.k === "h" && blockItem.l <= 2
                            y: blockItem.contentHeight - Math.round(6 * reader.s)
                            width: parent.width
                            height: Math.max(1, Math.round(2 * reader.s))
                            color: "black"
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
                                        width: parent.width - Math.round(30 * reader.s)
                                        horizontalAlignment: Text.AlignHCenter
                                        wrapMode: Text.Wrap
                                        maximumLineCount: 3
                                        elide: Text.ElideRight
                                        textFormat: Text.PlainText
                                        text: (blockItem.src === "-" ? "Image indisponible" : "Image…") + (blockItem.t !== "" ? "\n" + blockItem.t : "")
                                        font.family: "Noto Sans"
                                        font.italic: true
                                        font.pixelSize: Math.round(24 * reader.s)
                                    }
                                }

                                Image {
                                    id: picture
                                    objectName: "picture"
                                    anchors.centerIn: parent
                                    width: blockItem.w
                                    height: blockItem.h
                                    sourceSize.width: blockItem.w
                                    sourceSize.height: blockItem.h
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

        Column {
            anchors.centerIn: parent
            width: parent.width
            spacing: Math.round(40 * reader.s)
            visible: status.text !== ""

            Text {
                id: status
                objectName: "readerStatus"
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: {
                    if (reader.error !== "")
                        return reader.error;
                    return reader.busy && reader.model.count === 0 ? "Ouverture…" : "";
                }
                font.family: "Noto Sans"
                font.pixelSize: Math.round(34 * reader.s)
            }

            KButton {
                anchors.horizontalCenter: parent.horizontalCenter
                s: reader.s
                text: "Réessayer"
                visible: reader.error !== ""
                onClicked: reader.retryRequested()
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: reader.s
        status: reader.status

        RailButton {
            objectName: "homeButton"
            s: reader.s
            text: "Accueil"
            onClicked: reader.homeRequested()
        }

        RailButton {
            objectName: "searchButton"
            s: reader.s
            text: "Rechercher"
            onClicked: reader.searchRequested()
        }

        RailButton {
            objectName: "indexButton"
            s: reader.s
            text: "Index A-Z"
            onClicked: reader.indexRequested()
        }

        RailButton {
            objectName: "bookmarkButton"
            s: reader.s
            text: "Favori"
            selected: reader.bookmarked
            enabled: reader.model.count > 0
            onClicked: reader.bookmarkToggled()
        }

        RailButton {
            objectName: "summaryButton"
            s: reader.s
            text: "Résumé"
            enabled: reader.model.count > 0
            onClicked: reader.summaryRequested()
        }

        RailButton {
            objectName: "tocButton"
            s: reader.s
            text: "Sommaire"
            enabled: reader.model.count > 0
            onClicked: reader.tocRequested()
        }

        PageButtons {
            s: reader.s
            canPrevious: reader.page > 0
            canNext: reader.page + 1 < reader.pageCount
            canBack: reader.canBack
            onPrevious: reader.previousPage()
            onNext: reader.nextPage()
            onBack: reader.backRequested()
            onCloseRequested: reader.closeRequested()
        }
    }
}
