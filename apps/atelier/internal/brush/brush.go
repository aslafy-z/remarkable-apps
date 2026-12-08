// Package brush turns pen samples into paint: dabs placed along the path,
// shaped by pressure and tilt, plus procedural brushes.
package brush

import (
	"math"
	"math/rand/v2"

	"atelier/internal/paint"
)

// Kind identifies a brush.
type Kind int

// The brushes, in picker order.
const (
	Crayon Kind = iota
	Encre
	Feutre
	Fusain
	Aerographe
	Gomme
	Estompe
	Melanger
	Hachures
	Fils
	Gribouillis
	Pointille
)

// Spec describes a brush and its defaults.
type Spec struct {
	Kind    Kind
	Name    string
	Size    float64 // default diameter in document pixels (the page shows at 50 %)
	Opacity float64 // default opacity, 0..1
	spacing float64 // dab distance as a fraction of the diameter
}

// All lists every brush.
var All = []Spec{
	{Crayon, "Crayon", 6, 1, 0.15},
	{Encre, "Encre", 12, 1, 0.1},
	{Feutre, "Feutre", 32, 0.5, 0.1},
	{Fusain, "Fusain", 48, 1, 0.12},
	{Aerographe, "Aérographe", 128, 0.6, 0.12},
	{Gomme, "Gomme", 48, 1, 0.12},
	{Estompe, "Estompe", 64, 0.7, 0.1},
	{Melanger, "Mélanger", 64, 0.6, 0.2},
	{Hachures, "Hachures", 64, 1, 0.15},
	{Fils, "Fils", 96, 1, 0},
	{Gribouillis, "Gribouillis", 32, 1, 0},
	{Pointille, "Pointillé", 48, 1, 0.5},
}

// Get returns the spec of a kind.
func Get(k Kind) Spec {
	for _, s := range All {
		if s.Kind == k {
			return s
		}
	}
	return All[0]
}

// Sample is one pen report in document coordinates. P is pressure 0..1.
// TX and TY are the tilt in degrees, along the document x and y axes. T is
// the time in milliseconds since the stroke started; brushes ignore it.
type Sample struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	P  float64 `json:"p"`
	TX float64 `json:"tx"`
	TY float64 `json:"ty"`
	T  float64 `json:"t"`
}

// Params are the user's settings for a stroke.
type Params struct {
	Size    float64 // diameter in document pixels
	Opacity float64 // 0..1
	Value   uint8   // paint lightness, 0 black
}

// Stroke paints one stroke of one brush on one layer.
type Stroke struct {
	spec  Spec
	p     Params
	doc   *paint.Doc
	layer *paint.Layer
	rng   *rand.Rand

	last    Sample
	started bool
	walked  float64 // distance since the last dab
	dirty   paint.Rect

	mask   map[int]*[paint.TileSize * paint.TileSize]uint8 // wash coverage
	maskTi int                                             // last mask tile used
	maskT  *[paint.TileSize * paint.TileSize]uint8

	carried     []float32 // smudge: premultiplied ink and alpha, 2 per pixel
	carriedSide int

	hatch float64 // hatching angle, fixed for the stroke

	hist  [][2]float64 // Fils: earlier points
	phase float64      // Gribouillis
	prevG [2]float64
	hasG  bool

	sx, sy float64 // Encre: smoothed position
}

// NewStroke starts a stroke. The caller opens an undo action on the
// document first (Doc.Begin), which wash brushes read from.
func NewStroke(doc *paint.Doc, layer *paint.Layer, spec Spec, p Params, seed uint64) *Stroke {
	if p.Size < 1 {
		p.Size = 1
	}
	return &Stroke{spec: spec, p: p, doc: doc, layer: layer,
		rng:  rand.New(rand.NewPCG(seed, 0x5eed)),
		mask: map[int]*[paint.TileSize * paint.TileSize]uint8{}}
}

