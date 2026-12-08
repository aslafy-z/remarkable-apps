package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"golang.org/x/image/draw"
)

const (
	imageModel = "google/gemini-3.1-flash-lite-image"
	imageURL   = "https://openrouter.ai/api/v1/images"
	// The model's closest ratio to the 1204 x 1872 canvas; the reference
	// image is padded to it so the answer maps back onto the canvas.
	imageAspect = "2:3"
	// About 1300 output tokens at $30 per million for a 1K image.
	imageCostEstimate = 0.04
)

const imagePrompt = "Complete this hand-drawn sketch from an e-ink tablet. Keep every existing line exactly where it is and add what is missing so it reads as a finished drawing. Style: minimalist black ink line art on a pure white background, thin clean outlines, no fill, no colour, no grey areas, at most a few light hatching lines for shading, no text, no frame, no background scenery unless the sketch starts one. Most of the page must stay white."

// subjectPrompt names what the sketch shows, as read by the SVG engine:
// image models alone often read an unfinished house as a box.
func subjectPrompt(subject string) string {
	if subject == "" {
		return imagePrompt
	}
	return "The sketch shows: " + subject + ". " + imagePrompt
}

// imageEngine asks an image model through OpenRouter for a completed
// drawing and turns it into a mostly transparent layer.
type imageEngine struct {
	keyPath string
	http    *http.Client
	url     string
}

func newImageEngine(keyPath string) *imageEngine {
	return &imageEngine{
		keyPath: keyPath,
		url:     imageURL,
		http: &http.Client{Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			IdleConnTimeout:     5 * time.Minute,
			TLSHandshakeTimeout: 15 * time.Second,
			ForceAttemptHTTP2:   true,
		}},
	}
}

func (e *imageEngine) configured() bool {
	_, err := readKey(e.keyPath)
	return err == nil
}

type imageRequest struct {
	Model           string           `json:"model"`
	Prompt          string           `json:"prompt"`
	AspectRatio     string           `json:"aspect_ratio"`
	Resolution      string           `json:"resolution,omitempty"`
	N               int              `json:"n"`
	InputReferences []imageReference `json:"input_references"`
}

type imageReference struct {
	Type     string `json:"type"`
	ImageURL struct {
		URL string `json:"url"`
	} `json:"image_url"`
}

type imageResponse struct {
	Data []struct {
		B64  string `json:"b64_json"`
		URL  string `json:"url"`
		Type string `json:"media_type"`
	} `json:"data"`
	Usage struct {
		Cost float64 `json:"cost"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"error"`
}

// httpError is a non-2xx answer of OpenRouter.
type httpError struct {
	Status  int
	Message string
}

func (e *httpError) Error() string { return fmt.Sprintf("openrouter %d: %s", e.Status, e.Message) }

// imageOptions selects the model, the output size and the prompt; zero
// values mean the app's defaults.
type imageOptions struct {
	Model      string
	Resolution string // "" lets the model choose
	Prompt     string
}

func (o imageOptions) withDefaults() imageOptions {
	if o.Model == "" {
		o.Model = imageModel
		if o.Resolution == "" {
			o.Resolution = "1K"
		}
	}
	if o.Prompt == "" {
		o.Prompt = imagePrompt
	}
	return o
}

// run sends the reference image (PNG, 2:3) and returns the generated
// image and its cost in US dollars.
func (e *imageEngine) run(ctx context.Context, reference []byte, opt imageOptions) (image.Image, float64, error) {
	opt = opt.withDefaults()
	key, err := readKey(e.keyPath)
	if err != nil {
		return nil, 0, err
	}
	ref := imageReference{Type: "image_url"}
	ref.ImageURL.URL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(reference)
	body, _ := json.Marshal(imageRequest{
		Model: opt.Model, Prompt: opt.Prompt, AspectRatio: imageAspect, Resolution: opt.Resolution, N: 1,
		InputReferences: []imageReference{ref},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Title", "Esquisse")
	resp, err := e.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 40<<20))
	if err != nil {
		return nil, 0, err
	}
	var out imageResponse
	jsonErr := json.Unmarshal(raw, &out)
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(raw))
		if jsonErr == nil && out.Error != nil {
			msg = out.Error.Message
		}
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, 0, &httpError{Status: resp.StatusCode, Message: msg}
	}
	if jsonErr != nil {
		return nil, 0, jsonErr
	}
	cost := out.Usage.Cost
	if cost <= 0 {
		// No usage figure: count the list price of one image.
		cost = imageCostEstimate
	}
	if len(out.Data) == 0 {
		return nil, cost, errEmpty
	}
	var imgBytes []byte
	if out.Data[0].B64 != "" {
		imgBytes, err = base64.StdEncoding.DecodeString(out.Data[0].B64)
		if err != nil {
			return nil, cost, err
		}
	} else if out.Data[0].URL != "" {
		g, err := http.NewRequestWithContext(ctx, http.MethodGet, out.Data[0].URL, nil)
		if err != nil {
			return nil, cost, err
		}
		r, err := e.http.Do(g)
		if err != nil {
			return nil, cost, err
		}
		defer r.Body.Close()
		imgBytes, err = io.ReadAll(io.LimitReader(r.Body, 40<<20))
		if err != nil {
			return nil, cost, err
		}
	}
	img, _, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		return nil, cost, fmt.Errorf("decode image: %w", err)
	}
	return img, cost, nil
}

