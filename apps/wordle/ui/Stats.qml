pragma ComponentBehavior: Bound

import QtQuick 2.15

// Statistics of one language: counters, then one bar per number of tries.
Item {
    id: view

    property real s: 1
    property var stats: ({})
    property int streak: 0
    property string title: ""

    readonly property var dist: stats.dist || [0, 0, 0, 0, 0, 0]
    readonly property int most: Math.max(1, Math.max.apply(null, dist))

    Column {
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.top: parent.top
        anchors.topMargin: Math.round(40 * view.s)
        width: Math.min(parent.width, Math.round(1000 * view.s))
        spacing: Math.round(40 * view.s)

        Text {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: view.title
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(48 * view.s)
        }

        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: Math.round(30 * view.s)
            Repeater {
                model: [
                    [view.stats.played || 0, "parties"],
                    [view.stats.played ? Math.round(100 * view.stats.won / view.stats.played) : 0, "% gagnées"],
                    [view.streak, "série"],
                    [view.stats.best || 0, "meilleure série"]
                ]
                Column {
                    required property var modelData
                    width: Math.round(200 * view.s)
                    Text {
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        text: parent.modelData[0]
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(80 * view.s)
                    }
                    Text {
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        text: parent.modelData[1]
                        wrapMode: Text.WordWrap
                        font.family: "Noto Sans"
                        font.pixelSize: Math.round(28 * view.s)
                    }
                }
            }
        }

        Text {
            text: "Coups pour trouver"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: Math.round(34 * view.s)
        }

        Column {
            width: parent.width
            spacing: Math.round(16 * view.s)
            Repeater {
                model: 6
                Row {
                    id: bar
                    required property int index
                    spacing: Math.round(20 * view.s)
                    Text {
                        width: Math.round(40 * view.s)
                        anchors.verticalCenter: parent.verticalCenter
                        text: bar.index + 1
                        font.family: "Noto Sans"
                        font.bold: true
                        font.pixelSize: Math.round(36 * view.s)
                    }
                    Rectangle {
                        height: Math.round(64 * view.s)
                        width: Math.max(Math.round(70 * view.s), (view.width - Math.round(100 * view.s)) * 0.85 * view.dist[bar.index] / view.most)
                        color: view.dist[bar.index] ? "black" : "white"
                        border.color: "black"
                        border.width: Math.max(1, Math.round(2 * view.s))
                        Text {
                            anchors.right: parent.right
                            anchors.rightMargin: Math.round(18 * view.s)
                            anchors.verticalCenter: parent.verticalCenter
                            text: view.dist[bar.index]
                            color: view.dist[bar.index] ? "white" : "black"
                            font.family: "Noto Sans"
                            font.bold: true
                            font.pixelSize: Math.round(32 * view.s)
                        }
                    }
                }
            }
        }

        Text {
            width: parent.width
            wrapMode: Text.WordWrap
            color: "#555555"
            text: "La série compte les mots du jour trouvés des jours qui se suivent."
            font.family: "Noto Sans"
            font.pixelSize: Math.round(26 * view.s)
        }
    }
}
