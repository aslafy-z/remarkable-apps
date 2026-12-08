import QtQuick 2.15

// The bar above the tabs on every screen: cover, title and artist, the
// device button, the heart and play/pause. A tap on it opens Now Playing.
Rectangle {
    id: mini

    property real s: 1
    property var store: null
    // Backend nowPlaying, or null.
    property var player: null
    property bool loaded: false

    signal opened
    signal devices
    signal like
    signal toggle

    height: Math.round(128 * s)
    radius: Math.round(16 * s)
    color: area.armed ? "#d8d8d8" : "white"
    border.color: "black"
    border.width: Math.max(1, Math.round(3 * s))

    Cover {
        id: thumb
        x: Math.round(16 * mini.s)
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(96 * mini.s)
        height: width
        visible: mini.player !== null
        store: mini.store
        url: mini.player ? (mini.player.cover || "") : ""
    }

    Column {
        anchors.left: mini.player ? thumb.right : parent.left
        anchors.leftMargin: Math.round(24 * mini.s)
        anchors.right: buttons.left
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(2 * mini.s)

        Text {
            objectName: "miniTitle"
            width: parent.width
            text: mini.player ? mini.player.title : (mini.loaded ? "Rien ne joue" : "…")
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(28 * mini.s)
        }
        Text {
            width: parent.width
            text: mini.player ? mini.player.artist + (mini.player.device ? " · " + mini.player.device : "") : (mini.loaded ? "Ouvre Spotify sur le téléphone" : "")
            elide: Text.ElideRight
            textFormat: Text.PlainText
            color: "#505050"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * mini.s)
        }
    }

    TapArea {
        id: area
        anchors.left: parent.left
        anchors.right: buttons.left
        height: parent.height
        slop: Math.round(40 * mini.s)
        onTapped: mini.opened()
    }

    Row {
        id: buttons
        anchors.right: parent.right
        anchors.rightMargin: Math.round(12 * mini.s)
        anchors.verticalCenter: parent.verticalCenter

        IconButton {
            objectName: "miniDevices"
            s: mini.s
            icon: "devices"
            iconSize: 44 * mini.s
            onClicked: mini.devices()
        }
        IconButton {
            objectName: "miniHeart"
            s: mini.s
            icon: "heart"
            iconSize: 44 * mini.s
            on: mini.player !== null && mini.player.liked === true
            enabled: mini.player !== null
            onClicked: mini.like()
        }
        IconButton {
            objectName: "miniPlay"
            s: mini.s
            icon: mini.player && mini.player.playing ? "pause" : "play"
            iconSize: 48 * mini.s
            enabled: mini.player !== null
            onClicked: mini.toggle()
        }
    }
}