// referenceImage renders the page padded on the right to a 2:3 frame, at
// the given height.
func (s *store) referenceImage(ss *Session, height int) []byte {
	page := s.renderPage(ss, float64(height)/float64(ss.Height), false)
	w := int(math.Round(float64(height) * 2 / 3))
	frame := image.NewGray(image.Rect(0, 0, max(w, page.img.Bounds().Dx()), height))
	for i := range frame.Pix {
		frame.Pix[i] = 255
	}
	draw.Draw(frame, page.img.Bounds(), page.img, image.Point{}, draw.Src)
	var out bytes.Buffer
	png.Encode(&out, frame)
	return out.Bytes()
}

// Levels used to turn the generated picture into a light layer.
const (
	inkWhite    = 0.80 // luminance above this is paper
	maxInkShare = 0.15 // at most this share of the page carries ink
)

// imageLayer maps the generated 2:3 picture back onto the canvas and
// returns two RGBA PNGs, black with alpha in 16 levels, Floyd-Steinberg
// dithered: the full layer and the pending one at half strength. Paper and
// the user's own strokes (redrawn by the model) become transparent.
func imageLayer(ss *Session, gen image.Image) (full, pending []byte) {
	W, H := ss.Width, ss.Height
	frameW := int(math.Round(float64(H) * 2 / 3))
	// Composite over white first: a transparent background must read as
	// paper, not as black.
	scaled := image.NewGray(image.Rect(0, 0, max(frameW, W), H))
	for i := range scaled.Pix {
		scaled.Pix[i] = 255
	}
	draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), gen, gen.Bounds(), draw.Over, nil)
	mask := strokeMask(ss, W, H, 6)

	// Darkness 0..1 per canvas pixel, user strokes removed, and its
	// histogram for the ink-share threshold.
	dark := make([]float32, W*H)
	var hist [256]int
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			v := 255 - scaled.Pix[scaled.PixOffset(x, y)]
			if mask[y*W+x] {
				v = 0
			}
			dark[y*W+x] = float32(v) / 255
			hist[v]++
		}
	}
	// Paper threshold: at least 1-inkWhite, raised until at most
	// maxInkShare of the page is darker.
	level := int(math.Ceil((1 - inkWhite) * 255))
	allowed := int(maxInkShare * float64(W*H))
	above := 0
	for v := 255; v > level; v-- {
		above += hist[v]
		if above > allowed {
			level = v
			break
		}
	}
	threshold := float32(level) / 255
	for i, d := range dark {
		if d <= threshold {
			dark[i] = 0
		} else {
			dark[i] = (d - threshold) / (1 - threshold)
		}
	}
	alpha := ditherAlpha(dark, W, H)
	return encodeAlpha(alpha, W, H, 1), encodeAlpha(alpha, W, H, 0.5)
}

// ditherAlpha quantises darkness to 16 levels with Floyd-Steinberg error
// diffusion, in place, and returns alpha bytes.
func ditherAlpha(buf []float32, W, H int) []uint8 {
	out := make([]uint8, len(buf))
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			i := y*W + x
			v := min(max(buf[i], 0), 1)
			q := float32(math.Round(float64(v)*15)) / 15
			e := v - q
			if x+1 < W {
				buf[i+1] += e * 7 / 16
			}
			if y+1 < H {
				if x > 0 {
					buf[i+W-1] += e * 3 / 16
				}
				buf[i+W] += e * 5 / 16
				if x+1 < W {
					buf[i+W+1] += e * 1 / 16
				}
			}
			out[i] = uint8(math.Round(float64(q) * 255))
		}
	}
	return out
}

// encodeAlpha writes black pixels with the given alpha, scaled by strength.
func encodeAlpha(alpha []uint8, W, H int, strength float64) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	for i, a := range alpha {
		img.Pix[4*i+3] = uint8(math.Round(float64(a) * strength))
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	enc.Encode(&out, img)
	return out.Bytes()
}

// mergeLayers combines black-with-alpha layers, all of the same size, by
// keeping the strongest alpha of each pixel.
func mergeLayers(path func(string) string, files []string) ([]byte, error) {
	var acc *image.NRGBA
	for _, f := range files {
		data, err := os.ReadFile(path(f))
		if err != nil {
			return nil, err
		}
		src, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if acc == nil {
			acc = image.NewNRGBA(src.Bounds())
		}
		if src.Bounds() != acc.Bounds() {
			return nil, fmt.Errorf("layer %s has size %v, want %v", f, src.Bounds(), acc.Bounds())
		}
		b := src.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				_, _, _, al := src.At(x, y).RGBA()
				i := acc.PixOffset(x, y) + 3
				if v := uint8(al >> 8); v > acc.Pix[i] {
					acc.Pix[i] = v
				}
			}
		}
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&out, acc); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
