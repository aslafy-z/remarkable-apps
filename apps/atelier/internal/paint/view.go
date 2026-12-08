package paint

import "math"

// View places the drawing in the canvas area of the screen:
// screen = (doc - Origin) * Zoom.
type View struct {
	Zoom       float64
	OX, OY     float64 // document point at the top left of the canvas area
	VW, VH     int     // canvas area in screen pixels
	Background uint8   // lightness around the page
}

// ToDoc maps a screen point to the drawing.
func (v View) ToDoc(sx, sy float64) (float64, float64) {
	return sx/v.Zoom + v.OX, sy/v.Zoom + v.OY
}

// ToScreen maps a drawing point to the screen.
func (v View) ToScreen(dx, dy float64) (float64, float64) {
	return (dx - v.OX) * v.Zoom, (dy - v.OY) * v.Zoom
}

// DocToScreen returns the screen rectangle covering a drawing rectangle,
// clipped to the canvas area.
func (v View) DocToScreen(r Rect) Rect {
	x0, y0 := v.ToScreen(float64(r.X0), float64(r.Y0))
	x1, y1 := v.ToScreen(float64(r.X1), float64(r.Y1))
	s := Rect{int(math.Floor(x0)) - 1, int(math.Floor(y0)) - 1, int(math.Ceil(x1)) + 1, int(math.Ceil(y1)) + 1}
	return s.Intersect(Rect{0, 0, v.VW, v.VH})
}

// Fit returns a view showing the whole drawing, centred.
func Fit(docW, docH, vw, vh int) View {
	z := math.Min(float64(vw)/float64(docW), float64(vh)/float64(docH))
	v := View{Zoom: z, VW: vw, VH: vh, Background: 200}
	v.OX = (float64(docW) - float64(vw)/z) / 2
	v.OY = (float64(docH) - float64(vh)/z) / 2
	return v
}

// ZoomAt changes the zoom keeping the document point under (sx, sy) still.
func (v View) ZoomAt(z, sx, sy float64) View {
	dx, dy := v.ToDoc(sx, sy)
	v.Zoom = z
	v.OX = dx - sx/z
	v.OY = dy - sy/z
	return v
}

// Clamp keeps at least a quarter of the canvas area on the page.
func (v View) Clamp(docW, docH int) View {
	w, h := float64(v.VW)/v.Zoom, float64(v.VH)/v.Zoom
	v.OX = math.Max(-w*0.75, math.Min(v.OX, float64(docW)-w*0.25))
	v.OY = math.Max(-h*0.75, math.Min(v.OY, float64(docH)-h*0.25))
	return v
}

// bayer4 is the 4 x 4 ordered dither matrix.
var bayer4 = [16]uint8{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}

// Dither16 maps a lightness to one of the 16 panel greys (k * 17) with an
// ordered dither at screen position (x, y).
func Dither16(v uint8, x, y int) uint8 {
	t := uint32(bayer4[(y&3)*4+x&3])
	q := (uint32(v)*15*16 + t*255 + 128) / (255 * 16)
	if q > 15 {
		q = 15
	}
	return uint8(q * 17)
}

// Gray565 encodes a grey as an RGB565 pixel.
func Gray565(v uint8) uint16 {
	return uint16(v>>3)<<11 | uint16(v>>2)<<5 | uint16(v>>3)
}

var gray565 [256][2]byte

func init() {
	for i := range gray565 {
		g := Gray565(uint8(i))
		gray565[i] = [2]byte{byte(g), byte(g >> 8)}
	}
}

// Screen is an RGB565 frame, little endian, Stride bytes per row.
type Screen struct {
	W, H   int
	Stride int
	Pix    []byte
}

// NewScreen allocates a white screen.
func NewScreen(w, h int) *Screen {
	s := &Screen{W: w, H: h, Stride: w * 2, Pix: make([]byte, w*h*2)}
	for i := range s.Pix {
		s.Pix[i] = 0xff
	}
	return s
}

// Set writes a grey pixel.
func (s *Screen) Set(x, y int, v uint8) {
	if x < 0 || y < 0 || x >= s.W || y >= s.H {
		return
	}
	o := y*s.Stride + x*2
	g := gray565[v]
	s.Pix[o], s.Pix[o+1] = g[0], g[1]
}

// Get reads a pixel back as a grey.
func (s *Screen) Get(x, y int) uint8 {
	o := y*s.Stride + x*2
	g := uint16(s.Pix[o]) | uint16(s.Pix[o+1])<<8
	return uint8((g >> 5 & 63) << 2)
}

// Fill paints a rectangle with one grey, undithered.
func (s *Screen) Fill(r Rect, v uint8) {
	r = r.Intersect(Rect{0, 0, s.W, s.H})
	g := gray565[v]
	for y := r.Y0; y < r.Y1; y++ {
		o := y*s.Stride + r.X0*2
		for x := r.X0; x < r.X1; x++ {
			s.Pix[o], s.Pix[o+1] = g[0], g[1]
			o += 2
		}
	}
}

// Render draws the flat image into the screen rectangle r (canvas area
// coordinates, which are also screen coordinates), dithered to 16 greys.
// Below 100 % each screen pixel averages the document pixels it covers.
func (d *Doc) Render(s *Screen, v View, r Rect) {
	r = r.Intersect(Rect{0, 0, v.VW, v.VH})
	if r.Empty() {
		return
	}
	inv := 1 / v.Zoom
	step := 1
	if v.Zoom < 1 {
		step = int(math.Round(inv))
		if step < 1 {
			step = 1
		}
	}
	n := uint32(step * step)
	// Precompute the document column of every screen column.
	cols := make([]int, r.X1-r.X0)
	for x := r.X0; x < r.X1; x++ {
		cols[x-r.X0] = int(math.Floor((float64(x)+0.5)*inv + v.OX - float64(step-1)/2))
	}
	edge := uint8(80)
	for y := r.Y0; y < r.Y1; y++ {
		dy := int(math.Floor((float64(y)+0.5)*inv + v.OY - float64(step-1)/2))
		o := y*s.Stride + r.X0*2
		for i, dx := range cols {
			x := r.X0 + i
			var val uint8
			switch {
			case dy+step <= 0 || dy >= d.H || dx+step <= 0 || dx >= d.W:
				val = v.Background
				// Page edge: one dark screen pixel along the border.
				if (dy+step > -step && dy < d.H+step && (dx+step == 0 || dx == d.W)) ||
					(dx+step > -step && dx < d.W+step && (dy+step == 0 || dy == d.H)) {
					val = edge
				}
			case step == 1:
				val = d.Flat[dy*d.W+dx]
			default:
				var sum uint32
				for yy := dy; yy < dy+step; yy++ {
					cy := min(max(yy, 0), d.H-1)
					row := d.Flat[cy*d.W:]
					for xx := dx; xx < dx+step; xx++ {
						sum += uint32(row[min(max(xx, 0), d.W-1)])
					}
				}
				val = uint8(sum / n)
			}
			g := gray565[Dither16(val, x, y)]
			s.Pix[o], s.Pix[o+1] = g[0], g[1]
			o += 2
		}
	}
}
