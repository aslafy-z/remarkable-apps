pragma ComponentBehavior: Bound

import QtQuick 2.15
import "logic/game.mjs" as Game

// Ponts board. A tap in the gap between two islands cycles their bridges
// (0, 1, 2, 0); where two pairs cross the same cell, a drag that starts on
// an island picks the direction. An island with all its bridges turns
// black; one with too many gets a second ring.
Item {
    id: boardArea

    property var app
    property var gameView

    readonly property var info: app.info
    readonly property int n: info ? info.size : 7
    readonly property int cell: Math.floor(Math.min(110, width / n, height / n))
    readonly property var have: app.rev >= 0 && app.game && info ? Game.hashiCounts(app.game, info) : []

    function centre(i) {
        var isl = info.islands[i];
        return { x: (isl.c + 0.5) * cell, y: (isl.r + 0.5) * cell };
    }

    function cycle(k) {
        var move = Game.hashiCycle(app.game, info, k);
        if (!move.length)
            app.message = "Un pont barre le passage";
        else
            app.play(move);
    }

    Item {
        id: board
        objectName: "board"
        width: boardArea.cell * boardArea.n
        height: width
        anchors.bottom: parent.bottom
        anchors.horizontalCenter: parent.horizontalCenter

        // Dots on the free cells, to aim taps.
        Repeater {
            model: boardArea.n * boardArea.n
            Rectangle {
                required property int index
                width: Math.max(3, Math.round(boardArea.cell * 0.06))
                height: width
                radius: width / 2
                x: (index % boardArea.n + 0.5) * boardArea.cell - width / 2
                y: (Math.floor(index / boardArea.n) + 0.5) * boardArea.cell - height / 2
                color: "#8c8c8c"
            }
        }

        Repeater {
            model: boardArea.info ? boardArea.info.edges.length : 0
            Item {
                id: bridge
                required property int index
                readonly property var edge: boardArea.info.edges[index]
                readonly property var a: boardArea.centre(edge.a)
                readonly property var b: boardArea.centre(edge.b)
                readonly property int count: boardArea.app.rev >= 0 && boardArea.app.game ? boardArea.app.game.cells[index] : 0
                readonly property int bar: Math.max(3, Math.round(boardArea.cell * 0.06))
                readonly property int gap: Math.round(boardArea.cell * 0.14)
                x: Math.min(a.x, b.x)
                y: Math.min(a.y, b.y)
                width: Math.abs(b.x - a.x)
                height: Math.abs(b.y - a.y)
                visible: count > 0

                Repeater {
                    model: bridge.count
                    Rectangle {
                        required property int index
                        readonly property real off: bridge.count === 2 ? (index ? bridge.gap / 2 : -bridge.gap / 2) : 0
                        x: bridge.edge.horizontal ? 0 : off - bridge.bar / 2
                        y: bridge.edge.horizontal ? off - bridge.bar / 2 : 0
                        width: bridge.edge.horizontal ? bridge.width : bridge.bar
                        height: bridge.edge.horizontal ? bridge.bar : bridge.height
                        color: "black"
                    }
                }

                // Flag of Vérifier: a square in the middle of a wrong bridge.
                Rectangle {
                    visible: boardArea.app.marks.indexOf(bridge.index) >= 0
                    width: Math.round(boardArea.cell * 0.3)
                    height: width
                    x: bridge.width / 2 - width / 2
                    y: bridge.height / 2 - height / 2
                    color: "black"
                    border.color: "white"
                    border.width: 3
                }
            }
        }

        Repeater {
            model: boardArea.info ? boardArea.info.islands.length : 0
            Rectangle {
                id: island
                required property int index
                readonly property var isl: boardArea.info.islands[index]
                readonly property int got: boardArea.have.length ? boardArea.have[index] : 0
                readonly property bool full: got === isl.n
                readonly property bool over: got > isl.n
                width: Math.round(boardArea.cell * 0.8)
                height: width
                radius: width / 2
                x: (isl.c + 0.5) * boardArea.cell - width / 2
                y: (isl.r + 0.5) * boardArea.cell - height / 2
                color: full ? "black" : "white"
                border.color: "black"
                border.width: Math.max(3, Math.round(boardArea.cell * 0.05))

                Rectangle {
                    visible: island.over
                    anchors.centerIn: parent
                    width: parent.width - 2 * Math.round(boardArea.cell * 0.11)
                    height: width
                    radius: width / 2
                    color: "transparent"
                    border.color: "black"
                    border.width: Math.max(3, Math.round(boardArea.cell * 0.04))
                }

                Text {
                    anchors.centerIn: parent
                    text: island.isl.n
                    color: island.full ? "white" : "black"
                    font.family: "Noto Sans"
                    font.bold: true
                    font.pixelSize: Math.round(boardArea.cell * 0.46)
                }
            }
        }

        BoardInput {
            anchors.fill: parent
            property real x0: 0
            property real y0: 0

            onPressed: (x, y) => {
                x0 = x;
                y0 = y;
            }
            onReleased: (x, y) => {
                if (boardArea.app.game.solved)
                    return;
                boardArea.app.lastInput = Date.now();
                var r = Math.floor(y0 / boardArea.cell), c = Math.floor(x0 / boardArea.cell);
                if (r < 0 || c < 0 || r >= boardArea.n || c >= boardArea.n)
                    return;
                var dx = x - x0, dy = y - y0;
                var from = Game.hashiIslandAt(boardArea.info, r, c);
                var far = Math.max(Math.abs(dx), Math.abs(dy)) >= boardArea.cell * 0.45;
                if (far) {
                    if (from < 0)
                        return;
                    let k = Math.abs(dx) >= Math.abs(dy)
                        ? Game.hashiEdgeFrom(boardArea.info, from, 0, dx > 0 ? 1 : -1)
                        : Game.hashiEdgeFrom(boardArea.info, from, dy > 0 ? 1 : -1, 0);
                    if (k < 0)
                        boardArea.app.message = "Aucune île dans cette direction";
                    else
                        boardArea.cycle(k);
                    return;
                }
                if (from >= 0) {
                    boardArea.app.message = "Touchez entre deux îles";
                    return;
                }
                var e = Game.hashiEdgeAt(boardArea.app.game, boardArea.info, r, c);
                if (e === -2)
                    boardArea.app.message = "Deux ponts possibles : glissez depuis une île";
                else if (e >= 0)
                    boardArea.cycle(e);
            }
        }
    }
}
