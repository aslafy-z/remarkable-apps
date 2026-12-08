pragma ComponentBehavior: Bound
import QtQuick 2.15
import "util.js" as Util

// Index of one file: every article in title order, one line each, with a
// letter bar at the bottom to jump. Pages come from the backend.
Item {
    id: view

    // Layout scale, see main.qml.
    property real s: 1
    property string bookTitle: ""
    property var items: []
    // Position of the first item in the title order, of the item after
    // the last one, and their total.
    property int pos: 0
    property int next: 0
    property int total: 0
    property bool busy: false
    property string status: ""

    readonly property int rowHeight: Math.round(64 * s)
    readonly property int perPage: Math.max(1, Math.floor(list.height / rowHeight))
    readonly property string letters: "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

    signal openItem(var item)
    signal positionRequested(int pos)
    signal letterRequested(string letter)
    signal backRequested
    signal closeRequested

    function nextPage() {
        if (next < total)
            positionRequested(next);
    }

    function previousPage() {
        if (pos > 0)
            positionRequested(Math.max(0, pos - perPage));
    }

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        s: view.s
        title: "Index A-Z"
        subtitle: view.bookTitle + " · " + (view.total > 0 ? Util.count(view.pos + 1) + " sur " + Util.count(view.total) : "")
    }

    Item {
        id: list
        anchors.top: header.bottom
        anchors.topMargin: Math.round(10 * view.s)
        anchors.bottom: letterBar.top
        anchors.bottomMargin: Math.round(20 * view.s)
        anchors.left: parent.left
        anchors.right: rail.left

        Text {
            anchors.centerIn: parent
            visible: view.items.length === 0
            text: view.busy ? "Chargement…" : "Aucun article."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * view.s)
        }

        Column {
            width: parent.width

            Repeater {
                model: Math.min(view.items.length, view.perPage)

                Item {
                    id: row

                    required property int index
                    readonly property var item: view.items[index]

                    objectName: "entry-" + index
                    width: list.width
                    height: view.rowHeight

                    Rectangle {
                        anchors.fill: parent
                        anchors.leftMargin: Math.round(20 * view.s)
                        anchors.rightMargin: Math.round(20 * view.s)
                        color: tap.armed ? "black" : "white"
                    }

                    Text {
                        x: Math.round(40 * view.s)
                        width: parent.width - 2 * x
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.item ? row.item.title : ""
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: tap.armed ? "white" : "black"
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(30 * view.s)
                    }

                    Rectangle {
                        anchors.bottom: parent.bottom
                        x: Math.round(40 * view.s)
                        width: parent.width - 2 * x
                        height: 1
                        color: "#999999"
                    }

                    TapArea {
                        id: tap
                        anchors.fill: parent
                        slop: Math.round(30 * view.s)
                        onTapped: {
                            if (row.item)
                                view.openItem(row.item);
                        }
                    }
                }
            }
        }
    }

    Grid {
        id: letterBar
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(36 * view.s)
        x: Math.round(40 * view.s)
        columns: 9
        spacing: Math.round(10 * view.s)

        readonly property int keyWidth: Math.floor((rail.x - 2 * x - 8 * spacing) / 9)

        Repeater {
            model: view.letters.length

            KButton {
                required property int index
                objectName: "letter-" + view.letters.charAt(index)
                s: view.s
                width: letterBar.keyWidth
                height: Math.round(84 * view.s)
                radius: Math.round(18 * view.s)
                textSize: 34
                text: view.letters.charAt(index)
                onClicked: view.letterRequested(view.letters.charAt(index))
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
            canPrevious: view.pos > 0
            canNext: view.next < view.total
            onPrevious: view.previousPage()
            onNext: view.nextPage()
            onBack: view.backRequested()
            onCloseRequested: view.closeRequested()
        }
    }
}
