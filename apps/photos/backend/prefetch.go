package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"
)

// activity tells the prefetch of pinned collections when the user is
// waiting for something, so that it only uses the CPU and the network in
// between: rendering a large image costs about 0.7 s on the tablet.
type activity struct {
	mu       sync.Mutex
	inflight int
	last     time.Time
}

func (a *activity) begin() {
	a.mu.Lock()
	a.inflight++
	a.last = time.Now()
	a.mu.Unlock()
}

func (a *activity) end() {
	a.mu.Lock()
	a.inflight--
	a.last = time.Now()
	a.mu.Unlock()
}

// idleGap is how long the user must have asked nothing before the
// prefetch takes its next step.
var idleGap = time.Second

func (a *activity) idle() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.inflight == 0 && time.Since(a.last) >= idleGap
}

// waitIdle returns once the user asked nothing for idleGap, or when ctx
// ends.
func (a *activity) waitIdle(ctx context.Context) error {
	for !a.idle() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return ctx.Err()
}

// prefetchLoop syncs pinned collections one at a time, for ever.
func (s *server) prefetchLoop() {
	for {
		p, ctx := s.pins.next()
		err := s.syncPinSafely(ctx, p)
		if err != nil && ctx.Err() == nil {
			log.Printf("pin %s: %v", p.Key, err)
		}
		s.pins.finish(p.Key, err)
	}
}

func (s *server) syncPinSafely(ctx context.Context, p pin) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &upstreamError{code: "internal", message: "internal error"}
			log.Printf("pin %s: panic: %v", p.Key, r)
		}
	}()
	return s.syncPin(ctx, p)
}

// stepTimeout bounds one request of the prefetch, so that a request cut
// by the tablet's sleep fails some time after it wakes up. A 1440 px
// preview took up to 25 s on a hotel Wi-Fi.
var stepTimeout = 60 * time.Second

// maxPhotoFailures is how many syncs in a row one photo may stop before it
// is skipped: a photo Immich fails to serve must not hold the rest back.
const maxPhotoFailures = 3

// syncPin brings one pinned collection in line with Immich. Its months and
// their photos are read again first; only once all of them answered are
// the stored answers replaced and the photos gone from Immich dropped.
// Then a first pass stores every photo's details and thumbnail, so that
// an interrupted sync still leaves a complete grid, and a second pass the
// viewer images, in the order the grid shows them.
func (s *server) syncPin(ctx context.Context, p pin) error {
	if s.client() == nil {
		return &upstreamError{status: http.StatusUnauthorized, code: "not_paired", message: "Cette tablette n'est pas appairée."}
	}
	now := time.Now()
	months, err := s.answer(ctx, "/local/months", p.scopeQuery())
	if err != nil {
		return collectionError(err)
	}
	var m struct {
		Months []struct {
			Key string `json:"key"`
		} `json:"months"`
	}
	if err := json.Unmarshal(months, &m); err != nil {
		return err
	}
	type bucket struct {
		key  string
		body []byte
	}
	var buckets []bucket
	var monthKeys, assets []string
	seen := map[string]bool{}
	for _, month := range m.Months {
		q := p.scopeQuery()
		q.Set("b", month.Key)
		body, err := s.answer(ctx, "/local/bucket", q)
		if err != nil {
			return collectionError(err)
		}
		var b struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if err := json.Unmarshal(body, &b); err != nil {
			return err
		}
		buckets = append(buckets, bucket{answerKey("/local/bucket", q), body})
		monthKeys = append(monthKeys, month.Key)
		for _, it := range b.Items {
			if validID(it.ID) && !seen[it.ID] {
				seen[it.ID] = true
				assets = append(assets, it.ID)
			}
		}
	}
	// A collection that empties at once is more likely lost access or a
	// server being moved than a wish to delete the copy before a flight.
	if len(assets) == 0 && len(p.Assets) > 0 {
		return errGone
	}
	// The list the collection is picked from, so that it opens offline.
	list := "/local/albums"
	if p.Kind == "person" {
		list = "/local/people"
	}
	listBody, err := s.answer(ctx, list, nil)
	if err != nil {
		return err
	}
	cover := p.Cover
	if p.Kind == "album" {
		cover = albumCover(listBody, p.ID, cover)
	}
	// Old and new lists are both referenced while the answers are replaced,
	// so that a collection removed meanwhile cannot sweep the new ones.
	both := func(stored *pin) {
		stored.Months, stored.Assets, stored.Cover = union(stored.Months, monthKeys), union(stored.Assets, assets), cover
	}
	if !s.pins.update(p.Key, false, both) {
		return context.Canceled
	}
	if err := s.pins.putAnswer(listAnswerKey(p.Kind), listBody, now); err != nil {
		return err
	}
	if err := s.pins.putAnswer(answerKey("/local/months", p.scopeQuery()), months, now); err != nil {
		return err
	}
	for _, b := range buckets {
		if err := s.pins.putAnswer(b.key, b.body, now); err != nil {
			return err
		}
	}
	p.Months, p.Assets, p.Cover = monthKeys, assets, cover
	if !s.pins.update(p.Key, true, func(stored *pin) { stored.Months, stored.Assets = monthKeys, assets }) {
		return context.Canceled
	}
	// Photos removed from the collection, and months gone, are deleted.
	s.pins.gc()
	bytes, thumbs, done := s.pins.pinnedBytes(&p)
	s.pins.update(p.Key, false, func(stored *pin) { stored.Bytes, stored.Thumbs, stored.Done = bytes, thumbs, done })
	progress := func(i int) {
		s.pins.update(p.Key, i%20 == 19, func(stored *pin) { stored.Bytes, stored.Thumbs, stored.Done = bytes, thumbs, done })
	}

	for _, plan := range p.coverPlans() {
		n, err := s.pinImage(ctx, plan)
		if err != nil && !s.skip(err, plan.id) {
			return err
		}
		bytes += n
	}
	skipped := map[string]bool{}
	for i, id := range assets {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := s.pinInfo(ctx, id)
		bytes += n
		if err == nil {
			var m int64
			m, err = s.pinImage(ctx, p.assetPlans(id)[0])
			bytes += m
			n += m
		}
		if err != nil {
			if !s.skip(err, id) {
				return err
			}
			skipped[id] = true
			continue
		}
		if n > 0 {
			thumbs++
		}
		progress(i)
	}
	for i, id := range assets {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := s.pinImage(ctx, p.assetPlans(id)[1])
		if err != nil {
			if !s.skip(err, id) {
				return err
			}
			continue
		}
		bytes += n
		if n > 0 && !skipped[id] {
			done++
		}
		progress(i)
	}
	// Exact counts once complete: shared files and skipped photos make the
	// running ones approximate.
	s.recount(&p)
	s.photoFailures = map[string]int{}
	return nil
}

