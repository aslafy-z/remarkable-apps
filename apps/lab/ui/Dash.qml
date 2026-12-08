import QtQuick 2.15
import "Look.js" as L

// Home page: the incident briefing on top, then one block per source in
// two columns. A block shows a headline figure, a caption and up to four
// lines; a tap opens its section.
Item {
    id: dash
    property real u: 1
    property var cards: []
    // The incident briefing, or null; and per incident the row a tap opens.
    property var brief: null
    property var briefTargets: []
    property bool loading: false
    signal go(string section, string tab)
    signal opened(var target)

    readonly property real pad: 24 * u
    readonly property real gap: 0
    readonly property int rows: Math.max(1, Math.ceil(cards.length / 2))
    readonly property real cellW: (width - 2 * pad) / 2
    readonly property real briefH: briefing.visible ? briefing.height + 12 * u : 0
    readonly property real cellH: (height - pad - briefH) / 3

    Brief {
        id: briefing
        objectName: "brief"
        x: dash.pad
        y: 16 * dash.u
        width: parent.width - 2 * dash.pad
        u: dash.u
        model: dash.brief
        targets: dash.briefTargets
        onOpened: target => dash.opened(target)
    }

    Text {
        textFormat: Text.PlainText
        x: dash.pad
        y: dash.pad
        visible: dash.cards.length === 0
        text: dash.loading ? "Loading…" : "Nothing yet."
        color: "black"
        font.family: "Noto Serif"
        font.italic: true
        font.pixelSize: 26 * dash.u
    }

    Repeater {
        model: dash.cards
        Item {
            id: card
            readonly property var c: modelData
            objectName: "card" + index
            x: dash.pad + (index % 2) * dash.cellW
            y: dash.briefH + Math.floor(index / 2) * dash.cellH
            width: dash.cellW
            height: dash.cellH
            clip: true

            Rectangle { width: parent.width; height: 3 * dash.u; color: "black" }
            Rectangle {
                visible: index % 2 === 1
                width: 2 * dash.u
                height: parent.height
                color: "black"
            }
            Item {
                x: (index % 2 === 1 ? 26 : 0) * dash.u
                width: parent.width - x - 24 * dash.u
                height: parent.height

                Text {
                    textFormat: Text.PlainText
                    id: label
                    y: 22 * dash.u
                    text: card.c.label.toUpperCase()
                    color: "#333"
                    font.family: "Noto Mono"
                    font.pixelSize: 17 * dash.u
                    font.letterSpacing: 2 * dash.u
                }
                Rectangle {
                    visible: card.c.alarm
                    anchors.left: label.right
                    anchors.leftMargin: 14 * dash.u
                    anchors.verticalCenter: label.verticalCenter
                    width: 16 * dash.u
                    height: 16 * dash.u
                    color: "black"
                }
                Text {
                    textFormat: Text.PlainText
                    anchors.right: parent.right
                    anchors.baseline: label.baseline
                    visible: !!card.c.synced
                    text: String(card.c.synced || "").toUpperCase()
                    color: String(card.c.synced || "").indexOf("hors") === 0 ? "black" : "#555"
                    font.family: "Noto Mono"
                    font.bold: String(card.c.synced || "").indexOf("hors") === 0
                    font.pixelSize: 15 * dash.u
                    font.letterSpacing: 1 * dash.u
                }
                Text {
                    textFormat: Text.PlainText
                    id: value
                    y: 52 * dash.u
                    width: parent.width
                    elide: Text.ElideRight
                    text: card.c.value
                    color: "black"
                    font.family: "Noto Serif"
                    font.bold: true
                    font.pixelSize: (card.c.value.length > 8 ? 46 : 64) * dash.u
                }
                Text {
                    textFormat: Text.PlainText
                    id: caption
                    anchors.top: value.bottom
                    anchors.topMargin: 2 * dash.u
                    width: parent.width
                    wrapMode: Text.Wrap
                    maximumLineCount: 3
                    elide: Text.ElideRight
                    text: card.c.caption
                    color: "#222"
                    font.family: "Noto Sans"
                    font.pixelSize: 21 * dash.u
                }
                Column {
                    anchors.top: caption.bottom
                    anchors.topMargin: 16 * dash.u
                    width: parent.width
                    Repeater {
                        model: card.c.lines
                        Item {
                            width: parent.width
                            height: 48 * dash.u
                            Rectangle { width: parent.width; height: 1; color: "#999" }
                            Text {
                                textFormat: Text.PlainText
                                anchors.verticalCenter: parent.verticalCenter
                                width: parent.width - chip.width - 14 * dash.u
                                elide: Text.ElideRight
                                text: modelData[0]
                                color: "black"
                                font.family: "Noto Sans"
                                font.pixelSize: 20 * dash.u
                            }
                            Tag {
                                id: chip
                                unit: dash.u
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                width: Math.min(implicitWidth, parent.width * 0.45)
                                label: modelData[1]
                                loud: L.isAlarming(label)
                            }
                        }
                    }
                }
            }
            Touch {
                anchors.fill: parent
                unit: dash.u
                onTapped: dash.go(card.c.section, card.c.tab)
            }
        }
    }
}
