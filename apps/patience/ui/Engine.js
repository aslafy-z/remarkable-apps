.pragma library

// Rules of the three patience games, shared by the UI, the solver and the
// offline deal checker (tools/). Plain JavaScript: no QML API, so that node
// can load it too.
//
// A game is a mutable object:
//   variant      KLONDIKE, FREECELL or SPIDER
//   opts         { draw: 1|3, suits: 1|2|4 }
//   seed         deal number
//   suit[id]     0 spades, 1 hearts, 2 clubs, 3 diamonds (odd = red)
//   rank[id]     1 (ace) .. 13 (king)
//   up[id]       face up
//   piles[p]     card ids, bottom first
//   kind[p]      STOCK, WASTE, FOUND, CELL or TAB
//   stock, waste index of those piles, -1 when absent
//   found, cells, tabs   indices of the piles of each kind
//
// Atomic moves are small arrays, so a history serialises as plain JSON:
//   [MOVE, from, to, n, flip]  n cards from the top of `from` onto `to`;
//                              flip is 1 when the card left on top of
//                              `from` was turned face up
//   [DRAW, k]                  Klondike: k cards from stock to waste;
//                              Spider: one card from the stock on each column
//   [RECYCLE, k]               Klondike: the k waste cards back to the stock

var KLONDIKE = "klondike";
var FREECELL = "freecell";
var SPIDER = "spider";

var STOCK = 0, WASTE = 1, FOUND = 2, CELL = 3, TAB = 4;
var MOVE = 0, DRAW = 1, RECYCLE = 2;

