import QtQuick 2.15

// One playing card, drawn for 16-grey e-ink. Black suits: white face, solid
// pips. Red suits: grey face, hollow pips, so the colour reads from two cues.
// The index (rank and pip on one line) sits in the top band, which is all
// that shows of a card covered in a column.
Item {
    id: card

    // Layout scale, see Main.qml.
    property real s: 1
    property int rank: 1
    property int suit: 0
    property bool faceUp: false
    // Spider: part of a same-suit run, marked by a bar on the left edge.
    property bool inRun: false

    readonly property bool red: (suit & 1) === 1
    readonly property int line: Math.max(2, Math.round(3 * s))
    readonly property int indexSize: Math.max(24, Math.min(Math.round(40 * s), Math.round(width * 0.27)))
    readonly property var names: ["", "A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "V", "D", "R"]

    Rectangle {
        anchors.fill: parent
        radius: Math.round(9 * card.s)
        color: !card.faceUp ? "black" : (card.red ? "#cccccc" : "white")
        border.color: "black"
        border.width: card.line
    }

    // Back: plain black with a white inner frame; no fine pattern, which
    // turns to noise on the thin strips of a column.
    Rectangle {
        visible: !card.faceUp
        anchors.fill: parent
        anchors.margins: Math.round(9 * card.s)
        radius: Math.round(5 * card.s)
        color: "transparent"
        border.color: "white"
        border.width: card.line
    }

    Rectangle {
        visible: card.faceUp && card.inRun
        x: card.line
        y: Math.round(8 * card.s)
        width: Math.round(7 * card.s)
        height: card.height - Math.round(16 * card.s)
        color: "black"
    }

    Row {
        visible: card.faceUp
        x: Math.round(14 * card.s)
        y: Math.round(4 * card.s)
        spacing: Math.round(3 * card.s)

        Text {
            text: card.names[card.rank]
            color: "black"
            font.family: "Noto Sans"
            font.bold: true
            font.pixelSize: card.indexSize
            font.letterSpacing: card.rank === 10 ? -Math.round(2 * card.s) : 0
        }
        Pip {
            anchors.verticalCenter: parent.verticalCenter
            size: Math.round(card.indexSize * 0.92)
            suit: card.suit
        }
    }

    // Centre: a large pip, with the letter for the court cards.
    Column {
        visible: card.faceUp
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.verticalCenter: parent.verticalCenter
        anchors.verticalCenterOffset: Math.round(card.indexSize * 0.45)
        spacing: 0

        Text {
            visible: card.rank > 10
            anchors.horizontalCenter: parent.horizontalCenter
            text: card.names[card.rank]
            color: "black"
            font.family: "Noto Serif"
            font.bold: true
            font.pixelSize: Math.round(card.width * 0.36)
        }
        Pip {
            anchors.horizontalCenter: parent.horizontalCenter
            size: Math.round(card.width * (card.rank > 10 ? 0.26 : (card.rank === 1 ? 0.56 : 0.44)))
            suit: card.suit
        }
    }
}
