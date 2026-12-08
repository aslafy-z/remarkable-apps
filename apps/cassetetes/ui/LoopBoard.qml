pragma ComponentBehavior: Bound

import QtQuick 2.15
import "logic/game.mjs" as Game

// Boucle board: dots at the grid corners, numbers in the cells, sides drawn
// as thick lines or marked with a small cross. A tap cycles the nearest
// side (blank, line, cross); a drag from dot to dot draws a path, applied
// when the pen lifts (or erased, when it starts on a line).
Item {
    id: boardArea

    property var app
    property var gameView

    readonly property var info: app.info
    readonly property int cols: info ? info.w : 6
    readonly property int rows: info ? info.h : 6
    readonly property int cell: Math.floor(Math.min(112, width / (cols + 0.8), height / (rows + 0.8)))
    readonly property int margin: Math.round(cell * 0.4)
    readonly property var done: app.rev >= 0 && app.game && info ? Game.loopCluesDone(app.game, info) : []
    readonly property int bar: Math.max(5, Math.round(cell * 0.08))

    // Sides of the path being dragged.
    property var path: []

    Item {
        id: board
        objectName: "board"
        width: boardArea.cell * boardArea.cols + 2 * boardArea.margin
        height: boardArea.cell * boardArea.rows + 2 * boardArea.margin
        anchors.bottom: parent.bottom
        anchors.horizontalCenter: parent.horizontalCenter

        Repeater {
            model: boardArea.cols * boardArea.rows
            Text {
                required property int index
                readonly property int n: boardArea.info ? boardArea.info.clues[index] : -1
                x: boardArea.margin + (index % boardArea.cols) * boardArea.cell
                y: boardArea.margin + Math.floor(index / boardArea.cols) * boardArea.cell
                width: boardArea.cell
                height: boardArea.cell
                visible: n >= 0
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
                text: n
                color: boardArea.done[index] ? "#9a9a9a" : "black"
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(boardArea.cell * 0.5)
            }
        }

        Repeater {
            model: boardArea.info ? boardArea.info.shape.edges : 0
            Item {
                id: side
                required property int index
                readonly property bool horizontal: index < boardArea.info.shape.H
                readonly property int r: horizontal ? Math.floor(index / boardArea.cols) : Math.floor((index - boardArea.info.shape.H) / (boardArea.cols + 1))
                readonly property int c: horizontal ? index % boardArea.cols : (index - boardArea.info.shape.H) % (boardArea.cols + 1)
                readonly property int state_: boardArea.app.rev >= 0 && boardArea.app.game ? boardArea.app.game.cells[index] : 0
                readonly property bool inPath: boardArea.path.indexOf(index) >= 0
                x: boardArea.margin + c * boardArea.cell
                y: boardArea.margin + r * boardArea.cell
                width: horizontal ? boardArea.cell : 0
                height: horizontal ? 0 : boardArea.cell

                Rectangle {
                    visible: side.state_ === 1 || side.inPath
                    x: side.horizontal ? 0 : -width / 2
                    y: side.horizontal ? -height / 2 : 0
                    width: side.horizontal ? boardArea.cell : (side.inPath && side.state_ !== 1 ? 3 : boardArea.bar)
                    height: side.horizontal ? (side.inPath && side.state_ !== 1 ? 3 : boardArea.bar) : boardArea.cell
                    color: "black"
                }

                Repeater {
                    model: side.state_ === 2 ? 2 : 0
                    Rectangle {
                        required property int index
                        x: side.width / 2 - width / 2
                        y: side.height / 2 - height / 2
                        width: Math.round(boardArea.cell * 0.24)
                        height: Math.max(2, Math.round(boardArea.cell * 0.04))
                        rotation: index ? -45 : 45
                        color: "black"
                    }
                }

                // Flag of Vérifier.
                Rectangle {
                    visible: boardArea.app.marks.indexOf(side.index) >= 0
                    width: Math.round(boardArea.cell * 0.22)
                    height: width
                    x: side.width / 2 - width / 2
                    y: side.height / 2 - height / 2
                    color: "black"
                    border.color: "white"
                    border.width: 3
                }
            }
        }

        Repeater {
            model: (boardArea.cols + 1) * (boardArea.rows + 1)
            Rectangle {
                required property int index
                width: Math.max(8, Math.round(boardArea.cell * 0.1))
                height: width
                radius: width / 2
                x: boardArea.margin + (index % (boardArea.cols + 1)) * boardArea.cell - width / 2
                y: boardArea.margin + Math.floor(index / (boardArea.cols + 1)) * boardArea.cell - height / 2
                color: "black"
            }
        }

        BoardInput {
            anchors.fill: parent
            property real x0: 0
            property real y0: 0
            property int at: -1

            function unitX(x) {
                return (x - boardArea.margin) / boardArea.cell;
            }
            function unitY(y) {
                return (y - boardArea.margin) / boardArea.cell;
            }
            onPressed: (x, y) => {
                x0 = x;
                y0 = y;
                at = Game.loopVertexAt(boardArea.info, unitX(x), unitY(y), 0.3);
                boardArea.path = [];
            }
            // Extends the path to the dot under (x, y). A pointer that
            // jumped several dots along a row or a column gets every side
            // in between.
            function extendTo(x, y) {
                if (at < 0)
                    return;
                var v = Game.loopVertexAt(boardArea.info, unitX(x), unitY(y), 0.3);
                if (v < 0 || v === at)
                    return;
                var p = boardArea.path.slice();
                var steps = Game.loopStraight(boardArea.info, at, v);
                for (var k = 0; k < steps.length; k++) {
                    var e = steps[k];
                    // Going back over the last side takes it off the path.
                    if (p.length && p[p.length - 1] === e)
                        p.pop();
                    else if (p.indexOf(e) < 0)
                        p.push(e);
                }
                if (steps.length)
                    at = v;
                boardArea.path = p;
            }
            onMoved: (x, y) => extendTo(x, y)
            onReleased: (x, y) => {
                extendTo(x, y);
                var p = boardArea.path;
                boardArea.path = [];
                at = -1;
                if (boardArea.app.game.solved)
                    return;
                boardArea.app.message = "";
                if (p.length) {
                    boardArea.app.play(Game.loopPath(boardArea.app.game, p));
                    return;
                }
                var e = Game.loopEdgeAt(boardArea.info, unitX(x0), unitY(y0));
                if (e >= 0)
                    boardArea.app.play(Game.loopCycle(boardArea.app.game, e));
            }
        }
    }
}
