import QtQuick 2.15
import "Chess.js" as Chess
import "Draw.js" as Draw

// The chessboard: squares, pieces and marks painted on one Canvas, and the
// touch handling that turns taps, drags and swipes into signals. Squares
// are 0x88 indexes (see Chess.js).
Item {
    id: board

    // Layout scale, see Main.qml.
    property real s: 1
    // Position to show (a Chess.js position), or null.
    property var position: null
    // Black at the bottom.
    property bool flipped: false
    property int selected: -1
    // Legal targets of the selected piece.
    property var targets: []
    // Last move, or null: {from, to}.
    property var last: null
    // Square of the hinted piece, or -1.
    property int hint: -1
    // Square of a king in check, or -1.
    property int check: -1

    readonly property real cell: width / 8

    signal squareTapped(int sq)
    signal dragged(int from, int to)
    signal swipedLeft
    signal swipedRight

    // A drag from one square to another is a move; otherwise a long
    // horizontal drag is a swipe.
    property bool dragMoves: true

    onPositionChanged: canvas.requestPaint()
    onFlippedChanged: canvas.requestPaint()
    onSelectedChanged: canvas.requestPaint()
    onTargetsChanged: canvas.requestPaint()
    onLastChanged: canvas.requestPaint()
    onHintChanged: canvas.requestPaint()
    onCheckChanged: canvas.requestPaint()

    // Top left corner of a square on the board.
    function squareX(sq) { var f = sq & 7; return (flipped ? 7 - f : f) * cell; }
    function squareY(sq) { var r = sq >> 4; return (flipped ? 7 - r : r) * cell; }

    // The square under a point, or -1.
    function squareAt(x, y) {
        if (x < 0 || y < 0 || x >= width || y >= height) return -1;
        var f = Math.floor(x / cell), r = Math.floor(y / cell);
        if (flipped) { f = 7 - f; r = 7 - r; }
        return r * 16 + f;
    }

    Canvas {
        id: canvas
        anchors.fill: parent
        renderStrategy: Canvas.Immediate

        function frame(ctx, sq, inset, w) {
            ctx.lineWidth = w;
            ctx.strokeStyle = "#000000";
            ctx.strokeRect(board.squareX(sq) + inset + w / 2, board.squareY(sq) + inset + w / 2,
                           board.cell - 2 * inset - w, board.cell - 2 * inset - w);
        }

        function brackets(ctx, sq) {
            var x = board.squareX(sq), y = board.squareY(sq), c = board.cell;
            var t = Math.max(4, Math.round(10 * board.s)), l = Math.round(36 * board.s);
            ctx.fillStyle = "#000000";
            ctx.fillRect(x, y, l, t); ctx.fillRect(x, y, t, l);
            ctx.fillRect(x + c - l, y, l, t); ctx.fillRect(x + c - t, y, t, l);
            ctx.fillRect(x, y + c - t, l, t); ctx.fillRect(x, y + c - l, t, l);
            ctx.fillRect(x + c - l, y + c - t, l, t); ctx.fillRect(x + c - t, y + c - l, t, l);
        }

        onPaint: {
            var ctx = getContext("2d");
            var c = board.cell;
            ctx.reset();
            for (var r = 0; r < 8; r++)
                for (var f = 0; f < 8; f++) {
                    ctx.fillStyle = (r + f) % 2 ? "#bdbdbd" : "#ffffff";
                    ctx.fillRect(f * c, r * c, c, c);
                }
            if (board.last) {
                brackets(ctx, board.last.from);
                brackets(ctx, board.last.to);
            }
            if (board.check >= 0)
                frame(ctx, board.check, 0, Math.max(6, Math.round(14 * board.s)));
            if (board.selected >= 0)
                frame(ctx, board.selected, 0, Math.max(4, Math.round(10 * board.s)));
            if (board.hint >= 0) {
                frame(ctx, board.hint, 0, Math.max(3, Math.round(6 * board.s)));
                frame(ctx, board.hint, Math.round(14 * board.s), Math.max(3, Math.round(6 * board.s)));
            }
            var pos = board.position;
            if (pos) {
                for (var sq = 0; sq < 128; sq++) {
                    if (sq & 0x88) { sq += 7; continue; }
                    var p = pos.board[sq];
                    if (p !== "") Draw.piece(ctx, p, board.squareX(sq), board.squareY(sq), c);
                }
            }
            var targets = board.targets || [];
            for (var i = 0; i < targets.length; i++) {
                var tq = targets[i];
                var cx = board.squareX(tq) + c / 2, cy = board.squareY(tq) + c / 2;
                ctx.beginPath();
                if (pos && pos.board[tq] !== "") {
                    // Capture: a ring near the edge, lined with white.
                    var rr = c / 2 - Math.round(12 * board.s);
                    ctx.lineWidth = Math.round(16 * board.s);
                    ctx.strokeStyle = "#ffffff";
                    ctx.arc(cx, cy, rr, 0, 2 * Math.PI);
                    ctx.stroke();
                    ctx.beginPath();
                    ctx.lineWidth = Math.round(12 * board.s);
                    ctx.strokeStyle = "#000000";
                    ctx.arc(cx, cy, rr, 0, 2 * Math.PI);
                    ctx.stroke();
                } else {
                    ctx.fillStyle = "#ffffff";
                    ctx.arc(cx, cy, Math.round(22 * board.s), 0, 2 * Math.PI);
                    ctx.fill();
                    ctx.beginPath();
                    ctx.fillStyle = "#000000";
                    ctx.arc(cx, cy, Math.round(18 * board.s), 0, 2 * Math.PI);
                    ctx.fill();
                }
            }
            ctx.lineWidth = Math.max(2, Math.round(3 * board.s));
            ctx.strokeStyle = "#000000";
            ctx.strokeRect(0, 0, width, height);
        }
    }

    // Tap a square, drag a piece to a square, or swipe across the board.
    MouseArea {
        id: touch
        anchors.fill: parent
        property real downX: 0
        property real downY: 0
        onPressed: mouse => { downX = mouse.x; downY = mouse.y; }
        onReleased: mouse => {
            var dx = mouse.x - downX, dy = mouse.y - downY;
            var from = board.squareAt(downX, downY), to = board.squareAt(mouse.x, mouse.y);
            if (!board.dragMoves && Math.abs(dx) >= 150 * board.s && Math.abs(dx) > 2 * Math.abs(dy)) {
                if (dx < 0) board.swipedLeft(); else board.swipedRight();
                return;
            }
            if (from < 0) return;
            if (to === from || to < 0) board.squareTapped(from);
            else board.dragged(from, to);
        }
    }
}