// skip tells whether a failure about one photo should let the sync go on:
// the photo is gone or unreadable, or it failed in maxPhotoFailures syncs
// in a row. Only the worker goroutine calls it.
func (s *server) skip(err error, id string) bool {
	var bad unreadable
	if skippable(err) || errors.As(err, &bad) {
		log.Printf("photo %s skipped: %v", id, err)
		return true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, errPinsFull) || errors.Is(err, errDiskLow) {
		return false
	}
	if s.photoFailures == nil {
		s.photoFailures = map[string]int{}
	}
	s.photoFailures[id]++
	if s.photoFailures[id] > maxPhotoFailures {
		log.Printf("photo %s skipped after %d failures: %v", id, maxPhotoFailures, err)
		return true
	}
	return false
}

// albumCover reads the album's current cover from the albums list.
func albumCover(list []byte, id, fallback string) string {
	var l struct {
		Albums []struct {
			ID    string `json:"id"`
			Thumb string `json:"thumb"`
		} `json:"albums"`
	}
	if json.Unmarshal(list, &l) == nil {
		for _, a := range l.Albums {
			if a.ID == id && validID(a.Thumb) {
				return a.Thumb
			}
		}
	}
	return fallback
}

// recount sets what the pin has stored, from the files.
func (s *server) recount(p *pin) {
	bytes, thumbs, done := s.pins.pinnedBytes(p)
	s.pins.update(p.Key, true, func(stored *pin) { stored.Bytes, stored.Thumbs, stored.Done = bytes, thumbs, done })
}

// collectionError turns Immich's refusal of the collection itself (an
// album deleted, or no longer shared) into a state that keeps the copy.
func collectionError(err error) error {
	var ue *upstreamError
	if errors.As(err, &ue) && ue.code == "upstream" && ue.status >= 400 && ue.status < 500 {
		return errGone
	}
	return err
}

// skippable tells an error about one photo (deleted on Immich in the
// meantime, a file Immich cannot render) from one that stops the sync.
func skippable(err error) bool {
	var ue *upstreamError
	return errors.As(err, &ue) && ue.code == "upstream" && ue.status >= 400 && ue.status < 500
}

