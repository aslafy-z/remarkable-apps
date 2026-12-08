package main

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"

	"golang.org/x/image/draw"
)

// raster is a grey page, 255 white. Drawing only ever darkens a pixel, so
// layers can be painted in any order.
type raster struct {
	img   *image.Gray
	scale float64 // raster pixels per canvas pixel
}

func newRaster(canvasW, canvasH int, scale float64) *raster {
	w := max(1, int(math.Round(float64(canvasW)*scale)))
	h := max(1, int(math.Round(float64(canvasH)*scale)))
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	return &raster{img: img, scale: scale}
}

func (r *raster) png() []byte {
	var out bytes.Buffer
	png.Encode(&out, r.img)
	return out.Bytes()
}

// polyline draws pts (canvas pixels) with a round pen of the given width
// (canvas pixels) and grey level (0 black, 1 white).
func (r *raster) polyline(pts []float64, closed bool, width, grey float64) {
	if len(pts) < 2 {
		return
	}
	rad := math.Max(width*r.scale/2, 0.5)
	v := uint8(math.Round(math.Min(math.Max(grey, 0), 1) * 255))
	s := r.scale
	if len(pts) == 2 {
		r.disc(pts[0]*s, pts[1]*s, rad, v)
		return
	}
	for i := 2; i+1 < len(pts); i += 2 {
		r.segment(pts[i-2]*s, pts[i-1]*s, pts[i]*s, pts[i+1]*s, rad, v)
	}
	if closed && len(pts) >= 6 {
		n := len(pts)
		r.segment(pts[n-2]*s, pts[n-1]*s, pts[0]*s, pts[1]*s, rad, v)
	}
}

func (r *raster) segment(x0, y0, x1, y1, rad float64, v uint8) {
	step := math.Max(rad/2, 0.5)
	n := int(math.Ceil(math.Hypot(x1-x0, y1-y0) / step))
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		r.disc(x0+(x1-x0)*t, y0+(y1-y0)*t, rad, v)
	}
}

func (r *raster) disc(cx, cy, rad float64, v uint8) {
	b := r.img.Bounds()
	for y := int(cy - rad); y <= int(cy+rad)+1; y++ {
		for x := int(cx - rad); x <= int(cx+rad)+1; x++ {
			if !(image.Point{x, y}.In(b)) {
				continue
			}
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if dx*dx+dy*dy <= rad*rad {
				i := r.img.PixOffset(x, y)
				if r.img.Pix[i] > v {
					r.img.Pix[i] = v
				}
			}
		}
	}
}

// overlay darkens the page with an RGBA layer image written by the image
// engine (black with alpha), stretched over the whole canvas.
func (r *raster) overlay(path string, strength float64) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return
	}
	dst := image.NewNRGBA(r.img.Bounds())
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	for i := range r.img.Pix {
		a := float64(dst.Pix[4*i+3]) / 255 * strength
		v := uint8(math.Round(255 * (1 - a)))
		if r.img.Pix[i] > v {
			r.img.Pix[i] = v
		}
	}
}

// Line widths and greys, in canvas pixels, shared with the frontend.
const (
	userWidth     = 5.0
	lineWidth     = 3.0
	hatchWidth    = 2.0
	pendingGrey   = 0x80 / 255.0
	pendingHatchG = 0xa0 / 255.0
	acceptedHatch = 0x60 / 255.0
)

func elementStyle(e Element, accepted bool) (width, grey float64) {
	switch {
	case e.H && accepted:
		return hatchWidth, acceptedHatch
	case e.H:
		return hatchWidth, pendingHatchG
	case accepted:
		return lineWidth, 0
	}
	return lineWidth, pendingGrey
}

// renderPage paints the session: accepted layer, then the pending proposal
// (when withPending), then the user's strokes.
func (s *store) renderPage(ss *Session, scale float64, withPending bool) *raster {
	r := newRaster(ss.Width, ss.Height, scale)
	for _, img := range ss.AcceptedImages {
		r.overlay(s.file(ss.ID, img), 1)
	}
	for _, e := range ss.Accepted {
		w, g := elementStyle(e, true)
		for i, p := range e.Polys {
			r.polyline(p, e.Closed[i], w, g)
		}
	}
	if withPending && ss.Pending != nil {
		if ss.Pending.Image != "" {
			r.overlay(s.file(ss.ID, ss.Pending.Image), 0.5)
		}
		for _, e := range ss.Pending.Elements {
			w, g := elementStyle(e, false)
			for i, p := range e.Polys {
				r.polyline(p, e.Closed[i], w, g)
			}
		}
	}
	for _, st := range ss.Strokes {
		r.polyline(st.Pts, false, userWidth, 0)
	}
	return r
}

// strokeMask marks the pixels within margin of the user's strokes, at the
// given raster size; the image engine's answer is erased there so its
// redrawn copy of the user's lines does not double them.
func strokeMask(ss *Session, w, h int, margin float64) []bool {
	scale := float64(w) / float64(ss.Width)
	r := &raster{img: image.NewGray(image.Rect(0, 0, w, h)), scale: scale}
	for i := range r.img.Pix {
		r.img.Pix[i] = 255
	}
	for _, st := range ss.Strokes {
		r.polyline(st.Pts, false, userWidth+2*margin, 0)
	}
	mask := make([]bool, w*h)
	for i, v := range r.img.Pix {
		mask[i] = v < 128
	}
	return mask
}
