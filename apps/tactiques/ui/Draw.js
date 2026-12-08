.pragma library
.import "Pieces.js" as Pieces

// Draws one piece (FEN letter) in the square box (x, y, size) of a Canvas
// 2D context. Black pieces get a thin light halo so that they stay apart
// from dark squares and marks.
function piece(ctx, p, x, y, size) {
    var ops = Pieces.ops[p];
    if (!ops) return;
    var black = p === p.toLowerCase();
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(size / 45, size / 45);
    if (black) {
        for (var h = 0; h < ops.length; h++) {
            if (!ops[h].fill) continue;
            run(ctx, ops[h], function () {
                ctx.strokeStyle = "#ffffff";
                ctx.lineWidth = ops[h].w + 2.2;
                ctx.lineJoin = "round";
                ctx.lineCap = "round";
                ctx.stroke();
            });
        }
    }
    for (var i = 0; i < ops.length; i++) {
        var o = ops[i];
        run(ctx, o, function () {
            if (o.fill) {
                ctx.fillStyle = o.fill;
                ctx.fill();
            }
            if (o.stroke) {
                ctx.strokeStyle = o.stroke;
                ctx.lineWidth = o.w;
                ctx.lineCap = o.cap;
                ctx.lineJoin = o.join;
                ctx.stroke();
            }
        });
    }
    ctx.restore();
}

function run(ctx, o, paint) {
    ctx.beginPath();
    ctx.path = o.d;
    paint();
}
