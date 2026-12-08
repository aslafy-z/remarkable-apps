pragma ComponentBehavior: Bound
import QtQuick 2.15

// File d'attente: what plays now, then what comes next.
Rectangle {
    id: screen

    property real s: 1
    property var store: null
    property var player: null
    property var rows: []

    signal closed
    signal more(var row)

    color: "white"

    function turn(n) {
        return paged.turn(n);
    }

    MouseArea {
        anchors.fill: parent
    }

    Header {
        id: header
        width: parent.width
        s: screen.s
        title: "File d'attente"
        onBackClicked: screen.closed()
    }

    Paged {
        id: paged
        objectName: "queuePaged"
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        s: screen.s

        Text {
            x: Math.round(32 * screen.s)
            topPadding: Math.round(12 * screen.s)
            bottomPadding: Math.round(8 * screen.s)
            text: "En cours de lecture"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(36 * screen.s)
        }
        TrackRow {
            objectName: "queueCurrent"
            visible: screen.player !== null
            width: screen.width
            s: screen.s
            store: screen.store
            thumb: true
            current: true
            row: screen.player ? { k: "track", uri: screen.player.uri, t: screen.player.title, s: screen.player.artist, img: screen.player.cover, ar: screen.player.artistId, an: screen.player.artist, al: screen.player.albumId, aln: screen.player.album } : ({})
            onTapped: r => screen.more(r)
            onHeld: r => screen.more(r)
        }
        Text {
            x: Math.round(32 * screen.s)
            topPadding: Math.round(28 * screen.s)
            bottomPadding: Math.round(8 * screen.s)
            text: screen.rows.length > 0 ? "À suivre" : "Rien à suivre"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(36 * screen.s)
        }
        Repeater {
            model: screen.rows

            TrackRow {
                required property var modelData
                required property int index
                objectName: "queue-" + index
                width: screen.width
                s: screen.s
                store: screen.store
                thumb: true
                row: modelData
                onTapped: r => screen.more(r)
                onHeld: r => screen.more(r)
            }
        }
    }
}
