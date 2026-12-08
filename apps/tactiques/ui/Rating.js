.pragma library

// Glicko-1 rating of the player against puzzles. Each attempt is one game
// against the puzzle, rated r with deviation rd; the puzzle's own rating
// does not move.

var START = 1500;
var START_RD = 350;
// The deviation never drops below this, so the rating keeps following the
// player's level.
var MIN_RD = 60;
var MAX_RD = 350;
var MIN_RATING = 400;
var MAX_RATING = 3000;
// Deviation of every bundled puzzle.
var PUZZLE_RD = 75;

var Q = Math.LN10 / 400;

function g(rd) {
    return 1 / Math.sqrt(1 + 3 * Q * Q * rd * rd / (Math.PI * Math.PI));
}

// Probability that a player rated r solves a puzzle rated pr.
function expected(r, pr, prd) {
    return 1 / (1 + Math.pow(10, -g(prd) * (r - pr) / 400));
}

// New {rating, rd} after one attempt; `solved` is true or false.
function update(r, rd, pr, solved) {
    var gj = g(PUZZLE_RD);
    var e = expected(r, pr, PUZZLE_RD);
    var d2 = 1 / (Q * Q * gj * gj * e * (1 - e));
    var denom = 1 / (rd * rd) + 1 / d2;
    var nr = r + (Q / denom) * gj * ((solved ? 1 : 0) - e);
    var nrd = Math.sqrt(1 / denom);
    return {
        rating: Math.round(Math.max(MIN_RATING, Math.min(MAX_RATING, nr))),
        rd: Math.max(MIN_RD, Math.min(MAX_RD, Math.round(nrd)))
    };
}
