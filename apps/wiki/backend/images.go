package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"log"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// Images are enlarged at most this much: their declared sizes are CSS
	// pixels, drawn for screens with less than half the tablet's density.
	maxImageZoom = 2.0
	// Decoding is refused above this size, to bound memory on the tablet:
	// two renderers at 4 bytes per pixel stay under 50 MB.
	maxImagePixels = 6_000_000
	maxImageBytes  = 16 << 20
	jpegQuality    = 88
	// Images rendered at the same time: the tablet has two cores.
	imageRenderers = 2
)

// placeImages gives every image block the box its image will be drawn in,
// at most maxW by maxH pixels. The box is final, so the text never moves
// once laid out. Without declared sizes the image header is read.
func placeImages(z *zimFile, blocks []block, refs []imageRef, maxW, maxH int) []block {
	kept := blocks[:0:0]
	for _, b := range blocks {
		if b.Kind != kindImage {
			kept = append(kept, b)
			continue
		}
		ref := &refs[b.ID-1]
		w, h := ref.HintW, ref.HintH
		if w == 0 || h == 0 {
			w, h = imageSize(z, *ref)
		}
		if w > 0 && h > 0 && (w < minImageSide || h < minImageSide) {
			continue
		}
		if w > 0 && h > 0 {
			b.W, b.H = fitImage(w, h, maxW, maxH)
		} else {
			b.W, b.H = maxW, min(maxH, maxW*2/3)
		}
		kept = append(kept, b)
	}
	return kept
}

var svgSize = regexp.MustCompile(`(?s)<svg[^>]*?\swidth="([0-9.]+)(?:px|ex)?"[^>]*?\sheight="([0-9.]+)(?:px|ex)?"`)

// imageSize reads the natural size of an image in the archive, 0 when it
// cannot be known.
func imageSize(z *zimFile, ref imageRef) (int, int) {
	d, err := z.findPath(ref.NS, ref.Path)
	if err != nil {
		return 0, 0
	}
	data, mime, err := z.content(d)
	if err != nil {
		return 0, 0
	}
	if strings.Contains(mime, "svg") {
		if m := svgSize.FindSubmatch(data); m != nil {
			w, _ := strconv.ParseFloat(string(m[1]), 64)
			h, _ := strconv.ParseFloat(string(m[2]), 64)
			return int(w), int(h)
		}
		return 0, 0
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// fitImage scales a w by h image to fit in maxW by maxH.
func fitImage(w, h, maxW, maxH int) (int, int) {
	scale := math.Min(maxImageZoom, math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h)))
	return max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
}

// renderImage decodes an image and scales it to fit its box, in the 8-bit
// grayscale the e-ink screen shows. Transparent areas become white.
func renderImage(data []byte, boxW, boxH int) (*image.Gray, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// 64-bit product: on armv7 int is 32 bits and a forged size overflows.
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, errors.New("image too large")
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := decoded.Bounds()
	scale := math.Min(float64(boxW)/float64(bounds.Dx()), float64(boxH)/float64(bounds.Dy()))
	w := max(1, int(math.Round(float64(bounds.Dx())*scale)))
	h := max(1, int(math.Round(float64(bounds.Dy())*scale)))

	// Halving steps average exactly and are fast on the tablet; one last
	// bilinear step covers the rest.
	var current image.Image = decoded
	op := draw.Over
	shrink := func(dw, dh int, from image.Rectangle) {
		next := image.NewRGBA(image.Rect(0, 0, dw, dh))
		if op == draw.Over {
			draw.Draw(next, next.Bounds(), image.White, image.Point{}, draw.Src)
		}
		draw.ApproxBiLinear.Scale(next, next.Bounds(), current, from, op, nil)
		current, bounds, op = next, next.Bounds(), draw.Src
	}
	for bounds.Dx() >= 2*w && bounds.Dy() >= 2*h {
		halfW, halfH := bounds.Dx()/2, bounds.Dy()/2
		shrink(halfW, halfH, image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Min.X+2*halfW, bounds.Min.Y+2*halfH))
	}
	shrink(w, h, bounds)

	scaled := current.(*image.RGBA)
	gray := image.NewGray(scaled.Bounds())
	for i, j := 0, 0; j < len(gray.Pix); i, j = i+4, j+1 {
		r, g, b := uint32(scaled.Pix[i]), uint32(scaled.Pix[i+1]), uint32(scaled.Pix[i+2])
		gray.Pix[j] = uint8((299*r + 587*g + 114*b + 500) / 1000)
	}
	return gray, nil
}

