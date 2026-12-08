.pragma library
.import "Engine.js" as E

// Solvers for FreeCell and Klondike (where they see the face-down cards):
// a best-first search, used for hints and the offline deal check, and a
// depth-first one, the offline fallback. Both keep a table of positions
// already seen. A move heuristic gives the hint when the search runs out of
// time, and always in Spider.
//
// A step is [from, to, n] for a card move, or [-1] for the stock (draw,
// deal or recycle).

var STOCK_STEP = [-1];

function stepMove(g, step) {
    if (step[0] < 0)
        return E.stockMove(g);
    return E.makeMove(g, step[0], step[1], step[2]);
}

// Plays a step as the UI would (follow-up and safe moves included) and
// returns the group of atomic moves, or null when the step is not legal.
function playStep(g, step, auto) {
    var m = stepMove(g, step);
    if (!m)
        return null;
    return E.play(g, m, auto);
}

// Cards above the next card each foundation needs, summed over the suits.
function buried(g) {
    var need = E.foundRanks(g);
    var total = 0;
    for (var i = 0; i < g.tabs.length; i++) {
        var pile = g.piles[g.tabs[i]];
        for (var j = 0; j < pile.length; j++) {
            var c = pile[j];
            if (g.rank[c] === need[g.suit[c]] + 1)
                total += pile.length - 1 - j;
        }
    }
    return total;
}

function foundCount(g) {
    var c = 0;
    for (var i = 0; i < g.found.length; i++)
        c += g.piles[g.found[i]].length;
    return c;
}

// Weights of the position value, tuned on the first FreeCell and Klondike
// deals (tools/bench.mjs).
var W = { found: 20, buried: 3, empty: 8, down: 6, broken: 2, cell: 6 };

// Position value: higher is closer to a win.
function score(g) {
    var s = W.found * foundCount(g) - W.buried * buried(g);
    var i;
    for (i = 0; i < g.tabs.length; i++) {
        var pile = g.piles[g.tabs[i]];
        if (!pile.length) {
            s += W.empty;
            continue;
        }
        for (var j = 0; j < pile.length; j++) {
            if (!g.up[pile[j]])
                s -= W.down;
            else if (j > 0 && g.up[pile[j - 1]] && !E.stacks(g, pile[j], pile[j - 1]))
                s -= W.broken;
        }
    }
    for (i = 0; i < g.cells.length; i++)
        if (g.piles[g.cells[i]].length)
            s -= W.cell;
    return s;
}

// Candidate steps for the search, without moves that cannot help: parts of
// a Klondike run, cards coming back from a foundation, part of a FreeCell
// run onto an empty column.
function candidates(g) {
    var moves = E.legalMoves(g);
    var out = [];
    for (var i = 0; i < moves.length; i++) {
        var from = moves[i][0], to = moves[i][1], n = moves[i][2];
        var kf = g.kind[from], kt = g.kind[to];
        if (kf === E.FOUND)
            continue;
        if (kf === E.TAB && kt === E.TAB) {
            var max = E.maxRun(g, from);
            if (n < max) {
                if (g.variant === E.KLONDIKE) {
                    var pile = g.piles[from];
                    var exposed = pile[pile.length - n - 1];
                    if (!exposesFoundation(g, exposed))
                        continue;
                } else if (!g.piles[to].length) {
                    continue;
                }
            }
        }
        out.push(moves[i]);
    }
    if (E.stockMove(g))
        out.push(STOCK_STEP);
    return out;
}

function exposesFoundation(g, card) {
    var r = E.foundRanks(g);
    return g.rank[card] === r[g.suit[card]] + 1;
}

// Searches for a win from g (left unchanged). Gives up after `budget`
// positions or `ms` milliseconds. Returns { path, nodes, complete } where
// path is the list of steps to a win or null, and complete tells that the
// whole reachable space was explored (so null means lost).
function solve(g, budget, ms, auto, skip) {
    var w = E.clone(g);
    var useAuto = auto !== false;
    var seen = {};
    seen[E.positionKey(w)] = true;
    var deadline = ms ? Date.now() + ms : 0;
    var nodes = 0;
    if (E.isWon(w))
        return { path: [], nodes: 0, complete: true };
    var frames = [{ cands: without(ordered(w, useAuto), skip), i: 0, group: null, step: null }];
    while (frames.length) {
        if (nodes >= budget || (deadline && (nodes & 63) === 0 && Date.now() > deadline))
            return { path: null, nodes: nodes, complete: false };
        var fr = frames[frames.length - 1];
        if (fr.i >= fr.cands.length) {
            frames.pop();
            if (fr.group)
                E.undoGroup(w, fr.group);
            continue;
        }
        var step = fr.cands[fr.i++];
        var group = playStep(w, step, useAuto);
        if (!group)
            continue;
        var key = E.positionKey(w);
        if (seen[key]) {
            E.undoGroup(w, group);
            continue;
        }
        seen[key] = true;
        nodes++;
        if (E.isWon(w)) {
            var path = [];
            for (var k = 1; k < frames.length; k++)
                path.push(frames[k].step);
            path.push(step);
            return { path: path, nodes: nodes, complete: true };
        }
        frames.push({ cands: ordered(w, useAuto), i: 0, group: group, step: step });
    }
    return { path: null, nodes: nodes, complete: true };
}

