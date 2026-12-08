pragma ComponentBehavior: Bound
import QtQuick 2.15

// Accueil: greeting, the grid of eight shortcuts, then shelves of cards.
Item {
    id: screen

    property real s: 1
    property var store: null
    // Backend home event, or null while it loads.
    property var home: null
    // Découvrir rows, updated while the discovery runs.
    property var discover: []
    property bool discovering: false
    property var now: new Date()

    signal open(var row)
    signal more(var row)
    signal settings
    signal closeApp

    readonly property string greeting: {
        const h = now.getHours();
        if (h >= 18 || h < 4)
            return "Bonsoir";
        if (h < 12)
            return "Bonjour";
        return "Bon après-midi";
    }

    function turn(n) {
        return paged.turn(n);
    }

    // A horizontal swipe on a shelf turns that shelf.
    function swipeH(x, y, dir) {
        for (let i = 0; i < shelves.count; i++) {
            const sh = shelves.itemAt(i) as Shelf;
            if (!sh || !sh.visible)
                continue;
            const p = sh.mapFromItem(screen, x, y);
            if (p.y >= 0 && p.y <= sh.height)
                return sh.turn(dir);
        }
        return false;
    }

    function shelfRows(sh) {
        if (sh.key === "discover")
            return screen.discover.length > 0 ? screen.discover : sh.rows;
        return sh.rows;
    }

    Header {
        id: header
        width: parent.width
        s: screen.s
        big: true
        back: false
        title: screen.greeting
        icon1: "gear"
        icon2: "close"
        onIcon1Clicked: screen.settings()
        onIcon2Clicked: screen.closeApp()
    }

    Paged {
        id: paged
        objectName: "homePaged"
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        s: screen.s

        Grid {
            id: grid
            x: Math.round(32 * screen.s)
            columns: 2
            spacing: Math.round(20 * screen.s)
            bottomPadding: Math.round(24 * screen.s)

            Repeater {
                model: screen.home ? screen.home.shortcuts : []

                Rectangle {
                    id: tileItem

                    required property var modelData
                    required property int index
                    objectName: "shortcut-" + index
                    width: (screen.width - 2 * Math.round(32 * screen.s) - grid.spacing) / 2
                    height: Math.round(112 * screen.s)
                    radius: Math.round(10 * screen.s)
                    color: tileArea.armed ? "#c8c8c8" : "#ececec"

                    Cover {
                        id: tileCover
                        width: parent.height
                        height: parent.height
                        store: screen.store
                        url: tileItem.modelData.img || ""
                        tile: tileItem.modelData.k === "liked"
                        round: false
                    }
                    Text {
                        anchors.left: tileCover.right
                        anchors.leftMargin: Math.round(20 * screen.s)
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(16 * screen.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: tileItem.modelData.t
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(26 * screen.s)
                    }
                    TapArea {
                        id: tileArea
                        anchors.fill: parent
                        slop: Math.round(40 * screen.s)
                        onTapped: screen.open(tileItem.modelData)
                        onHeld: screen.more(tileItem.modelData)
                    }
                }
            }
        }

        Repeater {
            id: shelves
            model: screen.home ? screen.home.shelves : []

            Shelf {
                required property var modelData
                objectName: "shelf-" + modelData.key
                width: screen.width
                s: screen.s
                store: screen.store
                title: modelData.title
                rows: screen.shelfRows(modelData)
                onTapped: r => screen.open(r)
                onHeld: r => screen.more(r)
            }
        }

        Item {
            width: 1
            height: Math.round(40 * screen.s)
        }
    }

    Text {
        anchors.centerIn: parent
        visible: screen.home === null
        text: "Chargement…"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(32 * screen.s)
    }
}
