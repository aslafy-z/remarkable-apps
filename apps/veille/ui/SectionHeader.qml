import QtQuick 2.15

// Section header in a list, 56 px: uppercase label, a count on the right,
// a thick rule. Tappable when it opens the section.
Item {
    id: sh

    property real s: 1
    property string label: ""
    property string count: ""
    property bool tappable: true

    signal tapped
    signal swiped(string direction)

    height: Math.round(56 * s)

    Text {
        x: Math.round(36 * sh.s)
        y: Math.round(14 * sh.s)
        text: sh.label.toUpperCase()
        textFormat: Text.PlainText
        font.family: "Noto Sans"
        font.bold: true
        font.letterSpacing: Math.round(2 * sh.s)
        font.pixelSize: Math.round(24 * sh.s)
    }

    Text {
        x: Math.round(36 * sh.s)
        width: Math.round(1144 * sh.s)
        y: Math.round(18 * sh.s)
        horizontalAlignment: Text.AlignRight
        text: sh.count
        textFormat: Text.PlainText
        color: "#555555"
        font.family: "Noto Sans"
        font.pixelSize: Math.round(21 * sh.s)
    }

    Rectangle {
        x: Math.round(36 * sh.s)
        y: Math.round(53 * sh.s)
        width: Math.round(1144 * sh.s)
        height: Math.max(2, Math.round(3 * sh.s))
        color: "black"
    }

    TapArea {
        anchors.fill: parent
        s: sh.s
        onTapped: if (sh.tappable) sh.tapped()
        onSwiped: direction => sh.swiped(direction)
    }
}
