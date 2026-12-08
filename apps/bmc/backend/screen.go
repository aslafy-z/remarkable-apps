package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The console preview comes from the BMC's web interface, not Redfish:
// Redfish has no screenshot. Supermicro's web UI shows a small preview of
// the KVM screen with three calls on a web session:
//
//	POST /cgi/login.cgi                 name, pwd → cookie SID
//	GET  /cgi/CapturePreview.cgi?...    asks the BMC to capture the screen
//	GET  /cgi/url_redirect.cgi?url_name=Snapshot&url_type=img
//
// Newer firmware also wants the session's CSRF token, which the top menu
// page carries. The image is a BMP or a JPEG depending on the firmware; the
// companion turns it into a gray PNG sized for the tablet.

const screenWidth = 1120

type consoleSession struct {
	sid, csrf string
	at        time.Time
}

var csrfPattern = regexp.MustCompile(`SmcCsrfInsert\s*\(\s*"CSRF_TOKEN"\s*,\s*"([^"]+)"`)

func (s *server) screenPath() string { return filepath.Join(s.home, "screen.png") }

// handleScreen serves the last capture (?fresh=0) or a new one. The Image
// element of the frontend cannot send headers, so the key of /local/state
// stands in for the local header.
func (s *server) handleScreen(w http.ResponseWriter, r *http.Request) {
	if !isLoopback(r) || r.URL.Query().Get("k") != s.imageKey {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	c, ok := s.loadCredentials()
	if !ok {
		http.Error(w, "not paired", http.StatusUnauthorized)
		return
	}
	if r.URL.Query().Get("fresh") != "0" {
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		img, err := s.capture(ctx, c)
		s.mu.Lock()
		s.screenErr = ""
		if err != nil {
			s.screenErr = err.Error()
		}
		s.mu.Unlock()
		if err != nil {
			log.Printf("console capture: %v", err)
			w.Header().Set("X-Bmc-Error", strings.ReplaceAll(err.Error(), "\n", " "))
		} else {
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err == nil {
				_ = os.MkdirAll(s.home, 0o700)
				_ = os.WriteFile(s.screenPath(), buf.Bytes(), 0o600)
			}
		}
	}
	raw, err := os.ReadFile(s.screenPath())
	if err != nil {
		http.Error(w, "no capture yet", http.StatusNotFound)
		return
	}
	if info, err := os.Stat(s.screenPath()); err == nil {
		w.Header().Set("X-Bmc-Captured", fmt.Sprint(info.ModTime().Unix()))
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func (s *server) capture(ctx context.Context, c credentials) (image.Image, error) {
	cl := s.client(c)
	sess, err := s.webSession(ctx, cl, c, false)
	if err != nil {
		return nil, err
	}
	raw, err := snapshot(ctx, cl, c, sess)
	if errors.Is(err, errSessionGone) {
		// The BMC drops idle web sessions: sign in again once.
		if sess, err = s.webSession(ctx, cl, c, true); err != nil {
			return nil, err
		}
		raw, err = snapshot(ctx, cl, c, sess)
	}
	if err != nil {
		return nil, err
	}
	img, err := decodeAny(raw)
	if err != nil {
		return nil, err
	}
	return grayFit(img, screenWidth), nil
}

var errSessionGone = errors.New("web session expired")

func (s *server) webSession(ctx context.Context, cl *http.Client, c credentials, renew bool) (*consoleSession, error) {
	s.mu.Lock()
	cur := s.console
	s.mu.Unlock()
	if cur != nil && !renew && time.Since(cur.at) < 10*time.Minute {
		return cur, nil
	}
	form := url.Values{"name": {c.User}, "pwd": {c.Password}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.BMC+"/cgi/login.cgi", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", c.BMC+"/")
	resp, err := cl.Do(req)
	if err != nil {
		return nil, fmt.Errorf("web sign-in: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	sess := &consoleSession{at: time.Now()}
	for _, ck := range resp.Cookies() {
		if ck.Name == "SID" && ck.Value != "" {
			sess.sid = ck.Value
		}
	}
	if sess.sid == "" {
		return nil, fmt.Errorf("the web interface refused the sign-in (%s)", resp.Status)
	}
	// The CSRF token, when the firmware has one.
	if body, err := webGet(ctx, cl, c, sess, "/cgi/url_redirect.cgi?url_name=topmenu"); err == nil {
		if m := csrfPattern.FindSubmatch(body); m != nil {
			sess.csrf = string(m[1])
		}
	}
	s.mu.Lock()
	s.console = sess
	s.mu.Unlock()
	return sess, nil
}

func webGet(ctx context.Context, cl *http.Client, c credentials, sess *consoleSession, path string) ([]byte, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.BMC+path, nil)
	req.AddCookie(&http.Cookie{Name: "SID", Value: sess.sid})
	req.Header.Set("Referer", c.BMC+"/cgi/url_redirect.cgi?url_name=mainmenu")
	if sess.csrf != "" {
		req.Header.Set("CSRF_TOKEN", sess.csrf)
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		(resp.StatusCode >= 300 && resp.StatusCode < 400) {
		return nil, errSessionGone
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", path, resp.Status)
	}
	return body, nil
}

func stamp() string {
	return url.QueryEscape(time.Now().UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000"))
}

func snapshot(ctx context.Context, cl *http.Client, c credentials, sess *consoleSession) ([]byte, error) {
	if _, err := webGet(ctx, cl, c, sess, "/cgi/CapturePreview.cgi?IKVM_PREVIEW_XML=(0,0)&time_stamp="+stamp()); err != nil {
		return nil, err
	}
	// The capture is written asynchronously; the web UI waits too.
	var last error
	for attempt := 0; attempt < 4; attempt++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
		body, err := webGet(ctx, cl, c, sess, "/cgi/url_redirect.cgi?url_name=Snapshot&url_type=img&width=0&height=0&time_stamp="+stamp())
		if err != nil {
			return nil, err
		}
		if imageKind(body) != "" {
			return body, nil
		}
		last = fmt.Errorf("the BMC sent no image (%d bytes: %.60q)", len(body), body)
	}
	return nil, last
}

func imageKind(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("BM")) && len(b) > 54:
		return "bmp"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8}):
		return "jpeg"
	case bytes.HasPrefix(b, []byte("\x89PNG")):
		return "png"
	case bytes.HasPrefix(b, []byte("GIF8")):
		return "gif"
	}
	return ""
}

func decodeAny(b []byte) (image.Image, error) {
	switch imageKind(b) {
	case "bmp":
		return decodeBMP(b)
	case "jpeg":
		return jpeg.Decode(bytes.NewReader(b))
	case "png":
		return png.Decode(bytes.NewReader(b))
	case "gif":
		return gif.Decode(bytes.NewReader(b))
	}
	return nil, errors.New("unknown image format")
}

// decodeBMP reads uncompressed 8, 16 (5-6-5 or 5-5-5), 24 and 32 bit BMPs.
func decodeBMP(b []byte) (image.Image, error) {
	le := binary.LittleEndian
	off := int(le.Uint32(b[10:14]))
	hdr := int(le.Uint32(b[14:18]))
	if hdr < 40 || len(b) < 14+hdr {
		return nil, errors.New("bmp: unsupported header")
	}
	w := int(int32(le.Uint32(b[18:22])))
	h := int(int32(le.Uint32(b[22:26])))
	bpp := int(le.Uint16(b[28:30]))
	comp := le.Uint32(b[30:34])
	topDown := h < 0
	if topDown {
		h = -h
	}
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return nil, errors.New("bmp: bad size")
	}
	if comp != 0 && comp != 3 {
		return nil, fmt.Errorf("bmp: compression %d not supported", comp)
	}
	rgb565 := bpp == 16 && comp == 3 && 14+hdr+12 <= len(b) && le.Uint32(b[14+40:14+44]) == 0xf800
	var palette []color.Gray
	if bpp == 8 {
		n := int(le.Uint32(b[46:50]))
		if n == 0 {
			n = 256
		}
		p := 14 + hdr
		for i := 0; i < n && p+4 <= len(b); i, p = i+1, p+4 {
			palette = append(palette, grayOf(b[p+2], b[p+1], b[p]))
		}
	}
	stride := ((w*bpp + 31) / 32) * 4
	if off+stride*h > len(b) {
		return nil, errors.New("bmp: truncated")
	}
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := b[off+y*stride:]
		dy := h - 1 - y
		if topDown {
			dy = y
		}
		for x := 0; x < w; x++ {
			var g color.Gray
			switch bpp {
			case 32:
				g = grayOf(row[x*4+2], row[x*4+1], row[x*4])
			case 24:
				g = grayOf(row[x*3+2], row[x*3+1], row[x*3])
			case 16:
				v := le.Uint16(row[x*2:])
				if rgb565 {
					g = grayOf(byte(v>>11)<<3, byte(v>>5&0x3f)<<2, byte(v&0x1f)<<3)
				} else {
					g = grayOf(byte(v>>10&0x1f)<<3, byte(v>>5&0x1f)<<3, byte(v&0x1f)<<3)
				}
			case 8:
				if int(row[x]) < len(palette) {
					g = palette[row[x]]
				}
			default:
				return nil, fmt.Errorf("bmp: %d bits per pixel not supported", bpp)
			}
			img.SetGray(x, dy, g)
		}
	}
	return img, nil
}

func grayOf(r, g, b byte) color.Gray {
	return color.Gray{Y: uint8((299*int(r) + 587*int(g) + 114*int(b)) / 1000)}
}

// grayFit converts to gray and scales to the given width by averaging
// boxes, never enlarging by more than two.
func grayFit(src image.Image, width int) *image.Gray {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw == 0 || sh == 0 {
		return image.NewGray(image.Rect(0, 0, 1, 1))
	}
	if width > sw*2 {
		width = sw * 2
	}
	height := sh * width / sw
	out := image.NewGray(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		y0, y1 := y*sh/height, max((y+1)*sh/height, y*sh/height+1)
		for x := 0; x < width; x++ {
			x0, x1 := x*sw/width, max((x+1)*sw/width, x*sw/width+1)
			sum, n := 0, 0
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					sum += int(color.GrayModel.Convert(src.At(b.Min.X+xx, b.Min.Y+yy)).(color.Gray).Y)
					n++
				}
			}
			out.SetGray(x, y, color.Gray{Y: uint8(sum / n)})
		}
	}
	return out
}