// Dirty returns and clears the rectangle changed since the last call.
func (s *Stroke) Dirty() paint.Rect {
	r := s.dirty
	s.dirty = paint.Rect{}
	return r
}

func (s *Stroke) touch(x0, y0, x1, y1 int) {
	s.dirty = s.dirty.Union(paint.Rect{X0: x0, Y0: y0, X1: x1 + 1, Y1: y1 + 1})
}

// tilt returns the pen's altitude above the surface (90 is upright) and
// the azimuth of the lean in radians.
func tilt(sm Sample) (alt, az float64) {
	mag := math.Hypot(sm.TX, sm.TY)
	return 90 - math.Min(mag, 90), math.Atan2(sm.TY, sm.TX)
}

// side returns how much the pen lies on its side, 0 upright to 1 flat,
// starting below 55 degrees of altitude.
func side(sm Sample) float64 {
	alt, _ := tilt(sm)
	return clamp((55-alt)/35, 0, 1)
}

func clamp(v, lo, hi float64) float64 {
	// Plain comparisons: math.Max and math.Min handle NaN and are several
	// times slower in this per-pixel path.
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Add extends the stroke to a new sample.
func (s *Stroke) Add(sm Sample) {
	if !s.started {
		s.started = true
		s.last = sm
		s.sx, s.sy = sm.X, sm.Y
		s.begin(sm)
		s.place(sm)
		return
	}
	if s.spec.Kind == Encre {
		// Light smoothing: the ink follows the pen at 60 % per report.
		s.sx += (sm.X - s.sx) * 0.6
		s.sy += (sm.Y - s.sy) * 0.6
		sm.X, sm.Y = s.sx, s.sy
	}
	a := s.last
	dist := math.Hypot(sm.X-a.X, sm.Y-a.Y)
	t := 0.0
	for {
		step := s.step(lerp(a, sm, t))
		need := step - s.walked
		if dist*(1-t) < need {
			s.walked += dist * (1 - t)
			break
		}
		if dist > 0 {
			t += need / dist
		}
		s.walked = 0
		s.place(lerp(a, sm, t))
		if dist == 0 {
			break
		}
	}
	s.last = sm
}

// End finishes the stroke.
func (s *Stroke) End() {
	if s.spec.Kind == Encre && s.started {
		s.Add(s.last)
	}
}

func lerp(a, b Sample, t float64) Sample {
	return Sample{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t, a.P + (b.P-a.P)*t,
		a.TX + (b.TX-a.TX)*t, a.TY + (b.TY-a.TY)*t, a.T + (b.T-a.T)*t}
}

// radius returns the dab radius at a sample.
func (s *Stroke) radius(sm Sample) float64 {
	r := s.p.Size / 2
	switch s.spec.Kind {
	case Crayon:
		r *= (0.8 + 0.2*sm.P) * (1 + 2.5*side(sm))
	case Encre:
		r *= 0.25 + 0.75*sm.P
	case Fusain:
		r *= (0.6 + 0.4*sm.P) * (1 + 1.2*side(sm))
	case Gomme:
		r *= 0.4 + 0.6*sm.P
	case Gribouillis:
		r *= 0.3 + 0.7*sm.P
	}
	return math.Max(r, 0.5)
}

func (s *Stroke) step(sm Sample) float64 {
	switch s.spec.Kind {
	case Fils, Gribouillis:
		return 2
	}
	return math.Max(0.5, s.spec.spacing*2*s.radius(sm))
}

func (s *Stroke) begin(sm Sample) {
	_, az := tilt(sm)
	s.hatch = math.Pi / 4
	if math.Hypot(sm.TX, sm.TY) > 15 {
		s.hatch = az
	}
}

// place lays one dab, or one step of a path brush.
func (s *Stroke) place(sm Sample) {
	op := s.p.Opacity
	switch s.spec.Kind {
	case Crayon:
		sd := side(sm)
		_, az := tilt(sm)
		r := s.radius(sm)
		x, y := sm.X+math.Cos(az)*r*0.3*sd, sm.Y+math.Sin(az)*r*0.3*sd
		o := op * (0.15 + 0.85*math.Pow(sm.P, 1.3)) * (1 - 0.6*sd)
		s.dab(x, y, r, 1-0.6*sd, az, 0.5-0.3*sd, o, grainFine, 0.3+0.7*sm.P)
	case Encre:
		s.dab(sm.X, sm.Y, s.radius(sm), 1, 0, 1, op, nil, 0)
	case Feutre:
		ang := math.Pi / 4
		if math.Hypot(sm.TX, sm.TY) > 15 {
			_, ang = tilt(sm)
		}
		s.wash(sm.X, sm.Y, s.radius(sm), 0.35, ang, 0.9, op, nil)
	case Fusain:
		sd := side(sm)
		_, az := tilt(sm)
		o := op * (0.1 + 0.9*sm.P) * (1 - 0.4*sd)
		s.dab(sm.X, sm.Y, s.radius(sm), 1-0.5*sd, az, 0.3, o, grainCoarse, 0.25+0.75*sm.P)
	case Aerographe:
		s.spray(sm)
	case Gomme:
		s.erase(sm.X, sm.Y, s.radius(sm), 0.8, op)
	case Estompe:
		s.smudge(sm, op*(0.3+0.7*sm.P))
	case Melanger:
		s.soften(sm, op*(0.3+0.7*sm.P))
	case Hachures:
		s.hatching(sm)
	case Fils:
		s.threads(sm)
	case Gribouillis:
		s.scribble(sm)
	case Pointille:
		s.stipple(sm)
	}
}

// shape returns the coverage of a pixel offset (dx, dy) from the centre of
// an ellipse of radius r, aspect (minor/major) and angle, with a solid core
// up to hard (0..1) and an anti-aliased rim.
func shape(dx, dy, r, aspect, cosA, sinA, hard float64) float64 {
	u := dx*cosA + dy*sinA
	v := -dx*sinA + dy*cosA
	minor := r * aspect
	d2 := u*u/(r*r) + v*v/(minor*minor)
	if lim := 1 + 1/minor; d2 >= lim*lim {
		return 0
	}
	d := math.Sqrt(d2)
	edge := clamp((1-d)*minor+0.5, 0, 1)
	if hard >= 1 || d <= hard {
		return edge
	}
	if soft := clamp((1-d)/(1-hard), 0, 1); soft < edge {
		return soft
	}
	return edge
}

// dab lays paint over the layer. With a grain texture, paint only reaches
// the parts of the paper standing higher than 1 - depth.
func (s *Stroke) dab(x, y, r, aspect, ang, hard, op float64, grain func(int, int) float64, depth float64) {
	if op <= 0 {
		return
	}
	if r < 0.7 {
		// Smaller than a pixel: one pixel, coverage by area.
		px, py := int(math.Floor(x)), int(math.Floor(y))
		s.doc.Over(s.layer, px, py, s.p.Value, float32(op*math.Pi*r*r))
		s.touch(px, py, px, py)
		return
	}
	cosA, sinA := math.Cos(ang), math.Sin(ang)
	ext := r + 1
	x0, y0 := int(math.Floor(x-ext)), int(math.Floor(y-ext))
	x1, y1 := int(math.Ceil(x+ext)), int(math.Ceil(y+ext))
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			c := shape(float64(px)+0.5-x, float64(py)+0.5-y, r, aspect, cosA, sinA, hard)
			if c <= 0 {
				continue
			}
			if grain != nil {
				c *= clamp((grain(px, py)-(1-depth))*5, 0, 1)
			}
			s.doc.Over(s.layer, px, py, s.p.Value, float32(c*op))
		}
	}
	s.touch(x0, y0, x1, y1)
}