// pinInfo stores the details of one photo and returns the bytes written.
func (s *server) pinInfo(ctx context.Context, id string) (int64, error) {
	info := infoAnswerKey(id)
	if s.pins.hasAnswer(info) {
		return 0, nil
	}
	if err := s.activity.waitIdle(ctx); err != nil {
		return 0, err
	}
	body, err := s.answer(ctx, "/local/info", url.Values{"id": {id}})
	if err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return int64(len(body)), s.pins.putAnswer(info, body, time.Now())
}

// pinImage renders one image into the pinned store, from the LRU cache
// when the user already viewed it, and lets the user go first. It returns
// the bytes written.
func (s *server) pinImage(ctx context.Context, plan imagePlan) (int64, error) {
	if s.pins.hasImage(plan.key) {
		return 0, nil
	}
	if err := s.activity.waitIdle(ctx); err != nil {
		return 0, err
	}
	data, ok := s.cache.get(plan.key)
	if !ok {
		step, cancel := context.WithTimeout(ctx, stepTimeout)
		src, err := s.loadSource(step, plan.id, plan.size)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			return 0, err
		}
		if err := s.activity.waitIdle(ctx); err != nil {
			return 0, err
		}
		if data, err = s.renderPNG(ctx, src, plan); err != nil {
			return 0, err
		}
	}
	// Removed or paused meanwhile: nothing more is written.
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return int64(len(data)), s.pins.putImage(plan.key, data)
}

// answer runs a JSON route of the companion for the prefetch and returns
// the body it would send, without the sync stamp.
func (s *server) answer(ctx context.Context, path string, q url.Values) ([]byte, error) {
	handlers := map[string]http.HandlerFunc{
		"/local/months": s.handleMonths,
		"/local/bucket": s.handleBucket,
		"/local/albums": s.handleAlbums,
		"/local/people": s.handlePeople,
		"/local/info":   s.handleInfo,
	}
	target := path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	step, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(step, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	rec := httptest.NewRecorder()
	handlers[path](rec, req)
	if rec.Code == http.StatusOK {
		return rec.Body.Bytes(), nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var e struct {
		Code    string `json:"code"`
		Status  int    `json:"status"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if e.Code == "" {
		e.Code = "upstream"
	}
	if e.Status == 0 {
		e.Status = rec.Code
	}
	return nil, &upstreamError{status: e.Status, code: e.Code, message: e.Message}
}

// handlePins lists the pinned collections (GET) or changes them (POST with
// an action: pin, sync, remove, pause, resume).
func (s *server) handlePins(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		out := s.pins.status()
		out["simulated"] = s.simulatingOffline()
		writeJSON(w, http.StatusOK, out)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Action string   `json:"action"`
		Kind   string   `json:"kind"`
		ID     string   `json:"id"`
		Title  string   `json:"title"`
		Cover  string   `json:"cover"`
		Sizes  pinSizes `json:"sizes"`
		Force  bool     `json:"force"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "requête illisible"})
		return
	}
	bad := func(msg string) { writeJSON(w, http.StatusBadRequest, map[string]string{"message": msg}) }
	switch req.Action {
	case "pause", "resume":
		s.pins.setPaused(req.Action == "pause")
	case "sync_all":
		for _, p := range s.pins.status()["pins"].([]pinStatus) {
			s.pins.sync(p.Key, pinSizes{}, true)
		}
	case "pin", "sync", "remove":
		if (req.Kind != "album" && req.Kind != "person") || !validID(req.ID) {
			bad("collection inconnue")
			return
		}
		key := pinKey(req.Kind, req.ID)
		switch req.Action {
		case "pin":
			if !req.Sizes.valid() || (req.Cover != "" && !validID(req.Cover)) {
				bad("tailles ou couverture invalides")
				return
			}
			// A pin that cannot store anything is refused with the reason.
			if msg := s.pins.roomFor(); msg != "" {
				writeJSON(w, http.StatusInsufficientStorage, map[string]string{"code": "no_room", "message": msg})
				return
			}
			title := []rune(strings.TrimSpace(req.Title))
			s.pins.add(req.Kind, req.ID, string(title[:min(len(title), 200)]), req.Cover, req.Sizes)
		case "sync":
			s.pins.sync(key, req.Sizes, req.Force)
		case "remove":
			if err := s.pins.remove(key); err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"message": "pas gardé hors ligne"})
				return
			}
		}
	default:
		bad("action inconnue")
		return
	}
	out := s.pins.status()
	out["simulated"] = s.simulatingOffline()
	writeJSON(w, http.StatusOK, out)
}
