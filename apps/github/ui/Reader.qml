pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Look.js" as Look

// Paged reader for an issue, a pull request, a diff or a README.
//
// Every block sits on a grid of fixed-height lines and a page is a whole
// number of lines, so turning a page never cuts a line in half. Pages are
// shown by shifting the column; nothing scrolls on the e-ink screen.
//
// Comments and changed files fold: a tap anywhere on one, header or body,
// folds or unfolds it, and the page then shows its header.
Item {
    id: reader

    // Layout scale, see main.qml.
    property real s: 1
    // ListModel of blocks. Roles: k (kind), d (depth), t (text), n (note
    // shown on a folded header), i (image number), w and h (image box),
    // src (rendered image path, "-" if it failed), shut (folded header),
    // hide (folded away) and own (index of the header the block belongs
    // to, -1 for none).
    property var model
    property var head: ({})
    property bool busy: false
    property string error: ""
    property int page: 0

    readonly property int margin: Math.round(44 * s)
    readonly property int line: Math.max(1, Math.round(40 * s))
    readonly property int pageHeight: Math.max(line, Math.floor(viewport.height / line) * line)
    readonly property int pageCount: Math.max(1, Math.ceil(column.height / pageHeight))
    // Box an image may take: the text column by one page.
    readonly property int imageWidth: Math.round(column.width)
    readonly property int imageHeight: pageHeight

    signal retryRequested

    onPageCountChanged: {
        if (page >= pageCount)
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

    function lastPage() {
        page = pageCount - 1;
    }

    function isHeader(k) {
        return k === "c" || k === "file";
    }

    // Recomputes which blocks are folded away, from the shut flags of the
    // headers. One level: a header owns the blocks up to the next header.
    function refold() {
        let owner = -1;
        let shut = false;
        for (let i = 0; i < model.count; i++) {
            const b = model.get(i);
            if (isHeader(b.k)) {
                owner = i;
                shut = b.shut;
                model.setProperty(i, "hide", 0);
                model.setProperty(i, "own", i);
            } else {
                model.setProperty(i, "hide", shut && b.d > 0 ? 1 : 0);
                model.setProperty(i, "own", b.d > 0 ? owner : -1);
            }
        }
    }

    function toggle(index) {
        if (index < 0 || index >= model.count)
            return;
        model.setProperty(index, "shut", !model.get(index).shut);
        refold();
        showBlock(index);
    }

    // Folds every header when any is open, else unfolds them all.
    function foldAll() {
        let anyOpen = false;
        for (let i = 0; i < model.count; i++) {
            const b = model.get(i);
            if (isHeader(b.k) && !b.shut)
                anyOpen = true;
        }
        for (let i = 0; i < model.count; i++) {
            if (isHeader(model.get(i).k))
                model.setProperty(i, "shut", anyOpen);
        }
        refold();
        page = 0;
    }

    function showBlock(index) {
        const item = repeater.itemAt(index);
        if (item)
            page = Math.floor(item.y / pageHeight);
    }

    Item {
        id: viewport
        anchors.fill: parent
        anchors.topMargin: Math.round(36 * reader.s)
        anchors.bottomMargin: Math.round(44 * reader.s)
        anchors.leftMargin: reader.margin
        anchors.rightMargin: reader.margin

        // A tap on the left third goes back a page, elsewhere forward.
        // Comments and files, drawn above, take their own taps.
        TapArea {
            objectName: "pageTapArea"
            anchors.fill: parent
            slop: Math.round(40 * reader.s)
            onTapped: {
                if (mouseX < width / 3)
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

                HeadCard {
                    width: column.width
                    s: reader.s
                    line: reader.line
                    head: reader.head
                }

                Repeater {
                    id: repeater
                    model: reader.model

                    Item {
                        id: blockItem

                        required property int index
                        required property string k
                        required property int d
                        required property string t
                        required property string n
                        required property int w
                        required property int h
                        required property string src
                        required property int hide
                        required property bool shut
                        required property int own

                        readonly property bool isImage: k === "img"
                        readonly property bool isHeader: k === "c" || k === "file"
                        readonly property bool isDiff: k === "add" || k === "del" || k === "ctx" || k === "hunk"
                        readonly property bool isMono: isDiff || k === "pre" || k === "file"
                        readonly property int indent: isImage || isDiff ? 0 : Math.min(d, 6) * Math.round(28 * reader.s)
                        readonly property string nextKind: index + 1 < reader.model.count ? reader.model.get(index + 1).k : ""
                        // Blank line after the block. Headers, headings,
                        // diff lines and consecutive list items stay
                        // attached to what follows.
                        readonly property int gap: {
                            if (isHeader)
                                return shut ? reader.line / 2 : 0;
                            if (k === "h" || (isDiff && nextKind !== "file" && nextKind !== "") || (k === "li" && nextKind === "li"))
                                return 0;
                            return reader.line / 2;
                        }
                        readonly property int contentHeight: Math.max(1, Math.ceil((isImage ? h : body.implicitHeight) / reader.line)) * reader.line
                        // Space left on the page above an image that does
                        // not fit in what remains of it.
                        readonly property int pagePad: {
                            if (!isImage)
                                return 0;
                            const used = y % reader.pageHeight;
                            return used + contentHeight > reader.pageHeight ? reader.pageHeight - used : 0;
                        }
                        readonly property bool near: Math.abs(Math.floor((y + pagePad) / reader.pageHeight) - reader.page) <= 1

                        objectName: "block-" + index
                        visible: hide === 0
                        width: column.width
                        height: pagePad + contentHeight + gap

                        // Header rule and the shading of added lines.
                        Rectangle {
                            visible: blockItem.isHeader
                            width: parent.width
                            height: Math.max(1, Math.round(2 * reader.s))
                            color: "black"
                        }

                        Rectangle {
                            visible: blockItem.k === "add" || blockItem.k === "file"
                            width: parent.width
                            height: blockItem.contentHeight
                            color: blockItem.k === "file" ? "black" : "#e0e0e0"
                        }

                        Text {
                            id: body
                            visible: !blockItem.isImage
                            x: blockItem.indent + (blockItem.k === "file" ? Math.round(12 * reader.s) : 0)
                            width: parent.width - x
                            text: {
                                if (!blockItem.isHeader)
                                    return blockItem.t;
                                const sign = blockItem.shut ? "[+] " : "[–] ";
                                const note = blockItem.n !== "" ? "  " + blockItem.n : "";
                                return sign + blockItem.t + note;
                            }
                            textFormat: Text.PlainText
                            wrapMode: blockItem.isMono ? Text.WrapAnywhere : Text.Wrap
                            lineHeight: reader.line
                            lineHeightMode: Text.FixedHeight
                            color: {
                                if (blockItem.k === "file")
                                    return "white";
                                if (blockItem.k === "del" || blockItem.k === "hunk" || blockItem.k === "meta")
                                    return "#555555";
                                return "black";
                            }
                            font.family: blockItem.isMono ? "Noto Mono" : (blockItem.k === "p" || blockItem.k === "li" ? "Noto Serif" : "Noto Sans")
                            font.bold: blockItem.k === "h" || blockItem.isHeader || blockItem.k === "add"
                            font.italic: blockItem.k === "meta" || blockItem.k === "hunk"
                            font.pixelSize: {
                                if (blockItem.isMono)
                                    return Math.round(22 * reader.s);
                                if (blockItem.k === "h")
                                    return Math.round(32 * reader.s);
                                if (blockItem.isHeader || blockItem.k === "meta")
                                    return Math.round(25 * reader.s);
                                return Math.round(29 * reader.s);
                            }
                        }

                        // A tap anywhere on a comment or a file folds it.
                        TapArea {
                            objectName: "foldArea"
                            enabled: blockItem.own >= 0
                            width: parent.width
                            height: parent.height
                            slop: Math.round(40 * reader.s)
                            onTapped: reader.toggle(blockItem.own)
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
                                        text: (blockItem.src === "-" ? "Image unavailable" : "Loading image…") + (blockItem.t !== "" ? "\n" + blockItem.t : "")
                                        font.family: "Noto Sans"
                                        font.italic: true
                                        font.pixelSize: Math.round(24 * reader.s)
                                    }
                                }

                                Image {
                                    id: picture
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

        Column {
            anchors.centerIn: parent
            width: parent.width
            spacing: Math.round(40 * reader.s)
            visible: readerState.text !== ""

            Text {
                id: readerState
                objectName: "readerStatus"
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: {
                    if (reader.error !== "")
                        return reader.error;
                    return reader.busy && reader.model.count === 0 ? "Loading…" : "";
                }
                font.family: "Noto Sans"
                font.pixelSize: Math.round(34 * reader.s)
            }

            KButton {
                anchors.horizontalCenter: parent.horizontalCenter
                s: reader.s
                text: "Retry"
                visible: reader.error !== ""
                onClicked: reader.retryRequested()
            }
        }
    }
}
