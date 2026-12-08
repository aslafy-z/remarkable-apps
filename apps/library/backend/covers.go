package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// coverDir holds the covers ready for the screen: gray JPEGs at the size
// the list or the detail draws them, so the UI never decodes a large image.
// It survives reboots, so that cached pages keep their covers offline.
var coverDir = func() string {
	if v := os.Getenv("LIBRARY_RM_COVERS"); v != "" {
		return v
	}
	return "/home/root/.cache/library-rm/covers"
}()

var coverLocks sync.Map

// cover returns the path of the cover at href scaled to fit w x h.
func cover(ctx context.Context, c Catalog, href string, w, h int) (string, error) {
	if w <= 0 || h <= 0 || w > 1404 || h > 1872 {
		return "", fmt.Errorf("bad cover size %dx%d", w, h)
	}
	sum := sha256.Sum256([]byte(href))
	name := fmt.Sprintf("%s-%dx%d.jpg", hex.EncodeToString(sum[:12]), w, h)
	path := filepath.Join(coverDir, name)
	lock, _ := coverLocks.LoadOrStore(name, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	resp, err := open(ctx, c, href, "image/jpeg, image/png, image/webp, image/gif, */*;q=0.5")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	src, _, err := image.Decode(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return "", fmt.Errorf("unreadable cover: %w", err)
	}
	out := fitGray(src, w, h)
	if err := os.MkdirAll(coverDir, 0o755); err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if err := jpeg.Encode(f, out, &jpeg.Options{Quality: 85}); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return path, os.Rename(tmp, path)
}

// fitGray scales src to fit inside w x h, keeping its proportions, in 8-bit
// gray. Large images are halved first with an exact 2x2 average, which is
// much faster than one bilinear pass on the tablet's CPU.
func fitGray(src image.Image, w, h int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw == 0 || sh == 0 {
		return image.NewGray(image.Rect(0, 0, 1, 1))
	}
	scale := min(float64(w)/float64(sw), float64(h)/float64(sh), 1)
	tw, th := max(1, int(float64(sw)*scale)), max(1, int(float64(sh)*scale))
	cur := src
	for cur.Bounds().Dx() >= 2*tw && cur.Bounds().Dy() >= 2*th {
		cb := cur.Bounds()
		half := image.NewRGBA(image.Rect(0, 0, cb.Dx()/2, cb.Dy()/2))
		draw.ApproxBiLinear.Scale(half, half.Bounds(), cur, cb, draw.Src, nil)
		cur = half
	}
	dst := image.NewGray(image.Rect(0, 0, tw, th))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.BiLinear.Scale(dst, dst.Bounds(), cur, cur.Bounds(), draw.Over, nil)
	return dst
}