// wash lays paint whose coverage within the stroke is the maximum of its
// dabs, recomposed from the layer as it was before the stroke: a felt pen
// does not darken where its own stroke overlaps.
func (s *Stroke) wash(x, y, r, aspect, ang, hard, op float64, pattern func(int, int) float64) {
	cosA, sinA := math.Cos(ang), math.Sin(ang)
	ext := r + 1
	x0, y0 := int(math.Floor(x-ext)), int(math.Floor(y-ext))
	x1, y1 := int(math.Ceil(x+ext)), int(math.Ceil(y+ext))
	for py := max(y0, 0); py <= min(y1, s.doc.H-1); py++ {
		for px := max(x0, 0); px <= min(x1, s.doc.W-1); px++ {
			c := shape(float64(px)+0.5-x, float64(py)+0.5-y, r, aspect, cosA, sinA, hard)
			if pattern != nil && c > 0 {
				c *= pattern(px, py)
			}
			s.washPixel(px, py, c*op)
		}
	}
	s.touch(x0, y0, x1, y1)
}

func (s *Stroke) washPixel(px, py int, c float64) {
	if c <= 0 || px < 0 || py < 0 || px >= s.doc.W || py >= s.doc.H {
		return
	}
	ti := (py/paint.TileSize)*s.doc.TW + px/paint.TileSize
	m := s.maskT
	if m == nil || s.maskTi != ti {
		m = s.mask[ti]
		if m == nil {
			m = new([paint.TileSize * paint.TileSize]uint8)
			s.mask[ti] = m
		}
		s.maskT, s.maskTi = m, ti
	}
	i := (py%paint.TileSize)*paint.TileSize + px%paint.TileSize
	nc := uint8(math.Round(c * 255))
	if nc <= m[i] {
		return
	}
	m[i] = nc
	bv, ba := s.doc.Before(s.layer, px, py)
	cf := float64(nc) / 255
	a := float64(ba) / 255
	na := a + cf*(1-a)
	nv := (float64(bv)*a*(1-cf) + float64(s.p.Value)*cf) / na
	s.doc.Set(s.layer, px, py, uint8(math.Round(nv)), uint8(math.Round(na*255)))
}

