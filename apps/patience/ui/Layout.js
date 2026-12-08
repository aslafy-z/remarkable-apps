.pragma library
.import "Engine.js" as E

// Where every pile and card sits on the board, and which pile a tap hits.
// Pure functions of the game and the board size, in board pixels.
//
// The stock (and the waste, the free cells) sit on the right of the top
// row, next to the control rail; the foundations are on the left.

function columnsOf(g) {
    return g.variant === E.SPIDER ? 10 : (g.variant === E.FREECELL ? 8 : 7);
}

// Fan offsets at scale 1: face-up cards keep at least their index band
// visible, face-down cards only a sliver.
var UP = { klondike: 72, freecell: 66, spider: 56 };
var DOWN = { klondike: 24, freecell: 24, spider: 20 };
var UP_MIN = 40;
var DOWN_MIN = 8;

function compute(g, width, height, s) {
    var cols = columnsOf(g);
    var margin = Math.round(10 * s);
    var pitch = (width - 2 * margin) / cols;
    var cw = Math.floor(pitch * 0.93);
    var ch = Math.round(cw * 1.4);
    var topY = Math.round(12 * s);
    var tabY = topY + ch + Math.round(24 * s);
    var L = {
        cols: cols, margin: margin, pitch: pitch, cw: cw, ch: ch,
        topY: topY, tabY: tabY, width: width, height: height, s: s,
        slots: [], pos: [], up: Math.round(UP[g.variant] * s),
        fan: 0
    };
    function colX(i) {
        return Math.round(margin + i * pitch + (pitch - cw) / 2);
    }
    L.colX = [];
    for (var i = 0; i < cols; i++)
        L.colX.push(colX(i));
    var p, k;
    for (p = 0; p < g.piles.length; p++)
        L.slots.push({ x: 0, y: topY, w: cw, h: ch });
    if (g.variant === E.KLONDIKE) {
        for (k = 0; k < 4; k++)
            L.slots[g.found[k]].x = colX(k);
        L.slots[g.stock].x = colX(6);
        // The waste fans over columns 4 and 5, its top card rightmost.
        L.fan = Math.min(Math.round(60 * s), Math.floor((colX(6) - colX(4) - cw - Math.round(12 * s)) / 2));
        L.slots[g.waste].x = colX(4);
        L.slots[g.waste].w = cw + 2 * L.fan;
    } else if (g.variant === E.FREECELL) {
        for (k = 0; k < 4; k++) {
            L.slots[g.found[k]].x = colX(k);
            L.slots[g.cells[k]].x = colX(k + 4);
        }
    } else {
        for (k = 0; k < 8; k++)
            L.slots[g.found[k]].x = colX(k);
        // Remaining deals fan to the left of the last column.
        L.fan = Math.round(16 * s);
        L.slots[g.stock].x = colX(9) - 4 * L.fan;
        L.slots[g.stock].w = cw + 4 * L.fan;
    }
    for (k = 0; k < g.tabs.length; k++) {
        p = g.tabs[k];
        L.slots[p].x = colX(k);
        L.slots[p].y = tabY;
        L.slots[p].h = height - tabY;
    }

    for (var c = 0; c < g.n; c++)
        L.pos.push({ x: 0, y: 0, z: 0 });
    for (p = 0; p < g.piles.length; p++)
        place(g, L, p);
    return L;
}

// Offsets of one column so that it fits above the bottom edge: face-down
// spacing shrinks first, then face-up spacing.
function columnOffsets(g, L, p) {
    var pile = g.piles[p];
    var down = 0, up = 0;
    for (var i = 0; i < pile.length - 1; i++) {
        if (g.up[pile[i]])
            up++;
        else
            down++;
    }
    var avail = L.height - L.tabY - Math.round(8 * L.s) - L.ch;
    var du = L.up, dd = Math.round(DOWN[g.variant] * L.s);
    if (down * dd + up * du > avail)
        dd = Math.max(Math.round(DOWN_MIN * L.s), Math.floor((avail - up * du) / Math.max(1, down)));
    if (down * dd + up * du > avail)
        du = Math.max(Math.round(UP_MIN * L.s), Math.floor((avail - down * dd) / Math.max(1, up)));
    if (down * dd + up * du > avail)
        du = Math.max(1, Math.floor((avail - down * dd) / Math.max(1, up)));
    return { up: du, down: dd };
}

function place(g, L, p) {
    var pile = g.piles[p];
    var slot = L.slots[p];
    var kind = g.kind[p];
    var i, c;
    if (kind === E.TAB) {
        var off = columnOffsets(g, L, p);
        var y = slot.y;
        for (i = 0; i < pile.length; i++) {
            c = pile[i];
            L.pos[c] = { x: slot.x, y: y, z: 10 + i };
            y += g.up[c] ? off.up : off.down;
        }
        return;
    }
    if (kind === E.WASTE) {
        var shown = g.opts.draw === 3 ? Math.min(3, pile.length) : Math.min(1, pile.length);
        for (i = 0; i < pile.length; i++) {
            var rank = i - (pile.length - shown);
            L.pos[pile[i]] = { x: slot.x + Math.max(0, rank) * L.fan, y: slot.y, z: 1 + i };
        }
        return;
    }
    if (kind === E.STOCK && g.variant === E.SPIDER) {
        var groups = Math.ceil(pile.length / 10);
        for (i = 0; i < pile.length; i++) {
            var grp = Math.floor(i / 10);
            L.pos[pile[i]] = { x: slot.x + (4 - (groups - 1 - grp)) * L.fan, y: slot.y, z: 1 + i };
        }
        return;
    }
    for (i = 0; i < pile.length; i++)
        L.pos[pile[i]] = { x: slot.x, y: slot.y, z: 1 + i };
}

// Rectangle covering the cards from index i to the top of pile p (the
// empty slot when there is none).
function runRect(g, L, p, i) {
    var pile = g.piles[p];
    if (!pile.length || i < 0)
        return { x: L.slots[p].x, y: L.slots[p].y, w: L.cw, h: L.ch };
    var first = L.pos[pile[i]], last = L.pos[pile[pile.length - 1]];
    return { x: Math.min(first.x, last.x), y: first.y, w: Math.abs(last.x - first.x) + L.cw, h: last.y - first.y + L.ch };
}

// What a tap at (x, y) hits: { pile, index } where index is the card under
// the finger (-1 for an empty slot or below a column), or null.
function hit(g, L, x, y) {
    var p, slot;
    if (y < L.tabY - Math.round(12 * L.s)) {
        for (p = 0; p < g.piles.length; p++) {
            if (g.kind[p] === E.TAB)
                continue;
            slot = L.slots[p];
            var pad = Math.round(8 * L.s);
            if (x >= slot.x - pad && x < slot.x + slot.w + pad && y >= slot.y - pad && y < slot.y + slot.h + pad) {
                var n = g.piles[p].length;
                return { pile: p, index: n ? n - 1 : -1 };
            }
        }
        return null;
    }
    // Columns take the whole pitch, so the gap between two cards is no dead
    // zone.
    var col = Math.floor((x - L.margin) / L.pitch);
    if (col < 0 || col >= g.tabs.length)
        return null;
    p = g.tabs[col];
    var pile = g.piles[p];
    for (var i = pile.length - 1; i >= 0; i--)
        if (y >= L.pos[pile[i]].y)
            return { pile: p, index: (i === pile.length - 1 && y > L.pos[pile[i]].y + L.ch) ? -1 : i };
    return { pile: p, index: -1 };
}
