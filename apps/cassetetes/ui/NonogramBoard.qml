pragma ComponentBehavior: Bound

import QtQuick 2.15
import "logic/game.mjs" as Game

// Logimage grid with its clues: rows on the left, columns on top. A clue
// turns grey once its line matches it. A drag along a row or a column only
// draws an outline of the run; the run is painted when the pen lifts.
Item {
    id: boardArea

    property var app
    property var gameView

    readonly property var info: app.info
    readonly property int n: info ? info.size : 10
    readonly property int rowMax: {
        var m = 1;
        if (info)
            for (var k = 0; k < info.rows.length; k++)
                m = Math.max(m, info.rows[k].length);
        return m;
    }
    readonly property int colMax: {
        var m = 1;
        if (info)
            for (var k = 0; k < info.cols.length; k++)
                m = Math.max(m, info.cols[k].length);
        return m;
    }
    readonly property int cell: Math.floor(Math.min(90, width / (n + rowMax * 0.66 + 0.4), height / (n + colMax * 0.56 + 0.4)))
    readonly property int rowClueW: Math.ceil(rowMax * 0.66 * cell + 0.3 * cell)
    readonly property int colClueH: Math.ceil(colMax * 0.56 * cell + 0.3 * cell)
    readonly property var done: app.rev >= 0 && app.game && info ? Game.nonogramLinesDone(app.game, info) : []

    // Run being dragged, as first and last cell.
    property int runFrom: -1
    property int runTo: -1

    Item {
        id: whole
        width: boardArea.rowClueW + board.width
        height: boardArea.colClueH + board.height
        anchors.bottom: parent.bottom
        anchors.horizontalCenter: parent.horizontalCenter

        Repeater {
            model: boardArea.n
            Text {
                required property int index
                x: 0
                y: boardArea.colClueH + index * boardArea.cell
                width: boardArea.rowClueW - Math.round(0.25 * boardArea.cell)
                height: boardArea.cell
                horizontalAlignment: Text.AlignRight
                verticalAlignment: Text.AlignVCenter
                color: boardArea.done[index] ? "#9a9a9a" : "black"
                text: boardArea.info ? boardArea.info.rows[index].join("  ") || "0" : ""
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(boardArea.cell * 0.46)
            }
        }

        Repeater {
            model: boardArea.n
            Text {
                required property int index
                x: boardArea.rowClueW + index * boardArea.cell
                y: 0
                width: boardArea.cell
                height: boardArea.colClueH - Math.round(0.2 * boardArea.cell)
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignBottom
                lineHeight: 0.92
                color: boardArea.done[boardArea.n + index] ? "#9a9a9a" : "black"
                text: boardArea.info ? boardArea.info.cols[index].join("\n") || "0" : ""
                font.family: "Noto Sans"
                font.bold: true
                font.pixelSize: Math.round(boardArea.cell * 0.46)
            }
        }

        Item {
            id: board
            objectName: "board"
            x: boardArea.rowClueW
            y: boardArea.colClueH
            width: boardArea.cell * boardArea.n
            height: width

            Repeater {
                model: boardArea.n * boardArea.n
                NonogramCell {
                    required property int index
                    x: (index % boardArea.n) * boardArea.cell
                    y: Math.floor(index / boardArea.n) * boardArea.cell
                    width: boardArea.cell
                    height: boardArea.cell
                    code: boardArea.app.rev >= 0 && boardArea.app.game ? boardArea.app.game.cells[index] : 0
                    marked: boardArea.app.marks.indexOf(index) >= 0
                }
            }

            Repeater {
                model: boardArea.n + 1
                Rectangle {
                    required property int index
                    readonly property int w: index % 5 === 0 ? 4 : 1
                    x: index * boardArea.cell - Math.floor(w / 2)
                    width: w
                    height: board.height
                    color: "black"
                }
            }
            Repeater {
                model: boardArea.n + 1
                Rectangle {
                    required property int index
                    readonly property int w: index % 5 === 0 ? 4 : 1
                    y: index * boardArea.cell - Math.floor(w / 2)
                    width: board.width
                    height: w
                    color: "black"
                }
            }

            // Outline of the run being dragged.
            Rectangle {
                objectName: "runOutline"
                visible: boardArea.runFrom >= 0 && boardArea.runTo >= 0
                readonly property int r1: Math.floor(boardArea.runFrom / boardArea.n)
                readonly property int c1: boardArea.runFrom % boardArea.n
                readonly property int r2: Math.floor(boardArea.runTo / boardArea.n)
                readonly property int c2: boardArea.runTo % boardArea.n
                x: Math.min(c1, c2) * boardArea.cell - 4
                y: Math.min(r1, r2) * boardArea.cell - 4
                width: (Math.abs(c2 - c1) + 1) * boardArea.cell + 8
                height: (Math.abs(r2 - r1) + 1) * boardArea.cell + 8
                color: "transparent"
                border.color: "black"
                border.width: 6
            }

            BoardInput {
                id: input
                anchors.fill: parent
                property int start: -1

                function cellAt(x, y) {
                    var c = Math.floor(x / boardArea.cell), r = Math.floor(y / boardArea.cell);
                    c = Math.max(0, Math.min(boardArea.n - 1, c));
                    r = Math.max(0, Math.min(boardArea.n - 1, r));
                    return r * boardArea.n + c;
                }
                function runEnd(i) {
                    var run = Game.nonogramRun(boardArea.n, start, i);
                    return run[run.length - 1];
                }
                onPressed: (x, y) => {
                    if (boardArea.app.game.solved)
                        return;
                    start = cellAt(x, y);
                    boardArea.runFrom = -1;
                    boardArea.runTo = -1;
                }
                onMoved: (x, y) => {
                    if (start < 0)
                        return;
                    var end = runEnd(cellAt(x, y));
                    if (end === start && boardArea.runTo < 0)
                        return;
                    if (end !== boardArea.runTo) {
                        boardArea.runFrom = start;
                        boardArea.runTo = end;
                        boardArea.app.message = Game.nonogramRun(boardArea.n, start, end).length + " cases";
                    }
                }
                onReleased: (x, y) => {
                    if (start < 0)
                        return;
                    var end = boardArea.runTo >= 0 ? boardArea.runTo : start;
                    var run = Game.nonogramRun(boardArea.n, start, end);
                    start = -1;
                    boardArea.runFrom = -1;
                    boardArea.runTo = -1;
                    boardArea.app.message = "";
                    boardArea.app.play(Game.nonogramPaint(boardArea.app.game, run, boardArea.gameView.paintMark));
                }
            }
        }
    }
}
