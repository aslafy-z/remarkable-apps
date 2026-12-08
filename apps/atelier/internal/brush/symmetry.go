package brush

import (
	"math"

	"atelier/internal/paint"
)

// Symmetry repeats a stroke around the centre of the drawing.
type Symmetry int

// Symmetry modes, in picker order.
const (
	SymNone Symmetry = iota
	SymVertical
	SymHorizontal
	SymQuad
	SymRadial6
	SymRadial8
)

// SymmetryNames are the picker labels.
var SymmetryNames = []string{"Aucune", "Miroir |", "Miroir —", "Quatre", "Radiale 6", "Radiale 8"}

// affine maps a sample: point around (cx, cy) through the 2 x 2 matrix,
// and the tilt vector through the same matrix.
type affine struct{ a, b, c, d float64 }

func (m affine) apply(s Sample, cx, cy float64) Sample {
	dx, dy := s.X-cx, s.Y-cy
	s.X, s.Y = cx+m.a*dx+m.b*dy, cy+m.c*dx+m.d*dy
	s.TX, s.TY = m.a*s.TX+m.b*s.TY, m.c*s.TX+m.d*s.TY
	return s
}

func (y Symmetry) maps() []affine {
	id := affine{1, 0, 0, 1}
	switch y {
	case SymVertical:
		return []affine{id, {-1, 0, 0, 1}}
	case SymHorizontal:
		return []affine{id, {1, 0, 0, -1}}
	case SymQuad:
		return []affine{id, {-1, 0, 0, 1}, {1, 0, 0, -1}, {-1, 0, 0, -1}}
	case SymRadial6, SymRadial8:
		n := 6
		if y == SymRadial8 {
			n = 8
		}
		var ms []affine
		for i := 0; i < n; i++ {
			a := 2 * math.Pi * float64(i) / float64(n)
			ms = append(ms, affine{math.Cos(a), -math.Sin(a), math.Sin(a), math.Cos(a)})
		}
		return ms
	}
	return []affine{id}
}

// Group is a stroke and its symmetric copies, each with its own state.
type Group struct {
	strokes []*Stroke
	maps    []affine
	cx, cy  float64
}

// NewGroup starts a stroke with symmetry around (cx, cy).
func NewGroup(doc *paint.Doc, layer *paint.Layer, spec Spec, p Params, sym Symmetry, cx, cy float64, seed uint64) *Group {
	g := &Group{maps: sym.maps(), cx: cx, cy: cy}
	for i := range g.maps {
		g.strokes = append(g.strokes, NewStroke(doc, layer, spec, p, seed+uint64(i)*7919))
	}
	// Copies share the wash mask, so mirrored overlaps do not darken.
	for _, s := range g.strokes[1:] {
		s.mask = g.strokes[0].mask
	}
	return g
}

// Add extends every copy.
func (g *Group) Add(s Sample) {
	for i, st := range g.strokes {
		st.Add(g.maps[i].apply(s, g.cx, g.cy))
	}
}

// End finishes every copy.
func (g *Group) End() {
	for _, st := range g.strokes {
		st.End()
	}
}

// Dirty returns and clears the changed rectangle of each copy. They are
// kept apart: the union of radial copies is most of the page.
func (g *Group) Dirty() []paint.Rect {
	var out []paint.Rect
	for _, st := range g.strokes {
		if r := st.Dirty(); !r.Empty() {
			out = append(out, r)
		}
	}
	return out
}
