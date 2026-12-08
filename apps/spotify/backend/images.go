package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultCache = "/home/root/.cache/spotify-rm"
	// Rendered images kept on disk; the oldest go first past this size.
	imgCacheCap = 80 << 20
	// Sizes the frontend may ask for, in pixels: covers are square.
	minImgSize = 16
	maxImgSize = 1200
)

// imager turns Spotify image URLs into local grayscale PNGs drawn for the
// e-ink screen: scaled to the size they are shown at, contrast stretched,
// Floyd-Steinberg dithered to the panel's 16 gray levels, and cut to a
// circle for artists. QML then loads them from file:// paths.
type imager struct {
	dir  string
	http *http.Client
	// Hosts allowed to be fetched; empty allows any (tests).
	hosts []string

	sem      chan struct{}
	mu       sync.Mutex
	inflight map[string][]func(string, error)
	written  int
}

func newImager(dir string, hc *http.Client) *imager {
	return &imager{
		dir: dir, http: hc,
		hosts:    []string{"scdn.co", "spotifycdn.com"},
		sem:      make(chan struct{}, 3),
		inflight: map[string][]func(string, error){},
	}
}

func (im *imager) pathFor(u string, size, height int, round bool) string {
	sum := sha1.Sum([]byte(u))
	name := hex.EncodeToString(sum[:10]) + "-" + fmt.Sprint(size)
	if height > 0 && height != size {
		name += "x" + fmt.Sprint(height)
	}
	if round {
		name += "r"
	}
	return filepath.Join(im.dir, name+".png")
}

func (im *imager) allowed(u string) bool {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "https" && p.Scheme != "http") {
		return false
	}
	if len(im.hosts) == 0 {
		return true
	}
	if p.Scheme != "https" {
		return false
	}
	h := p.Hostname()
	for _, s := range im.hosts {
		if h == s || strings.HasSuffix(h, "."+s) {
			return true
		}
	}
	return false
}

// get calls done with the local path of the rendered image, at once when
// it is on disk, else once rendered. Requests for one file share one job.
// The image is size pixels wide and height high (square when 0).
func (im *imager) get(u string, size, height int, round bool, done func(string, error)) {
	if height <= 0 {
		height = size
	}
	if size < minImgSize || size > maxImgSize || height < minImgSize || height > maxImgSize || !im.allowed(u) {
		done("", errors.New("image refusée"))
		return
	}
	path := im.pathFor(u, size, height, round)
	if _, err := os.Stat(path); err == nil {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
		done(path, nil)
		return
	}
	im.mu.Lock()
	if waiting, ok := im.inflight[path]; ok {
		im.inflight[path] = append(waiting, done)
		im.mu.Unlock()
		return
	}
	im.inflight[path] = []func(string, error){done}
	im.mu.Unlock()
	go func() {
		im.sem <- struct{}{}
		err := im.render(u, size, height, round, path)
		<-im.sem
		im.mu.Lock()
		waiting := im.inflight[path]
		delete(im.inflight, path)
		im.written++
		prune := im.written%20 == 0
		im.mu.Unlock()
		if err != nil {
			log.Printf("image %s: %v", u, err)
			path = ""
		}
		for _, f := range waiting {
			f(path, err)
		}
		if prune {
			im.prune(imgCacheCap)
		}
	}()
}