func (s *Stroke) erase(x, y, r, hard, op float64) {
	ext := r + 1
	x0, y0 := int(math.Floor(x-ext)), int(math.Floor(y-ext))
	x1, y1 := int(math.Ceil(x+ext)), int(math.Ceil(y+ext))
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			c := shape(float64(px)+0.5-x, float64(py)+0.5-y, r, 1, 1, 0, hard)
			s.doc.Erase(s.layer, px, py, float32(c*op))
		}
	}
	s.touch(x0, y0, x1, y1)
}

// spray scatters single-pixel dots in a Gaussian disc: an airbrush drawn
// as dither, which suits the panel's few greys.
func (s *Stroke) spray(sm Sample) {
	r := s.p.Size / 2
	sigma := r / 2.2
	n := r * 1.6 * sm.P * s.p.Opacity
	k := int(n)
	if s.rng.Float64() < n-float64(k) {
		k++
	}
	for i := 0; i < k; i++ {
		dx, dy := s.rng.NormFloat64()*sigma, s.rng.NormFloat64()*sigma
		if dx*dx+dy*dy > r*r {
			continue
		}
		px, py := int(math.Floor(sm.X+dx)), int(math.Floor(sm.Y+dy))
		s.doc.Over(s.layer, px, py, s.p.Value, 1)
	}
	s.touch(int(sm.X-r)-1, int(sm.Y-r)-1, int(sm.X+r)+1, int(sm.Y+r)+1)
}

// ink returns the premultiplied darkness and alpha of a layer pixel.
func (s *Stroke) ink(px, py int) (float32, float32) {
	v, a := s.doc.Pixel(s.layer, px, py)
	fa := float32(a) / 255
	return fa * (255 - float32(v)), fa
}

