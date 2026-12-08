package brush

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"atelier/internal/paint"
)

// wave paints a wavy stroke from x0 to x1 at height y with a pressure
// ramp from 0.1 to 1 and the given tilt.
func wave(g *Group, x0, x1, y, tx, ty float64) {
	n := 120
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		g.Add(Sample{X: x0 + (x1-x0)*t, Y: y + 18*math.Sin(t*2*math.Pi), P: 0.1 + 0.9*t, TX: tx, TY: ty})
	}
	g.End()
}

func sheet(t *testing.T) *paint.Doc {
	d := paint.NewDoc(1000, 110*len(All)+20, 2)
	for i, sp := range All {
		y := 60 + float64(i)*110
		if sp.Kind == Gomme || sp.Kind == Estompe || sp.Kind == Melanger {
			// Something to erase or smudge first.
			d.Begin()
			g := NewGroup(d, d.Layers[0], Get(Encre), Params{Size: 30, Opacity: 1, Value: 0}, SymNone, 0, 0, 1)
			wave(g, 60, 940, y, 0, 0)
			d.Commit()
		}
		d.Begin()
		g := NewGroup(d, d.Layers[0], sp, Params{Size: sp.Size, Opacity: sp.Opacity, Value: 0}, SymNone, 0, 0, 2)
		wave(g, 40, 470, y, 0, 0)
		g = NewGroup(d, d.Layers[0], sp, Params{Size: sp.Size, Opacity: sp.Opacity, Value: 0}, SymNone, 0, 0, 3)
		wave(g, 530, 960, y, 50, 20) // tilted: altitude about 36 degrees
		d.Commit()
	}
	d.Composite(d.Bounds())
	return d
}

func save(t *testing.T, name string, d *paint.Doc) {
	dir := os.Getenv("ATELIER_SHOTS")
	if dir == "" {
		return
	}
	img := image.NewGray(image.Rect(0, 0, d.W, d.H))
	copy(img.Pix, d.Flat)
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func TestEveryBrushPaints(t *testing.T) {
	d := sheet(t)
	save(t, "brushes.png", d)
	for i, sp := range All {
		dark := 0
		for y := 60 + i*110 - 50; y < 60+i*110+50; y++ {
			for x := 0; x < d.W; x++ {
				if d.Flat[y*d.W+x] < 128 {
					dark++
				}
			}
		}
		if dark == 0 && sp.Kind != Gomme {
			t.Errorf("%s left no dark pixel", sp.Name)
		}
	}
}

func TestEraserClears(t *testing.T) {
	d := paint.NewDoc(200, 100, 1)
	d.Begin()
	g := NewGroup(d, d.Layers[0], Get(Encre), Params{Size: 20, Opacity: 1}, SymNone, 0, 0, 1)
	g.Add(Sample{X: 20, Y: 50, P: 1})
	g.Add(Sample{X: 180, Y: 50, P: 1})
	g.End()
	d.Commit()
	d.Begin()
	g = NewGroup(d, d.Layers[0], Get(Gomme), Params{Size: 60, Opacity: 1}, SymNone, 0, 0, 1)
	g.Add(Sample{X: 0, Y: 50, P: 1})
	g.Add(Sample{X: 200, Y: 50, P: 1})
	g.End()
	d.Commit()
	if _, a := d.Pixel(d.Layers[0], 100, 50); a != 0 {
		t.Fatalf("alpha after erase = %d", a)
	}
	d.Undo()
	if v, a := d.Pixel(d.Layers[0], 100, 50); a != 255 || v != 0 {
		t.Fatalf("after undo got v %d a %d", v, a)
	}
}

func TestFeltDoesNotDarkenItsOwnOverlap(t *testing.T) {
	d := paint.NewDoc(200, 200, 1)
	d.Begin()
	g := NewGroup(d, d.Layers[0], Get(Feutre), Params{Size: 30, Opacity: 0.5}, SymNone, 0, 0, 1)
	for _, x := range []float64{20, 180, 20, 180} {
		g.Add(Sample{X: x, Y: 100, P: 1})
	}
	g.End()
	d.Commit()
	_, a := d.Pixel(d.Layers[0], 100, 100)
	if a < 120 || a > 135 {
		t.Fatalf("alpha %d, want about 128 for one pass at 50 %%", a)
	}
}

func TestSymmetryMirrors(t *testing.T) {
	d := paint.NewDoc(200, 200, 1)
	d.Begin()
	g := NewGroup(d, d.Layers[0], Get(Encre), Params{Size: 6, Opacity: 1}, SymVertical, 100, 100, 1)
	g.Add(Sample{X: 30, Y: 50, P: 1})
	g.Add(Sample{X: 40, Y: 60, P: 1})
	g.End()
	d.Commit()
	if _, a := d.Pixel(d.Layers[0], 165, 55); a == 0 {
		t.Fatal("mirrored copy missing")
	}
}