func (im *imager) render(u string, size, height int, round bool, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	res, err := im.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	src, _, err := image.Decode(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	g := dither(stretch(scaleGray(luma(src), size, height)))
	if round {
		circle(g)
	}
	if err := os.MkdirAll(im.dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".new"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(f, g); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// prune deletes the least recently used images until the directory holds
// 70 % of limit.
func (im *imager) prune(limit int64) {
	entries, err := os.ReadDir(im.dir)
	if err != nil {
		return
	}
	type file struct {
		path string
		size int64
		mod  time.Time
	}
	var files []file
	var total int64
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !strings.HasSuffix(e.Name(), ".png") {
			continue
		}
		files = append(files, file{filepath.Join(im.dir, e.Name()), info.Size(), info.ModTime()})
		total += info.Size()
	}
	if total <= limit {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	for _, f := range files {
		if total <= limit*7/10 {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}

// luma returns the luminance; a JPEG's Y plane is copied as is.
func luma(src image.Image) *image.Gray {
	b := src.Bounds()
	g := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	if y, ok := src.(*image.YCbCr); ok {
		for row := 0; row < b.Dy(); row++ {
			copy(g.Pix[row*g.Stride:row*g.Stride+b.Dx()], y.Y[(row+b.Min.Y-y.Rect.Min.Y)*y.YStride+(b.Min.X-y.Rect.Min.X):])
		}
		return g
	}
	for yy := 0; yy < b.Dy(); yy++ {
		for xx := 0; xx < b.Dx(); xx++ {
			g.Pix[yy*g.Stride+xx] = color.GrayModel.Convert(src.At(b.Min.X+xx, b.Min.Y+yy)).(color.Gray).Y
		}
	}
	return g
}

// scaleGray crops the centre to the aspect of w x h and scales it: area
// averaging when shrinking, bilinear when enlarging.
func scaleGray(src *image.Gray, w, h int) *image.Gray {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewGray(image.Rect(0, 0, w, h))
	if sw == 0 || sh == 0 {
		return dst
	}
	// Source window with the target's aspect.
	cw, ch := sw, sw*h/w
	if ch > sh {
		cw, ch = sh*w/h, sh
	}
	x0, y0 := (sw-cw)/2, (sh-ch)/2
	if cw >= w && ch >= h {
		for dy := 0; dy < h; dy++ {
			sy0, sy1 := y0+dy*ch/h, y0+(dy+1)*ch/h
			if sy1 == sy0 {
				sy1++
			}
			for dx := 0; dx < w; dx++ {
				sx0, sx1 := x0+dx*cw/w, x0+(dx+1)*cw/w
				if sx1 == sx0 {
					sx1++
				}
				sum, n := 0, 0
				for sy := sy0; sy < sy1; sy++ {
					row := src.Pix[sy*src.Stride:]
					for sx := sx0; sx < sx1; sx++ {
						sum += int(row[sx])
						n++
					}
				}
				dst.Pix[dy*dst.Stride+dx] = uint8(sum / n)
			}
		}
		return dst
	}
	p := func(x, y int) float64 { return float64(src.Pix[(y0+y)*src.Stride+x0+x]) }
	for dy := 0; dy < h; dy++ {
		fy := max(0, (float64(dy)+0.5)*float64(ch)/float64(h)-0.5)
		iy := min(int(fy), ch-1)
		ty := fy - float64(iy)
		iy1 := min(iy+1, ch-1)
		for dx := 0; dx < w; dx++ {
			fx := max(0, (float64(dx)+0.5)*float64(cw)/float64(w)-0.5)
			ix := min(int(fx), cw-1)
			tx := fx - float64(ix)
			ix1 := min(ix+1, cw-1)
			v := (p(ix, iy)*(1-tx)+p(ix1, iy)*tx)*(1-ty) + (p(ix, iy1)*(1-tx)+p(ix1, iy1)*tx)*ty
			dst.Pix[dy*dst.Stride+dx] = uint8(min(255, v+0.5))
		}
	}
	return dst
}

// stretch maps the 1st and 99th percentiles of the histogram to black and
// white: covers are often mid-gray, which e-ink renders flat.
func stretch(g *image.Gray) *image.Gray {
	var hist [256]int
	for _, v := range g.Pix {
		hist[v]++
	}
	n := len(g.Pix)
	lo, hi := 0, 255
	for acc := 0; lo < 255; lo++ {
		acc += hist[lo]
		if acc > n/100 {
			break
		}
	}
	for acc := 0; hi > 0; hi-- {
		acc += hist[hi]
		if acc > n/100 {
			break
		}
	}
	if hi-lo < 32 {
		return g
	}
	var lut [256]uint8
	for i := range lut {
		v := (i - lo) * 255 / (hi - lo)
		lut[i] = uint8(max(0, min(255, v)))
	}
	for i, v := range g.Pix {
		g.Pix[i] = lut[v]
	}
	return g
}

// dither reduces to 16 levels (multiples of 17) with serpentine
// Floyd-Steinberg, the error kept in sixteenths.
func dither(g *image.Gray) *image.Gray {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	cur := make([]int, w+2)
	next := make([]int, w+2)
	for y := 0; y < h; y++ {
		row := g.Pix[y*g.Stride:]
		ltr := y%2 == 0
		for i := 0; i < w; i++ {
			x, dir := i, 1
			if !ltr {
				x, dir = w-1-i, -1
			}
			v := int(row[x]) + cur[x+1]/16
			v = max(0, min(255, v))
			q := (v + 8) / 17 * 17
			q = min(255, q)
			row[x] = uint8(q)
			e := v - q
			cur[x+1+dir] += e * 7
			next[x+1-dir] += e * 3
			next[x+1] += e * 5
			next[x+1+dir] += e
		}
		cur, next = next, cur
		for i := range next {
			next[i] = 0
		}
	}
	return g
}

// circle whitens what lies outside the inscribed circle.
func circle(g *image.Gray) {
	w := g.Rect.Dx()
	r := float64(min(w, g.Rect.Dy())) / 2
	cx, cy := float64(w)/2, float64(g.Rect.Dy())/2
	for y := 0; y < g.Rect.Dy(); y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if dx*dx+dy*dy > r*r {
				g.Pix[y*g.Stride+x] = 255
			}
		}
	}
}
