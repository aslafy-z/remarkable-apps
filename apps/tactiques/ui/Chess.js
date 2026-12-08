.pragma library

// Chess rules: FEN parsing, legal move generation, check and mate
// detection, UCI parsing and French algebraic notation.
//
// The board is a 0x88 array of 128 cells: index = rank * 16 + file, with
// rank 0 being the eighth rank (FEN order) and file 0 the a-file. A cell
// holds "" or a FEN piece letter (upper case white, lower case black).
// Positions are immutable: play() returns a new position.

var N = -16, S = 16, E = 1, W = -1;
var KNIGHT = [-33, -31, -18, -14, 14, 18, 31, 33];
var KING = [-17, -16, -15, -1, 1, 15, 16, 17];
var BISHOP = [-17, -15, 15, 17];
var ROOK = [-16, -1, 1, 16];

function onBoard(s) { return (s & 0x88) === 0; }
function colorOf(p) { return p === "" ? "" : (p === p.toUpperCase() ? "w" : "b"); }
function other(c) { return c === "w" ? "b" : "w"; }

// "e4" -> 0x88 index, and back.
function square(name) {
    return (8 - Number(name[1])) * 16 + (name.charCodeAt(0) - 97);
}
function squareName(s) {
    return String.fromCharCode(97 + (s & 7)) + (8 - (s >> 4));
}
// 0x88 index <-> 0..63 in FEN order (a8 = 0, h1 = 63), used by the UI.
function to64(s) { return (s >> 4) * 8 + (s & 7); }
function from64(i) { return (i >> 3) * 16 + (i & 7); }

function parseFen(fen) {
    var parts = fen.trim().split(/\s+/);
    var b = new Array(128);
    for (var i = 0; i < 128; i++) b[i] = "";
    var rows = parts[0].split("/");
    if (rows.length !== 8) throw new Error("bad FEN: " + fen);
    var kings = { w: -1, b: -1 };
    for (var r = 0; r < 8; r++) {
        var f = 0;
        for (var j = 0; j < rows[r].length; j++) {
            var ch = rows[r][j];
            if (ch >= "1" && ch <= "8") {
                f += Number(ch);
            } else {
                var s = r * 16 + f;
                b[s] = ch;
                if (ch === "K") kings.w = s;
                if (ch === "k") kings.b = s;
                f++;
            }
        }
        if (f !== 8) throw new Error("bad FEN rank: " + fen);
    }
    return {
        board: b,
        turn: parts[1] || "w",
        castling: parts[2] && parts[2] !== "-" ? parts[2] : "",
        ep: parts[3] && parts[3] !== "-" ? square(parts[3]) : -1,
        half: Number(parts[4] || 0),
        full: Number(parts[5] || 1),
        kings: kings
    };
}

function toFen(pos) {
    var rows = [];
    for (var r = 0; r < 8; r++) {
        var row = "", empty = 0;
        for (var f = 0; f < 8; f++) {
            var p = pos.board[r * 16 + f];
            if (p === "") {
                empty++;
            } else {
                if (empty) row += empty;
                empty = 0;
                row += p;
            }
        }
        if (empty) row += empty;
        rows.push(row);
    }
    return rows.join("/") + " " + pos.turn + " " + (pos.castling || "-") + " "
        + (pos.ep >= 0 ? squareName(pos.ep) : "-") + " " + pos.half + " " + pos.full;
}

// Whether a piece of color `by` attacks square s.
function attacked(pos, s, by) {
    var b = pos.board, i, t, p;
    var white = by === "w";
    // Pawns: a white pawn attacks upwards, so it sits below the square.
    var pawn = white ? "P" : "p";
    var pd = white ? [15, 17] : [-15, -17];
    for (i = 0; i < 2; i++) {
        t = s + pd[i];
        if (onBoard(t) && b[t] === pawn) return true;
    }
    var knight = white ? "N" : "n", king = white ? "K" : "k";
    for (i = 0; i < 8; i++) {
        t = s + KNIGHT[i];
        if (onBoard(t) && b[t] === knight) return true;
        t = s + KING[i];
        if (onBoard(t) && b[t] === king) return true;
    }
    var bishop = white ? "B" : "b", rook = white ? "R" : "r", queen = white ? "Q" : "q";
    for (i = 0; i < 4; i++) {
        for (t = s + BISHOP[i]; onBoard(t); t += BISHOP[i]) {
            p = b[t];
            if (p === "") continue;
            if (p === bishop || p === queen) return true;
            break;
        }
        for (t = s + ROOK[i]; onBoard(t); t += ROOK[i]) {
            p = b[t];
            if (p === "") continue;
            if (p === rook || p === queen) return true;
            break;
        }
    }
    return false;
}

