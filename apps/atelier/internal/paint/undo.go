package paint

import (
	"bytes"
	"compress/flate"
	"io"
	"os"
)

type tileKey struct {
	l   *Layer
	idx int
}

// Action is one undoable step: tile contents before and after, and the
// layer list and properties around it.
type Action struct {
	before map[tileKey]*Tile // raw copies while recording, nil for an empty tile
	tiles  []tileChange

	layersBefore, layersAfter []*Layer
	curBefore, curAfter       int
	props                     []propChange
}

type tileChange struct {
	key           tileKey
	before, after blob
}

type propChange struct {
	l             *Layer
	before, after LayerProps
}

// LayerProps are the layer settings undo restores.
type LayerProps struct {
	Name    string
	Visible bool
	Opacity uint8
}

func (a *Action) touch(l *Layer, idx int) {
	k := tileKey{l, idx}
	if _, ok := a.before[k]; ok {
		return
	}
	var c *Tile
	if t := l.Tiles[idx]; t != nil {
		c = new(Tile)
		*c = *t
	}
	a.before[k] = c
}

// blob is a flate-compressed tile, kept in memory or spilled to a file.
type blob struct {
	data      []byte // nil when spilled or for an empty tile
	off, n    int64
	spilled   bool
	empty     bool
	rawLength int
}

func pack(t *Tile) blob {
	if t == nil || t.Empty() {
		return blob{empty: true}
	}
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestSpeed)
	w.Write(t.V[:])
	w.Write(t.A[:])
	w.Close()
	return blob{data: b.Bytes()}
}

// unpack decompresses a tile; ok is false when it cannot be read back.
func (h *History) unpack(b blob) (t *Tile, ok bool) {
	if b.empty {
		return nil, true
	}
	data := b.data
	if b.spilled {
		data = make([]byte, b.n)
		if h.spill == nil {
			return nil, false
		}
		if _, err := h.spill.ReadAt(data, b.off); err != nil {
			return nil, false
		}
	}
	t = new(Tile)
	r := flate.NewReader(bytes.NewReader(data))
	if _, err := io.ReadFull(r, t.V[:]); err != nil {
		return nil, false
	}
	if _, err := io.ReadFull(r, t.A[:]); err != nil {
		return nil, false
	}
	return t, true
}

// History is the undo and redo stack.
type History struct {
	done, undone []*Action
	mem          int
	// MemLimit is the compressed size kept in memory; older actions go to
	// SpillPath.
	MemLimit  int
	SpillPath string
	// SpillOK, when set, is asked before n more bytes go to the file; a
	// refusal keeps the history in memory.
	SpillOK  func(n int64) bool
	spill    *os.File
	spillEnd int64
}

// NewHistory returns an empty history.
func NewHistory() *History { return &History{MemLimit: 64 << 20} }

// History gives access to the undo stack, for settings and tests.
func (d *Doc) History() *History { return d.undo }

// CanUndo and CanRedo report whether there is something to undo or redo.
func (d *Doc) CanUndo() bool { return len(d.undo.done) > 0 }
func (d *Doc) CanRedo() bool { return len(d.undo.undone) > 0 }

// Begin starts recording an action. Changes to tiles and layers made until
// Commit are undone together.
func (d *Doc) Begin() {
	if d.act != nil {
		d.Commit()
	}
	d.dropCache()
	d.act = &Action{before: map[tileKey]*Tile{}, curBefore: d.Cur,
		layersBefore: append([]*Layer(nil), d.Layers...)}
}

// Recording reports whether an action is open.
func (d *Doc) Recording() bool { return d.act != nil }

// SetProps changes layer settings inside the open action.
func (d *Doc) SetProps(l *Layer, p LayerProps) {
	if d.act != nil {
		d.act.props = append(d.act.props, propChange{l, LayerProps{l.Name, l.Visible, l.Opacity}, p})
	}
	l.Name, l.Visible, l.Opacity = p.Name, p.Visible, p.Opacity
}

// Commit closes the open action and returns the rectangle it changed.
// An action that changed nothing is dropped.
func (d *Doc) Commit() Rect {
	a := d.act
	d.act = nil
	d.dropCache()
	if a == nil {
		return Rect{}
	}
	var changed Rect
	for k, bt := range a.before {
		at := k.l.Tiles[k.idx]
		if at != nil && at.Empty() {
			k.l.Tiles[k.idx] = nil
			at = nil
		}
		if bt == nil && at == nil {
			continue
		}
		if bt != nil && at != nil && *bt == *at {
			continue
		}
		c := tileChange{key: k, before: pack(bt), after: pack(at)}
		d.undo.mem += len(c.before.data) + len(c.after.data)
		a.tiles = append(a.tiles, c)
		changed = changed.Union(d.TileRect(k.idx))
	}
	a.before = nil
	a.layersAfter = append([]*Layer(nil), d.Layers...)
	a.curAfter = d.Cur
	sameLayers := len(a.layersBefore) == len(a.layersAfter)
	for i := 0; sameLayers && i < len(a.layersBefore); i++ {
		sameLayers = a.layersBefore[i] == a.layersAfter[i]
	}
	if sameLayers {
		a.layersBefore, a.layersAfter = nil, nil
	} else {
		changed = d.Bounds()
	}
	if len(a.props) > 0 {
		changed = d.Bounds()
	}
	if len(a.tiles) == 0 && a.layersAfter == nil && len(a.props) == 0 && a.curBefore == a.curAfter {
		return Rect{}
	}
	d.undo.done = append(d.undo.done, a)
	d.undo.dropUndone()
	d.undo.trim()
	return changed
}