func unink(ink, a float32) (uint8, uint8) {
	if a <= 0 {
		return 255, 0
	}
	v := 255 - ink/a
	return uint8(math.Round(float64(clamp32(v, 0, 255)))), uint8(math.Round(float64(clamp32(a*255, 0, 255))))
}

func clamp32(v, lo, hi float32) float32 { return max(lo, min(hi, v)) }

// smudge drags the paint picked up under the previous dabs onto the new
// position and picks up a quarter of what it covers.
func (s *Stroke) smudge(sm Sample, strength float64) {
	r := s.p.Size / 2
	side := int(math.Ceil(r))*2 + 1
	half := side / 2
	cx, cy := int(math.Round(sm.X)), int(math.Round(sm.Y))
	if s.carried == nil || s.carriedSide != side {
		s.carriedSide = side
		s.carried = make([]float32, side*side*2)
		for j := 0; j < side; j++ {
			for i := 0; i < side; i++ {
				k, a := s.ink(cx-half+i, cy-half+j)
				s.carried[(j*side+i)*2], s.carried[(j*side+i)*2+1] = k, a
			}
		}
		return
	}
	for j := 0; j < side; j++ {
		for i := 0; i < side; i++ {
			px, py := cx-half+i, cy-half+j
			c := shape(float64(i-half), float64(j-half), r, 1, 1, 0, 0.3) * strength
			if c <= 0 || px < 0 || py < 0 || px >= s.doc.W || py >= s.doc.H {
				continue
			}
			o := (j*side + i) * 2
			uk, ua := s.ink(px, py)
			tv, ta := unink(s.carried[o], s.carried[o+1])
			s.doc.Mix(s.layer, px, py, tv, ta, float32(c))
			s.carried[o] += (uk - s.carried[o]) * 0.25
			s.carried[o+1] += (ua - s.carried[o+1]) * 0.25
		}
	}
	s.touch(cx-half, cy-half, cx+half, cy+half)
}

// soften moves each pixel of the dab towards the average of its 5 x 5
// neighbourhood.
func (s *Stroke) soften(sm Sample, strength float64) {
	r := s.p.Size / 2
	ri := int(math.Ceil(r))
	cx, cy := int(math.Round(sm.X)), int(math.Round(sm.Y))
	w := 2*ri + 5
	inkBuf := make([]float32, w*w)
	aBuf := make([]float32, w*w)
	for j := 0; j < w; j++ {
		for i := 0; i < w; i++ {
			inkBuf[j*w+i], aBuf[j*w+i] = s.ink(cx-ri-2+i, cy-ri-2+j)
		}
	}
	for j := 2; j < w-2; j++ {
		for i := 2; i < w-2; i++ {
			c := shape(float64(i-2-ri), float64(j-2-ri), r, 1, 1, 0, 0.2) * strength
			if c <= 0 {
				continue
			}
			var sk, sa float32
			for yy := -2; yy <= 2; yy++ {
				for xx := -2; xx <= 2; xx++ {
					sk += inkBuf[(j+yy)*w+i+xx]
					sa += aBuf[(j+yy)*w+i+xx]
				}
			}
			tv, ta := unink(sk/25, sa/25)
			s.doc.Mix(s.layer, cx-ri-2+i, cy-ri-2+j, tv, ta, float32(c))
		}
	}
	s.touch(cx-ri, cy-ri, cx+ri, cy+ri)
}

