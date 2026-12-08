// Package paint holds the drawing: tiled grey layers with alpha, the flat
// composite the screen is drawn from, and undo.
package paint

// TileSize is the side of a layer tile in document pixels.
const TileSize = 128

// Tile holds one square of a layer: paint lightness (0 black, 255 white)
// and alpha, row after row.
type Tile struct {
	V [TileSize * TileSize]uint8
	A [TileSize * TileSize]uint8
}

// Empty reports whether no pixel of t is visible.
func (t *Tile) Empty() bool {
	for _, a := range t.A {
		if a != 0 {
			return false
		}
	}
	return true
}

// Layer is one sheet of the drawing. Tiles are nil while empty.
type Layer struct {
	ID      int
	Name    string
	Visible bool
	Opacity uint8
	Tiles   []*Tile
}

// Rect is a half-open rectangle [X0, X1) x [Y0, Y1).
type Rect struct{ X0, Y0, X1, Y1 int }

// Empty reports whether r covers no pixel.
func (r Rect) Empty() bool { return r.X0 >= r.X1 || r.Y0 >= r.Y1 }

// Union returns the smallest rectangle holding r and s.
func (r Rect) Union(s Rect) Rect {
	if r.Empty() {
		return s
	}
	if s.Empty() {
		return r
	}
	return Rect{min(r.X0, s.X0), min(r.Y0, s.Y0), max(r.X1, s.X1), max(r.Y1, s.Y1)}
}

// Intersect returns the overlap of r and s.
func (r Rect) Intersect(s Rect) Rect {
	o := Rect{max(r.X0, s.X0), max(r.Y0, s.Y0), min(r.X1, s.X1), min(r.Y1, s.Y1)}
	if o.Empty() {
		return Rect{}
	}
	return o
}

// Inset grows r by d on every side.
func (r Rect) Inset(d int) Rect { return Rect{r.X0 - d, r.Y0 - d, r.X1 + d, r.Y1 + d} }

// Doc is a drawing: layers bottom first, and the flat composite.
type Doc struct {
	W, H   int
	TW, TH int // tiles across and down
	Layers []*Layer
	Cur    int     // index of the layer being painted
	Flat   []uint8 // composite over white paper, W*H
	nextID int
	rng    uint32 // xorshift state: cheap on 32-bit ARM, unlike PCG
	undo   *History
	act    *Action // action being recorded, nil when none

	changed map[tileKey]bool // tiles written since TakeChanged

	// Last tile written, so painting inside one tile skips the map
	// bookkeeping; cleared whenever tiles can be swapped (undo, actions).
	wKey  tileKey
	wTile *Tile
	// Last tile read by Before.
	bKey  tileKey
	bTile *Tile
	bOK   bool
}

func (d *Doc) dropCache() {
	d.wTile, d.wKey = nil, tileKey{}
	d.bOK, d.bTile, d.bKey = false, nil, tileKey{}
}

// ChangedTile names a tile written since the last TakeChanged.
type ChangedTile struct {
	Layer *Layer
	Index int
}

// TakeChanged returns and clears the tiles written since the last call.
func (d *Doc) TakeChanged() []ChangedTile {
	var out []ChangedTile
	for k := range d.changed {
		out = append(out, ChangedTile{k.l, k.idx})
	}
	d.changed = map[tileKey]bool{}
	return out
}

// ChangedCount returns the number of tiles written since TakeChanged.
func (d *Doc) ChangedCount() int { return len(d.changed) }

// MarkAllChanged marks every tile of every layer, for a first save.
func (d *Doc) MarkAllChanged() {
	for _, l := range d.Layers {
		for i := range l.Tiles {
			d.changed[tileKey{l, i}] = true
		}
	}
}

// MaxLayers bounds the layer count.
const MaxLayers = 6