func writeJPEG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// imageEvent tells the frontend that the image of an "img" block is ready
// at Path, or that it will never be.
type imageEvent struct {
	Ev     string `json:"ev"`
	Req    int    `json:"req"`
	ID     int    `json:"id"`
	Path   string `json:"path,omitempty"`
	Failed bool   `json:"failed,omitempty"`
}

// imageSet holds the images of the document on screen. The frontend asks
// for the images near the page it shows; the latest request is rendered
// first. Files are written to a directory emptied for every document, and
// names are never reused, since QML caches images by path.
type imageSet struct {
	dir  string
	emit func(any) error

	mu     sync.Mutex
	z      *zimFile
	req    int
	prefix string
	refs   []imageRef
	boxes  map[int][2]int
	done   map[int]imageEvent
	queued []int
	busy   map[int]bool
	seq    int
	wake   chan struct{}
}

func newImageSet(dir string) *imageSet {
	s := &imageSet{dir: dir, wake: make(chan struct{}, 1)}
	for range imageRenderers {
		go s.worker()
	}
	return s
}

// reset installs the images of a new document.
func (s *imageSet) reset(z *zimFile, req int, refs []imageRef, blocks []block) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	os.RemoveAll(s.dir)
	os.MkdirAll(s.dir, 0o755)
	s.z, s.req, s.refs = z, req, refs
	s.prefix = filepath.Join(s.dir, fmt.Sprintf("%d-%d-", os.Getpid(), s.seq))
	s.boxes = map[int][2]int{}
	for _, b := range blocks {
		if b.Kind == kindImage {
			s.boxes[b.ID] = [2]int{b.W, b.H}
		}
	}
	s.done = map[int]imageEvent{}
	s.busy = map[int]bool{}
	s.queued = nil
}

// request asks for images of the current document, most wanted last.
func (s *imageSet) request(req int, ids []int) {
	s.mu.Lock()
	if req != s.req {
		s.mu.Unlock()
		return
	}
	var ready []imageEvent
	for _, id := range ids {
		if ev, ok := s.done[id]; ok {
			ready = append(ready, ev)
			continue
		}
		if _, ok := s.boxes[id]; !ok || s.busy[id] {
			continue
		}
		s.queued = append(s.queued, id)
	}
	s.mu.Unlock()
	for _, ev := range ready {
		s.emit(ev)
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *imageSet) worker() {
	for range s.wake {
		for s.renderNext() {
		}
	}
}

// renderNext renders the most recently requested image. It reports false
// when the queue is empty.
func (s *imageSet) renderNext() bool {
	s.mu.Lock()
	var id int
	for len(s.queued) > 0 {
		id = s.queued[len(s.queued)-1]
		s.queued = s.queued[:len(s.queued)-1]
		if _, ok := s.done[id]; !ok && !s.busy[id] {
			break
		}
		id = 0
	}
	if id == 0 {
		s.mu.Unlock()
		return false
	}
	s.busy[id] = true
	z, req, ref, box, prefix, seq := s.z, s.req, s.refs[id-1], s.boxes[id], s.prefix, s.seq
	s.mu.Unlock()

	ev := imageEvent{Ev: "image", Req: req, ID: id}
	path, err := safeRender(z, ref, box[0], box[1], prefix+strconv.Itoa(id))
	if err != nil {
		ev.Failed = true
	} else {
		ev.Path = path
	}

	s.mu.Lock()
	current := seq == s.seq
	if current {
		s.done[id] = ev
		delete(s.busy, id)
	}
	s.mu.Unlock()
	if current {
		s.emit(ev)
	}
	// Another worker may have been woken for the same queue.
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return true
}

// safeRender runs renderRef, turning a panic of a decoder into an error:
// the backend must never exit.
func safeRender(z *zimFile, ref imageRef, boxW, boxH int, base string) (path string, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("image %s: panic: %v", ref.Path, r)
			path, err = "", fmt.Errorf("panic: %v", r)
		}
	}()
	return renderRef(z, ref, boxW, boxH, base)
}

// renderRef writes the image of ref for the frontend and returns its path.
// SVG drawings are written as they are, for QML to rasterise.
func renderRef(z *zimFile, ref imageRef, boxW, boxH int, base string) (string, error) {
	d, err := z.findPath(ref.NS, ref.Path)
	if err != nil {
		return "", err
	}
	data, mime, err := z.content(d)
	if err != nil {
		return "", err
	}
	if len(data) > maxImageBytes {
		return "", errors.New("image file too large")
	}
	if strings.Contains(mime, "svg") {
		path := base + ".svg"
		return path, os.WriteFile(path, data, 0o644)
	}
	gray, err := renderImage(data, boxW, boxH)
	if err != nil {
		return "", err
	}
	path := base + ".jpg"
	return path, writeJPEG(path, gray)
}