var RANKS = ["", "A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "V", "D", "R"];
var SUIT_GLYPHS = ["♠", "♥", "♣", "♦"];

function isRed(s) {
    return (s & 1) === 1;
}

// Deterministic generator (mulberry32) so that a deal number always gives
// the same cards.
function rng(seed) {
    var a = seed >>> 0;
    return function () {
        a = (a + 0x6D2B79F5) >>> 0;
        var t = a;
        t = Math.imul(t ^ (t >>> 15), t | 1);
        t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
}

function shuffle(arr, rand) {
    for (var i = arr.length - 1; i > 0; i--) {
        var j = Math.floor(rand() * (i + 1));
        var t = arr[i];
        arr[i] = arr[j];
        arr[j] = t;
    }
    return arr;
}

// The numbered FreeCell deals in the order of the classic Windows game: a
// linear congruential generator picks cards from an ordered deck (aces
// first, clubs diamonds hearts spades). Returns 52 codes, rank * 4 + suit
// in that order, in dealing order (row by row over 8 columns).
function msDeal(seed) {
    var cards = [];
    for (var i = 0; i < 52; i++)
        cards.push(51 - i);
    var state = seed;
    for (i = 0; i < 52; i++) {
        state = (state * 214013 + 2531011) % 2147483648;
        var r = Math.floor(state / 65536);
        var j = 51 - r % (52 - i);
        var t = cards[i];
        cards[i] = cards[j];
        cards[j] = t;
    }
    return cards;
}

function addPiles(g, kind, count) {
    var list = [];
    for (var i = 0; i < count; i++) {
        list.push(g.piles.length);
        g.piles.push([]);
        g.kind.push(kind);
    }
    return list;
}

function blank(variant, opts, seed, n) {
    var g = {
        variant: variant,
        opts: { draw: opts && opts.draw === 3 ? 3 : 1, suits: opts && (opts.suits === 2 || opts.suits === 4) ? opts.suits : 1 },
        seed: seed,
        n: n,
        suit: [],
        rank: [],
        up: [],
        piles: [],
        kind: [],
        stock: -1,
        waste: -1,
        found: [],
        cells: [],
        tabs: []
    };
    for (var i = 0; i < n; i++)
        g.up.push(false);
    return g;
}

function newGame(variant, opts, seed) {
    var g, i, c, order;
    if (variant === FREECELL) {
        g = blank(FREECELL, opts, seed, 52);
        g.cells = addPiles(g, CELL, 4);
        g.found = addPiles(g, FOUND, 4);
        g.tabs = addPiles(g, TAB, 8);
        // Card id = Windows code, so the deal order needs no table.
        var msSuit = [2, 3, 1, 0]; // clubs diamonds hearts spades
        for (i = 0; i < 52; i++) {
            g.rank.push((i >> 2) + 1);
            g.suit.push(msSuit[i & 3]);
        }
        order = msDeal(seed);
        for (i = 0; i < 52; i++) {
            g.piles[g.tabs[i % 8]].push(order[i]);
            g.up[order[i]] = true;
        }
        return g;
    }
    if (variant === SPIDER) {
        g = blank(SPIDER, opts, seed, 104);
        g.stock = addPiles(g, STOCK, 1)[0];
        g.found = addPiles(g, FOUND, 8);
        g.tabs = addPiles(g, TAB, 10);
        var suitSets = { 1: [0], 2: [0, 1], 4: [0, 1, 2, 3] };
        var set = suitSets[g.opts.suits];
        for (i = 0; i < 104; i++) {
            g.rank.push(i % 13 + 1);
            g.suit.push(set[Math.floor(i / 13) % set.length]);
        }
        order = shuffle(range(104), rng(seed));
        var k = 0;
        for (i = 0; i < 10; i++) {
            var height = i < 4 ? 6 : 5;
            for (var h = 0; h < height; h++)
                g.piles[g.tabs[i]].push(order[k++]);
            g.up[top(g, g.tabs[i])] = true;
        }
        while (k < 104)
            g.piles[g.stock].push(order[k++]);
        return g;
    }
    g = blank(KLONDIKE, opts, seed, 52);
    g.stock = addPiles(g, STOCK, 1)[0];
    g.waste = addPiles(g, WASTE, 1)[0];
    g.found = addPiles(g, FOUND, 4);
    g.tabs = addPiles(g, TAB, 7);
    for (i = 0; i < 52; i++) {
        g.rank.push(i % 13 + 1);
        g.suit.push(Math.floor(i / 13));
    }
    order = shuffle(range(52), rng(seed));
    c = 0;
    for (var row = 0; row < 7; row++)
        for (var col = row; col < 7; col++)
            g.piles[g.tabs[col]].push(order[c++]);
    for (col = 0; col < 7; col++)
        g.up[top(g, g.tabs[col])] = true;
    while (c < 52)
        g.piles[g.stock].push(order[c++]);
    return g;
}

function range(n) {
    var a = [];
    for (var i = 0; i < n; i++)
        a.push(i);
    return a;
}

function clone(g) {
    var c = {};
    for (var k in g)
        c[k] = g[k];
    c.up = g.up.slice();
    c.piles = g.piles.map(function (p) { return p.slice(); });
    return c;
}

function top(g, p) {
    var pile = g.piles[p];
    return pile.length ? pile[pile.length - 1] : -1;
}

function cardName(g, id) {
    return RANKS[g.rank[id]] + SUIT_GLYPHS[g.suit[id]];
}

// --- rules ---------------------------------------------------------------

// Whether card a may lie directly on card b in a column.
function stacks(g, a, b) {
    if (g.rank[b] !== g.rank[a] + 1)
        return false;
    return g.variant === SPIDER || isRed(g.suit[a]) !== isRed(g.suit[b]);
}

// Whether the top n cards of pile p form a run that moves as a unit.
function runOK(g, p, n) {
    var pile = g.piles[p];
    if (n < 1 || n > pile.length)
        return false;
    var start = pile.length - n;
    if (!g.up[pile[start]])
        return false;
    for (var i = start + 1; i < pile.length; i++) {
        var a = pile[i], b = pile[i - 1];
        if (!g.up[a] || !stacks(g, a, b))
            return false;
        if (g.variant === SPIDER && g.suit[a] !== g.suit[b])
            return false;
    }
    return true;
}

// Longest run on top of pile p that may be picked up.
function maxRun(g, p) {
    var pile = g.piles[p];
    if (!pile.length || !g.up[pile[pile.length - 1]])
        return 0;
    if (g.kind[p] !== TAB)
        return 1;
    var n = 1;
    while (n < pile.length && runOK(g, p, n + 1))
        n++;
    return n;
}

function emptyCount(g, list, except) {
    var c = 0;
    for (var i = 0; i < list.length; i++)
        if (list[i] !== except && g.piles[list[i]].length === 0)
            c++;
    return c;
}

// FreeCell: how many cards can move at once onto pile `to`, through the
// free cells and the empty columns other than the destination.
function capacity(g, to) {
    return (emptyCount(g, g.cells, -1) + 1) * Math.pow(2, emptyCount(g, g.tabs, to));
}

// Whether the top n cards of `from` may be picked up at all.
function canPick(g, from, n) {
    var k = g.kind[from];
    if (!g.piles[from].length)
        return false;
    if (k === TAB)
        return runOK(g, from, n);
    if (n !== 1)
        return false;
    if (k === WASTE || k === CELL)
        return true;
    if (k === FOUND)
        return g.variant === KLONDIKE;
    return false;
}

function canMove(g, from, to, n) {
    if (from === to || !canPick(g, from, n))
        return false;
    var pile = g.piles[from];
    var card = pile[pile.length - n];
    var dest = g.piles[to];
    var k = g.kind[to];
    if (k === TAB) {
        if (g.variant === FREECELL && n > capacity(g, to))
            return false;
        if (!dest.length)
            return g.variant !== KLONDIKE || g.rank[card] === 13;
        var t = dest[dest.length - 1];
        return g.up[t] && stacks(g, card, t);
    }
    if (k === FOUND) {
        if (n !== 1 || g.variant === SPIDER || g.kind[from] === FOUND)
            return false;
        if (!dest.length)
            return g.rank[card] === 1;
        var f = dest[dest.length - 1];
        return g.suit[f] === g.suit[card] && g.rank[card] === g.rank[f] + 1;
    }
    if (k === CELL)
        return n === 1 && !dest.length;
    return false;
}

function makeMove(g, from, to, n) {
    var pile = g.piles[from];
    var below = pile.length - n - 1;
    var flip = g.kind[from] === TAB && below >= 0 && !g.up[pile[below]] ? 1 : 0;
    return [MOVE, from, to, n, flip];
}

// The stock action available now: a draw, a waste recycle, or null.
function stockMove(g) {
    if (g.stock < 0)
        return null;
    var stock = g.piles[g.stock];
    if (g.variant === SPIDER) {
        if (!stock.length || emptyCount(g, g.tabs, -1) > 0)
            return null;
        return [DRAW, g.tabs.length];
    }
    if (stock.length)
        return [DRAW, Math.min(g.opts.draw, stock.length)];
    var waste = g.piles[g.waste];
    if (waste.length)
        return [RECYCLE, waste.length];
    return null;
}

function apply(g, m) {
    var i, c;
    if (m[0] === MOVE) {
        var src = g.piles[m[1]];
        var cards = src.splice(src.length - m[3], m[3]);
        var dst = g.piles[m[2]];
        for (i = 0; i < cards.length; i++)
            dst.push(cards[i]);
        if (m[4])
            g.up[src[src.length - 1]] = true;
    } else if (m[0] === DRAW) {
        var stock = g.piles[g.stock];
        if (g.variant === SPIDER) {
            for (i = 0; i < g.tabs.length; i++) {
                c = stock.pop();
                g.up[c] = true;
                g.piles[g.tabs[i]].push(c);
            }
        } else {
            for (i = 0; i < m[1]; i++) {
                c = stock.pop();
                g.up[c] = true;
                g.piles[g.waste].push(c);
            }
        }
    } else if (m[0] === RECYCLE) {
        for (i = 0; i < m[1]; i++) {
            c = g.piles[g.waste].pop();
            g.up[c] = false;
            g.piles[g.stock].push(c);
        }
    }
}

function undo(g, m) {
    var i, c;
    if (m[0] === MOVE) {
        var src = g.piles[m[1]];
        if (m[4])
            g.up[src[src.length - 1]] = false;
        var dst = g.piles[m[2]];
        var cards = dst.splice(dst.length - m[3], m[3]);
        for (i = 0; i < cards.length; i++)
            src.push(cards[i]);
    } else if (m[0] === DRAW) {
        var stock = g.piles[g.stock];
        if (g.variant === SPIDER) {
            for (i = g.tabs.length - 1; i >= 0; i--) {
                c = g.piles[g.tabs[i]].pop();
                g.up[c] = false;
                stock.push(c);
            }
        } else {
            for (i = 0; i < m[1]; i++) {
                c = g.piles[g.waste].pop();
                g.up[c] = false;
                stock.push(c);
            }
        }
    } else if (m[0] === RECYCLE) {
        for (i = 0; i < m[1]; i++) {
            c = g.piles[g.stock].pop();
            g.up[c] = true;
            g.piles[g.waste].push(c);
        }
    }
}

function applyGroup(g, group) {
    for (var i = 0; i < group.length; i++)
        apply(g, group[i]);
}

function undoGroup(g, group) {
    for (var i = group.length - 1; i >= 0; i--)
        undo(g, group[i]);
}

// --- follow-up moves -----------------------------------------------------

// Rank on the foundation of each suit (0 when empty).
function foundRanks(g) {
    var r = [0, 0, 0, 0];
    for (var i = 0; i < g.found.length; i++) {
        var t = top(g, g.found[i]);
        if (t >= 0 && g.variant !== SPIDER)
            r[g.suit[t]] = g.rank[t];
    }
    return r;
}

// A card is safe to send up when no card of the other colour could still
// need it in a column.
function isSafe(g, card, ranks) {
    var r = g.rank[card];
    if (r <= 2)
        return true;
    var red = isRed(g.suit[card]);
    for (var s = 0; s < 4; s++)
        if (isRed(s) !== red && ranks[s] < r - 1)
            return false;
    return true;
}

// Foundation pile that accepts the top of `from`, or -1.
function foundationFor(g, from) {
    if (g.variant === SPIDER || g.kind[from] === FOUND)
        return -1;
    var c = top(g, from);
    if (c < 0 || !g.up[c])
        return -1;
    var r = g.rank[c], s = g.suit[c];
    for (var i = 0; i < g.found.length; i++) {
        var f = top(g, g.found[i]);
        if (r === 1 ? f < 0 : (f >= 0 && g.suit[f] === s && g.rank[f] === r - 1))
            return g.found[i];
    }
    return -1;
}

// Sources whose top card may go to a foundation, in a fixed order.
function foundationSources(g) {
    var list = [];
    if (g.waste >= 0)
        list.push(g.waste);
    return list.concat(g.cells, g.tabs);
}

// Next safe move to a foundation, or null. With all = true any card that
// fits goes, safe or not (the Ranger button).
function nextAuto(g, all) {
    if (g.variant === SPIDER)
        return null;
    var ranks = foundRanks(g);
    var src = foundationSources(g);
    for (var i = 0; i < src.length; i++) {
        // Draw 3 leaves the waste to the player: sending a card up changes
        // which cards the next passes reach.
        if (!all && src[i] === g.waste && g.opts.draw === 3)
            continue;
        var t = top(g, src[i]);
        if (t < 0 || !g.up[t])
            continue;
        var f = foundationFor(g, src[i]);
        if (f >= 0 && (all || isSafe(g, t, ranks)))
            return makeMove(g, src[i], f, 1);
    }
    return null;
}

// Spider: a complete king-to-ace run of one suit on top of a column.
function completedRun(g) {
    for (var i = 0; i < g.tabs.length; i++) {
        var p = g.tabs[i];
        var pile = g.piles[p];
        if (pile.length < 13 || g.rank[pile[pile.length - 1]] !== 1)
            continue;
        if (runOK(g, p, 13) && g.rank[pile[pile.length - 13]] === 13) {
            for (var f = 0; f < g.found.length; f++)
                if (!g.piles[g.found[f]].length)
                    return makeMove(g, p, g.found[f], 13);
        }
    }
    return null;
}

// Plays one user move (an atomic move) and what follows from it: Spider
// runs that are complete leave, and with auto = true safe cards go to the
// foundations. Returns the group of atomic moves applied, for undo.
function play(g, m, auto) {
    var group = [m];
    apply(g, m);
    for (;;) {
        var next = g.variant === SPIDER ? completedRun(g) : (auto ? nextAuto(g, false) : null);
        if (!next)
            break;
        apply(g, next);
        group.push(next);
    }
    return group;
}

// Sends every card that fits to the foundations, safe or not.
function collect(g) {
    var group = [];
    for (;;) {
        var next = nextAuto(g, true);
        if (!next)
            break;
        apply(g, next);
        group.push(next);
    }
    return group;
}

function isWon(g) {
    var c = 0;
    for (var i = 0; i < g.found.length; i++)
        c += g.piles[g.found[i]].length;
    return c === g.n;
}

// --- destinations --------------------------------------------------------

// Best destination for the top n cards of `from`, or -1: a foundation
// first, then a column that continues a run (same suit first in Spider),
// then a free cell, then an empty column (worth more than a cell).
function bestTarget(g, from, n) {
    var i, p;
    if (n === 1) {
        var up = foundationFor(g, from);
        if (up >= 0)
            return up;
    }
    var pile = g.piles[from];
    var card = pile[pile.length - n];
    var fallback = -1;
    for (i = 0; i < g.tabs.length; i++) {
        p = g.tabs[i];
        if (!g.piles[p].length || !canMove(g, from, p, n))
            continue;
        if (g.variant !== SPIDER || g.suit[top(g, p)] === g.suit[card])
            return p;
        if (fallback < 0)
            fallback = p;
    }
    if (fallback >= 0)
        return fallback;
    if (n === 1 && g.kind[from] !== CELL)
        for (i = 0; i < g.cells.length; i++)
            if (canMove(g, from, g.cells[i], 1))
                return g.cells[i];
    // A whole column moved to an empty one changes nothing.
    if (g.kind[from] === TAB && n === pile.length)
        return -1;
    for (i = 0; i < g.tabs.length; i++) {
        p = g.tabs[i];
        if (!g.piles[p].length && canMove(g, from, p, n))
            return p;
    }
    return -1;
}

// Every legal user move, as [from, to, n], without the obviously useless
// ones (a whole column onto an empty column, a card from one free cell to
// another, the same card to several empty columns or cells).
function legalMoves(g) {
    var out = [];
    var sources = foundationSources(g);
    if (g.variant === KLONDIKE)
        sources = sources.concat(g.found);
    var targets = g.tabs.concat(g.cells);
    for (var s = 0; s < sources.length; s++) {
        var from = sources[s];
        var pile = g.piles[from];
        var max = maxRun(g, from);
        if (!max)
            continue;
        var up = foundationFor(g, from);
        if (up >= 0)
            out.push([from, up, 1]);
        var topRank = g.rank[pile[pile.length - 1]];
        var emptyTabDone = false, emptyCellDone = false;
        for (var t = 0; t < targets.length; t++) {
            var to = targets[t];
            if (to === from)
                continue;
            var dest = g.piles[to];
            var k = g.kind[to];
            var n;
            if (k === TAB && dest.length) {
                // Ranks rise by one from the top of a run down to its
                // base, so only one run length can fit on this card.
                n = g.rank[dest[dest.length - 1]] - topRank;
                if (n >= 1 && n <= max && canMove(g, from, to, n))
                    out.push([from, to, n]);
            } else if (k === TAB) {
                if (emptyTabDone)
                    continue;
                emptyTabDone = true;
                for (n = 1; n <= max; n++)
                    if (!(g.kind[from] === TAB && n === pile.length) && canMove(g, from, to, n))
                        out.push([from, to, n]);
            } else if (k === CELL) {
                if (emptyCellDone || g.kind[from] === CELL || dest.length)
                    continue;
                emptyCellDone = true;
                if (canMove(g, from, to, 1))
                    out.push([from, to, 1]);
            }
        }
    }
    return out;
}

// --- persistence ---------------------------------------------------------

// Rebuilds a game from its deal and the groups of atomic moves played.
// Returns null when a move is not legal where it is replayed (a history
// saved by a build with other rules or another shuffle).
function replay(variant, opts, seed, history) {
    var g = newGame(variant, opts, seed);
    for (var i = 0; i < history.length; i++) {
        if (!groupLegal(g, history[i]))
            return null;
        applyGroup(g, history[i]);
    }
    return g;
}

// Whether atomic move m may be applied to g as it stands.
function atomicLegal(g, m) {
    if (!m || !m.length)
        return false;
    if (m[0] === MOVE) {
        var from = m[1], to = m[2], n = m[3];
        if (!(from >= 0 && from < g.piles.length && to >= 0 && to < g.piles.length && n >= 1))
            return false;
        var ok;
        if (g.variant === SPIDER && g.kind[to] === FOUND)
            ok = n === 13 && !g.piles[to].length && g.kind[from] === TAB && runOK(g, from, 13)
                && g.rank[g.piles[from][g.piles[from].length - 13]] === 13;
        else
            ok = canMove(g, from, to, n);
        return ok && makeMove(g, from, to, n)[4] === m[4];
    }
    var st = stockMove(g);
    return st !== null && st[0] === m[0] && st[1] === m[1];
}

// Whether a whole group applies legally, move after move; g is left as it
// was.
function groupLegal(g, group) {
    if (!group || !group.length)
        return false;
    var done = 0, ok = true;
    for (; done < group.length; done++) {
        if (!atomicLegal(g, group[done])) {
            ok = false;
            break;
        }
        apply(g, group[done]);
    }
    for (var i = done - 1; i >= 0; i--)
        undo(g, group[i]);
    return ok;
}

// Short key of the position, used by the solver to skip positions already
// seen. Column order does not matter, nor does the order of free cells.
function positionKey(g) {
    var parts = [];
    var cols = [];
    for (var i = 0; i < g.tabs.length; i++)
        cols.push(pileKey(g, g.tabs[i]));
    cols.sort();
    parts.push(cols.join("/"));
    if (g.cells.length) {
        var cells = [];
        for (i = 0; i < g.cells.length; i++)
            cells.push(pileKey(g, g.cells[i]));
        cells.sort();
        parts.push(cells.join(""));
    }
    if (g.variant === SPIDER) {
        var done = 0;
        for (i = 0; i < g.found.length; i++)
            if (g.piles[g.found[i]].length)
                done++;
        parts.push(done);
    } else {
        parts.push(foundRanks(g).join(","));
    }
    if (g.stock >= 0)
        parts.push(pileKey(g, g.stock));
    if (g.waste >= 0)
        parts.push(pileKey(g, g.waste));
    return parts.join("|");
}

function pileKey(g, p) {
    var pile = g.piles[p];
    var s = "";
    for (var i = 0; i < pile.length; i++)
        s += String.fromCharCode((g.up[pile[i]] ? 48 : 160) + pile[i]);
    return s;
}
