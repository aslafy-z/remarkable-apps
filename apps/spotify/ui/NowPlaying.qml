pragma ComponentBehavior: Bound
import QtQuick 2.15

// Lecture: the cover, the track, its artist and album, the progress, then
// the queue. Taps on the title, artist or album open them; controls are in
// the rail.
Item {
    id: np

    property real s: 1
    // Backend nowPlaying, or null when nothing plays.
    property var player: null
    property bool loaded: false
    // Shown when nothing plays.
    property string message: ""
    property var queue: []

    signal titleTapped
    signal artistTapped
    signal albumTapped
    signal queueTapped(var row)

    function clock(sec) {
        const m = Math.floor(sec / 60);
        const r = sec % 60;
        return m + ":" + (r < 10 ? "0" : "") + r;
    }

    Column {
        anchors.centerIn: parent
        width: parent.width - Math.round(120 * np.s)
        spacing: Math.round(28 * np.s)
        visible: np.loaded && np.player === null

        Text {
            objectName: "idleText"
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: np.message
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(40 * np.s)
        }
        Text {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            text: "Ou choisis un appareil avec « Appareils »."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * np.s)
        }
    }

    Text {
        anchors.centerIn: parent
        visible: !np.loaded
        text: "Chargement…"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(32 * np.s)
    }

    Item {
        id: playing
        anchors.fill: parent
        visible: np.player !== null

        Rectangle {
            id: frame
            x: Math.round(32 * np.s)
            y: Math.round(32 * np.s)
            width: Math.round(440 * np.s)
            height: width
            border.color: "black"
            border.width: Math.max(1, Math.round(2 * np.s))

            Image {
                id: art
                objectName: "cover"
                anchors.fill: parent
                anchors.margins: parent.border.width
                asynchronous: true
                fillMode: Image.PreserveAspectFit
                sourceSize.width: Math.round(440 * np.s)
                source: np.player && np.player.cover ? np.player.cover : ""
            }

            Text {
                anchors.centerIn: parent
                visible: art.status !== Image.Ready
                text: art.status === Image.Loading ? "…" : "Pochette"
                color: "#808080"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(28 * np.s)
            }
        }

        Column {
            anchors.left: frame.right
            anchors.leftMargin: Math.round(36 * np.s)
            anchors.right: parent.right
            anchors.rightMargin: Math.round(32 * np.s)
            y: frame.y
            spacing: Math.round(14 * np.s)

            Text {
                objectName: "trackTitle"
                width: parent.width
                wrapMode: Text.Wrap
                maximumLineCount: 3
                elide: Text.ElideRight
                textFormat: Text.PlainText
                text: np.player ? np.player.title : ""
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(42 * np.s)

                TapArea {
                    anchors.fill: parent
                    onTapped: np.titleTapped()
                }
            }
            Text {
                objectName: "trackArtist"
                width: parent.width
                wrapMode: Text.Wrap
                maximumLineCount: 2
                elide: Text.ElideRight
                textFormat: Text.PlainText
                text: np.player ? np.player.artist : ""
                font.family: "Noto Sans"
                font.underline: !!(np.player && np.player.artistId)
                font.pixelSize: Math.round(32 * np.s)

                TapArea {
                    anchors.fill: parent
                    onTapped: np.artistTapped()
                }
            }
            Text {
                objectName: "trackAlbum"
                width: parent.width
                wrapMode: Text.Wrap
                maximumLineCount: 2
                elide: Text.ElideRight
                textFormat: Text.PlainText
                text: np.player ? np.player.album : ""
                color: "#404040"
                font.family: "Noto Sans"
                font.underline: !!(np.player && np.player.albumId)
                font.pixelSize: Math.round(28 * np.s)

                TapArea {
                    anchors.fill: parent
                    onTapped: np.albumTapped()
                }
            }

            Item {
                width: 1
                height: Math.round(12 * np.s)
            }

            Rectangle {
                width: parent.width
                height: Math.round(14 * np.s)
                border.color: "black"
                border.width: Math.max(1, Math.round(2 * np.s))

                Rectangle {
                    objectName: "progressFill"
                    height: parent.height
                    width: np.player && np.player.duration > 0 ? Math.round(parent.width * Math.min(1, np.player.progress / np.player.duration)) : 0
                    color: "black"
                }
            }
            Text {
                objectName: "progressText"
                text: np.player ? np.clock(np.player.progress) + " / " + np.clock(np.player.duration) : ""
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * np.s)
            }
            Text {
                objectName: "modesText"
                width: parent.width
                wrapMode: Text.Wrap
                text: {
                    if (!np.player)
                        return "";
                    const parts = [np.player.playing ? "En lecture" : "En pause"];
                    if (np.player.shuffle)
                        parts.push("aléatoire");
                    if (np.player.repeat === "context")
                        parts.push("répète tout");
                    else if (np.player.repeat === "track")
                        parts.push("répète le titre");
                    if (np.player.volume >= 0)
                        parts.push("volume " + np.player.volume + " %");
                    return parts.join(" · ");
                }
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * np.s)
            }
        }

        Text {
            id: nextTitle
            x: Math.round(32 * np.s)
            y: frame.y + frame.height + Math.round(40 * np.s)
            text: np.queue.length > 0 ? "À suivre" : "File d'attente vide"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(30 * np.s)
        }

        RowList {
            objectName: "queueList"
            anchors.top: nextTitle.bottom
            anchors.topMargin: Math.round(8 * np.s)
            anchors.bottom: parent.bottom
            width: parent.width
            s: np.s
            rows: np.queue
            onTapped: row => np.queueTapped(row)
            onHeld: row => np.queueTapped(row)
        }
    }
}
