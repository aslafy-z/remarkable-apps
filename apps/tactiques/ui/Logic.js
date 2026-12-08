.pragma library
.import "Chess.js" as Chess
.import "Themes.js" as Themes

// Puzzle logic without any QML: shard parsing, the solving state machine,
// puzzle choice and the "seen" bit set.

// ---- Puzzles -------------------------------------------------------------

function bandOf(rating) {
    return Math.max(Themes.FIRST_BAND, Math.min(Themes.LAST_BAND, Math.floor(rating / 100)));
}

function shardName(band) {
    return "r" + (band < 10 ? "0" : "") + band + ".txt";
}

// Lines of a shard file, without the trailing empty one.
function splitShard(text) {
    var lines = text.split("\n");
    if (lines.length && lines[lines.length - 1] === "") lines.pop();
    return lines;
}

// Index of the puzzle `id` in a shard, trying `hint` first; -1 if absent.
// A missing id (state saved by an older version) trusts the hint.
function findInShard(lines, id, hint) {
    if (hint >= 0 && hint < lines.length && (!id || lines[hint].substring(0, id.length + 1) === id + "|"))
        return hint;
    if (!id) return -1;
    for (var i = 0; i < lines.length; i++)
        if (lines[i].substring(0, id.length + 1) === id + "|") return i;
    return -1;
}

// One shard line `id|fen|moves|rating|codes` as a puzzle object.
function parseLine(line, band, index) {
    var f = line.split("|");
    return {
        id: f[0],
        fen: f[1] + " 0 1",
        moves: f[2].split(" "),
        rating: Number(f[3]),
        codes: f[4] || "",
        band: band,
        index: index
    };
}

// Global number of a puzzle, for the seen set.
function globalIndex(band, index) {
    return (band - Themes.FIRST_BAND) * Themes.BAND_SIZE + index;
}

// ---- Themes --------------------------------------------------------------

var byCode = {};
var byKey = {};
(function () {
    for (var i = 0; i < Themes.list.length; i++) {
        byCode[Themes.list[i].code] = Themes.list[i];
        byKey[Themes.list[i].key] = Themes.list[i];
    }
})();

function themeLabel(code) {
    return byCode[code] ? byCode[code].label : "";
}

function pickableThemes() {
    return Themes.list.filter(function (t) { return t.pick; });
}

// Labels of a puzzle's themes, pickable ones first.
function themeLabels(codes) {
    var first = [], rest = [];
    for (var i = 0; i < codes.length; i++) {
        var t = byCode[codes[i]];
        if (!t) continue;
        (t.pick ? first : rest).push(t.label);
    }
    return first.concat(rest);
}

// ---- Seen set --------------------------------------------------------------

// A bit set stored as a string of 6-bit characters.
var B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";

function seenHas(set, n) {
    var c = Math.floor(n / 6);
    if (c >= set.length) return false;
    return (B64.indexOf(set[c]) >> (n % 6) & 1) === 1;
}

function seenAdd(set, n) {
    var c = Math.floor(n / 6);
    while (set.length <= c) set += "A";
    var v = B64.indexOf(set[c]) | (1 << (n % 6));
    return set.substring(0, c) + B64[v] + set.substring(c + 1);
}

// Forgets the seen puzzles of one band.
function seenClearBand(set, band) {
    var first = globalIndex(band, 0), last = globalIndex(band, Themes.BAND_SIZE - 1);
    var c0 = Math.floor(first / 6), c1 = Math.floor(last / 6);
    if (c0 >= set.length) return set;
    var out = set.substring(0, c0);
    for (var c = c0; c <= c1 && c < set.length; c++) {
        var v = B64.indexOf(set[c]);
        for (var b = 0; b < 6; b++) {
            var n = c * 6 + b;
            if (n >= first && n <= last) v &= ~(1 << b);
        }
        out += B64[v];
    }
    return out + set.substring(Math.min(set.length, c1 + 1));
}

// ---- Choice of the next puzzle ---------------------------------------------

// Index in `lines` of an unseen puzzle of `band` whose rating is closest to
// `target`, among the `spread` nearest candidates, with an optional theme
// code. Returns -1 when every matching puzzle was seen. `rand` returns a
// number in [0, 1).
function pickInBand(lines, band, target, code, seen, rand, spread) {
    var cand = [];
    for (var i = 0; i < lines.length; i++) {
        if (seenHas(seen, globalIndex(band, i))) continue;
        var parts = lines[i].split("|");
        if (code && parts[4].indexOf(code) < 0) continue;
        cand.push({ i: i, d: Math.abs(Number(parts[3]) - target) });
    }
    if (!cand.length) return -1;
    cand.sort(function (a, b) { return a.d - b.d; });
    var n = Math.min(cand.length, spread || 30);
    return cand[Math.floor(rand() * n)].i;
}

// Bands to try for a target rating, nearest first; with a theme code, only
// bands that hold puzzles of that theme.
function bandOrder(target, code) {
    var first = bandOf(target), out = [];
    for (var d = 0; d <= Themes.LAST_BAND - Themes.FIRST_BAND; d++) {
        var cands = d === 0 ? [first] : [first + d, first - d];
        for (var j = 0; j < cands.length; j++) {
            var b = cands[j];
            if (b < Themes.FIRST_BAND || b > Themes.LAST_BAND) continue;
            if (code && byCode[code].counts[b - Themes.FIRST_BAND] === 0) continue;
            out.push(b);
        }
    }
    return out;
}