function inCheck(pos) {
    return attacked(pos, pos.kings[pos.turn], other(pos.turn));
}

// Moves that follow the piece rules but may leave the own king in check.
// A move is {from, to, promo} with 0x88 squares and promo "" or "q", "r",
// "b", "n".
function pseudoMoves(pos) {
    var b = pos.board, us = pos.turn, them = other(us), out = [];
    var white = us === "w";
    for (var s = 0; s < 128; s++) {
        if (!onBoard(s)) { s += 7; continue; }
        var p = b[s];
        if (p === "" || colorOf(p) !== us) continue;
        var kind = p.toLowerCase(), i, t;
        if (kind === "p") {
            var dir = white ? N : S;
            var startRank = white ? 6 : 1, lastRank = white ? 0 : 7;
            t = s + dir;
            if (onBoard(t) && b[t] === "") {
                pushPawn(out, s, t, lastRank);
                if ((s >> 4) === startRank && b[t + dir] === "")
                    out.push({ from: s, to: t + dir, promo: "" });
            }
            for (i = -1; i <= 1; i += 2) {
                t = s + dir + i;
                if (!onBoard(t)) continue;
                if (b[t] !== "" && colorOf(b[t]) === them)
                    pushPawn(out, s, t, lastRank);
                else if (t === pos.ep)
                    out.push({ from: s, to: t, promo: "" });
            }
        } else if (kind === "n" || kind === "k") {
            var steps = kind === "n" ? KNIGHT : KING;
            for (i = 0; i < 8; i++) {
                t = s + steps[i];
                if (onBoard(t) && colorOf(b[t]) !== us)
                    out.push({ from: s, to: t, promo: "" });
            }
            if (kind === "k") castles(pos, s, out);
        } else {
            var rays = kind === "b" ? BISHOP : kind === "r" ? ROOK : KING;
            for (i = 0; i < rays.length; i++) {
                for (t = s + rays[i]; onBoard(t); t += rays[i]) {
                    if (b[t] === "") {
                        out.push({ from: s, to: t, promo: "" });
                        continue;
                    }
                    if (colorOf(b[t]) === them) out.push({ from: s, to: t, promo: "" });
                    break;
                }
            }
        }
    }
    return out;
}

function pushPawn(out, from, to, lastRank) {
    if ((to >> 4) === lastRank) {
        out.push({ from: from, to: to, promo: "q" });
        out.push({ from: from, to: to, promo: "r" });
        out.push({ from: from, to: to, promo: "b" });
        out.push({ from: from, to: to, promo: "n" });
    } else {
        out.push({ from: from, to: to, promo: "" });
    }
}

// Castling: rights, empty squares between king and rook, and no attacked
// square on the king's path (start, crossed and arrival).
function castles(pos, s, out) {
    var b = pos.board, us = pos.turn, them = other(us);
    var home = us === "w" ? 0x74 : 0x04;
    if (s !== home) return;
    var k = us === "w" ? "K" : "k", q = us === "w" ? "Q" : "q";
    var rook = us === "w" ? "R" : "r";
    if (pos.castling.indexOf(k) >= 0 && b[s + 1] === "" && b[s + 2] === "" && b[s + 3] === rook
        && !attacked(pos, s, them) && !attacked(pos, s + 1, them) && !attacked(pos, s + 2, them))
        out.push({ from: s, to: s + 2, promo: "" });
    if (pos.castling.indexOf(q) >= 0 && b[s - 1] === "" && b[s - 2] === "" && b[s - 3] === ""
        && b[s - 4] === rook
        && !attacked(pos, s, them) && !attacked(pos, s - 1, them) && !attacked(pos, s - 2, them))
        out.push({ from: s, to: s - 2, promo: "" });
}

// Castling rights lost when a piece leaves or lands on a square.
var RIGHTS = { 116: "KQ", 119: "K", 112: "Q", 4: "kq", 7: "k", 0: "q" };

