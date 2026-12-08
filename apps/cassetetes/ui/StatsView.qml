pragma ComponentBehavior: Bound

import QtQuick 2.15
import "logic/game.mjs" as Game

// Stats per genre: for each level the puzzles solved, the record (games
// without hints) and the average time; then the daily puzzles.
Item {
    id: stats

    property var app
    readonly property real s: app.s

    Header {
        id: header
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: parent.top
        app: stats.app
        title: "Statistiques"
    }

    Column {
        anchors.left: parent.left
        anchors.right: rail.left
        anchors.top: header.bottom
        anchors.margins: Math.round(40 * stats.s)
        spacing: Math.round(40 * stats.s)

        Repeater {
            model: Game.GENRES.length
            Column {
                id: block
                required property int index
                readonly property var genre: Game.GENRES[index]
                width: parent.width
                spacing: Math.round(8 * stats.s)

                Text {
                    text: block.genre.name
                    font.family: "Noto Serif"
                    font.bold: true
                    font.pixelSize: Math.round(42 * stats.s)
                }

                Repeater {
                    model: block.genre.levels.length + 1
                    Row {
                        id: line
                        required property int index
                        readonly property bool head: index === 0
                        readonly property var st: head ? null : stats.app.stats[block.genre.key + "/" + block.genre.levels[index - 1].key]
                        readonly property var cols: head ? ["Niveau", "Résolues", "Record", "Moyenne"]
                            : [block.genre.levels[index - 1].name,
                               st ? String(st.solved) : "0",
                               st && st.best ? Game.minutes(st.best) : "-",
                               st && st.solved ? Game.minutes(Math.round(st.total / st.solved)) : "-"]
                        Repeater {
                            model: 4
                            Text {
                                required property int index
                                width: Math.round((index === 0 ? 320 : 230) * stats.s)
                                text: line.cols[index]
                                font.family: "Noto Sans"
                                font.bold: line.head
                                font.pixelSize: Math.round(28 * stats.s)
                            }
                        }
                    }
                }

                Text {
                    readonly property var d: stats.app.stats[block.genre.key + "/daily"]
                    text: "Défis du jour réussis : " + (d ? d.solved + " · série en cours : " + stats.app.streak(block.genre.key) : "0")
                    font.family: "Noto Sans"
                    font.pixelSize: Math.round(28 * stats.s)
                }
            }
        }
    }

    Rail {
        id: rail
        s: stats.s
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom

        RailButton {
            s: stats.s
            text: "Accueil"
            onClicked: stats.app.view = "home"
        }
        RailButton {
            s: stats.s
            text: "Fermer"
            onClicked: {
                stats.app.saveNow();
                stats.app.close();
            }
        }
    }
}
