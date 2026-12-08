package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Image routes, all answering a dithered grey PNG of exactly the size the
// frontend draws, so that QML never rescales (which would blur the
// dithering):
//
//	/img/thumb/<asset>?w=&h=           grid cell, cropped to fill
//	/img/person/<person>?w=&h=         face, cropped to fill
//	/img/view/<asset>?w=&h=            whole photo fitted in the view
//	/img/view/<asset>?w=&h=&z=&cx=&cy= zoomed window centred on cx, cy
//	/img/sleep/<asset>                 sleep screen preview (1404 x 1872)
func (s *server) handleImage(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/img/"), "/")
	if len(parts) != 2 || !validID(parts[1]) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	q := r.URL.Query()
	plan, ok := newImagePlan(parts[0], parts[1], atoi(q.Get("w"), 200), atoi(q.Get("h"), 200),
		atof(q.Get("z"), 1), atof(q.Get("cx"), 0.5), atof(q.Get("cy"), 0.5))
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if data, ok := s.pins.image(plan.key); ok {
		servePNG(w, data)
		return
	}
	if data, ok := s.cache.get(plan.key); ok {
		servePNG(w, data)
		return
	}
	// Right after Immich failed, an image that is not on the tablet fails
	// at once rather than after another network timeout.
	if s.recentlyOffline() {
		writeError(w, errors.New("hors ligne"))
		return
	}
	start := time.Now()
	src, err := s.source(r.Context(), plan.id, plan.size)
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("image %s: %v", plan.key, err)
			if networkFailure(err) {
				s.markOffline()
			}
		}
		writeError(w, err)
		return
	}
	data, err := s.renderPNG(r.Context(), src, plan)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.onlineAgain()
	s.cache.put(plan.key, data)
	if d := time.Since(start); d > 2*time.Second {
		log.Printf("image %s took %s", plan.key, d.Round(time.Millisecond))
	}
	servePNG(w, data)
}

// imagePlan is one rendering: which Immich image to start from, how to
// lay it out, and the cache key, shared by the viewer and the prefetch of
// pinned albums so that both find the same file.
type imagePlan struct {
	key, id, mode, size string
	w, h                int
	zoom, cx, cy        float64
}

func newImagePlan(kind, id string, width, height int, zoom, cx, cy float64) (imagePlan, bool) {
	p := imagePlan{
		id:   id,
		w:    clampInt(width, 16, 2000),
		h:    clampInt(height, 16, 2000),
		zoom: clampFloat(zoom, 1, 8),
		cx:   clampFloat(cx, 0, 1),
		cy:   clampFloat(cy, 0, 1),
	}
	switch kind {
	case "thumb":
		p.mode, p.size = "fill", "thumbnail"
		if p.w > 300 || p.h > 300 {
			p.size = "preview"
		}
	case "person":
		p.mode, p.size = "fill", "person"
	case "view":
		p.mode, p.size = "fit", "preview"
		if p.zoom > 1 {
			p.mode, p.size = "zoom", "fullsize"
		}
	case "sleep":
		p.mode, p.size, p.w, p.h = "fill", "preview", screenWidth, screenHeight
	default:
		return imagePlan{}, false
	}
	p.key = fmt.Sprintf("%s/%s/%s/%dx%d", kind, id, p.mode, p.w, p.h)
	if p.mode == "zoom" {
		p.key += fmt.Sprintf("/z%.2f/%.3f,%.3f", p.zoom, p.cx, p.cy)
	}
	return p, true
}

// imageTimeout bounds the download of one image the user is waiting for.
var imageTimeout = 30 * time.Second

func servePNG(w http.ResponseWriter, data []byte) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

func (s *server) renderPNG(ctx context.Context, src *image.Gray, p imagePlan) ([]byte, error) {
	select {
	case s.cpuSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.cpuSlots }()
	out, err := render(src, p.mode, p.w, p.h, p.zoom, p.cx, p.cy)
	if err != nil {
		return nil, err
	}
	return encodePNG(out)
}

// source returns the decoded luminance of an asset at one of Immich's
// sizes, from memory when it was used recently. Concurrent requests for
// the same source share one download.
func (s *server) source(ctx context.Context, id, size string) (*image.Gray, error) {
	// The download is shared by every request for this source, so it does
	// not end with the request that started it.
	return s.sources.get(size+"/"+id, func() (*image.Gray, error) {
		shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), imageTimeout)
		defer cancel()
		return s.loadSource(shared, id, size)
	})
}

// networkFailure tells that Immich could not be reached (no route, DNS,
// a timeout), not that a request was abandoned or a photo was unreadable.
func networkFailure(err error) bool {
	var ue *url.Error
	return errors.As(err, &ue) || errors.Is(err, context.DeadlineExceeded)
}

