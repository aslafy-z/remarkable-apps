.pragma library

// Game rules, independent of the UI so that they can be tested alone.
// A game is a plain object; every function mutates it in place.

// Cell states.
var HIDDEN = 0;
var OPEN = 1;
var FLAG = 2;

// Codes returned by view() for each cell.
var V_HIDDEN = -1;
var V_FLAG = -2;
var V_MINE = 9;       // mine shown at the end of a lost game
var V_BOOM = 10;      // the mine that was hit
var V_WRONG = 11;     // flag on a cell without a mine, shown when lost

var LEVELS = [
    { key: "easy", name: "Facile", cols: 9, rows: 12, mines: 15 },
    { key: "medium", name: "Moyen", cols: 12, rows: 16, mines: 32 },
    { key: "hard", name: "Difficile", cols: 15, rows: 20, mines: 60 },
    { key: "expert", name: "Expert", cols: 18, rows: 24, mines: 99 }
];

function level(key) {
    for (var i = 0; i < LEVELS.length; i++)
        if (LEVELS[i].key === key)
            return LEVELS[i];
    return LEVELS[0];
}

function create(cols, rows, mines) {
    var n = cols * rows;
    var g = {
        cols: cols, rows: rows, mines: mines,
        mine: [], adj: [], state: [],
        placed: false, over: false, won: false,
        opened: 0, flags: 0, boom: -1
    };
    for (var i = 0; i < n; i++) {
        g.mine.push(false);
        g.adj.push(0);
        g.state.push(HIDDEN);
    }
    return g;
}

function neighbours(g, i) {
    var x = i % g.cols, y = Math.floor(i / g.cols), out = [];
    for (var dy = -1; dy <= 1; dy++)
        for (var dx = -1; dx <= 1; dx++) {
            if (!dx && !dy)
                continue;
            var nx = x + dx, ny = y + dy;
            if (nx >= 0 && ny >= 0 && nx < g.cols && ny < g.rows)
                out.push(ny * g.cols + nx);
        }
    return out;
}

// Places the mines away from the first opened cell and its neighbours, so
// the first tap always opens an area. rand() returns a float in [0, 1).
function place(g, first, rand) {
    rand = rand || Math.random;
    var banned = {};
    banned[first] = true;
    var around = neighbours(g, first);
    // On a tiny board keep at least the first cell free.
    if (g.cols * g.rows - 1 - around.length >= g.mines)
        for (var k = 0; k < around.length; k++)
            banned[around[k]] = true;
    var pool = [];
    for (var i = 0; i < g.mine.length; i++)
        if (!banned[i])
            pool.push(i);
    for (var m = 0; m < g.mines && pool.length; m++) {
        var j = Math.floor(rand() * pool.length);
        g.mine[pool[j]] = true;
        pool[j] = pool[pool.length - 1];
        pool.pop();
    }
    computeAdj(g);
    g.placed = true;
}

function computeAdj(g) {
    for (var i = 0; i < g.mine.length; i++) {
        var nb = neighbours(g, i), c = 0;
        for (var k = 0; k < nb.length; k++)
            if (g.mine[nb[k]])
                c++;
        g.adj[i] = c;
    }
}

// Opens a hidden cell, flooding through zero cells. Returns true when
// something changed.
function open(g, i, rand) {
    if (g.over || g.state[i] !== HIDDEN)
        return false;
    if (!g.placed)
        place(g, i, rand);
    if (g.mine[i]) {
        g.state[i] = OPEN;
        g.boom = i;
        g.over = true;
        g.won = false;
        return true;
    }
    var stack = [i];
    while (stack.length) {
        var c = stack.pop();
        if (g.state[c] !== HIDDEN)
            continue;
        g.state[c] = OPEN;
        g.opened++;
        if (g.adj[c] === 0) {
            var nb = neighbours(g, c);
            for (var k = 0; k < nb.length; k++)
                if (g.state[nb[k]] === HIDDEN && !g.mine[nb[k]])
                    stack.push(nb[k]);
        }
    }
    checkWin(g);
    return true;
}

function toggleFlag(g, i) {
    if (g.over || g.state[i] === OPEN)
        return false;
    if (g.state[i] === FLAG) {
        g.state[i] = HIDDEN;
        g.flags--;
    } else {
        g.state[i] = FLAG;
        g.flags++;
    }
    return true;
}

// On an open number whose flags around it match, opens the other
// neighbours.
function chord(g, i) {
    if (g.over || g.state[i] !== OPEN || g.adj[i] === 0)
        return false;
    var nb = neighbours(g, i), flags = 0, k;
    for (k = 0; k < nb.length; k++)
        if (g.state[nb[k]] === FLAG)
            flags++;
    if (flags !== g.adj[i])
        return false;
    var changed = false;
    for (k = 0; k < nb.length && !g.over; k++)
        if (g.state[nb[k]] === HIDDEN)
            changed = open(g, nb[k]) || changed;
    return changed;
}

function checkWin(g) {
    if (!g.over && g.opened === g.cols * g.rows - g.mines) {
        g.over = true;
        g.won = true;
        // Flag the remaining mines, as the counter then reads zero.
        for (var i = 0; i < g.mine.length; i++)
            if (g.mine[i] && g.state[i] !== FLAG) {
                g.state[i] = FLAG;
                g.flags++;
            }
    }
}

// One code per cell for the board view.
function view(g) {
    var out = [];
    var lost = g.over && !g.won;
    for (var i = 0; i < g.state.length; i++) {
        var s = g.state[i];
        if (s === OPEN)
            out.push(g.mine[i] ? V_BOOM : g.adj[i]);
        else if (s === FLAG)
            out.push(lost && !g.mine[i] ? V_WRONG : V_FLAG);
        else
            out.push(lost && g.mine[i] ? V_MINE : V_HIDDEN);
    }
    return out;
}

// Compact text form for saving a game in progress.
function save(g) {
    var cells = "";
    for (var i = 0; i < g.state.length; i++)
        cells += String((g.mine[i] ? 4 : 0) + g.state[i]);
    return [g.cols, g.rows, g.mines, g.placed ? 1 : 0, cells].join(":");
}

function load(text) {
    var p = String(text || "").split(":");
    if (p.length !== 5)
        return null;
    var cols = parseInt(p[0], 10), rows = parseInt(p[1], 10), mines = parseInt(p[2], 10);
    if (!(cols > 0 && rows > 0 && mines > 0) || p[4].length !== cols * rows)
        return null;
    var g = create(cols, rows, mines);
    g.placed = p[3] === "1";
    for (var i = 0; i < p[4].length; i++) {
        var v = parseInt(p[4].charAt(i), 10);
        if (isNaN(v) || v > 6 || (v & 3) === 3)
            return null;
        g.mine[i] = v >= 4;
        g.state[i] = v & 3;
        if (g.state[i] === OPEN) {
            if (g.mine[i])
                return null;
            g.opened++;
        } else if (g.state[i] === FLAG) {
            g.flags++;
        }
    }
    computeAdj(g);
    return g;
}

function formatTime(seconds) {
    var m = Math.floor(seconds / 60), s = seconds % 60;
    return m + ":" + (s < 10 ? "0" : "") + s;
}
