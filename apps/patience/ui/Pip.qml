import QtQuick 2.15

// A suit sign drawn from the app's own shapes (suits/*.svg): solid for
// spades and clubs, hollow for hearts and diamonds. Falls back to the font
// glyph if the image cannot load.
Item {
    id: pip
    property int size: 32
    property int suit: 0

    readonly property var files: ["spade", "heart", "club", "diamond"]

    width: size
    height: size

    Image {
        id: image
        anchors.fill: parent
        source: "suits/" + pip.files[pip.suit] + ".svg"
        sourceSize.width: pip.size
        sourceSize.height: pip.size
        smooth: true
    }

    Text {
        visible: image.status === Image.Error
        anchors.centerIn: parent
        text: ["♠", "♥", "♣", "♦"][pip.suit]
        font.family: "Noto Sans"
        font.pixelSize: pip.size
        color: "black"
    }
}
