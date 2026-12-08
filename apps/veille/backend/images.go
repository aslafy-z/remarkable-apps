package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
)

const (
	// Images kept per article.
	maxImages = 24
	// Smaller images are icons, avatars or tracking pixels.
	minImageSide  = 80
	maxImageBytes = 8 << 20
	// Decoding is refused above this size, to bound memory on the tablet:
	// a decoded image takes up to 4 bytes per pixel.
	maxImagePixels = 16_000_000
	// Parallel image downloads.
	imageDownloads = 4
	// How long an article waits for image sizes before its text is sent.
	imageSizeWait = 2500 * time.Millisecond
	// Images are enlarged at most this much: web images are drawn for
	// screens with less than half the pixel density of the tablet.
	maxImageZoom = 2.0
	// Images rendered at the same time.
	imageRenderers = 2
	jpegQuality    = 88
)

// imageRef is an image found in an article. The hints are the width and
// height attributes of its element, 0 when absent.
type imageRef struct {
	URL   string
	HintW int
	HintH int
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

// imageJob is the download of one image. done is closed once data, the
// natural size and err are final.
type imageJob struct {
	ref  imageRef
	done chan struct{}
	data []byte
	w, h int
	err  error
	// Box reserved for the image in the document, in pixels. Zero when the
	// image was left out.
	boxW, boxH int
}

func (j *imageJob) finished() bool {
	select {
	case <-j.done:
		return true
	default:
		return false
	}
}

// imageSource picks the URL of an <img>, looking past the placeholders of
// lazy-loading scripts.
func imageSource(n *html.Node) string {
	for _, name := range []string{"src", "data-src", "data-original", "data-lazy-src"} {
		if v := strings.TrimSpace(attribute(n, name)); v != "" && !strings.HasPrefix(v, "data:") {
			return v
		}
	}
	for _, name := range []string{"srcset", "data-srcset"} {
		if v := srcsetCandidate(attribute(n, name)); v != "" {
			return v
		}
	}
	return ""
}

// srcsetCandidate returns the narrowest candidate at least 1000 pixels
// wide, or else the widest one.
func srcsetCandidate(srcset string) string {
	best, bestWidth := "", 0
	for _, candidate := range strings.Split(srcset, ",") {
		fields := strings.Fields(candidate)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "data:") {
			continue
		}
		width := 0
		if len(fields) > 1 && strings.HasSuffix(fields[1], "w") {
			width, _ = strconv.Atoi(strings.TrimSuffix(fields[1], "w"))
		}
		better := best == "" ||
			(bestWidth < 1000 && width > bestWidth) ||
			(width >= 1000 && width < bestWidth)
		if better {
			best, bestWidth = fields[0], width
		}
	}
	return best
}

func attribute(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func intAttribute(n *html.Node, name string) int {
	v, err := strconv.Atoi(strings.TrimSpace(attribute(n, name)))
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// downloadImages starts fetching every image and returns at once. referer
// is the page the images belong to; some hosts refuse requests without it.
func downloadImages(ctx context.Context, client *http.Client, referer string, refs []imageRef) []*imageJob {
	jobs := make([]*imageJob, len(refs))
	sem := make(chan struct{}, imageDownloads)
	for i, ref := range refs {
		job := &imageJob{ref: ref, done: make(chan struct{})}
		jobs[i] = job
		go func() {
			defer close(job.done)
			sem <- struct{}{}
			defer func() { <-sem }()
			job.data, job.err = downloadImage(ctx, client, referer, ref.URL)
			if job.err == nil {
				job.w, job.h, job.err = checkImage(job.data)
			}
			if job.err != nil {
				job.data = nil
			}
		}()
	}
	return jobs
}

// transientError is a download that failed on the way (connection, time
// limit), not because of the image: fetching it again may work.
type transientError struct{ error }

func (e transientError) Unwrap() error { return e.error }

func isTransient(err error) bool {
	var t transientError
	return errors.As(err, &t) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// checkImage reads the size of an image and refuses those too small to be
// content or too large to decode safely.
func checkImage(data []byte) (int, int, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	switch {
	case err != nil:
		return 0, 0, err
	case config.Width < minImageSide || config.Height < minImageSide:
		return 0, 0, errors.New("image too small")
	case config.Width*config.Height > maxImagePixels:
		return 0, 0, errors.New("image too large")
	}
	return config.Width, config.Height, nil
}

func downloadImage(ctx context.Context, client *http.Client, referer, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "image/jpeg,image/png,image/gif,image/webp;q=0.9,*/*;q=0.5")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, transientError{err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, transientError{err}
	}
	if len(data) > maxImageBytes {
		return nil, errors.New("image file too large")
	}
	return data, nil
}

// waitForImages blocks until every download is finished, the delay has
// elapsed or ctx is done.
func waitForImages(ctx context.Context, jobs []*imageJob, delay time.Duration) {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	for _, job := range jobs {
		select {
		case <-job.done:
		case <-timer.C:
			return
		case <-ctx.Done():
			return
		}
	}
}

// placeImages gives every image block the box its image will be drawn in,
// at most maxW by maxH pixels, and drops the blocks of images already known
// to be unusable. The box is final: an image that arrives later is fitted
// into it, so the text never moves once it is laid out.
func placeImages(blocks []block, jobs []*imageJob, maxW, maxH int) []block {
	kept := blocks[:0:0]
	for _, b := range blocks {
		if b.Kind != kindImage {
			kept = append(kept, b)
			continue
		}
		job := jobs[b.ID-1]
		w, h := job.ref.HintW, job.ref.HintH
		if job.finished() {
			if job.err != nil {
				continue
			}
			w, h = job.w, job.h
		}
		if w > 0 && h > 0 {
			job.boxW, job.boxH = fitImage(w, h, maxW, maxH)
		} else {
			job.boxW, job.boxH = maxW, min(maxH, maxW*2/3)
		}
		b.W, b.H = job.boxW, job.boxH
		kept = append(kept, b)
	}
	return kept
}

// fitImage scales a w by h image to fit in maxW by maxH.
func fitImage(w, h, maxW, maxH int) (int, int) {
	scale := math.Min(maxImageZoom, math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h)))
	return max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
}