// NewDoc returns a white drawing of w x h pixels with n empty layers.
func NewDoc(w, h, n int) *Doc {
	d := &Doc{W: w, H: h, TW: (w + TileSize - 1) / TileSize, TH: (h + TileSize - 1) / TileSize}
	d.rng = 0x9e3779b9
	d.Flat = make([]uint8, w*h)
	for i := range d.Flat {
		d.Flat[i] = 255
	}
	for i := 0; i < n; i++ {
		d.Layers = append(d.Layers, d.NewLayer())
	}
	d.undo = NewHistory()
	d.changed = map[tileKey]bool{}
	return d
}

// NewLayer returns an empty layer with a fresh id, not yet in the drawing.
func (d *Doc) NewLayer() *Layer {
	d.nextID++
	return &Layer{ID: d.nextID, Name: layerName(d.nextID), Visible: true, Opacity: 255,
		Tiles: make([]*Tile, d.TW*d.TH)}
}

// SetNextID makes later layers start after id, for loaded drawings.
func (d *Doc) SetNextID(id int) {
	if id > d.nextID {
		d.nextID = id
	}
}

func layerName(id int) string {
	return "Calque " + itoa(id)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// Bounds is the whole drawing.
func (d *Doc) Bounds() Rect { return Rect{0, 0, d.W, d.H} }

// Layer returns the layer being painted.
func (d *Doc) Layer() *Layer { return d.Layers[d.Cur] }

// Pixel returns the lightness and alpha of a layer pixel.
func (d *Doc) Pixel(l *Layer, x, y int) (uint8, uint8) {
	if x < 0 || y < 0 || x >= d.W || y >= d.H {
		return 255, 0
	}
	t := l.Tiles[(y/TileSize)*d.TW+x/TileSize]
	if t == nil {
		return 255, 0
	}
	i := (y%TileSize)*TileSize + x%TileSize
	return t.V[i], t.A[i]
}

// tileFor returns the tile under (x, y), created and recorded for undo when
// write is true.
func (d *Doc) tileFor(l *Layer, x, y int) (*Tile, int) {
	idx := (y/TileSize)*d.TW + x/TileSize
	if d.wTile != nil && d.wKey.l == l && d.wKey.idx == idx {
		return d.wTile, (y%TileSize)*TileSize + x%TileSize
	}
	if d.act != nil {
		d.act.touch(l, idx)
	}
	d.changed[tileKey{l, idx}] = true
	t := l.Tiles[idx]
	if t == nil {
		t = &Tile{}
		for i := range t.V {
			t.V[i] = 255
		}
		l.Tiles[idx] = t
	}
	d.wKey, d.wTile = tileKey{l, idx}, t
	return t, (y%TileSize)*TileSize + x%TileSize
}

// Rand returns a random float in [0, 1), from the drawing's generator.
func (d *Doc) Rand() float64 { return float64(d.next()>>8) / (1 << 24) }

func (d *Doc) next() uint32 {
	x := d.rng
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	d.rng = x
	return x
}

// round8 rounds v (0..255) to an integer, randomly up or down in
// proportion to the fraction, so faint paint still accumulates on average.
func (d *Doc) round8(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	i := uint8(v)
	if float32(d.next()>>8)/(1<<24) < v-float32(i) {
		i++
	}
	return i
}

// Over lays paint of lightness val with coverage c (0..1) on a pixel.
func (d *Doc) Over(l *Layer, x, y int, val uint8, c float32) {
	if c <= 0 || x < 0 || y < 0 || x >= d.W || y >= d.H {
		return
	}
	t, i := d.tileFor(l, x, y)
	a := float32(t.A[i]) / 255
	na := a + c*(1-a)
	if na <= 0 {
		return
	}
	nv := (float32(t.V[i])*a*(1-c) + float32(val)*c) / na
	t.V[i] = d.round8(nv)
	t.A[i] = d.round8(na * 255)
}

// Erase removes coverage c (0..1) of a pixel's alpha.
func (d *Doc) Erase(l *Layer, x, y int, c float32) {
	if c <= 0 || x < 0 || y < 0 || x >= d.W || y >= d.H {
		return
	}
	if v, a := d.Pixel(l, x, y); a == 0 {
		_ = v
		return
	}
	t, i := d.tileFor(l, x, y)
	t.A[i] = d.round8(float32(t.A[i]) * (1 - c))
}

// Set writes a pixel's lightness and alpha.
func (d *Doc) Set(l *Layer, x, y int, v, a uint8) {
	if x < 0 || y < 0 || x >= d.W || y >= d.H {
		return
	}
	if _, oa := d.Pixel(l, x, y); oa == 0 && a == 0 {
		return
	}
	t, i := d.tileFor(l, x, y)
	t.V[i], t.A[i] = v, a
}

// Mix moves a pixel towards (tv, ta) by c (0..1), in premultiplied space,
// so transparent and painted pixels blend without dark fringes.
func (d *Doc) Mix(l *Layer, x, y int, tv, ta uint8, c float32) {
	if c <= 0 || x < 0 || y < 0 || x >= d.W || y >= d.H {
		return
	}
	v, a := d.Pixel(l, x, y)
	if a == 0 && ta == 0 {
		return
	}
	fa, ta2 := float32(a)/255, float32(ta)/255
	ink := fa*(255-float32(v))*(1-c) + ta2*(255-float32(tv))*c
	na := fa*(1-c) + ta2*c
	nv := float32(255)
	if na > 0 {
		nv = 255 - ink/na
	}
	t, i := d.tileFor(l, x, y)
	t.V[i] = d.round8(nv)
	t.A[i] = d.round8(na * 255)
}

// Before returns a pixel as it was when the current action started.
func (d *Doc) Before(l *Layer, x, y int) (uint8, uint8) {
	if x < 0 || y < 0 || x >= d.W || y >= d.H {
		return 255, 0
	}
	if d.act != nil {
		k := tileKey{l, (y/TileSize)*d.TW + x/TileSize}
		if !d.bOK || d.bKey != k {
			t, ok := d.act.before[k]
			if !ok {
				// Not written yet in this action: the live tile is the
				// before state.
				return d.Pixel(l, x, y)
			}
			d.bKey, d.bTile, d.bOK = k, t, true
		}
		if d.bTile == nil {
			return 255, 0
		}
		i := (y%TileSize)*TileSize + x%TileSize
		return d.bTile.V[i], d.bTile.A[i]
	}
	return d.Pixel(l, x, y)
}

// Composite recomputes the flat image inside r.
func (d *Doc) Composite(r Rect) {
	r = r.Intersect(d.Bounds())
	if r.Empty() {
		return
	}
	var vis []*Layer
	for _, l := range d.Layers {
		if l.Visible && l.Opacity > 0 {
			vis = append(vis, l)
		}
	}
	for ty := r.Y0 / TileSize; ty <= (r.Y1-1)/TileSize; ty++ {
		for tx := r.X0 / TileSize; tx <= (r.X1-1)/TileSize; tx++ {
			idx := ty*d.TW + tx
			x0, y0 := max(r.X0, tx*TileSize), max(r.Y0, ty*TileSize)
			x1, y1 := min(r.X1, (tx+1)*TileSize), min(r.Y1, (ty+1)*TileSize)
			for y := y0; y < y1; y++ {
				row := d.Flat[y*d.W : (y+1)*d.W]
				for x := x0; x < x1; x++ {
					row[x] = 255
				}
			}
			for _, l := range vis {
				t := l.Tiles[idx]
				if t == nil {
					continue
				}
				op := uint32(l.Opacity)
				for y := y0; y < y1; y++ {
					row := d.Flat[y*d.W : (y+1)*d.W]
					ti := (y-ty*TileSize)*TileSize - tx*TileSize
					for x := x0; x < x1; x++ {
						a := uint32(t.A[ti+x])
						if a == 0 {
							continue
						}
						a = a * op / 255
						c := uint32(row[x])
						row[x] = uint8((c*(255-a) + uint32(t.V[ti+x])*a + 127) / 255)
					}
				}
			}
		}
	}
}

// TileRect returns the document rectangle of tile idx.
func (d *Doc) TileRect(idx int) Rect {
	tx, ty := idx%d.TW, idx/d.TW
	return Rect{tx * TileSize, ty * TileSize, min(d.W, (tx+1)*TileSize), min(d.H, (ty+1)*TileSize)}
}
