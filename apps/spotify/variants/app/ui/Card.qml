import QtQuick 2.15

// A square card of a shelf: cover (round for an artist), title, and one
// line under it.
Item {
    id: card

    property real s: 1
    property var store: null
    property var row: ({})

    readonly property bool artist: row.k === "artist"

    signal tapped(var row)
    signal held(var row)

    height: pic.height + texts.height + Math.round(16 * s)

    Cover {
        id: pic
        width: card.width
        height: card.width
        store: card.store
        url: card.row.img || ""
        round: card.artist
        tile: card.row.k === "liked"
        glyph: card.artist ? "artist" : (card.row.k === "album" ? "album" : "note")
    }

    Rectangle {
        anchors.fill: pic
        color: "transparent"
        radius: card.artist ? width / 2 : 0
        border.color: "black"
        border.width: area.armed ? Math.round(6 * card.s) : 0
    }

    Column {
        id: texts
        anchors.top: pic.bottom
        anchors.topMargin: Math.round(12 * card.s)
        width: card.width

        Text {
            width: parent.width
            horizontalAlignment: card.artist ? Text.AlignHCenter : Text.AlignLeft
            text: card.row.t || ""
            elide: Text.ElideRight
            maximumLineCount: card.artist ? 1 : 2
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(26 * card.s)
        }
        Text {
            width: parent.width
            horizontalAlignment: card.artist ? Text.AlignHCenter : Text.AlignLeft
            visible: text !== ""
            text: card.row.s || ""
            elide: Text.ElideRight
            maximumLineCount: 2
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            color: "#505050"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(22 * card.s)
        }
    }

    TapArea {
        id: area
        anchors.fill: parent
        slop: Math.round(40 * card.s)
        onTapped: card.tapped(card.row)
        onHeld: card.held(card.row)
    }
}