function dropRights(castling, sq) {
    var lost = RIGHTS[sq];
    if (!lost) return castling;
    for (var i = 0; i < lost.length; i++) castling = castling.replace(lost[i], "");
    return castling;
}

// Plays a move assumed pseudo-legal; returns the new position.
function play(pos, m) {
    var b = pos.board.slice(), p = b[m.from], us = pos.turn;
    var kind = p.toLowerCase(), captured = b[m.to];
    b[m.to] = m.promo ? (us === "w" ? m.promo.toUpperCase() : m.promo) : p;
    b[m.from] = "";
    var kings = { w: pos.kings.w, b: pos.kings.b };
    var ep = -1;
    if (kind === "p") {
        if (m.to === pos.ep) {
            // En passant: the captured pawn sits behind the target square.
            b[m.to + (us === "w" ? S : N)] = "";
            captured = us === "w" ? "p" : "P";
        }
        if (Math.abs(m.to - m.from) === 32) ep = (m.to + m.from) / 2;
    }
    if (kind === "k") {
        kings[us] = m.to;
        if (m.to - m.from === 2) { b[m.from + 1] = b[m.from + 3]; b[m.from + 3] = ""; }
        if (m.from - m.to === 2) { b[m.from - 1] = b[m.from - 4]; b[m.from - 4] = ""; }
    }
    var castling = pos.castling;
    if (castling) castling = dropRights(dropRights(castling, m.from), m.to);
    return {
        board: b,
        turn: other(us),
        castling: castling,
        ep: ep,
        half: (kind === "p" || captured !== "") ? 0 : pos.half + 1,
        full: pos.full + (us === "b" ? 1 : 0),
        kings: kings
    };
}

function legalMoves(pos) {
    var us = pos.turn, them = other(us);
    return pseudoMoves(pos).filter(function (m) {
        var next = play(pos, m);
        return !attacked(next, next.kings[us], them);
    });
}

function isCheckmate(pos) { return inCheck(pos) && legalMoves(pos).length === 0; }
function isStalemate(pos) { return !inCheck(pos) && legalMoves(pos).length === 0; }

function perft(pos, depth) {
    if (depth === 0) return 1;
    var moves = legalMoves(pos);
    if (depth === 1) return moves.length;
    var n = 0;
    for (var i = 0; i < moves.length; i++) n += perft(play(pos, moves[i]), depth - 1);
    return n;
}

function uci(m) { return squareName(m.from) + squareName(m.to) + (m.promo || ""); }

// The legal move written as `text` in UCI ("e2e4", "e7e8q"), or null.
function findUci(pos, text) {
    var moves = legalMoves(pos);
    for (var i = 0; i < moves.length; i++)
        if (uci(moves[i]) === text) return moves[i];
    return null;
}

// French piece letters: Roi, Dame, Tour, Fou, Cavalier.
var FRENCH = { k: "R", q: "D", r: "T", b: "F", n: "C", p: "" };

// Algebraic notation of a legal move, with French piece letters.
function san(pos, m) {
    var p = pos.board[m.from], kind = p.toLowerCase(), text;
    if (kind === "k" && Math.abs(m.to - m.from) === 2) {
        text = m.to > m.from ? "O-O" : "O-O-O";
    } else {
        var capture = pos.board[m.to] !== "" || (kind === "p" && m.to === pos.ep);
        text = FRENCH[kind];
        if (kind === "p") {
            if (capture) text = squareName(m.from)[0];
        } else {
            var rivals = legalMoves(pos).filter(function (o) {
                return o.to === m.to && o.from !== m.from && pos.board[o.from] === p;
            });
            if (rivals.length) {
                var sameFile = rivals.some(function (o) { return (o.from & 7) === (m.from & 7); });
                var sameRank = rivals.some(function (o) { return (o.from >> 4) === (m.from >> 4); });
                var from = squareName(m.from);
                if (!sameFile) text += from[0];
                else if (!sameRank) text += from[1];
                else text += from;
            }
        }
        if (capture) text += "x";
        text += squareName(m.to);
        if (m.promo) text += "=" + FRENCH[m.promo];
    }
    var next = play(pos, m);
    if (inCheck(next)) text += legalMoves(next).length === 0 ? "#" : "+";
    return text;
}
