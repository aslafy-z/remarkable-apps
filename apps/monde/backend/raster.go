package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// renderStrokes draws the scene in light gray and the pen strokes in thick
// black on a white square of size px, as a PNG for the model. It also
// returns the bounding box of the strokes in scene units.
func renderStrokes(prims []Prim, lines [][]float64, px int) ([]byte, [4]int, error) {
	img := image.NewGray(image.Rect(0, 0, px, px))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	s := float64(px) / sceneSize
	for _, p := range prims {
		w := math.Max(1, p.W*s)
		pts := make([]float64, len(p.P))
		for i, v := range p.P {
			pts[i] = float64(v) * s
		}
		polyline(img, pts, p.Z, w, 170)
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, l := range lines {
		pts := make([]float64, 0, len(l))
		for i := 0; i+1 < len(l); i += 2 {
			x, y := clamp(l[i], 0, sceneSize), clamp(l[i+1], 0, sceneSize)
			minX, minY = math.Min(minX, x), math.Min(minY, y)
			maxX, maxY = math.Max(maxX, x), math.Max(maxY, y)
			pts = append(pts, x*s, y*s)
		}
		if len(pts) == 2 {
			pts = append(pts, pts[0], pts[1])
		}
		polyline(img, pts, false, math.Max(4, 7*s), 0)
	}
	var box [4]int
	if !math.IsInf(minX, 1) {
		box = [4]int{int(minX), int(minY), int(math.Ceil(maxX - minX)), int(math.Ceil(maxY - minY))}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, box, err
	}
	return buf.Bytes(), box, nil
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// polyline stamps square pens of width w along each segment. Darker
// pixels win, so gray never covers black.
func polyline(img *image.Gray, pts []float64, closed bool, w float64, level uint8) {
	n := len(pts) / 2
	if n < 2 {
		return
	}
	seg := func(x0, y0, x1, y1 float64) {
		steps := int(math.Max(1, math.Hypot(x1-x0, y1-y0)*2))
		for k := 0; k <= steps; k++ {
			t := float64(k) / float64(steps)
			dot(img, x0+(x1-x0)*t, y0+(y1-y0)*t, w, level)
		}
	}
	for i := 0; i+1 < n; i++ {
		seg(pts[2*i], pts[2*i+1], pts[2*i+2], pts[2*i+3])
	}
	if closed {
		seg(pts[2*n-2], pts[2*n-1], pts[0], pts[1])
	}
}

func dot(img *image.Gray, cx, cy, w float64, level uint8) {
	r := w / 2
	b := img.Bounds()
	for y := int(math.Floor(cy - r)); y <= int(math.Ceil(cy+r)); y++ {
		for x := int(math.Floor(cx - r)); x <= int(math.Ceil(cx+r)); x++ {
			if !(image.Point{x, y}.In(b)) {
				continue
			}
			if img.GrayAt(x, y).Y > level {
				img.SetGray(x, y, color.Gray{level})
			}
		}
	}
}