// Best-first variant: always expands the most promising position seen so
// far, which avoids the long dead branches a depth-first walk can enter.
// Stores positions, so it is meant for bounded budgets.
function solveBest(g, budget, ms, auto, skip) {
    var useAuto = auto !== false;
    var root = E.clone(g);
    if (E.isWon(root))
        return { path: [], nodes: 0, complete: true };
    var seen = {};
    seen[E.positionKey(root)] = true;
    var heap = [];
    var deadline = ms ? Date.now() + ms : 0;
    var nodes = 0;
    push(heap, { v: score(root), g: root, parent: null, step: null, depth: 0 });
    while (heap.length) {
        // One expansion is the unit of work, so the clock is read before
        // each: on the tablet an expansion takes tens of milliseconds.
        if (nodes >= budget || (deadline && Date.now() > deadline))
            return { path: null, nodes: nodes, complete: false };
        var node = pop(heap);
        var cands = candidates(node.g);
        if (!node.parent)
            cands = without(cands, skip);
        for (var i = 0; i < cands.length; i++) {
            var w = E.clone(node.g);
            var group = playStep(w, cands[i], useAuto);
            if (!group)
                continue;
            var key = E.positionKey(w);
            if (seen[key])
                continue;
            seen[key] = true;
            nodes++;
            var child = { v: 0, g: w, parent: node, step: cands[i], depth: node.depth + 1 };
            if (E.isWon(w)) {
                var path = [];
                for (var n = child; n.parent; n = n.parent)
                    path.unshift(n.step);
                return { path: path, nodes: nodes, complete: true };
            }
            child.v = score(w);
            push(heap, child);
        }
        node.g = null;
    }
    return { path: null, nodes: nodes, complete: true };
}

// The candidates other than `skip` (a step, or null).
function without(cands, skip) {
    if (!skip)
        return cands;
    return cands.filter(function (c) {
        return !(c[0] === skip[0] && c[1] === skip[1] && c[2] === skip[2]);
    });
}

// Binary max-heap on .v.
function push(h, x) {
    h.push(x);
    var i = h.length - 1;
    while (i > 0) {
        var p = (i - 1) >> 1;
        if (h[p].v >= h[i].v)
            break;
        var t = h[p]; h[p] = h[i]; h[i] = t;
        i = p;
    }
}

function pop(h) {
    var top = h[0];
    var last = h.pop();
    if (h.length) {
        h[0] = last;
        var i = 0;
        for (;;) {
            var l = 2 * i + 1, r = l + 1, m = i;
            if (l < h.length && h[l].v > h[m].v) m = l;
            if (r < h.length && h[r].v > h[m].v) m = r;
            if (m === i) break;
            var t = h[m]; h[m] = h[i]; h[i] = t;
            i = m;
        }
    }
    return top;
}

// Candidates sorted by the value of the position each one leads to.
function ordered(g, auto) {
    var cands = candidates(g);
    var scored = [];
    for (var i = 0; i < cands.length; i++) {
        var group = playStep(g, cands[i], auto);
        if (!group)
            continue;
        var v = score(g);
        if (cands[i][0] < 0)
            v -= 4;
        scored.push({ s: v, step: cands[i] });
        E.undoGroup(g, group);
    }
    scored.sort(function (a, b) { return b.s - a.s; });
    return scored.map(function (x) { return x.step; });
}

// --- hints ---------------------------------------------------------------

