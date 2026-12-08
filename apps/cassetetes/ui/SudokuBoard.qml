pragma ComponentBehavior: Bound

import QtQuick 2.15

// The 9 x 9 grid, at the bottom of its area. Each cell is its own item
// bound to its own value, so a move redraws only the cells it changed.
Item {
    id: boardArea

    property var app
    property var gameView

    readonly property int cell: Math.min(124, Math.floor(Math.min(width, height) / 9))

    Item {
        id: board
        objectName: "board"
        width: boardArea.cell * 9
        height: width
        anchors.bottom: parent.bottom
        anchors.horizontalCenter: parent.horizontalCenter

        Repeater {
            model: 81
            SudokuCell {
                required property int index
                x: (index % 9) * boardArea.cell
                y: Math.floor(index / 9) * boardArea.cell
                width: boardArea.cell
                height: boardArea.cell
                code: boardArea.app.rev >= 0 && boardArea.app.game ? boardArea.app.game.cells[index] : 0
                given: boardArea.app.info ? boardArea.app.info.given[index] > 0 : false
                chosen: boardArea.gameView.selected === index
                lit: boardArea.gameView.highlight > 0 && (code & 15) === boardArea.gameView.highlight
                marked: boardArea.app.marks.indexOf(index) >= 0
            }
        }

        // Grid lines: thin between cells, thick around boxes.
        Repeater {
            model: 10
            Rectangle {
                required property int index
                readonly property int w: index % 3 === 0 ? 5 : 1
                x: index * boardArea.cell - Math.floor(w / 2)
                y: 0
                width: w
                height: board.height
                color: "black"
            }
        }
        Repeater {
            model: 10
            Rectangle {
                required property int index
                readonly property int w: index % 3 === 0 ? 5 : 1
                x: 0
                y: index * boardArea.cell - Math.floor(w / 2)
                width: board.width
                height: w
                color: "black"
            }
        }

        BoardInput {
            anchors.fill: parent
            property int downCell: -1
            function cellAt(x, y) {
                var c = Math.floor(x / boardArea.cell), r = Math.floor(y / boardArea.cell);
                if (c < 0 || r < 0 || c > 8 || r > 8)
                    return -1;
                return r * 9 + c;
            }
            onPressed: (x, y) => downCell = cellAt(x, y)
            onReleased: (x, y) => {
                var i = cellAt(x, y);
                if (i >= 0 && i === downCell && !boardArea.app.game.solved)
                    boardArea.gameView.sudokuCell(i);
                downCell = -1;
            }
        }
    }
}