// loadSource downloads and decodes an image without keeping it in memory.
func (s *server) loadSource(ctx context.Context, id, size string) (*image.Gray, error) {
	data, err := s.download(ctx, id, size)
	if err != nil && size == "fullsize" {
		// Servers that do not generate full-size images.
		data, err = s.download(ctx, id, "preview")
	}
	if err != nil {
		return nil, err
	}
	select {
	case s.cpuSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.cpuSlots }()
	img, err := decodeGray(data)
	if err != nil {
		return nil, unreadable{err}
	}
	return img, nil
}

// unreadable is a photo Immich sent but that cannot be decoded.
type unreadable struct{ error }

func (s *server) download(ctx context.Context, id, size string) ([]byte, error) {
	select {
	case s.fetchSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.fetchSlots }()
	c := s.client()
	if c == nil {
		return nil, &upstreamError{status: http.StatusUnauthorized, code: "not_paired", message: "Cette tablette n'est pas appairée."}
	}
	if size == "person" {
		return c.fetch(ctx, "/people/"+id+"/thumbnail", nil)
	}
	return c.fetch(ctx, "/assets/"+id+"/thumbnail", url.Values{"size": {size}})
}

// sourceCache keeps the last few decoded sources: panning a zoomed photo
// re-renders from memory instead of downloading and decoding again.
// Thumbnails are small and only rendered once, so they skip it.
type sourceCache struct {
	mu       sync.Mutex
	capacity int
	order    []string
	items    map[string]*image.Gray
	inflight map[string]*flight
}

type flight struct {
	done chan struct{}
	img  *image.Gray
	err  error
}

func newSourceCache(capacity int) *sourceCache {
	return &sourceCache{capacity: capacity, items: map[string]*image.Gray{}, inflight: map[string]*flight{}}
}

func (c *sourceCache) get(key string, load func() (*image.Gray, error)) (*image.Gray, error) {
	keep := !strings.HasPrefix(key, "thumbnail/") && !strings.HasPrefix(key, "person/")
	c.mu.Lock()
	if img, ok := c.items[key]; ok {
		c.touch(key)
		c.mu.Unlock()
		return img, nil
	}
	if f, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-f.done
		return f.img, f.err
	}
	f := &flight{done: make(chan struct{})}
	c.inflight[key] = f
	c.mu.Unlock()

	f.img, f.err = load()
	close(f.done)

	c.mu.Lock()
	delete(c.inflight, key)
	if f.err == nil && keep {
		c.items[key] = f.img
		c.touch(key)
		for len(c.order) > c.capacity {
			delete(c.items, c.order[0])
			c.order = c.order[1:]
		}
	}
	c.mu.Unlock()
	return f.img, f.err
}

func (c *sourceCache) touch(key string) {
	for i, k := range c.order {
		if k == key {
			c.order = append(c.order[:i], c.order[i+1:]...)
			break
		}
	}
	c.order = append(c.order, key)
}

// diskCache stores rendered PNGs under /home, which has room, keyed by a
// hash of the request. trim removes the least recently used files beyond
// the size limit.
type diskCache struct {
	dir   string
	limit int64
	mu    sync.Mutex
	added int64
}

func newDiskCache(dir string, limit int64) *diskCache {
	return &diskCache{dir: dir, limit: limit}
}

func (c *diskCache) path(key string) string {
	sum := sha1.Sum([]byte(key))
	name := hex.EncodeToString(sum[:])
	return filepath.Join(c.dir, name[:2], name+".png")
}

func (c *diskCache) get(key string) ([]byte, bool) {
	p := c.path(key)
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	now := time.Now()
	_ = os.Chtimes(p, now, now)
	return data, true
}

func (c *diskCache) put(key string, data []byte) {
	// Under the free space floor the image is served but not kept.
	if freeSpace(c.dir)-int64(len(data)) < minFree {
		return
	}
	p := c.path(key)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, data, 0o600) != nil || os.Rename(tmp, p) != nil {
		os.Remove(tmp)
		return
	}
	c.mu.Lock()
	c.added += int64(len(data))
	due := c.added > c.limit/10
	if due {
		c.added = 0
	}
	c.mu.Unlock()
	if due {
		go c.trim()
	}
}

func (c *diskCache) trim() {
	type entry struct {
		path string
		size int64
		used time.Time
	}
	var entries []entry
	var total int64
	_ = filepath.WalkDir(c.dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		entries = append(entries, entry{p, info.Size(), info.ModTime()})
		total += info.Size()
		return nil
	})
	if total <= c.limit {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].used.Before(entries[j].used) })
	for _, e := range entries {
		if total <= c.limit*8/10 {
			break
		}
		if os.Remove(e.path) == nil {
			total -= e.size
		}
	}
}

func (c *diskCache) clear() error {
	return os.RemoveAll(c.dir)
}

func atoi(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

func atof(s string, def float64) float64 {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return def
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
