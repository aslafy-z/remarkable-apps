package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"

	_ "golang.org/x/image/webp"
)

// levels is the number of grey levels the rM2 panel shows. Images are
// dithered to exactly these values so that the panel does not quantise
// them again with its own, coarser, rounding.
const levels = 16

// decodeGray decodes JPEG, WebP, PNG or GIF bytes into 8-bit luminance.
// JPEG and lossy WebP decode to YCbCr, whose Y plane is the luminance:
// it is copied without any colour conversion.
func decodeGray(data []byte) (*image.Gray, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	out := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	switch src := img.(type) {
	case *image.YCbCr:
		for y := 0; y < b.Dy(); y++ {
			copy(out.Pix[y*out.Stride:y*out.Stride+b.Dx()], src.Y[(y)*src.YStride:(y)*src.YStride+b.Dx()])
		}
	case *image.Gray:
		for y := 0; y < b.Dy(); y++ {
			copy(out.Pix[y*out.Stride:y*out.Stride+b.Dx()], src.Pix[y*src.Stride:y*src.Stride+b.Dx()])
		}
	default:
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				// Transparent areas read as white, like paper.
				r, g, bl, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
				lum := (19595*r + 38470*g + 7471*bl + 1<<15) >> 16
				lum = lum + (0xffff - a)
				if lum > 0xffff {
					lum = 0xffff
				}
				out.Pix[y*out.Stride+x] = uint8(lum >> 8)
			}
		}
	}
	return out, nil
}

// resample scales the source rectangle r of src to w x h pixels. Shrinking
// averages every source pixel under a destination pixel (area filter, no
// aliasing on fine patterns); enlarging interpolates bilinearly.
func resample(src *image.Gray, r image.Rectangle, w, h int) *image.Gray {
	out := image.NewGray(image.Rect(0, 0, w, h))
	if w <= 0 || h <= 0 || r.Empty() {
		return out
	}
	sx := float64(r.Dx()) / float64(w)
	sy := float64(r.Dy()) / float64(h)
	if sx >= 1 && sy >= 1 {
		areaShrink(src, r, out, sx, sy)
		return out
	}
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*sy - 0.5 + float64(r.Min.Y)
		y0 := int(math.Floor(fy))
		ty := fy - float64(y0)
		y1 := clampInt(y0+1, r.Min.Y, r.Max.Y-1)
		y0 = clampInt(y0, r.Min.Y, r.Max.Y-1)
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*sx - 0.5 + float64(r.Min.X)
			x0 := int(math.Floor(fx))
			tx := fx - float64(x0)
			x1 := clampInt(x0+1, r.Min.X, r.Max.X-1)
			x0 = clampInt(x0, r.Min.X, r.Max.X-1)
			a := float64(src.Pix[y0*src.Stride+x0])*(1-tx) + float64(src.Pix[y0*src.Stride+x1])*tx
			b := float64(src.Pix[y1*src.Stride+x0])*(1-tx) + float64(src.Pix[y1*src.Stride+x1])*tx
			out.Pix[y*out.Stride+x] = uint8(a*(1-ty) + b*ty + 0.5)
		}
	}
	return out
}

// areaShrink is the box filter of resample, with fractional coverage of
// the pixels on the borders of each destination pixel. It is separable:
// rows first, then columns, with the weights of each axis computed once.
func areaShrink(src *image.Gray, r image.Rectangle, out *image.Gray, sx, sy float64) {
	w, h := out.Rect.Dx(), out.Rect.Dy()
	rows := r.Dy()
	xw := boxWeights(r.Dx(), w, sx)
	yw := boxWeights(rows, h, sy)
	tmp := make([]float32, rows*w)
	for yy := 0; yy < rows; yy++ {
		line := src.Pix[(r.Min.Y+yy)*src.Stride+r.Min.X : (r.Min.Y+yy)*src.Stride+r.Max.X]
		dst := tmp[yy*w : yy*w+w]
		for x := range dst {
			span := xw[x]
			var sum float32
			for k, wt := range span.w {
				sum += float32(line[span.first+k]) * wt
			}
			dst[x] = sum
		}
	}
	acc := make([]float32, w)
	for y := 0; y < h; y++ {
		for i := range acc {
			acc[i] = 0
		}
		span := yw[y]
		for k, wt := range span.w {
			row := tmp[(span.first+k)*w : (span.first+k)*w+w]
			for x, v := range row {
				acc[x] += v * wt
			}
		}
		dst := out.Pix[y*out.Stride : y*out.Stride+w]
		for x, v := range acc {
			v += 0.5
			if v > 255 {
				v = 255
			}
			dst[x] = uint8(v)
		}
	}
}

type span struct {
	first int
	w     []float32
}

// boxWeights gives, for each of m destination pixels, the source pixels
// it covers out of n and their share, summing to 1.
func boxWeights(n, m int, scale float64) []span {
	spans := make([]span, m)
	for i := range spans {
		x0 := float64(i) * scale
		x1 := math.Min(x0+scale, float64(n))
		first := int(x0)
		last := min(int(math.Ceil(x1)), n)
		ws := make([]float32, 0, last-first)
		for xi := first; xi < last; xi++ {
			cover := math.Min(x1, float64(xi+1)) - math.Max(x0, float64(xi))
			ws = append(ws, float32(cover/scale))
		}
		spans[i] = span{first: first, w: ws}
	}
	return spans
}

