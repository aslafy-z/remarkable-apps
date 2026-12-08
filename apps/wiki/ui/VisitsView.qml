pragma ComponentBehavior: Bound
import QtQuick 2.15
import "util.js" as Util

// History or bookmarks: articles with their source and when they were
// read or kept, most recent first. A tap opens one.
Item {
    id: view

    // Layout scale, see main.qml.
    property real s: 1
    // "history" or "bookmarks".
    property string kind: "history"
    property var items: []
    property bool busy: false
    property string status: ""
    property int page: 0

    readonly property int rowHeight: Math.round(100 * s)
    readonly property int perPage: Math.max(1, Math.floor(list.height / rowHeight))
    readonly property int pageCount: Math.max(1, Math.ceil(items.length / perPage))

    signal openVisit(var visit)
    signal backRequested
    signal closeRequested

    function nextPage() {
        if (page + 1 < pageCount)
            page += 1;
    }

    function previousPage() {
        if (page > 0)
            page -= 1;
    }

    onItemsChanged: page = Math.min(page, pageCount - 1)
    onKindChanged: page = 0

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        s: view.s
        title: view.kind === "history" ? "Historique" : "Favoris"
        subtitle: view.items.length + (view.items.length === 1 ? " article" : " articles") + (view.kind === "history" ? " · les plus récents d'abord" : "")
    }

    Item {
        id: list
        anchors.top: header.bottom
        anchors.topMargin: Math.round(10 * view.s)
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(20 * view.s)
        anchors.left: parent.left
        anchors.right: rail.left

        Text {
            anchors.centerIn: parent
            width: parent.width - Math.round(80 * view.s)
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            visible: view.items.length === 0
            text: view.busy ? "Chargement…" : (view.kind === "history" ? "Aucun article lu pour l'instant." : "Aucun favori. Le bouton Favori du lecteur garde l'article ouvert.")
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * view.s)
        }

        Column {
            width: parent.width

            Repeater {
                model: Math.max(0, Math.min(view.perPage, view.items.length - view.page * view.perPage))

                Item {
                    id: row

                    required property int index
                    readonly property var visit: view.items[view.page * view.perPage + index]

                    objectName: "visit-" + index
                    width: list.width
                    height: view.rowHeight

                    Rectangle {
                        anchors.fill: parent
                        anchors.leftMargin: Math.round(20 * view.s)
                        anchors.rightMargin: Math.round(20 * view.s)
                        color: tap.armed ? "black" : "white"
                    }

                    Column {
                        x: Math.round(40 * view.s)
                        width: parent.width - 2 * x
                        anchors.verticalCenter: parent.verticalCenter

                        Text {
                            width: parent.width
                            text: row.visit ? row.visit.title : ""
                            textFormat: Text.PlainText
                            elide: Text.ElideRight
                            color: tap.armed ? "white" : "black"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(32 * view.s)
                        }

                        Text {
                            width: parent.width
                            text: row.visit ? row.visit.source + " · " + Util.when(row.visit.time, new Date()) : ""
                            textFormat: Text.PlainText
                            elide: Text.ElideRight
                            color: tap.armed ? "white" : "black"
                            font.family: "Noto Sans"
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
                            if (row.visit)
                                view.openVisit(row.visit);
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

        PageButtons {
            s: view.s
            canPrevious: view.page > 0
            canNext: view.page + 1 < view.pageCount
            onPrevious: view.previousPage()
            onNext: view.nextPage()
            onBack: view.backRequested()
            onCloseRequested: view.closeRequested()
        }
    }
}
