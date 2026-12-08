package ui

import (
	"math"

	"atelier/internal/paint"
)

// RoundRect fills a rounded rectangle with fill and outlines it with a
// border of width bw in grey line (no border when bw is 0).
func RoundRect(s *paint.Screen, r paint.Rect, rad, bw int, fill, line uint8) {
	cx, cy := float64(r.X0+r.X1)/2, float64(r.Y0+r.Y1)/2
	hx, hy := float64(r.X1-r.X0)/2-float64(rad), float64(r.Y1-r.Y0)/2-float64(rad)
	for y := r.Y0; y < r.Y1; y++ {
		for x := r.X0; x < r.X1; x++ {
			qx := math.Abs(float64(x)+0.5-cx) - hx
			qy := math.Abs(float64(y)+0.5-cy) - hy
			sd := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - float64(rad)
			// Coverage of the shape and of its inside, anti-aliased over
			// one pixel and rounded to the 16 panel greys.
			outer := math.Max(0, math.Min(1, 0.5-sd))
			if outer == 0 {
				continue
			}
			inner := math.Max(0, math.Min(1, 0.5-sd-float64(bw)))
			if bw == 0 {
				inner = 1
			}
			v := float64(line)*(1-inner) + float64(fill)*inner
			if outer < 1 {
				v = float64(s.Get(x, y))*(1-outer) + v*outer
			}
			s.Set(x, y, uint8((int(math.Round(v))+8)/17*17))
		}
	}
}

// Line draws a horizontal or vertical bar.
func Line(s *paint.Screen, r paint.Rect, v uint8) { s.Fill(r, v) }

// Outline draws a rectangle border of width w.
func Outline(s *paint.Screen, r paint.Rect, w int, v uint8) {
	s.Fill(paint.Rect{X0: r.X0, Y0: r.Y0, X1: r.X1, Y1: r.Y0 + w}, v)
	s.Fill(paint.Rect{X0: r.X0, Y0: r.Y1 - w, X1: r.X1, Y1: r.Y1}, v)
	s.Fill(paint.Rect{X0: r.X0, Y0: r.Y0, X1: r.X0 + w, Y1: r.Y1}, v)
	s.Fill(paint.Rect{X0: r.X1 - w, Y0: r.Y0, X1: r.X1, Y1: r.Y1}, v)
}

// Disc fills a circle.
func Disc(s *paint.Screen, cx, cy, r float64, v uint8) {
	for y := int(cy - r - 1); y <= int(cy+r+1); y++ {
		for x := int(cx - r - 1); x <= int(cx+r+1); x++ {
			if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) <= r {
				s.Set(x, y, v)
			}
		}
	}
}

// Dithered fills a rectangle with a lightness dithered to the panel greys.
func Dithered(s *paint.Screen, r paint.Rect, v uint8) {
	for y := r.Y0; y < r.Y1; y++ {
		for x := r.X0; x < r.X1; x++ {
			s.Set(x, y, paint.Dither16(v, x, y))
		}
	}
}
