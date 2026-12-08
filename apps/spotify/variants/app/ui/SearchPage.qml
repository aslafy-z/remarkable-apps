pragma ComponentBehavior: Bound
import QtQuick 2.15

// Rechercher: the field, the on-screen keyboard, results grouped by kind
// (ten each, Spotify's limit), and "Parcourir" tiles of the user's top
// artists while the field is empty.
Item {
    id: screen

    property real s: 1
    property var store: null
    property string query: ""
    // Backend search event for the current query, or null.
    property var results: null
    property bool searching: false
    property var browse: []
    property bool keyboard: false
    property string playingUri: ""

    signal edit(string text)
    signal keyboardWanted(bool on)
    signal submit
    signal open(var row)
    signal more(var row)
    signal closeApp

    readonly property var sections: {
        const r = results;
        if (!r)
            return [];
        return [["Artistes", r.artists], ["Titres", r.tracks], ["Albums", r.albums], ["Playlists", r.playlists]].filter(x => x[1] && x[1].length > 0);
    }

    function turn(n) {
        return paged.turn(n);
    }

    function swipeH(x, y, dir) {
        return false;
    }

    Header {
        id: header
        width: parent.width
        s: screen.s
        big: true
        back: false
        title: "Rechercher"
        icon1: "close"
        onIcon1Clicked: screen.closeApp()
    }

    Rectangle {
        id: field
        objectName: "searchField"
        anchors.top: header.bottom
        x: Math.round(32 * screen.s)
        width: parent.width - 2 * x
        height: Math.round(96 * screen.s)
        radius: Math.round(12 * screen.s)
        color: "white"
        border.color: "black"
        border.width: Math.max(2, Math.round(3 * screen.s))

        Icon {
            id: lens
            x: Math.round(24 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(44 * screen.s)
            height: width
            name: "search"
        }
        Text {
            objectName: "searchText"
            anchors.left: lens.right
            anchors.leftMargin: Math.round(20 * screen.s)
            anchors.right: clear.left
            anchors.verticalCenter: parent.verticalCenter
            text: screen.query !== "" ? screen.query + (screen.keyboard ? "|" : "") : "Que souhaitez-vous écouter ?"
            color: screen.query !== "" ? "black" : "#707070"
            elide: Text.ElideLeft
            textFormat: Text.PlainText
            font.family: "Noto Sans"
            font.bold: screen.query !== ""
            font.pixelSize: Math.round(32 * screen.s)
        }
        TapArea {
            anchors.fill: parent
            onTapped: screen.keyboardWanted(true)
        }
        IconButton {
            id: clear
            objectName: "searchClear"
            visible: screen.query !== ""
            anchors.right: parent.right
            anchors.rightMargin: Math.round(8 * screen.s)
            anchors.verticalCenter: parent.verticalCenter
            s: screen.s
            icon: "close"
            iconSize: 36 * screen.s
            onClicked: {
                screen.edit("");
                screen.keyboardWanted(true);
            }
        }
    }

    Paged {
        id: paged
        objectName: "searchPaged"
        anchors.top: field.bottom
        anchors.topMargin: Math.round(16 * screen.s)
        anchors.bottom: screen.keyboard ? keys.top : parent.bottom
        width: parent.width
        s: screen.s

        // Parcourir: top artists as tiles.
        Text {
            visible: screen.query === ""
            x: Math.round(32 * screen.s)
            topPadding: Math.round(16 * screen.s)
            bottomPadding: Math.round(20 * screen.s)
            text: "Parcourir tes artistes"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(36 * screen.s)
        }
        Grid {
            id: tiles
            visible: screen.query === ""
            x: Math.round(32 * screen.s)
            columns: 2
            spacing: Math.round(24 * screen.s)

            Repeater {
                model: screen.query === "" ? screen.browse.slice(0, 12) : []

                Rectangle {
                    id: tileItem

                    required property var modelData
                    required property int index
                    objectName: "browse-" + index
                    width: (screen.width - 2 * Math.round(32 * screen.s) - tiles.spacing) / 2
                    height: Math.round(200 * screen.s)
                    radius: Math.round(12 * screen.s)
                    clip: true
                    color: tileArea.armed ? "#a8a8a8" : (index % 3 === 0 ? "#d0d0d0" : (index % 3 === 1 ? "#e4e4e4" : "#bcbcbc"))

                    Text {
                        x: Math.round(24 * screen.s)
                        y: Math.round(20 * screen.s)
                        width: parent.width * 0.55
                        text: tileItem.modelData.t
                        wrapMode: Text.Wrap
                        maximumLineCount: 3
                        elide: Text.ElideRight
                        textFormat: Text.PlainText
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(32 * screen.s)
                    }
                    Cover {
                        x: parent.width - width * 0.8
                        y: parent.height - height * 0.8
                        width: Math.round(176 * screen.s)
                        height: width
                        rotation: 20
                        store: screen.store
                        url: tileItem.modelData.img || ""
                        glyph: "artist"
                    }
                    TapArea {
                        id: tileArea
                        anchors.fill: parent
                        slop: Math.round(40 * screen.s)
                        onTapped: screen.open(tileItem.modelData)
                    }
                }
            }
        }

        Repeater {
            model: screen.query !== "" ? screen.sections : []

            Column {
                id: section

                required property var modelData
                width: screen.width

                Text {
                    x: Math.round(32 * screen.s)
                    topPadding: Math.round(20 * screen.s)
                    bottomPadding: Math.round(8 * screen.s)
                    text: section.modelData[0]
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(36 * screen.s)
                }
                Repeater {
                    model: section.modelData[1]

                    ListRow {
                        required property var modelData
                        width: screen.width
                        s: screen.s
                        store: screen.store
                        row: modelData
                        current: modelData.uri === screen.playingUri
                        onTapped: r => screen.open(r)
                        onHeld: r => screen.more(r)
                    }
                }
            }
        }

        Text {
            visible: screen.query !== "" && screen.sections.length === 0
            x: Math.round(32 * screen.s)
            width: screen.width - 2 * x
            topPadding: Math.round(60 * screen.s)
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            text: screen.searching || screen.results === null ? "Recherche…" : "Aucun résultat pour « " + screen.query + " »"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(30 * screen.s)
        }
    }

    Keyboard {
        id: keys
        objectName: "keyboard"
        visible: screen.keyboard
        anchors.bottom: parent.bottom
        width: parent.width
        s: screen.s
        onTyped: t => screen.edit(screen.query + t)
        onErased: screen.edit(screen.query.slice(0, -1))
        onSubmitted: {
            screen.keyboardWanted(false);
            screen.submit();
        }
        onHidden: screen.keyboardWanted(false)
    }
}
