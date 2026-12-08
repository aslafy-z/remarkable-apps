pragma ComponentBehavior: Bound
import QtQuick 2.15

// A titled row of cards that turns by pages: a horizontal swipe on it, or
// the arrows next to the title.
Item {
    id: shelf

    property real s: 1
    property var store: null
    property string title: ""
    property var rows: []
    property int page: 0
    property int perPage: 4

    readonly property real gap: Math.round(28 * s)
    readonly property real cardWidth: Math.floor((width - 2 * Math.round(32 * s) - (perPage - 1) * gap) / perPage)
    readonly property int pageCount: Math.max(1, Math.ceil(rows.length / perPage))

    signal tapped(var row)
    signal held(var row)

    // Turns the shelf; reports whether it moved.
    function turn(n) {
        const p = Math.max(0, Math.min(pageCount - 1, page + n));
        if (p === page)
            return false;
        page = p;
        return true;
    }

    onRowsChanged: {
        if (page >= pageCount)
            page = 0;
    }

    height: visible ? head.height + cards.height + Math.round(40 * s) : 0
    visible: rows.length > 0

    Item {
        id: head
        width: parent.width
        height: Math.round(88 * shelf.s)

        Text {
            x: Math.round(32 * shelf.s)
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - x - arrows.width - Math.round(24 * shelf.s)
            text: shelf.title
            elide: Text.ElideRight
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(38 * shelf.s)
        }

        Row {
            id: arrows
            visible: shelf.pageCount > 1
            anchors.right: parent.right
            anchors.rightMargin: Math.round(16 * shelf.s)
            anchors.verticalCenter: parent.verticalCenter

            IconButton {
                objectName: "shelfPrevious"
                s: shelf.s
                iconSize: 36 * shelf.s
                icon: "back"
                enabled: shelf.page > 0
                onClicked: shelf.turn(-1)
            }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: (shelf.page + 1) + " / " + shelf.pageCount
                color: "#505050"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(22 * shelf.s)
            }
            IconButton {
                objectName: "shelfNext"
                s: shelf.s
                iconSize: 36 * shelf.s
                icon: "back"
                rotation: 180
                enabled: shelf.page + 1 < shelf.pageCount
                onClicked: shelf.turn(1)
            }
        }
    }

    Row {
        id: cards
        anchors.top: head.bottom
        x: Math.round(32 * shelf.s)
        spacing: shelf.gap

        Repeater {
            model: shelf.rows.slice(shelf.page * shelf.perPage, (shelf.page + 1) * shelf.perPage)

            Card {
                required property var modelData
                required property int index
                objectName: "card-" + index
                width: shelf.cardWidth
                s: shelf.s
                store: shelf.store
                row: modelData
                onTapped: r => shelf.tapped(r)
                onHeld: r => shelf.held(r)
            }
        }
    }
}
