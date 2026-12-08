import QtQuick 2.15

// Full-screen Now Playing: context, big cover, title and artist with the
// heart, progress, the transport row, then devices and queue buttons.
Rectangle {
    id: screen

    property real s: 1
    property var store: null
    property var player: null
    property bool loaded: false

    signal closed
    signal more
    signal like
    signal control(string act, string val)
    signal devices
    signal queue
    signal artist
    signal album

    color: "white"

    function clock(sec) {
        const m = Math.floor(sec / 60);
        const r = sec % 60;
        return m + ":" + (r < 10 ? "0" : "") + r;
    }

    function ctxLabel() {
        const c = player ? player.ctx || "" : "";
        if (c.indexOf(":collection") > 0)
            return "LECTURE DEPUIS TA BIBLIOTHÈQUE";
        if (c.indexOf("spotify:playlist:") === 0)
            return "LECTURE DEPUIS LA PLAYLIST";
        if (c.indexOf("spotify:artist:") === 0)
            return "LECTURE DEPUIS L'ARTISTE";
        if (c.indexOf("spotify:album:") === 0)
            return "LECTURE DEPUIS L'ALBUM";
        return "EN LECTURE";
    }

    // Swallows taps aimed at the page underneath.
    MouseArea {
        anchors.fill: parent
    }

    Item {
        id: topBar
        width: parent.width
        height: Math.round(136 * screen.s)

        IconButton {
            objectName: "nowClose"
            x: Math.round(16 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: "down"
            onClicked: screen.closed()
        }
        Column {
            anchors.centerIn: parent
            width: parent.width - Math.round(320 * screen.s)

            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: screen.ctxLabel()
                font.family: "Noto Sans"
                font.pixelSize: Math.round(20 * screen.s)
                font.letterSpacing: Math.round(2 * screen.s)
            }
            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                text: screen.player ? screen.player.ctxName || "" : ""
                elide: Text.ElideRight
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(26 * screen.s)
            }
        }
        IconButton {
            objectName: "nowMore"
            anchors.right: parent.right
            anchors.rightMargin: Math.round(16 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: "more"
            enabled: screen.player !== null
            onClicked: screen.more()
        }
    }

    Cover {
        id: art
        objectName: "nowCover"
        anchors.top: topBar.bottom
        anchors.topMargin: Math.round(24 * screen.s)
        anchors.horizontalCenter: parent.horizontalCenter
        width: Math.round(1000 * screen.s)
        height: width
        store: screen.store
        url: screen.player ? (screen.player.img || screen.player.cover || "") : ""
    }

    Text {
        anchors.centerIn: art
        visible: screen.loaded && screen.player === null
        width: art.width - Math.round(80 * screen.s)
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        text: "Rien ne joue : ouvre Spotify sur le téléphone, ou choisis un appareil."
        font.family: "Noto Sans"
        font.bold: true
        font.pixelSize: Math.round(36 * screen.s)
    }

    Item {
        id: titles
        anchors.top: art.bottom
        anchors.topMargin: Math.round(40 * screen.s)
        x: Math.round(72 * screen.s)
        width: parent.width - 2 * x
        height: Math.round(120 * screen.s)

        Column {
            anchors.left: parent.left
            anchors.right: heart.left
            anchors.verticalCenter: parent.verticalCenter

            Text {
                objectName: "nowTitle"
                width: parent.width
                text: screen.player ? screen.player.title : ""
                elide: Text.ElideRight
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(48 * screen.s)

                TapArea {
                    anchors.fill: parent
                    onTapped: screen.album()
                }
            }
            Text {
                objectName: "nowArtist"
                width: parent.width
                text: screen.player ? screen.player.artist : ""
                elide: Text.ElideRight
                textFormat: Text.PlainText
                color: "#404040"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(32 * screen.s)

                TapArea {
                    anchors.fill: parent
                    onTapped: screen.artist()
                }
            }
        }
        IconButton {
            id: heart
            objectName: "nowHeart"
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: "heart"
            iconSize: 56 * screen.s
            on: screen.player !== null && screen.player.liked === true
            enabled: screen.player !== null
            onClicked: screen.like()
        }
    }

    Item {
        id: progress
        anchors.top: titles.bottom
        anchors.topMargin: Math.round(24 * screen.s)
        x: titles.x
        width: titles.width
        height: Math.round(72 * screen.s)

        Rectangle {
            id: track
            width: parent.width
            height: Math.round(8 * screen.s)
            radius: height / 2
            color: "#c0c0c0"

            Rectangle {
                objectName: "nowProgress"
                height: parent.height
                radius: height / 2
                width: screen.player && screen.player.duration > 0 ? parent.width * Math.min(1, screen.player.progress / screen.player.duration) : 0
                color: "black"
            }
            Rectangle {
                visible: screen.player !== null
                x: (screen.player && screen.player.duration > 0 ? parent.width * Math.min(1, screen.player.progress / screen.player.duration) : 0) - width / 2
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(24 * screen.s)
                height: width
                radius: width / 2
                color: "black"
            }
        }
        Text {
            anchors.left: parent.left
            anchors.bottom: parent.bottom
            text: screen.player ? screen.clock(screen.player.progress) : ""
            color: "#404040"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * screen.s)
        }
        Text {
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            text: screen.player ? "-" + screen.clock(Math.max(0, screen.player.duration - screen.player.progress)) : ""
            color: "#404040"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(24 * screen.s)
        }
    }

    Item {
        id: transport
        anchors.top: progress.bottom
        anchors.topMargin: Math.round(16 * screen.s)
        x: Math.round(40 * screen.s)
        width: parent.width - 2 * x
        height: Math.round(200 * screen.s)

        IconButton {
            objectName: "nowShuffle"
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: "shuffle"
            iconSize: 56 * screen.s
            on: screen.player !== null && screen.player.shuffle
            enabled: screen.player !== null
            onClicked: screen.control("shuffle", screen.player.shuffle ? "false" : "true")
        }
        IconButton {
            objectName: "nowPrevious"
            anchors.right: play.left
            anchors.rightMargin: Math.round(56 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: "previous"
            iconSize: 80 * screen.s
            enabled: screen.player !== null
            onClicked: screen.control("previous", "")
        }
        IconButton {
            id: play
            objectName: "nowPlay"
            anchors.centerIn: parent
            s: screen.s
            filled: true
            icon: screen.player && screen.player.playing ? "pause" : "play"
            iconSize: 80 * screen.s
            width: Math.round(184 * screen.s)
            enabled: screen.player !== null
            onClicked: screen.control(screen.player.playing ? "pause" : "play", "")
        }
        IconButton {
            objectName: "nowNext"
            anchors.left: play.right
            anchors.leftMargin: Math.round(56 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: "next"
            iconSize: 80 * screen.s
            enabled: screen.player !== null
            onClicked: screen.control("next", "")
        }
        IconButton {
            objectName: "nowRepeat"
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: screen.player && screen.player.repeat === "track" ? "repeat1" : "repeat"
            iconSize: 56 * screen.s
            on: screen.player !== null && screen.player.repeat !== "off"
            enabled: screen.player !== null
            onClicked: {
                const order = ["off", "context", "track"];
                screen.control("repeat", order[(Math.max(0, order.indexOf(screen.player.repeat)) + 1) % 3]);
            }
        }
    }

    Item {
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(24 * screen.s)
        x: Math.round(40 * screen.s)
        width: parent.width - 2 * x
        height: Math.round(96 * screen.s)

        Rectangle {
            objectName: "nowDevices"
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            width: devRow.width + Math.round(40 * screen.s)
            height: Math.round(80 * screen.s)
            radius: height / 2
            color: devArea.armed ? "#d0d0d0" : "white"
            border.color: "#808080"
            border.width: 1

            Row {
                id: devRow
                anchors.centerIn: parent
                spacing: Math.round(14 * screen.s)

                Icon {
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(40 * screen.s)
                    height: width
                    name: "devices"
                }
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: screen.player && screen.player.device ? screen.player.device : "Appareils"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(26 * screen.s)
                }
            }
            TapArea {
                id: devArea
                anchors.fill: parent
                onTapped: screen.devices()
            }
        }
        IconButton {
            objectName: "nowQueue"
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: "queue"
            onClicked: screen.queue()
        }
    }
}