// renderImage decodes an image and scales it to fit its box, in the 8-bit
// grayscale the e-ink screen shows. Transparent areas become white.
func renderImage(data []byte, boxW, boxH int) (*image.Gray, error) {
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := decoded.Bounds()
	scale := math.Min(float64(boxW)/float64(bounds.Dx()), float64(boxH)/float64(bounds.Dy()))
	w := max(1, int(math.Round(float64(bounds.Dx())*scale)))
	h := max(1, int(math.Round(float64(bounds.Dy())*scale)))

	// The scaler reads four source pixels per output pixel. That is an
	// exact average when halving and aliases beyond, so a large image is
	// halved until one last step of less than half remains. On the tablet
	// this is several times faster than a kernel scaler.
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

// deliverImages renders the placed images to pathOf(number), reports each
// one to the frontend and returns the numbers of those rendered. Images are
// taken in document order, two at a time: the tablet has two cores.
func (a *app) deliverImages(ctx context.Context, req int, jobs []*imageJob, pathOf func(int) string) map[int]bool {
	var placed []int
	for i, job := range jobs {
		if job.boxW > 0 {
			placed = append(placed, i)
		}
	}
	rendered := map[int]bool{}
	if len(placed) == 0 {
		return rendered
	}
	var mu sync.Mutex
	next := make(chan int)
	var wg sync.WaitGroup
	for range imageRenderers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				job := jobs[i]
				select {
				case <-job.done:
				case <-ctx.Done():
					continue
				}
				ev := imageEvent{Ev: "image", Req: req, ID: i + 1}
				err := renderJob(job, pathOf(i+1))
				if err == nil {
					ev.Path = pathOf(i + 1)
					mu.Lock()
					rendered[i+1] = true
					mu.Unlock()
				} else {
					ev.Failed = true
				}
				if ctx.Err() == nil {
					a.emit(ev)
				}
			}
		}()
	}
	for _, i := range placed {
		next <- i
	}
	close(next)
	wg.Wait()
	return rendered
}

// renderJob renders a downloaded image into its box as a JPEG file at
// path, then frees the downloaded data.
func renderJob(job *imageJob, path string) error {
	defer func() { job.data = nil }()
	if job.err != nil {
		return job.err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	rendered, err := renderImage(job.data, job.boxW, job.boxH)
	if err != nil {
		return err
	}
	return writeJPEG(path, rendered)
}

// fetchImagesInTurn downloads, sizes and renders the images of an article
// one at a time, for the offline pack: one downloaded image per article
// in memory. Each decode and render runs between acquire() and the
// function it returns, which lets the caller keep a single decoded image
// in memory across articles and leave the CPU to the reader. The returned jobs are finished; their box is set
// for those rendered to pathOf(number).
func fetchImagesInTurn(ctx context.Context, client *http.Client, referer string, refs []imageRef,
	maxW, maxH int, pathOf func(int) string, acquire func() (release func())) []*imageJob {
	jobs := make([]*imageJob, len(refs))
	for i, ref := range refs {
		job := &imageJob{ref: ref, done: make(chan struct{})}
		jobs[i] = job
		close(job.done)
		if ctx.Err() != nil {
			job.err = ctx.Err()
			continue
		}
		job.data, job.err = downloadImage(ctx, client, referer, ref.URL)
		if job.err == nil {
			job.w, job.h, job.err = checkImage(job.data)
		}
		if job.err == nil {
			job.boxW, job.boxH = fitImage(job.w, job.h, maxW, maxH)
			release := acquire()
			job.err = renderJob(job, pathOf(i+1))
			release()
			if job.err != nil {
				job.boxW, job.boxH = 0, 0
			}
		}
		job.data = nil
	}
	return jobs
}