// Value of one step for a hint, from what a player can see; <= 0 means not
// worth suggesting. `last` is the previous user step, so that its reverse
// is not suggested.
function stepValue(g, mv, last) {
    var from = mv[0], to = mv[1], n = mv[2];
    var kf = g.kind[from], kt = g.kind[to];
    if (last && last[0] === to && last[1] === from && last[2] === n)
        return 0;
    if (kf === E.FOUND)
        return 0;
    var pile = g.piles[from];
    var base = pile[pile.length - n];
    var below = pile.length - n - 1;
    var belowCard = below >= 0 ? pile[below] : -1;
    var reveals = kf === E.TAB && belowCard >= 0 && !g.up[belowCard];
    var empties = kf === E.TAB && below < 0;
    var v = 0;
    if (kt === E.FOUND)
        v += 100;
    if (reveals) {
        var hidden = 0;
        for (var i = 0; i <= below; i++)
            if (!g.up[pile[i]])
                hidden++;
        v += 60 + 3 * hidden;
    }
    if (kt === E.TAB) {
        var dest = g.piles[to];
        if (!dest.length) {
            // An empty column is worth spending on a run that frees a
            // face-down card, or on a king in Klondike. In FreeCell it also
            // takes a card or run off its column; in Spider the stock
            // cannot be dealt until every column is filled.
            var onAny = belowCard >= 0 && g.up[belowCard] && E.stacks(g, base, belowCard);
            if (reveals || (g.variant === E.KLONDIKE && kf === E.WASTE))
                v -= 10;
            else if (g.variant === E.FREECELL && !empties && !onAny)
                v += kf === E.CELL ? 1 : 3 + n;
            else if (g.variant === E.SPIDER && g.piles[g.stock].length && !empties)
                v += onAny ? 1 : 4;
            else
                return 0;
        } else {
            var t = dest[dest.length - 1];
            var onParent = belowCard >= 0 && g.up[belowCard] && E.stacks(g, base, belowCard);
            if (g.variant === E.SPIDER) {
                var same = g.suit[t] === g.suit[base];
                var wasSame = onParent && g.suit[belowCard] === g.suit[base];
                if (wasSame)
                    return 0;
                if (same)
                    v += 40 + n;
                else if (!reveals && !empties)
                    return 0;
                else
                    v += 5;
            } else {
                if (onParent && !exposesFoundation(g, belowCard))
                    return 0;
                v += kf === E.WASTE || kf === E.CELL ? 30 : 10;
            }
        }
        if (empties)
            v += 25;
    }
    if (kt === E.CELL) {
        if (reveals || (belowCard >= 0 && exposesFoundation(g, belowCard)))
            v -= 20;
        else if (g.variant === E.FREECELL && !empties && !(belowCard >= 0 && E.stacks(g, base, belowCard)))
            v += 2;
        else
            return 0;
    }
    if (g.variant === E.SPIDER && kt === E.TAB) {
        // A run that would complete a suit.
        var group = E.play(g, E.makeMove(g, from, to, n), false);
        if (group.length > 1)
            v += 200;
        E.undoGroup(g, group);
    }
    return v;
}

function heuristicHint(g, last) {
    var moves = E.legalMoves(g);
    var best = null, bestValue = 0;
    for (var i = 0; i < moves.length; i++) {
        var v = stepValue(g, moves[i], last);
        if (v > bestValue) {
            best = moves[i];
            bestValue = v;
        }
    }
    if (best)
        return best;
    if (E.stockMove(g))
        return STOCK_STEP;
    // Nothing useful: any legal move other than the way back, so that
    // "no move" is only said when there is none.
    for (i = 0; i < moves.length; i++)
        if (g.kind[moves[i][0]] !== E.FOUND && !(last && last[0] === moves[i][1] && last[1] === moves[i][0] && last[2] === moves[i][2]))
            return moves[i];
    return null;
}

// Hint for the current position: { step, how, nodes, ms }. `how` is
// "solver" when the step comes from a found win, "lost" when the search
// proved there is none, "guess" for the heuristic, "none" when nothing
// moves.
function hint(g, last, budget, ms, auto) {
    var t0 = Date.now();
    var res = null;
    // Undoing the previous move is never suggested.
    var back = last ? [last[1], last[0], last[2]] : null;
    if (g.variant !== E.SPIDER) {
        res = solveBest(g, budget, ms, auto, back);
        if (res.path && res.path.length)
            return { step: res.path[0], how: "solver", nodes: res.nodes, ms: Date.now() - t0 };
        // With the way back left out, an exhausted search proves nothing.
        if (res.path === null && res.complete && !back)
            return { step: null, how: "lost", nodes: res.nodes, ms: Date.now() - t0 };
    }
    var step = heuristicHint(g, last);
    return { step: step, how: step ? "guess" : "none", nodes: res ? res.nodes : 0, ms: Date.now() - t0 };
}
