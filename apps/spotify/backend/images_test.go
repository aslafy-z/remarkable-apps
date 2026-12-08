package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func testJPEG(t *testing.T) []byte {
	t.Helper()
	src := image.NewRGBA(image.Rect(0, 0, 640, 640))
	for y := 0; y < 640; y++ {
		for x := 0; x < 640; x++ {
			// A low-contrast gradient: 80 to 180.
			v := uint8(80 + (x+y)*100/1280)
			src.Set(x, y, color.RGBA{v, v / 2, 255 - v, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, src, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func waitPath(t *testing.T, im *imager, u string, size int, round bool) string {
	t.Helper()
	ch := make(chan string, 1)
	im.get(u, size, 0, round, func(p string, err error) {
		if err != nil {
			t.Errorf("get %s: %v", u, err)
		}
		ch <- p
	})
	select {
	case p := <-ch:
		return p
	case <-time.After(10 * time.Second):
		t.Fatal("image never rendered")
	}
	return ""
}

func TestImager(t *testing.T) {
	body := testJPEG(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(body)
	}))
	defer srv.Close()
	im := newImager(t.TempDir(), srv.Client())
	im.hosts = nil
	u := srv.URL + "/image/ab12"

	path := waitPath(t, im, u, 280, true)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if g.Bounds().Dx() != 280 || g.Bounds().Dy() != 280 {
		t.Errorf("size %v", g.Bounds())
	}
	gray := g.(*image.Gray)
	levels := map[uint8]bool{}
	darkest := uint8(255)
	for _, v := range gray.Pix {
		if v%17 != 0 {
			t.Fatalf("level %d is not one of the 16", v)
		}
		levels[v] = true
		darkest = min(darkest, v)
	}
	// Stretched: the low-contrast gradient reaches near black.
	if darkest > 34 || len(levels) < 8 {
		t.Errorf("levels used: %d, darkest %d", len(levels), darkest)
	}
	if gray.GrayAt(0, 0).Y != 255 || gray.GrayAt(279, 279).Y != 255 {
		t.Error("corners of a round image are not white")
	}

	// Second ask: from disk, no download.
	if waitPath(t, im, u, 280, true) != path || hits.Load() != 1 {
		t.Errorf("not served from the cache: %d downloads", hits.Load())
	}
	// A wide crop for an artist header.
	wide := make(chan string, 1)
	im.get(u, 1000, 400, false, func(p string, err error) { wide <- p })
	if wf, err := os.Open(<-wide); err != nil {
		t.Error(err)
	} else {
		cfg, _, _ := image.DecodeConfig(wf)
		wf.Close()
		if cfg.Width != 1000 || cfg.Height != 400 {
			t.Errorf("wide image %dx%d", cfg.Width, cfg.Height)
		}
	}
	// Enlarging works too.
	if p := waitPath(t, im, u, 900, false); filepath.Base(p) == filepath.Base(path) {
		t.Error("same file for another size")
	}

	im2 := newImager(t.TempDir(), srv.Client())
	done := make(chan error, 1)
	im2.get("https://evil.example.com/x.jpg", 100, 0, false, func(_ string, err error) { done <- err })
	if <-done == nil {
		t.Error("a host outside Spotify's CDN was fetched")
	}
	if !im2.allowed("https://i.scdn.co/image/ab67616d00001e02") || im2.allowed("http://i.scdn.co/image/x") {
		t.Error("CDN rule")
	}
}

func TestImagePrune(t *testing.T) {
	dir := t.TempDir()
	im := newImager(dir, http.DefaultClient)
	for i, name := range []string{"a.png", "b.png", "c.png"} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, make([]byte, 1000), 0o644)
		at := time.Now().Add(time.Duration(i-3) * time.Hour)
		os.Chtimes(p, at, at)
	}
	im.prune(2500)
	if _, err := os.Stat(filepath.Join(dir, "a.png")); err == nil {
		t.Error("oldest image kept")
	}
	if _, err := os.Stat(filepath.Join(dir, "c.png")); err != nil {
		t.Error("newest image deleted")
	}
}

// SPOTIFY_IMG_SAMPLE=<jpeg> renders a file to $SPOTIFY_IMG_OUT/sample-*.png
// to look at the dithering by eye.
func TestImageSample(t *testing.T) {
	in, out := os.Getenv("SPOTIFY_IMG_SAMPLE"), os.Getenv("SPOTIFY_IMG_OUT")
	if in == "" || out == "" {
		t.Skip("no sample")
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		name string
		img  *image.Gray
	}{
		{"plain", scaleGray(luma(src), 600, 600)},
		{"stretched", stretch(scaleGray(luma(src), 600, 600))},
		{"dithered", dither(stretch(scaleGray(luma(src), 600, 600)))},
	} {
		w, _ := os.Create(filepath.Join(out, "sample-"+v.name+".png"))
		png.Encode(w, v.img)
		w.Close()
	}
}