// ---- Solving ---------------------------------------------------------------

// The state of one attempt. `positions[k]` is the position after k moves of
// the stored line; `ply` is how many of them are on the board. Ply 1 (the
// opponent's first move) is where the player starts.
function startAttempt(puzzle) {
    var positions = [Chess.parseFen(puzzle.fen)];
    var sans = [];
    for (var i = 0; i < puzzle.moves.length; i++) {
        var pos = positions[i];
        var m = Chess.findUci(pos, puzzle.moves[i]);
        if (!m) throw new Error("illegal move " + puzzle.moves[i] + " in puzzle " + puzzle.id);
        sans.push(Chess.san(pos, m));
        positions.push(Chess.play(pos, m));
    }
    return {
        puzzle: puzzle,
        positions: positions,
        sans: sans,
        player: positions[1].turn,
        ply: 0,
        // A move off the line that is on the board, or null.
        wrong: null,
        failed: false,
        solved: false,
        // The player's mating move when it differs from the stored one.
        altMate: null
    };
}

// The position on the board.
function current(a) {
    if (a.wrong) return a.wrong.pos;
    if (a.altMate) return a.altMate.pos;
    return a.positions[a.ply];
}

// Last move on the board as {from, to} (0x88), or null.
function lastMove(a) {
    if (a.wrong) return a.wrong.move;
    if (a.altMate) return a.altMate.move;
    if (a.ply === 0) return null;
    return Chess.findUci(a.positions[a.ply - 1], a.puzzle.moves[a.ply - 1]);
}

function finished(a) {
    return a.ply >= a.puzzle.moves.length || a.altMate !== null;
}

// Whether the player is to move in a running attempt.
function playerToMove(a) {
    return !finished(a) && !a.wrong && a.ply >= 1 && a.ply % 2 === 1;
}

// Plays the player's move. Returns "next" when the opponent answers next,
// "solved" when the line is complete, "wrong" otherwise. A mating move is
// accepted even when it is not the stored one.
function playerMove(a, move) {
    var pos = a.positions[a.ply];
    var text = Chess.uci(move);
    if (text === a.puzzle.moves[a.ply]) {
        a.ply++;
        if (finished(a)) {
            a.solved = !a.failed;
            return "solved";
        }
        return "next";
    }
    var after = Chess.play(pos, move);
    if (Chess.isCheckmate(after)) {
        a.altMate = { pos: after, move: move, san: Chess.san(pos, move) };
        a.solved = !a.failed;
        return "solved";
    }
    a.wrong = { pos: after, move: move, san: Chess.san(pos, move) };
    a.failed = true;
    return "wrong";
}

// Plays the next stored move (the opponent's answer, or one step of the
// solution); takes a wrong move back first.
function advance(a) {
    a.wrong = null;
    if (!finished(a)) a.ply++;
}

// Takes the wrong move back.
function retry(a) {
    a.wrong = null;
}

// Marks the attempt failed (hint or solution used).
function giveUp(a) {
    a.failed = true;
    a.solved = false;
}

// The stored move the player should play now, as {from, to}.
function expectedMove(a) {
    return Chess.findUci(a.positions[a.ply], a.puzzle.moves[a.ply]);
}

// ---- History and statistics ---------------------------------------------------

var HISTORY_MAX = 1000;

// Adds an entry at the front, newest first, capped.
function addHistory(history, entry) {
    var out = [entry].concat(history);
    if (out.length > HISTORY_MAX) out.length = HISTORY_MAX;
    return out;
}

// Failed puzzles whose latest attempt is still a failure, newest first.
function failedQueue(history) {
    var latest = {}, out = [];
    for (var i = 0; i < history.length; i++) {
        var h = history[i];
        if (latest[h.id] !== undefined) continue;
        latest[h.id] = h.ok;
        if (!h.ok) out.push(h);
    }
    return out;
}

// Adds one rated attempt to the per-theme statistics {code: [tried, solved]}.
function addStats(stats, codes, ok) {
    var out = {};
    for (var k in stats) out[k] = stats[k].slice();
    for (var i = 0; i < codes.length; i++) {
        var c = codes[i];
        if (!out[c]) out[c] = [0, 0];
        out[c][0]++;
        if (ok) out[c][1]++;
    }
    return out;
}

// "12/15 · 80 %" or "" when never tried.
function statText(entry) {
    if (!entry || !entry[0]) return "";
    return entry[1] + "/" + entry[0] + " · " + Math.round(100 * entry[1] / entry[0]) + " %";
}

// Weak theme: under 60 % over at least 10 attempts.
function weak(entry) {
    return !!entry && entry[0] >= 10 && entry[1] / entry[0] < 0.6;
}

// ---- Série ---------------------------------------------------------------------

var STREAK_START = 800;
var STREAK_STEP = 60;
var STREAK_SECONDS = 300;

function streakTarget(solved) {
    return STREAK_START + STREAK_STEP * solved;
}

function pad2(n) { return (n < 10 ? "0" : "") + n; }

function clockText(seconds) {
    seconds = Math.max(0, Math.ceil(seconds));
    return Math.floor(seconds / 60) + ":" + pad2(seconds % 60);
}

function dateText(t) {
    var d = new Date(t * 1000);
    return pad2(d.getDate()) + "/" + pad2(d.getMonth() + 1) + " " + pad2(d.getHours()) + ":" + pad2(d.getMinutes());
}
