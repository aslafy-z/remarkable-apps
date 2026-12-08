pragma ComponentBehavior: Bound
import QtQuick 2.15

// Bibliothèque: filter chips, Titres likés pinned first, then playlists,
// albums and followed artists, as a list or a grid.
Item {
    id: screen

    property real s: 1
    property var store: null
    property string user: ""
    property var playlists: []
    property var albums: []
    property var artists: []
    property int likedTotal: 0
    property bool loading: false
    // "", "playlists", "albums" or "artists".
    property string filter: ""
    property bool grid: false

    signal open(var row)
    signal more(var row)
    signal closeApp

    readonly property var items: {
        const f = filter;
        let out = [];
        if (f === "" || f === "playlists")
            out.push({ k: "liked", t: "Titres likés", s: likedTotal > 0 ? likedTotal + " titres" : "", uri: "" });
        if (f === "" || f === "playlists")
            out = out.concat(playlists);
        if (f === "" || f === "albums")
            out = out.concat(albums);
        if (f === "" || f === "artists")
            out = out.concat(artists);
        return out;
    }

    function turn(n) {
        return paged.turn(n);
    }

    function swipeH(x, y, dir) {
        return false;
    }

    Item {
        id: header
        width: parent.width
        height: Math.round(136 * screen.s)

        Rectangle {
            id: avatar
            x: Math.round(32 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(72 * screen.s)
            height: width
            radius: width / 2
            color: "black"

            Text {
                anchors.centerIn: parent
                text: (screen.user || "?").slice(0, 1).toUpperCase()
                color: "white"
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(36 * screen.s)
            }
        }
        Text {
            anchors.left: avatar.right
            anchors.leftMargin: Math.round(24 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            text: "Bibliothèque"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(56 * screen.s)
        }
        Row {
            anchors.right: parent.right
            anchors.rightMargin: Math.round(20 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(8 * screen.s)

            IconButton {
                objectName: "layoutToggle"
                s: screen.s
                icon: screen.grid ? "list" : "grid"
                onClicked: screen.grid = !screen.grid
            }
            IconButton {
                objectName: "libraryClose"
                s: screen.s
                icon: "close"
                onClicked: screen.closeApp()
            }
        }
    }

    Row {
        id: chips
        anchors.top: header.bottom
        x: Math.round(32 * screen.s)
        spacing: Math.round(16 * screen.s)

        Repeater {
            model: [["playlists", "Playlists"], ["albums", "Albums"], ["artists", "Artistes"]]

            Pill {
                required property var modelData
                objectName: "chip-" + modelData[0]
                s: screen.s
                text: modelData[1]
                selected: screen.filter === modelData[0]
                onClicked: screen.filter = screen.filter === modelData[0] ? "" : modelData[0]
            }
        }
    }

    Paged {
        id: paged
        objectName: "libraryPaged"
        anchors.top: chips.bottom
        anchors.topMargin: Math.round(20 * screen.s)
        anchors.bottom: parent.bottom
        width: parent.width
        s: screen.s

        Repeater {
            model: screen.grid ? [] : screen.items

            ListRow {
                required property var modelData
                required property int index
                objectName: "lib-" + index
                width: screen.width
                s: screen.s
                store: screen.store
                row: modelData
                more: modelData.k !== "liked"
                onTapped: r => screen.open(r)
                onHeld: r => screen.more(r)
            }
        }

        Grid {
            id: cards
            visible: screen.grid
            x: Math.round(32 * screen.s)
            columns: 3
            spacing: Math.round(28 * screen.s)

            Repeater {
                model: screen.grid ? screen.items : []

                Card {
                    required property var modelData
                    width: Math.floor((screen.width - 2 * Math.round(32 * screen.s) - 2 * cards.spacing) / 3)
                    s: screen.s
                    store: screen.store
                    row: modelData
                    onTapped: r => screen.open(r)
                    onHeld: r => screen.more(r)
                }
            }
        }
    }

    Text {
        anchors.centerIn: parent
        visible: screen.loading && screen.items.length <= 1
        text: "Chargement…"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(32 * screen.s)
    }
}
