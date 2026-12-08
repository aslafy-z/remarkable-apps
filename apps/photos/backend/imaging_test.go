package main

import (
	"image"
	"math"
	"testing"
)

func gradient(w, h int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Pix[y*img.Stride+x] = uint8(255 * x / (w - 1))
		}
	}
	return img
}

func mean(img *image.Gray) float64 {
	var sum float64
	for _, v := range img.Pix {
		sum += float64(v)
	}
	return sum / float64(len(img.Pix))
}

func TestDitherKeepsToneWithSixteenLevels(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 64, 64))
	for i := range img.Pix {
		img.Pix[i] = 100 // between levels 85 and 102
	}
	dither(img)
	seen := map[uint8]bool{}
	for _, v := range img.Pix {
		if v%17 != 0 {
			t.Fatalf("value %d off the 16 levels", v)
		}
		seen[v] = true
	}
	if len(seen) < 2 {
		t.Fatal("flat grey between two levels was not dithered")
	}
	if m := mean(img); math.Abs(m-100) > 1 {
		t.Fatalf("mean tone moved to %.1f", m)
	}
}

func TestResampleShrinkAveragesAndEnlargeInterpolates(t *testing.T) {
	src := gradient(400, 10)
	small := resample(src, src.Rect, 100, 5)
	if math.Abs(mean(small)-mean(src)) > 1 {
		t.Fatalf("shrink changed the mean: %.1f vs %.1f", mean(small), mean(src))
	}
	big := resample(src, image.Rect(0, 0, 40, 10), 160, 40)
	if big.Rect.Dx() != 160 || big.Pix[0] > big.Pix[159] {
		t.Fatalf("enlarge: %v, %d..%d", big.Rect, big.Pix[0], big.Pix[159])
	}
}

func TestLayouts(t *testing.T) {
	if w, h := fitSize(4000, 3000, 1204, 1872); w != 1204 || h != 903 {
		t.Fatalf("fit landscape %dx%d", w, h)
	}
	if w, h := fitSize(3000, 4000, 1204, 1872); w != 1204 || h != 1605 {
		t.Fatalf("fit portrait %dx%d", w, h)
	}
	if r := cropFill(4000, 3000, 100, 100); r.Dx() != 3000 || r.Min.X != 500 {
		t.Fatalf("fill crop %v", r)
	}
	r, w, h := zoomWindow(4000, 3000, 1204, 1872, 2, 0, 0)
	if r.Min.X != 0 || r.Min.Y != 0 || w != 1204 || h != 1806 {
		t.Fatalf("zoom at the corner: %v %dx%d", r, w, h)
	}
	r, _, _ = zoomWindow(4000, 3000, 1204, 1872, 2, 1, 1)
	if r.Max.X != 4000 || r.Max.Y != 3000 {
		t.Fatalf("zoom clamped to the far corner: %v", r)
	}
}
