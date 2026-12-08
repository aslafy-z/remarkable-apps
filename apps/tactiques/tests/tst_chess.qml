import QtQuick 2.15
import QtTest 1.15
import "../ui/Chess.js" as Chess

// Move generation, check detection and notation. Deeper perft counts run
// under Node in tools/validate.js.
TestCase {
    name: "Chess"

    function perftAt(fen, counts) {
        var pos = Chess.parseFen(fen);
        for (var d = 1; d <= counts.length; d++)
            compare(Chess.perft(pos, d), counts[d - 1], fen + " depth " + d);
    }

    function test_perft_start() { perftAt("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", [20, 400, 8902]); }
    // Castling, en passant, promotions and pins.
    function test_perft_kiwipete() { perftAt("r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", [48, 2039]); }
    function test_perft_endgame() { perftAt("8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", [14, 191, 2812]); }
    function test_perft_promotions() { perftAt("r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", [6, 264]); }
    function test_perft_position5() { perftAt("rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", [44, 1486]); }

    function test_fenRoundTrip() {
        var fens = ["rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
                    "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R b Kq e3 5 20"];
        for (var i = 0; i < fens.length; i++)
            compare(Chess.toFen(Chess.parseFen(fens[i])), fens[i]);
    }

    function test_play() {
        var pos = Chess.parseFen("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1");
        pos = Chess.play(pos, Chess.findUci(pos, "e2e4"));
        compare(Chess.toFen(pos), "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1");
        compare(Chess.findUci(pos, "e2e4"), null);
        // En passant removes the captured pawn.
        var ep = Chess.parseFen("4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1");
        ep = Chess.play(ep, Chess.findUci(ep, "e5d6"));
        compare(Chess.toFen(ep), "4k3/8/3P4/8/8/8/8/4K3 b - - 0 1");
        // Castling moves the rook and drops both rights.
        var c = Chess.parseFen("r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1");
        c = Chess.play(c, Chess.findUci(c, "e1g1"));
        compare(Chess.toFen(c), "r3k2r/8/8/8/8/8/8/R4RK1 b kq - 1 1");
        // Capturing a rook on its square drops that right.
        var r = Chess.parseFen("r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1");
        r = Chess.play(r, Chess.findUci(r, "a1a8"));
        compare(r.castling, "Kk");
        // Promotion.
        var p = Chess.parseFen("8/1P2k3/8/8/8/8/8/4K3 w - - 0 1");
        compare(Chess.legalMoves(p).filter(function (m) { return m.from === Chess.square("b7"); }).length, 4);
        p = Chess.play(p, Chess.findUci(p, "b7b8n"));
        compare(p.board[Chess.square("b8")], "N");
    }

    function test_castlingThroughCheck() {
        // The f1 square is attacked: no king-side castling.
        var pos = Chess.parseFen("4k3/8/8/8/8/8/5r2/R3K2R w KQ - 0 1");
        verify(Chess.findUci(pos, "e1g1") === null);
        var inCheck = Chess.parseFen("4k3/8/8/8/8/8/4r3/R3K2R w KQ - 0 1");
        verify(Chess.inCheck(inCheck));
        compare(Chess.findUci(inCheck, "e1g1"), null);
        compare(Chess.findUci(inCheck, "e1c1"), null);
    }

    function test_mateAndStalemate() {
        var mate = Chess.parseFen("rnb1kbnr/pppp1ppp/8/4p3/6Pq/5P2/PPPPP2P/RNBQKBNR w KQkq - 1 3");
        verify(Chess.inCheck(mate));
        verify(Chess.isCheckmate(mate));
        var stale = Chess.parseFen("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1");
        verify(Chess.isStalemate(stale));
        verify(!Chess.isCheckmate(stale));
    }

    function test_frenchNotation() {
        var pos = Chess.parseFen("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1");
        compare(Chess.san(pos, Chess.findUci(pos, "g1f3")), "Cf3");
        compare(Chess.san(pos, Chess.findUci(pos, "e2e4")), "e4");
        // Disambiguation by file, then by rank.
        var two = Chess.parseFen("4k3/8/8/8/8/8/4K3/R6R w - - 0 1");
        compare(Chess.san(two, Chess.findUci(two, "a1d1")), "Tad1");
        var ranks = Chess.parseFen("4k3/8/8/R7/8/8/8/R3K3 w - - 0 1");
        compare(Chess.san(ranks, Chess.findUci(ranks, "a1a3")), "T1a3");
        var mate = Chess.parseFen("6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1");
        compare(Chess.san(mate, Chess.findUci(mate, "a1a8")), "Ta8#");
        var promo = Chess.parseFen("8/1P2k3/8/8/8/8/8/4K3 w - - 0 1");
        compare(Chess.san(promo, Chess.findUci(promo, "b7b8q")), "b8=D");
        var cap = Chess.parseFen("4k3/8/8/3p4/4P3/8/8/4K3 w - - 0 1");
        compare(Chess.san(cap, Chess.findUci(cap, "e4d5")), "exd5");
        var castle = Chess.parseFen("r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1");
        compare(Chess.san(castle, Chess.findUci(castle, "e1c1")), "O-O-O");
        var check = Chess.parseFen("4k3/8/8/8/8/8/8/3QK3 w - - 0 1");
        compare(Chess.san(check, Chess.findUci(check, "d1d7")), "Dd7+");
    }
}