// hatching lays parallel lines fixed in document space, so dabs join into
// continuous hatches; above 60 % pressure a second direction crosses them.
func (s *Stroke) hatching(sm Sample) {
	gap := 5 + s.p.Size*0.06
	w := 0.6 + 1.6*sm.P
	cross := clamp((sm.P-0.6)/0.4, 0, 1)
	c1, s1 := math.Cos(s.hatch), math.Sin(s.hatch)
	c2, s2 := math.Cos(s.hatch+math.Pi/2), math.Sin(s.hatch+math.Pi/2)
	line := func(u float64) float64 {
		d := math.Abs(u - gap*math.Round(u/gap))
		return clamp(w/2-d+0.5, 0, 1)
	}
	pattern := func(px, py int) float64 {
		x, y := float64(px)+0.5, float64(py)+0.5
		v := line(-x*s1 + y*c1)
		if cross > 0 {
			v = math.Max(v, cross*line(-x*s2+y*c2))
		}
		return v
	}
	s.wash(sm.X, sm.Y, s.p.Size/2, 1, 0, 0.6, s.p.Opacity, pattern)
}

// line draws an anti-aliased segment of width w over the layer.
func (s *Stroke) line(x0, y0, x1, y1, w, op float64) {
	hw := w / 2
	minX, maxX := int(math.Floor(math.Min(x0, x1)-hw-1)), int(math.Ceil(math.Max(x0, x1)+hw+1))
	minY, maxY := int(math.Floor(math.Min(y0, y1)-hw-1)), int(math.Ceil(math.Max(y0, y1)+hw+1))
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			fx, fy := float64(px)+0.5, float64(py)+0.5
			t := 0.0
			if l2 > 0 {
				t = clamp(((fx-x0)*dx+(fy-y0)*dy)/l2, 0, 1)
			}
			d := math.Hypot(fx-(x0+t*dx), fy-(y0+t*dy))
			c := clamp(hw-d+0.5, 0, 1)
			if c > 0 {
				s.doc.Over(s.layer, px, py, s.p.Value, float32(c*op))
			}
		}
	}
	s.touch(minX, minY, maxX, maxY)
}

// threads draws the path thinly and links each new point to some earlier
// points of the stroke that lie within the brush size, like sketched
// construction lines.
func (s *Stroke) threads(sm Sample) {
	p := [2]float64{sm.X, sm.Y}
	n := len(s.hist)
	if n > 0 {
		q := s.hist[n-1]
		if math.Hypot(p[0]-q[0], p[1]-q[1]) < 3 {
			return
		}
		s.line(q[0], q[1], p[0], p[1], 1, s.p.Opacity*(0.4+0.5*sm.P))
	}
	reach := s.p.Size
	for i := max(0, n-400); i < n-1; i++ {
		q := s.hist[i]
		d := math.Hypot(p[0]-q[0], p[1]-q[1])
		if d < reach && s.rng.Float64() < 0.35 {
			ex, ey := (q[0]-p[0])*0.2, (q[1]-p[1])*0.2
			s.line(p[0]+ex, p[1]+ey, q[0]-ex, q[1]-ey, 1, s.p.Opacity*0.12*(0.5+sm.P))
		}
	}
	s.hist = append(s.hist, p)
}

// scribble draws loops around the path: a point turning around the pen at
// a radius set by pressure, joined by a thin line.
func (s *Stroke) scribble(sm Sample) {
	r := s.radius(sm)
	s.phase += 2 / math.Max(r, 1) * 1.6
	jit := 1 + 0.15*(s.rng.Float64()-0.5)
	g := [2]float64{sm.X + r*jit*math.Cos(s.phase), sm.Y + r*0.8*jit*math.Sin(s.phase)}
	if s.hasG {
		s.line(s.prevG[0], s.prevG[1], g[0], g[1], 1.2, s.p.Opacity*0.9)
	}
	s.prevG, s.hasG = g, true
}

// stipple drops round dots near the path, bigger with pressure.
func (s *Stroke) stipple(sm Sample) {
	r := s.p.Size / 2
	for i := 0; i < 2; i++ {
		ang := s.rng.Float64() * 2 * math.Pi
		d := math.Sqrt(s.rng.Float64()) * r * 0.8
		s.dab(sm.X+d*math.Cos(ang), sm.Y+d*math.Sin(ang), 0.6+2.2*sm.P, 1, 0, 1, s.p.Opacity, nil, 0)
	}
}
