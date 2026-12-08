pragma ComponentBehavior: Bound
import QtQuick 2.15
import "Draw.js" as Draw

// Promotion picker laid over the board: four squares stacked from the
// promotion square towards the centre, queen on that square. A tap
// anywhere else cancels.
Item {
    id: picker

    property real s: 1
    property var board
    // 0x88 target square of the promotion.
    property int square: -1
    property bool white: true

    signal chosen(string piece)
    signal canceled

    readonly property var pieces: ["q", "r", "b", "n"]

    MouseArea {
        anchors.fill: parent
        onClicked: picker.canceled()
    }

    Rectangle {
        anchors.fill: parent
        color: "white"
        opacity: 0.6
    }

    Repeater {
        model: picker.pieces
        Rectangle {
            id: tile
            required property string modelData
            required property int index
            objectName: "promote_" + modelData
            readonly property real cell: picker.board ? picker.board.cell : 0
            // The promotion square is on the top edge as seen by the player,
            // so the column grows downwards.
            x: picker.square >= 0 && picker.board ? picker.board.squareX(picker.square) : 0
            y: picker.square >= 0 && picker.board ? picker.board.squareY(picker.square) + index * cell : 0
            width: cell
            height: cell
            color: "white"
            border.color: "black"
            border.width: Math.max(2, Math.round(6 * picker.s))

            Canvas {
                anchors.fill: parent
                anchors.margins: Math.round(6 * picker.s)
                onPaint: {
                    var ctx = getContext("2d");
                    ctx.reset();
                    Draw.piece(ctx, picker.white ? tile.modelData.toUpperCase() : tile.modelData, 0, 0, width);
                }
                Component.onCompleted: requestPaint()
                onWidthChanged: requestPaint()
            }

            TapArea {
                anchors.fill: parent
                onTapped: picker.chosen(tile.modelData)
            }
        }
    }
}