// dither reduces img in place to the panel's grey levels with
// Floyd-Steinberg error diffusion, scanning rows in alternate directions
// so that the error does not drift into diagonal streaks.
func dither(img *image.Gray) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w == 0 || h == 0 {
		return
	}
	const step = 255 / (levels - 1)
	cur := make([]int32, w+2)
	next := make([]int32, w+2)
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w]
		for i := range next {
			next[i] = 0
		}
		x, dir, end := 0, 1, w
		if y%2 == 1 {
			x, dir, end = w-1, -1, -1
		}
		// Errors are carried in sixteenths of a grey step.
		for ; x != end; x += dir {
			old := int32(row[x])*16 + cur[x+1]
			q := (old + step*8) / (step * 16)
			if old < 0 {
				q = 0
			} else if q > levels-1 {
				q = levels - 1
			}
			v := q * step
			row[x] = uint8(v)
			e := old - v*16
			cur[x+1+dir] += e * 7 / 16
			next[x+1-dir] += e * 3 / 16
			next[x+1] += e * 5 / 16
			next[x+1+dir] += e / 16
		}
		cur, next = next, cur
	}
}

// fitSize returns the largest size with the ratio of sw x sh inside w x h.
func fitSize(sw, sh, w, h int) (int, int) {
	if sw <= 0 || sh <= 0 {
		return 0, 0
	}
	s := math.Min(float64(w)/float64(sw), float64(h)/float64(sh))
	return max(1, int(math.Round(float64(sw)*s))), max(1, int(math.Round(float64(sh)*s)))
}

// cropFill returns the centred rectangle of src that has the ratio w:h.
func cropFill(sw, sh, w, h int) image.Rectangle {
	if float64(sw)*float64(h) > float64(sh)*float64(w) {
		cw := int(math.Round(float64(sh) * float64(w) / float64(h)))
		x := (sw - cw) / 2
		return image.Rect(x, 0, x+cw, sh)
	}
	ch := int(math.Round(float64(sw) * float64(h) / float64(w)))
	y := (sh - ch) / 2
	return image.Rect(0, y, sw, y+ch)
}

// zoomWindow returns the part of a sw x sh source shown in a w x h view at
// zoom z (1 = whole image fitted), centred on (cx, cy) given as fractions
// of the source, and the size it is drawn at. The centre is moved back
// inside the image so that the view never shows past its edges.
func zoomWindow(sw, sh, w, h int, z, cx, cy float64) (image.Rectangle, int, int) {
	if z < 1 {
		z = 1
	}
	fit := math.Min(float64(w)/float64(sw), float64(h)/float64(sh))
	scale := fit * z
	vw := math.Min(float64(sw), float64(w)/scale)
	vh := math.Min(float64(sh), float64(h)/scale)
	x0 := cx*float64(sw) - vw/2
	y0 := cy*float64(sh) - vh/2
	x0 = math.Max(0, math.Min(x0, float64(sw)-vw))
	y0 = math.Max(0, math.Min(y0, float64(sh)-vh))
	r := image.Rect(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x0+vw)), int(math.Round(y0+vh)))
	r = r.Intersect(image.Rect(0, 0, sw, sh))
	dw := max(1, int(math.Round(float64(r.Dx())*scale)))
	dh := max(1, int(math.Round(float64(r.Dy())*scale)))
	return r, min(dw, w), min(dh, h)
}

// render applies one of the layouts to a decoded source and dithers it.
//
//	fill: the w x h box is covered, the overflow is cropped (grid cells).
//	fit:  the whole image inside w x h, ratio kept.
//	zoom: the window around (cx, cy) at zoom z, inside w x h.
func render(src *image.Gray, mode string, w, h int, z, cx, cy float64) (*image.Gray, error) {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if sw == 0 || sh == 0 {
		return nil, errors.New("empty image")
	}
	var out *image.Gray
	switch mode {
	case "fill":
		out = resample(src, cropFill(sw, sh, w, h), w, h)
	case "fit":
		dw, dh := fitSize(sw, sh, w, h)
		out = resample(src, src.Rect, dw, dh)
	case "zoom":
		r, dw, dh := zoomWindow(sw, sh, w, h, z, cx, cy)
		out = resample(src, r, dw, dh)
	default:
		return nil, errors.New("unknown layout " + mode)
	}
	dither(out)
	return out, nil
}

// greyPalette holds the panel's 16 levels. A paletted PNG of 16 entries
// is written with 4 bits per pixel, a quarter to a third smaller than 8-bit
// grey for dithered photos, which matters for pinned albums.
var greyPalette = func() color.Palette {
	p := make(color.Palette, levels)
	for i := range p {
		p[i] = color.Gray{uint8(i * 255 / (levels - 1))}
	}
	return p
}()

// encodePNG writes a dithered image as a 4-bit paletted PNG.
func encodePNG(img *image.Gray) ([]byte, error) {
	out := image.NewPaletted(img.Rect, greyPalette)
	step := 255 / (levels - 1)
	for y := 0; y < img.Rect.Dy(); y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+img.Rect.Dx()]
		dst := out.Pix[y*out.Stride : y*out.Stride+out.Rect.Dx()]
		for x, v := range src {
			dst[x] = uint8((int(v) + step/2) / step)
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// placeholder is a light grey square shown where an image failed.
func placeholder(w, h int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, max(1, w), max(1, h)))
	for i := range img.Pix {
		img.Pix[i] = 0xdd
	}
	for x := 0; x < img.Rect.Dx(); x++ {
		img.SetGray(x, 0, color.Gray{0x88})
		img.SetGray(x, img.Rect.Dy()-1, color.Gray{0x88})
	}
	return img
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
