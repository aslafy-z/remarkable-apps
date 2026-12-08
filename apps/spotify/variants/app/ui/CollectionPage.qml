pragma ComponentBehavior: Bound
import QtQuick 2.15

// An album, a playlist or Titres likés: big cover, title, owner or artist,
// details, heart, "…", shuffle and the big play button, then the numbered
// tracks with the one playing marked.
Item {
    id: screen

    property real s: 1
    property var store: null
    // "album", "playlist" or "liked".
    property string kind: "album"
    // Backend list event merged with what is known before it arrives:
    // {title, sub, img, meta, liked, ctx, rows, next, note, loading}.
    property var info: null
    property string playingUri: ""
    property string playingCtx: ""
    property bool playing: false

    signal back
    signal open(var row)
    signal more(var row)
    signal play(bool shuffle)
    signal like
    signal pageMore
    signal artist

    function turn(n) {
        return paged.turn(n);
    }

    function swipeH(x, y, dir) {
        return false;
    }

    function reset() {
        paged.reset();
    }

    readonly property bool playingHere: info !== null && !!info.ctx && info.ctx === playingCtx

    Header {
        id: header
        width: parent.width
        s: screen.s
        title: paged.offset > 0 && screen.info ? screen.info.title || "" : ""
        onBackClicked: screen.back()
    }

    Paged {
        id: paged
        objectName: "collectionPaged"
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        s: screen.s
        onReachedEnd: {
            if (screen.info && screen.info.next >= 0 && !screen.info.more)
                screen.pageMore();
        }

        Item {
            width: screen.width
            height: Math.round(600 * screen.s)

            Cover {
                objectName: "bigCover"
                anchors.centerIn: parent
                width: Math.round(560 * screen.s)
                height: width
                store: screen.store
                url: screen.info && screen.info.img ? screen.info.img : ""
                tile: screen.kind === "liked"
                glyph: screen.kind === "album" ? "album" : "note"
            }
        }

        Column {
            x: Math.round(40 * screen.s)
            width: screen.width - 2 * x
            spacing: Math.round(8 * screen.s)

            Text {
                objectName: "collectionTitle"
                width: parent.width
                text: screen.info ? screen.info.title || "" : ""
                wrapMode: Text.Wrap
                maximumLineCount: 2
                elide: Text.ElideRight
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(54 * screen.s)
            }
            Text {
                width: parent.width
                visible: text !== ""
                text: screen.info ? (screen.info.sub || "").split(" · ")[0] : ""
                elide: Text.ElideRight
                textFormat: Text.PlainText
                font.family: "Noto Sans"
                font.bold: true
                font.underline: screen.kind === "album"
                font.pixelSize: Math.round(30 * screen.s)

                TapArea {
                    anchors.fill: parent
                    enabled: screen.kind === "album"
                    onTapped: screen.artist()
                }
            }
            Text {
                width: parent.width
                visible: text !== ""
                text: {
                    const d = screen.info;
                    if (!d)
                        return "";
                    if (screen.kind === "playlist")
                        return d.meta ? "Playlist · " + d.meta : "Playlist";
                    if (screen.kind === "liked")
                        return "Playlist · " + d.total + " titres";
                    return d.meta || "";
                }
                elide: Text.ElideRight
                textFormat: Text.PlainText
                color: "#505050"
                font.family: "Noto Sans"
                font.pixelSize: Math.round(26 * screen.s)
            }
        }

        Item {
            width: screen.width
            height: Math.round(176 * screen.s)

            Row {
                x: Math.round(24 * screen.s)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(8 * screen.s)

                IconButton {
                    objectName: "collectionHeart"
                    visible: screen.kind !== "liked"
                    s: screen.s
                    icon: "heart"
                    iconSize: 52 * screen.s
                    on: screen.info !== null && screen.info.liked === true
                    onClicked: screen.like()
                }
                IconButton {
                    objectName: "collectionMore"
                    visible: screen.kind !== "liked"
                    s: screen.s
                    icon: "more"
                    iconSize: 52 * screen.s
                    onClicked: screen.more(null)
                }
            }
            Row {
                anchors.right: parent.right
                anchors.rightMargin: Math.round(40 * screen.s)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(24 * screen.s)

                IconButton {
                    objectName: "collectionShuffle"
                    anchors.verticalCenter: parent.verticalCenter
                    s: screen.s
                    icon: "shuffle"
                    iconSize: 56 * screen.s
                    onClicked: screen.play(true)
                }
                IconButton {
                    objectName: "collectionPlay"
                    s: screen.s
                    filled: true
                    icon: screen.playingHere && screen.playing ? "pause" : "play"
                    iconSize: 64 * screen.s
                    width: Math.round(136 * screen.s)
                    onClicked: screen.play(false)
                }
            }
        }

        Text {
            visible: screen.info !== null && !!screen.info.note
            x: Math.round(40 * screen.s)
            width: screen.width - 2 * x
            bottomPadding: Math.round(24 * screen.s)
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: screen.info ? screen.info.note || "" : ""
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * screen.s)
        }

        Repeater {
            model: screen.info ? screen.info.rows : []

            TrackRow {
                required property var modelData
                required property int index
                objectName: "track-" + index
                width: screen.width
                s: screen.s
                store: screen.store
                row: modelData
                thumb: screen.kind !== "album"
                number: modelData.n || index + 1
                current: modelData.uri === screen.playingUri
                onTapped: r => screen.open(r)
                onHeld: r => screen.more(r)
            }
        }

        Text {
            visible: screen.info !== null && (screen.info.loading || screen.info.more === true)
            x: Math.round(40 * screen.s)
            topPadding: Math.round(24 * screen.s)
            text: "Chargement…"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(28 * screen.s)
        }

        Item {
            width: 1
            height: Math.round(60 * screen.s)
        }
    }
}
