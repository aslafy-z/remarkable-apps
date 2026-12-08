pragma ComponentBehavior: Bound
import QtQuick 2.15
import "util.js" as Util

// Start view: the ZIM files on the tablet, and the article to resume.
// A tap on a file opens its main page; a long press searches in it.
Item {
    id: view

    // Layout scale, see main.qml.
    property real s: 1
    property var books: []
    // Article to resume ({title, source, page}), null when none.
    property var resume: null
    property string status: ""
    property string error: ""
    property bool busy: false
    property int page: 0

    readonly property int rowHeight: Math.round(150 * s)
    readonly property int perPage: Math.max(1, Math.floor(list.height / rowHeight))
    // The resume row takes the first place of the first page.
    readonly property int rowCount: books.length + (resume ? 1 : 0)
    readonly property int pageCount: Math.max(1, Math.ceil(rowCount / perPage))
    readonly property real totalBytes: {
        let total = 0;
        for (const b of books)
            total += b.bytes;
        return total;
    }

    signal openBook(string id)
    signal searchBook(string id)
    signal resumeRequested
    signal searchRequested
    signal randomRequested
    signal historyRequested
    signal bookmarksRequested
    signal closeRequested

    function nextPage() {
        if (page + 1 < pageCount)
            page += 1;
    }

    function previousPage() {
        if (page > 0)
            page -= 1;
    }

    onPageCountChanged: page = Math.min(page, pageCount - 1)

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        s: view.s
        title: "Wiki"
        subtitle: "hors ligne · " + view.books.length + (view.books.length === 1 ? " fichier · " : " fichiers · ") + Util.size(view.totalBytes)
    }

    Item {
        id: list
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(20 * view.s)
        anchors.left: parent.left
        anchors.right: rail.left

        Text {
            anchors.centerIn: parent
            width: parent.width - Math.round(80 * view.s)
            visible: text !== ""
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: {
                if (view.error !== "")
                    return view.error;
                if (view.busy && view.books.length === 0)
                    return "Lecture de la bibliothèque…";
                if (view.books.length === 0)
                    return "Aucun fichier ZIM dans /home/root/zim.";
                return "";
            }
            font.family: "Noto Sans"
            font.pixelSize: Math.round(32 * view.s)
        }

        Column {
            width: parent.width

            Repeater {
                model: Math.max(0, Math.min(view.perPage, view.rowCount - view.page * view.perPage))

                Item {
                    id: row

                    required property int index
                    readonly property int position: view.page * view.perPage + index
                    readonly property bool isResume: view.resume !== null && position === 0
                    readonly property var book: isResume ? null : view.books[position - (view.resume ? 1 : 0)]

                    objectName: isResume ? "resumeRow" : "bookRow-" + (book ? book.id : "")
                    width: list.width
                    height: view.rowHeight

                    Rectangle {
                        anchors.fill: parent
                        anchors.margins: Math.round(6 * view.s)
                        color: tap.armed ? "black" : "white"
                    }

                    Rectangle {
                        id: icon
                        x: Math.round(40 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.round(72 * view.s)
                        height: width
                        radius: Math.round(12 * view.s)
                        color: row.isResume ? "black" : "white"
                        border.color: "black"
                        border.width: Math.max(1, Math.round(2 * view.s))

                        Image {
                            anchors.centerIn: parent
                            width: Math.round(56 * view.s)
                            height: width
                            visible: !row.isResume && !!row.book && !!row.book.icon
                            source: visible ? "file://" + row.book.icon : ""
                            smooth: true
                            asynchronous: true
                        }

                        Text {
                            anchors.centerIn: parent
                            visible: row.isResume
                            text: "›"
                            color: "white"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(56 * view.s)
                        }
                    }

                    Column {
                        anchors.left: icon.right
                        anchors.leftMargin: Math.round(28 * view.s)
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(30 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(4 * view.s)

                        Text {
                            width: parent.width
                            text: row.isResume ? "Reprendre : " + view.resume.title : (row.book ? row.book.title : "")
                            textFormat: Text.PlainText
                            elide: Text.ElideRight
                            color: tap.armed ? "white" : "black"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(32 * view.s)
                        }

                        Text {
                            width: parent.width
                            text: {
                                if (row.isResume)
                                    return view.resume.source + " · " + (view.resume.depth > 1 ? view.resume.depth + " articles ouverts" : "dernier article lu");
                                const b = row.book;
                                if (!b)
                                    return "";
                                if (b.error)
                                    return b.error;
                                const parts = [Util.language(b.lang), Util.count(b.articles) + " articles", Util.size(b.bytes)];
                                if (b.date)
                                    parts.push(b.date.slice(0, 7));
                                parts.push(b.indexed ? "prêt" : (b.note || "index en cours"));
                                return parts.join(" · ");
                            }
                            textFormat: Text.PlainText
                            elide: Text.ElideRight
                            color: tap.armed ? "white" : "black"
                            font.family: "Noto Sans"
                            font.pixelSize: Math.round(26 * view.s)
                        }

                        Text {
                            width: parent.width
                            visible: !row.isResume && !!row.book && row.book.desc !== ""
                            text: row.book ? row.book.desc : ""
                            textFormat: Text.PlainText
                            elide: Text.ElideRight
                            color: tap.armed ? "white" : "#333333"
                            font.family: "Noto Sans"
                            font.italic: true
                            font.pixelSize: Math.round(24 * view.s)
                        }
                    }

                    Rectangle {
                        anchors.bottom: parent.bottom
                        x: Math.round(40 * view.s)
                        width: parent.width - 2 * x
                        height: 1
                        color: "black"
                    }

                    TapArea {
                        id: tap
                        anchors.fill: parent
                        slop: Math.round(40 * view.s)
                        onTapped: {
                            if (row.isResume)
                                view.resumeRequested();
                            else if (row.book && !row.book.error)
                                view.openBook(row.book.id);
                        }
                        onHeld: {
                            if (row.book && !row.book.error)
                                view.searchBook(row.book.id);
                        }
                    }
                }
            }
        }
    }

    Rail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        s: view.s
        status: view.status

        RailButton {
            objectName: "searchButton"
            s: view.s
            text: "Rechercher"
            onClicked: view.searchRequested()
        }

        RailButton {
            objectName: "randomButton"
            s: view.s
            text: "Au hasard"
            enabled: view.books.length > 0
            onClicked: view.randomRequested()
        }

        RailButton {
            objectName: "historyButton"
            s: view.s
            text: "Historique"
            onClicked: view.historyRequested()
        }

        RailButton {
            objectName: "bookmarksButton"
            s: view.s
            text: "Favoris"
            onClicked: view.bookmarksRequested()
        }

        PageButtons {
            s: view.s
            canPrevious: view.page > 0
            canNext: view.page + 1 < view.pageCount
            canBack: false
            onPrevious: view.previousPage()
            onNext: view.nextPage()
            onCloseRequested: view.closeRequested()
        }
    }
}
