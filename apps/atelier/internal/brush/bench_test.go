package brush

import (
	"testing"

	"atelier/internal/paint"
)

// BenchmarkBigCrayon times a 160 px pencil, the heaviest common case.
func BenchmarkBigCrayon(b *testing.B) {
	d := paint.NewDoc(2408, 3744, 3)
	d.Begin()
	g := NewGroup(d, d.Layers[1], Get(Crayon), Params{Size: 160, Opacity: 1}, SymNone, 0, 0, 1)
	for i := 0; i < b.N; i++ {
		g.Add(Sample{X: 400 + float64(i%800), Y: 900, P: 0.9})
	}
}
