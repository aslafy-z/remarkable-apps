package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
)

// Largest canvas side accepted, a little above the rM2 screen.
const maxCanvasSide = 4096

// renderStrokes draws the strokes, black on white, into a PNG of the given
// size. Each stroke is a flat list x0, y0, x1, y1, ... in pixels. Lines are
// drawn by stamping discs along each segment, which gives round caps and
// joins.
func renderStrokes(width, height int, strokes [][]float64, lineWidth float64) ([]byte, error) {
	if width <= 0 || height <= 0 || width > maxCanvasSide || height > maxCanvasSide {
		return nil, errors.New("bad canvas size")
	}
	img := image.NewGray(image.Rect(0, 0, width, height))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	r := math.Max(lineWidth/2, 0.5)
	for _, s := range strokes {
		if len(s)%2 != 0 || len(s) == 0 {
			return nil, errors.New("bad stroke")
		}
		if len(s) == 2 {
			disc(img, s[0], s[1], r)
			continue
		}
		for i := 2; i+1 < len(s); i += 2 {
			segment(img, s[i-2], s[i-1], s[i], s[i+1], r)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func segment(img *image.Gray, x0, y0, x1, y1, r float64) {
	n := int(math.Ceil(math.Hypot(x1-x0, y1-y0)))
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		disc(img, x0+(x1-x0)*t, y0+(y1-y0)*t, r)
	}
}

func disc(img *image.Gray, cx, cy, r float64) {
	b := img.Bounds()
	for y := int(cy - r); y <= int(cy+r)+1; y++ {
		for x := int(cx - r); x <= int(cx+r)+1; x++ {
			if !(image.Point{x, y}.In(b)) {
				continue
			}
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if dx*dx+dy*dy <= r*r {
				img.SetGray(x, y, color.Gray{0})
			}
		}
	}
}
