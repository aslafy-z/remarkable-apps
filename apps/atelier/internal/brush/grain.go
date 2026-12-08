package brush

import (
	"math"
	"math/rand/v2"
)

const grainSide = 256

// Paper textures: tiling value noise, heights 0..1, fixed in document
// space so the grain stays put under successive strokes like real paper.
var fineTex, coarseTex = makeGrain(1, []float64{128, 64, 32}), makeGrain(2, []float64{64, 32, 16, 8})

func grainFine(x, y int) float64 {
	return fineTex[(y&(grainSide-1))*grainSide+x&(grainSide-1)]
}

func grainCoarse(x, y int) float64 {
	return coarseTex[(y&(grainSide-1))*grainSide+x&(grainSide-1)]
}

// makeGrain sums octaves of smoothly interpolated random lattices; each
// entry of cells is the lattice size of one octave, finest weighted most.
func makeGrain(seed uint64, cells []float64) []float64 {
	r := rand.New(rand.NewPCG(seed, 99))
	out := make([]float64, grainSide*grainSide)
	total := 0.0
	for oi, n := range cells {
		w := 1 / float64(oi+1)
		total += w
		cn := int(n)
		lat := make([]float64, cn*cn)
		for i := range lat {
			lat[i] = r.Float64()
		}
		cell := grainSide / n
		for y := 0; y < grainSide; y++ {
			for x := 0; x < grainSide; x++ {
				fx, fy := float64(x)/cell, float64(y)/cell
				x0, y0 := int(fx), int(fy)
				tx, ty := smooth(fx-float64(x0)), smooth(fy-float64(y0))
				a := lat[(y0%cn)*cn+x0%cn]
				b := lat[(y0%cn)*cn+(x0+1)%cn]
				c := lat[((y0+1)%cn)*cn+x0%cn]
				d := lat[((y0+1)%cn)*cn+(x0+1)%cn]
				out[y*grainSide+x] += w * (a + (b-a)*tx + (c-a)*ty + (a-b-c+d)*tx*ty)
			}
		}
	}
	// Normalise to 0..1 by rank, so every texture uses the full range.
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range out {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	for i, v := range out {
		out[i] = (v - lo) / (hi - lo)
	}
	return out
}

func smooth(t float64) float64 { return t * t * (3 - 2*t) }
