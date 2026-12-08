pragma ComponentBehavior: Bound
import QtQuick 2.15

// An artist: wide picture, the name in big type, Suivre / Abonné, shuffle
// and play, the newest release with its tracks (Spotify no longer gives
// popular tracks), the discography, and "Les fans aiment aussi".
Item {
    id: screen

    property real s: 1
    property var store: null
    // Backend artist event plus "similar" rows, or a stub while loading.
    property var info: null
    property string playingUri: ""
    property string disco: "albums"

    signal back
    signal open(var row)
    signal more(var row)
    signal play(bool shuffle)
    signal follow

    function turn(n) {
        return paged.turn(n);
    }

    function swipeH(x, y, dir) {
        for (const sh of [discoShelf, fansShelf]) {
            if (!sh.visible)
                continue;
            const p = sh.mapFromItem(screen, x, y);
            if (p.y >= 0 && p.y <= sh.height)
                return sh.turn(dir);
        }
        return false;
    }

    function reset() {
        paged.reset();
        disco = "albums";
    }

    Header {
        id: header
        width: parent.width
        s: screen.s
        title: paged.offset > 0 && screen.info ? screen.info.name || "" : ""
        onBackClicked: screen.back()
    }

    Paged {
        id: paged
        objectName: "artistPaged"
        anchors.top: header.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        s: screen.s

        Item {
            width: screen.width
            height: Math.round(480 * screen.s)

            Cover {
                objectName: "artistImage"
                anchors.fill: parent
                store: screen.store
                url: screen.info && screen.info.img ? screen.info.img : ""
                glyph: "artist"
            }
        }

        Text {
            objectName: "artistName"
            x: Math.round(40 * screen.s)
            width: screen.width - 2 * x
            topPadding: Math.round(16 * screen.s)
            text: screen.info ? screen.info.name || "" : ""
            wrapMode: Text.Wrap
            maximumLineCount: 2
            elide: Text.ElideRight
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(84 * screen.s)
        }

        Item {
            width: screen.width
            height: Math.round(168 * screen.s)

            Row {
                x: Math.round(40 * screen.s)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(16 * screen.s)

                Pill {
                    objectName: "followButton"
                    anchors.verticalCenter: parent.verticalCenter
                    s: screen.s
                    text: screen.info && screen.info.followed ? "Abonné" : "Suivre"
                    onClicked: screen.follow()
                }
                IconButton {
                    objectName: "artistMore"
                    s: screen.s
                    icon: "more"
                    onClicked: screen.more(null)
                }
            }
            Row {
                anchors.right: parent.right
                anchors.rightMargin: Math.round(40 * screen.s)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(24 * screen.s)

                IconButton {
                    objectName: "artistShuffle"
                    anchors.verticalCenter: parent.verticalCenter
                    s: screen.s
                    icon: "shuffle"
                    iconSize: 56 * screen.s
                    onClicked: screen.play(true)
                }
                IconButton {
                    objectName: "artistPlay"
                    s: screen.s
                    filled: true
                    icon: "play"
                    iconSize: 64 * screen.s
                    width: Math.round(136 * screen.s)
                    onClicked: screen.play(false)
                }
            }
        }

        // Newest release.
        Text {
            visible: screen.info !== null && !!screen.info.latest
            x: Math.round(40 * screen.s)
            bottomPadding: Math.round(12 * screen.s)
            text: "Dernière sortie"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(38 * screen.s)
        }
        ListRow {
            objectName: "latestRelease"
            visible: screen.info !== null && !!screen.info.latest
            width: screen.width
            s: screen.s
            store: screen.store
            row: screen.info && screen.info.latest ? screen.info.latest : ({})
            onTapped: r => screen.open(r)
            onHeld: r => screen.more(r)
        }
        Repeater {
            model: screen.info && screen.info.latestRows ? screen.info.latestRows.slice(0, 5) : []

            TrackRow {
                required property var modelData
                required property int index
                objectName: "latest-" + index
                width: screen.width
                s: screen.s
                store: screen.store
                row: modelData
                number: modelData.n || index + 1
                current: modelData.uri === screen.playingUri
                onTapped: r => screen.open(r)
                onHeld: r => screen.more(r)
            }
        }

        Item {
            width: 1
            height: Math.round(24 * screen.s)
        }

        Text {
            visible: screen.info !== null && (screen.info.albums || []).length + (screen.info.singles || []).length > 0
            x: Math.round(40 * screen.s)
            text: "Discographie"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(38 * screen.s)
        }
        Row {
            visible: screen.info !== null && (screen.info.albums || []).length + (screen.info.singles || []).length > 0
            x: Math.round(40 * screen.s)
            topPadding: Math.round(16 * screen.s)
            spacing: Math.round(16 * screen.s)

            Pill {
                objectName: "discoAlbums"
                s: screen.s
                text: "Albums"
                selected: screen.disco === "albums"
                onClicked: screen.disco = "albums"
            }
            Pill {
                objectName: "discoSingles"
                s: screen.s
                text: "Singles et EP"
                selected: screen.disco === "singles"
                onClicked: screen.disco = "singles"
            }
        }
        Shelf {
            id: discoShelf
            objectName: "discoShelf"
            width: screen.width
            s: screen.s
            store: screen.store
            title: ""
            rows: screen.info ? (screen.disco === "albums" ? screen.info.albums || [] : screen.info.singles || []) : []
            onTapped: r => screen.open(r)
            onHeld: r => screen.more(r)
        }

        Shelf {
            id: fansShelf
            objectName: "fansShelf"
            width: screen.width
            s: screen.s
            store: screen.store
            title: "Les fans aiment aussi"
            rows: screen.info && screen.info.similar ? screen.info.similar : []
            onTapped: r => screen.open(r)
            onHeld: r => screen.more(r)
        }
        Text {
            visible: screen.info !== null && screen.info.similar === undefined && !screen.info.loading
            x: Math.round(40 * screen.s)
            topPadding: Math.round(12 * screen.s)
            text: "Recherche des artistes proches…"
            color: "#505050"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * screen.s)
        }

        Item {
            width: 1
            height: Math.round(60 * screen.s)
        }
    }

    Text {
        anchors.centerIn: parent
        visible: screen.info !== null && screen.info.loading === true
        text: "Chargement…"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(32 * screen.s)
    }
}
