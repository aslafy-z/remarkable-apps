pragma ComponentBehavior: Bound
import QtQuick 2.15

// Accueil, Rechercher, Bibliothèque along the bottom edge.
Rectangle {
    id: bar

    property real s: 1
    property string current: "home"

    signal picked(string tab)

    height: Math.round(136 * s)
    color: "white"

    Rectangle {
        width: parent.width
        height: Math.max(1, Math.round(2 * bar.s))
        color: "#a0a0a0"
    }

    Row {
        anchors.fill: parent

        Repeater {
            model: [["home", "Accueil"], ["search", "Rechercher"], ["library", "Bibliothèque"]]

            Item {
                id: tab

                required property var modelData
                readonly property bool on: bar.current === modelData[0]

                objectName: "tab-" + modelData[0]
                width: bar.width / 3
                height: bar.height

                Column {
                    anchors.centerIn: parent
                    spacing: Math.round(6 * bar.s)

                    Icon {
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: Math.round(52 * bar.s)
                        height: width
                        name: tab.modelData[0]
                        filled: tab.on
                        stroke: tab.on ? 2.5 : 2
                    }
                    Text {
                        anchors.horizontalCenter: parent.horizontalCenter
                        text: tab.modelData[1]
                        color: tab.on ? "black" : "#505050"
                        font.family: "Noto Sans"
                        font.bold: tab.on
                        font.pixelSize: Math.round(24 * bar.s)
                    }
                }

                TapArea {
                    anchors.fill: parent
                    slop: Math.round(40 * bar.s)
                    onTapped: bar.picked(tab.modelData[0])
                }
            }
        }
    }
}
