import QtQuick 2.15

// A library or search row: thumbnail (round for an artist), title, a gray
// line such as "Playlist · sam", and "…" on the right.
Rectangle {
    id: rowItem

    property real s: 1
    property var store: null
    property var row: ({})
    // Grayed title: the row is the one playing.
    property bool current: false
    property bool more: true

    signal tapped(var row)
    signal held(var row)

    height: Math.round(120 * s)
    color: area.armed ? "#d8d8d8" : "white"

    Cover {
        id: thumb
        x: Math.round(32 * rowItem.s)
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(96 * rowItem.s)
        height: width
        store: rowItem.store
        url: rowItem.row.img || ""
        round: rowItem.row.k === "artist"
        tile: rowItem.row.k === "liked"
        glyph: rowItem.row.k === "artist" ? "artist" : (rowItem.row.k === "album" ? "album" : "note")
    }

    Column {
        anchors.left: thumb.right
        anchors.leftMargin: Math.round(24 * rowItem.s)
        anchors.right: dots.left
        anchors.rightMargin: Math.round(8 * rowItem.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(4 * rowItem.s)

        Text {
            width: parent.width
            text: rowItem.row.t || ""
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.underline: rowItem.current
            font.pixelSize: Math.round(30 * rowItem.s)
        }
        Text {
            width: parent.width
            text: rowItem.subtitle()
            elide: Text.ElideRight
            textFormat: Text.PlainText
            color: "#505050"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * rowItem.s)
        }
    }

    function subtitle() {
        const r = row;
        switch (r.k) {
        case "playlist":
            return "Playlist" + (r.s ? " · " + r.s : "") + (r.lk ? " · titres non lisibles" : "");
        case "album":
            // Discography rows already read "2013 · Single".
            return /^\d{4}/.test(r.s || "") ? r.s : "Album · " + (r.s || "");
        case "artist":
            return "Artiste";
        case "liked":
            return "Playlist · " + (r.s || "");
        case "track":
            return "Titre · " + (r.s || "");
        }
        return r.s || "";
    }

    IconButton {
        id: dots
        visible: rowItem.more
        objectName: "rowMore"
        s: rowItem.s
        icon: "more"
        anchors.right: parent.right
        anchors.rightMargin: Math.round(12 * rowItem.s)
        anchors.verticalCenter: parent.verticalCenter
        onClicked: rowItem.held(rowItem.row)
    }

    TapArea {
        id: area
        anchors.left: parent.left
        anchors.right: dots.left
        height: parent.height
        slop: Math.round(40 * rowItem.s)
        onTapped: rowItem.tapped(rowItem.row)
        onHeld: rowItem.held(rowItem.row)
    }
}
