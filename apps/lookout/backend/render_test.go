package main

import (
	"bytes"
	"image/png"
	"testing"
)

func TestRenderStrokesDrawsLines(t *testing.T) {
	data, err := renderStrokes(200, 100, [][]float64{{10, 50, 190, 50}}, 6)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 200 || b.Dy() != 100 {
		t.Fatalf("size = %v", b)
	}
	gray := func(x, y int) uint32 { r, _, _, _ := img.At(x, y).RGBA(); return r >> 8 }
	if g := gray(100, 50); g != 0 {
		t.Fatalf("pixel on the line = %d, want 0", g)
	}
	if g := gray(100, 10); g != 255 {
		t.Fatalf("pixel off the line = %d, want 255", g)
	}
}

func TestRenderStrokesRejectsBadInput(t *testing.T) {
	if _, err := renderStrokes(0, 100, nil, 5); err == nil {
		t.Fatal("want an error for a zero width")
	}
	if _, err := renderStrokes(100, 100, [][]float64{{1, 2, 3}}, 5); err == nil {
		t.Fatal("want an error for an odd coordinate count")
	}
	if _, err := renderStrokes(20000, 100, nil, 5); err == nil {
		t.Fatal("want an error for an oversized canvas")
	}
}