// Cancel restores everything the open action changed and drops it.
func (d *Doc) Cancel() Rect {
	a := d.act
	d.act = nil
	d.dropCache()
	if a == nil {
		return Rect{}
	}
	var r Rect
	for k, bt := range a.before {
		k.l.Tiles[k.idx] = bt
		d.changed[k] = true
		r = r.Union(d.TileRect(k.idx))
	}
	for i := len(a.props) - 1; i >= 0; i-- {
		p := a.props[i]
		p.l.Name, p.l.Visible, p.l.Opacity = p.before.Name, p.before.Visible, p.before.Opacity
		r = d.Bounds()
	}
	if len(a.layersBefore) != len(d.Layers) {
		r = d.Bounds()
	}
	d.Layers = a.layersBefore
	d.Cur = a.curBefore
	return r
}

// Undo reverts the last action and returns the rectangle to redraw.
func (d *Doc) Undo() Rect {
	if d.act != nil {
		d.Commit()
	}
	h := d.undo
	if len(h.done) == 0 {
		return Rect{}
	}
	a := h.done[len(h.done)-1]
	h.done = h.done[:len(h.done)-1]
	h.undone = append(h.undone, a)
	return d.apply(a, true)
}

// Redo replays the last undone action.
func (d *Doc) Redo() Rect {
	h := d.undo
	if len(h.undone) == 0 {
		return Rect{}
	}
	a := h.undone[len(h.undone)-1]
	h.undone = h.undone[:len(h.undone)-1]
	h.done = append(h.done, a)
	return d.apply(a, false)
}

func (d *Doc) apply(a *Action, back bool) Rect {
	d.dropCache()
	var r Rect
	for _, c := range a.tiles {
		b := c.after
		if back {
			b = c.before
		}
		t, ok := d.undo.unpack(b)
		if !ok {
			// Unreadable history: leave the tile as it is rather than blank it.
			continue
		}
		c.key.l.Tiles[c.key.idx] = t
		d.changed[c.key] = true
		r = r.Union(d.TileRect(c.key.idx))
	}
	if back {
		for i := len(a.props) - 1; i >= 0; i-- {
			p := a.props[i]
			p.l.Name, p.l.Visible, p.l.Opacity = p.before.Name, p.before.Visible, p.before.Opacity
		}
	} else {
		for _, p := range a.props {
			p.l.Name, p.l.Visible, p.l.Opacity = p.after.Name, p.after.Visible, p.after.Opacity
		}
	}
	if len(a.props) > 0 {
		r = d.Bounds()
	}
	if a.layersBefore != nil {
		if back {
			d.Layers = append([]*Layer(nil), a.layersBefore...)
		} else {
			d.Layers = append([]*Layer(nil), a.layersAfter...)
		}
		r = d.Bounds()
	}
	if back {
		d.Cur = a.curBefore
	} else {
		d.Cur = a.curAfter
	}
	if d.Cur >= len(d.Layers) {
		d.Cur = len(d.Layers) - 1
	}
	return r
}

// trim moves the oldest in-memory tiles to the spill file while the
// history holds more than MemLimit bytes.
func (h *History) trim() {
	if h.mem <= h.MemLimit || h.SpillPath == "" {
		return
	}
	if h.spill == nil {
		f, err := os.OpenFile(h.SpillPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return
		}
		h.spill = f
	}
	for _, a := range h.done {
		for i := range a.tiles {
			for _, b := range []*blob{&a.tiles[i].before, &a.tiles[i].after} {
				if b.empty || b.spilled {
					continue
				}
				if h.SpillOK != nil && !h.SpillOK(int64(len(b.data))) {
					return
				}
				if _, err := h.spill.WriteAt(b.data, h.spillEnd); err != nil {
					return
				}
				b.off, b.n, b.spilled = h.spillEnd, int64(len(b.data)), true
				h.spillEnd += b.n
				h.mem -= len(b.data)
				b.data = nil
			}
		}
		if h.mem <= h.MemLimit/2 {
			return
		}
	}
}

// Close removes the spill file.
func (h *History) Close() {
	if h.spill != nil {
		h.spill.Close()
		os.Remove(h.SpillPath)
		h.spill = nil
	}
}

// Len returns the number of actions that can be undone.
func (h *History) Len() int { return len(h.done) }

// DropRedo forgets the undone actions.
func (d *Doc) DropRedo() { d.undo.dropUndone() }

// dropUndone forgets the redo list and its in-memory bytes.
func (h *History) dropUndone() {
	for _, a := range h.undone {
		for _, c := range a.tiles {
			h.mem -= len(c.before.data) + len(c.after.data)
		}
	}
	h.undone = nil
}

// Top returns the action Undo would revert, nil when none.
func (h *History) Top() *Action {
	if len(h.done) == 0 {
		return nil
	}
	return h.done[len(h.done)-1]
}
