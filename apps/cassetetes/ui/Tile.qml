import QtQuick 2.15

// One tile of the home page: a level, or the daily puzzle, with its state.
// A game in progress has a thick border; a tile that cannot open yet is
// dimmed.
Rectangle {
    id: tile

    property real s: 1
    property string title: ""
    property string line1: ""
    property string line2: ""
    property bool current: false
    property bool waiting: false

    signal clicked

    width: Math.round(206 * s)
    height: Math.round(170 * s)
    radius: Math.round(16 * s)
    color: tap.pressed ? "black" : "white"
    border.color: "black"
    border.width: Math.round((current ? 6 : 2) * s)
    opacity: waiting ? 0.45 : 1

    Column {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: Math.round(18 * tile.s)
        spacing: Math.round(8 * tile.s)

        Text {
            width: parent.width
            text: tile.title
            elide: Text.ElideRight
            color: tap.pressed ? "white" : "black"
            font.family: "Noto Sans"
            font.bold: true
            fontSizeMode: Text.HorizontalFit
            minimumPixelSize: Math.round(20 * tile.s)
            font.pixelSize: Math.round(30 * tile.s)
        }
        Text {
            width: parent.width
            text: tile.line1
            elide: Text.ElideRight
            color: tap.pressed ? "white" : "black"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(23 * tile.s)
        }
        Text {
            width: parent.width
            text: tile.line2
            elide: Text.ElideRight
            color: tap.pressed ? "white" : "black"
            font.family: "Noto Sans"
            font.pixelSize: Math.round(23 * tile.s)
        }
    }

    TapHandler {
        id: tap
        acceptedDevices: PointerDevice.AllDevices
        onTapped: tile.clicked()
    }
}
