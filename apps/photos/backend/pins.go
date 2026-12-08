package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// freeSpace is the room left for files on the partition holding dir.
func freeSpace(dir string) int64 {
	for d := dir; ; d = filepath.Dir(d) {
		var fs syscall.Statfs_t
		if syscall.Statfs(d, &fs) == nil {
			return int64(fs.Bavail) * int64(fs.Bsize)
		}
		if d == filepath.Dir(d) {
			return 1 << 62
		}
	}
}

// Pinned collections (albums or people) are kept whole on the tablet for
// use without a network: their JSON answers, the grid thumbnails and the
// viewer images, rendered at the sizes the frontend draws. They live in
// their own directory, which the LRU image cache never trims, under a
// total cap. Images are stored once by render key and shared between pins;
// whatever no pin references any more is deleted.
//
//	<dir>/pins.json        the pins, in the order they were added
//	<dir>/img/xx/<sha1>.png rendered images, by render key
//	<dir>/json/<sha1>.json  stored answers, by normalised path and query

// Pin states. A pin in any state keeps what it already has.
const (
	pinQueued  = "queued"
	pinSyncing = "syncing"
	pinDone    = "done"
	pinWaiting = "waiting" // Immich unreachable, retried later
	pinFull    = "full"    // the cap or the free space limit was reached
	pinError   = "error"   // Immich refused or lost the collection; files kept
)

var (
	errPinsFull = errors.New("the offline storage limit is reached")
	errDiskLow  = errors.New("less than the required free space is left on the tablet")
	errNoPin    = errors.New("no such pin")
	errGone     = &upstreamError{status: http.StatusNotFound, code: "gone", message: "La collection est vide ou introuvable sur Immich ; la copie hors ligne est gardée."}
)

// minFree is the room always left free on /home, whatever the cap: the
// tablet's documents and about ten apps share the partition (rule set for
// every app on the tablet).
var minFree int64 = 1536 << 20

// pinSizes are the sizes, in pixels, the frontend draws a pinned
// collection's images at: grid cells, the fitted viewer, and the cover in
// the lists.
type pinSizes struct {
	Cell  int `json:"cell"`
	ViewW int `json:"view_w"`
	ViewH int `json:"view_h"`
	Cover int `json:"cover"`
}

func (z pinSizes) valid() bool {
	return z.Cell >= 16 && z.Cell <= 2000 && z.ViewW >= 16 && z.ViewW <= 2000 &&
		z.ViewH >= 16 && z.ViewH <= 2000 && z.Cover >= 16 && z.Cover <= 2000
}

type pin struct {
	Key    string   `json:"key"`
	Kind   string   `json:"kind"` // album or person
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Cover  string   `json:"cover,omitempty"` // album cover asset
	Sizes  pinSizes `json:"sizes"`
	Months []string `json:"months"`
	Assets []string `json:"assets"`
	// Assets whose details and thumbnail are stored, and assets that also
	// have their viewer image.
	Thumbs int    `json:"thumbs"`
	Done   int    `json:"done"`
	Bytes  int64  `json:"bytes"`
	State  string `json:"state"`
	Error  string `json:"error,omitempty"`
	// Last complete sync with Immich.
	Synced time.Time `json:"synced"`
	Added  time.Time `json:"added"`
	// Earliest retry of a waiting pin, failures in a row, and a change made
	// during a sync that needs another one; not saved.
	retryAt  time.Time
	failures int
	again    bool
}

func pinKey(kind, id string) string { return kind + ":" + id }

// scopeQuery is the query the frontend sends for this collection.
func (p *pin) scopeQuery() url.Values {
	if p.Kind == "album" {
		return url.Values{"album": {p.ID}}
	}
	return url.Values{"person": {p.ID}}
}

// assetPlans are the images one asset needs offline.
func (p *pin) assetPlans(id string) []imagePlan {
	thumb, _ := newImagePlan("thumb", id, p.Sizes.Cell, p.Sizes.Cell, 1, 0.5, 0.5)
	view, _ := newImagePlan("view", id, p.Sizes.ViewW, p.Sizes.ViewH, 1, 0.5, 0.5)
	return []imagePlan{thumb, view}
}

// coverPlans are the images that stand for the collection in the lists.
func (p *pin) coverPlans() []imagePlan {
	var out []imagePlan
	if p.Kind == "person" {
		face, _ := newImagePlan("person", p.ID, p.Sizes.Cell, p.Sizes.Cell, 1, 0.5, 0.5)
		cover, _ := newImagePlan("person", p.ID, p.Sizes.Cover, p.Sizes.Cover, 1, 0.5, 0.5)
		return append(out, face, cover)
	}
	if p.Cover != "" {
		cover, _ := newImagePlan("thumb", p.Cover, p.Sizes.Cover, p.Sizes.Cover, 1, 0.5, 0.5)
		out = append(out, cover)
	}
	return out
}

func infoAnswerKey(id string) string { return answerKey("/local/info", url.Values{"id": {id}}) }

// answerKeys are the stored answers of the collection itself.
func (p *pin) answerKeys() []string {
	q := p.scopeQuery()
	keys := []string{answerKey("/local/months", q)}
	for _, m := range p.Months {
		b := p.scopeQuery()
		b.Set("b", m)
		keys = append(keys, answerKey("/local/bucket", b))
	}
	return keys
}

// listAnswerKey is the list a collection of this kind is picked from.
func listAnswerKey(kind string) string {
	if kind == "person" {
		return answerKey("/local/people", nil)
	}
	return answerKey("/local/albums", nil)
}

// answerKey names a JSON answer by its path and its query in a stable
// order, so that the frontend's request and the prefetch's agree.
func answerKey(path string, q url.Values) string { return path + "?" + q.Encode() }

type pinStore struct {
	dir string
	cap int64

	mu     sync.Mutex
	pins   []*pin
	paused bool
	total  int64
	// The pin being synced, and how to stop it.
	active string
	cancel context.CancelFunc
	wake   chan struct{}
}

func newPinStore(dir string, capBytes int64) *pinStore {
	st := &pinStore{dir: dir, cap: capBytes, wake: make(chan struct{}, 1)}
	st.reload()
	return st
}

// reload reads the index and the disk usage again.
func (st *pinStore) reload() {
	st.mu.Lock()
	defer st.mu.Unlock()
	var idx pinIndex
	if raw, err := os.ReadFile(st.indexPath()); err == nil {
		if err := json.Unmarshal(raw, &idx); err != nil {
			log.Printf("pins: %v", err)
		}
	}
	st.pins, st.paused = idx.Pins, idx.Paused
	for _, p := range st.pins {
		// Interrupted by a restart: finish it.
		if p.State == pinSyncing || p.State == pinWaiting {
			p.State = pinQueued
		}
	}
	st.total = st.diskUsage()
}

func (st *pinStore) indexPath() string { return filepath.Join(st.dir, "pins.json") }

func hashName(key string) string {
	sum := sha1.Sum([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (st *pinStore) imagePath(key string) string {
	name := hashName(key)
	return filepath.Join(st.dir, "img", name[:2], name+".png")
}

func (st *pinStore) answerPath(key string) string {
	return filepath.Join(st.dir, "json", hashName(key)+".json")
}

// diskUsage is the size of the stored images and answers.
func (st *pinStore) diskUsage() int64 {
	var total int64
	for _, sub := range []string{"img", "json"} {
		_ = filepath.WalkDir(filepath.Join(st.dir, sub), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if info, err := d.Info(); err == nil {
					total += info.Size()
				}
			}
			return nil
		})
	}
	return total
}

type pinIndex struct {
	Paused bool   `json:"paused"`
	Pins   []*pin `json:"pins"`
}

// saveLocked writes the index; st.mu is held.
func (st *pinStore) saveLocked() {
	raw, err := json.MarshalIndent(pinIndex{Paused: st.paused, Pins: st.pins}, "", " ")
	if err == nil {
		err = os.MkdirAll(st.dir, 0o700)
	}
	if err == nil {
		err = writeAtomic(st.indexPath(), raw)
	}
	if err != nil {
		log.Printf("pins: save: %v", err)
	}
}

func (st *pinStore) findLocked(key string) *pin {
	for _, p := range st.pins {
		if p.Key == key {
			return p
		}
	}
	return nil
}

func (st *pinStore) image(key string) ([]byte, bool) {
	data, err := os.ReadFile(st.imagePath(key))
	return data, err == nil
}

func (st *pinStore) hasImage(key string) bool { return fileExists(st.imagePath(key)) }

func (st *pinStore) answer(key string) (storedAnswer, bool) {
	var a storedAnswer
	raw, err := os.ReadFile(st.answerPath(key))
	if err != nil || json.Unmarshal(raw, &a) != nil {
		return storedAnswer{}, false
	}
	return a, true
}

func (st *pinStore) hasAnswer(key string) bool { return fileExists(st.answerPath(key)) }

// putFile writes data at p, refusing when the total would pass the cap.
// Answers may pass it (they are small and replace older copies); images
// may not.
func (st *pinStore) putFile(p string, data []byte, capped bool) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	var old int64
	if info, err := os.Stat(p); err == nil {
		old = info.Size()
	}
	if capped && st.total-old+int64(len(data)) > st.cap {
		return errPinsFull
	}
	if capped && freeSpace(st.dir)-int64(len(data)) < minFree {
		return errDiskLow
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := writeAtomic(p, data); err != nil {
		return err
	}
	st.total += int64(len(data)) - old
	return nil
}

func (st *pinStore) putImage(key string, data []byte) error {
	return st.putFile(st.imagePath(key), data, true)
}

func (st *pinStore) putAnswer(key string, body []byte, at time.Time) error {
	raw, err := json.Marshal(storedAnswer{At: at, Body: body})
	if err != nil {
		return err
	}
	return st.putFile(st.answerPath(key), raw, false)
}

// pinStatus is what the frontend shows of a pin.
type pinStatus struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Cover  string `json:"cover"`
	Count  int    `json:"count"`
	Thumbs int    `json:"thumbs"`
	Done   int    `json:"done"`
	Bytes  int64  `json:"bytes"`
	State  string `json:"state"`
	Error  string `json:"error"`
	Synced string `json:"synced"`
}

func (st *pinStore) status() map[string]any {
	st.mu.Lock()
	defer st.mu.Unlock()
	list := make([]pinStatus, 0, len(st.pins))
	for _, p := range st.pins {
		synced := ""
		if !p.Synced.IsZero() {
			synced = syncLabel(p.Synced)
		}
		list = append(list, pinStatus{Key: p.Key, Kind: p.Kind, ID: p.ID, Title: p.Title, Cover: p.Cover,
			Count: len(p.Assets), Thumbs: p.Thumbs, Done: p.Done, Bytes: p.Bytes, State: p.State, Error: p.Error, Synced: synced})
	}
	return map[string]any{"pins": list, "total": st.total, "cap": st.cap, "active": st.active, "paused": st.paused}
}

// add pins a collection, or updates its title, cover and sizes, and queues
// a sync.
func (st *pinStore) add(kind, id, title, cover string, sizes pinSizes) {
	st.mu.Lock()
	key := pinKey(kind, id)
	p := st.findLocked(key)
	if p == nil {
		p = &pin{Key: key, Kind: kind, ID: id, Added: time.Now().UTC()}
		st.pins = append(st.pins, p)
	}
	p.Title, p.Cover, p.Sizes = title, cover, sizes
	if p.State != pinSyncing {
		p.State, p.Error, p.failures = pinQueued, "", 0
	} else {
		p.again = true
	}
	st.saveLocked()
	st.mu.Unlock()
	st.signal()
}

// minResync is how soon a pin opened again is checked with Immich again.
const minResync = 2 * time.Minute

// sync queues a check of a pin against Immich, unless one is running or
// queued, or it was checked moments ago with the same sizes. Sizes that
// changed (a new layout) make every image be rendered again; a pin waiting
// for the network is retried at once.
func (st *pinStore) sync(key string, sizes pinSizes, force bool) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	p := st.findLocked(key)
	if p == nil || p.State == pinQueued {
		return false
	}
	resized := sizes.valid() && sizes != p.Sizes
	if resized {
		p.Sizes = sizes
	}
	if p.State == pinSyncing {
		// The running sync has the old sizes: one more after it.
		p.again = p.again || resized
		return false
	}
	if !force && !resized && p.State == pinDone && time.Since(p.Synced) < minResync {
		return false
	}
	p.State, p.Error, p.failures = pinQueued, "", 0
	st.saveLocked()
	st.signal()
	return true
}

// setPaused stops or resumes all prefetching. Pausing interrupts the
// running sync, which starts again where it was on resume.
func (st *pinStore) setPaused(paused bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.paused = paused
	if paused && st.cancel != nil {
		st.cancel()
	}
	if !paused {
		for _, p := range st.pins {
			if p.State == pinWaiting || p.State == pinError || p.State == pinFull {
				p.State, p.Error, p.failures = pinQueued, "", 0
			}
		}
		st.signal()
	}
	st.saveLocked()
}

// remove unpins a collection and deletes what no other pin uses. Pins that
// had hit the cap are queued again, since room was made.
func (st *pinStore) remove(key string) error {
	st.mu.Lock()
	idx := -1
	for i, p := range st.pins {
		if p.Key == key {
			idx = i
		}
	}
	if idx < 0 {
		st.mu.Unlock()
		return errNoPin
	}
	if st.active == key && st.cancel != nil {
		st.cancel()
	}
	st.pins = append(st.pins[:idx:idx], st.pins[idx+1:]...)
	requeued := false
	for _, p := range st.pins {
		if p.State == pinFull {
			p.State, p.Error = pinQueued, ""
			requeued = true
		}
	}
	st.saveLocked()
	st.gcLocked()
	st.mu.Unlock()
	if requeued {
		st.signal()
	}
	return nil
}

// clear forgets every pin, for unpairing.
func (st *pinStore) clear() {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cancel != nil {
		st.cancel()
	}
	st.pins, st.paused = nil, false
	_ = os.RemoveAll(st.dir)
	st.total = 0
}

func (st *pinStore) signal() {
	select {
	case st.wake <- struct{}{}:
	default:
	}
}

// next blocks until a pin is due, marks it syncing and returns a snapshot
// of it with a context that a pause or a removal cancels.
func (st *pinStore) next() (pin, context.Context) {
	for {
		st.mu.Lock()
		wait := time.Hour
		for _, p := range st.pins {
			if st.paused {
				break
			}
			due := p.State == pinQueued
			if p.State == pinWaiting {
				if d := time.Until(p.retryAt); d > 0 {
					wait = min(wait, d)
				} else {
					due = true
				}
			}
			if due {
				ctx, cancel := context.WithCancel(context.Background())
				p.State, p.Error = pinSyncing, ""
				st.active, st.cancel = p.Key, cancel
				snap := *p
				snap.Assets = append([]string(nil), p.Assets...)
				snap.Months = append([]string(nil), p.Months...)
				st.mu.Unlock()
				return snap, ctx
			}
		}
		st.mu.Unlock()
		select {
		case <-st.wake:
		case <-time.After(wait):
		}
	}
}

// retryDelay is how long a pin first waits for Immich to answer again;
// it doubles with each failure in a row, up to maxRetryDelay.
var (
	retryDelay    = 30 * time.Second
	maxRetryDelay = 5 * time.Minute
)

// finish records how a sync ended. A sync interrupted by a pause or a
// removal goes back to the queue or disappears.
func (st *pinStore) finish(key string, err error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.active == key {
		st.cancel()
		st.active, st.cancel = "", nil
	}
	p := st.findLocked(key)
	if p == nil {
		// Removed while it ran: what it wrote since is not referenced.
		st.gcLocked()
		return
	}
	if p.State != pinSyncing {
		return
	}
	var ue *upstreamError
	switch {
	case p.again:
		p.State, p.again = pinQueued, false
		st.signal()
	case err == nil:
		p.State, p.Error, p.Synced, p.failures = pinDone, "", time.Now().UTC(), 0
	case errors.Is(err, context.Canceled):
		// Paused, or resumed before the sync unwound.
		p.State = pinQueued
		st.signal()
	case errors.Is(err, errPinsFull):
		p.State, p.Error = pinFull, "limite hors ligne de "+sizeLabel(st.cap)+" atteinte"
	case errors.Is(err, errDiskLow):
		p.State, p.Error = pinFull, "moins de "+sizeLabel(minFree)+" libres sur la tablette"
	case errors.As(err, &ue) && !offlineError(ue):
		p.State, p.Error = pinError, ue.message
	default:
		p.failures++
		delay := retryDelay << min(p.failures-1, 8)
		p.State, p.Error, p.retryAt = pinWaiting, shortError(err), time.Now().Add(min(delay, maxRetryDelay))
	}
	st.saveLocked()
}

// update applies a change to the pin being synced, if it is still pinned.
func (st *pinStore) update(key string, save bool, change func(p *pin)) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	p := st.findLocked(key)
	if p == nil {
		return false
	}
	change(p)
	if save {
		st.saveLocked()
	}
	return true
}

func (st *pinStore) gc() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.gcLocked()
}

// gcLocked deletes the images and answers no pin references.
func (st *pinStore) gcLocked() {
	images := map[string]bool{}
	answers := map[string]bool{}
	for _, p := range st.pins {
		for _, plan := range p.coverPlans() {
			images[filepath.Base(st.imagePath(plan.key))] = true
		}
		for _, id := range p.Assets {
			for _, plan := range p.assetPlans(id) {
				images[filepath.Base(st.imagePath(plan.key))] = true
			}
			answers[filepath.Base(st.answerPath(infoAnswerKey(id)))] = true
		}
		for _, k := range append(p.answerKeys(), listAnswerKey(p.Kind)) {
			answers[filepath.Base(st.answerPath(k))] = true
		}
	}
	sweep := func(dir string, keep map[string]bool) {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") || keep[d.Name()] {
				return nil
			}
			if info, err := d.Info(); err == nil && os.Remove(path) == nil {
				st.total -= info.Size()
			}
			return nil
		})
	}
	sweep(filepath.Join(st.dir, "img"), images)
	sweep(filepath.Join(st.dir, "json"), answers)
}

// pinnedBytes adds the size of the files a pin references and counts its
// assets with details and thumbnail, and those also with the viewer image.
func (st *pinStore) pinnedBytes(p *pin) (total int64, thumbs, done int) {
	size := func(path string) bool {
		info, err := os.Stat(path)
		if err != nil {
			return false
		}
		total += info.Size()
		return true
	}
	for _, plan := range p.coverPlans() {
		size(st.imagePath(plan.key))
	}
	for _, k := range p.answerKeys() {
		size(st.answerPath(k))
	}
	for _, id := range p.Assets {
		plans := p.assetPlans(id)
		info := size(st.answerPath(infoAnswerKey(id)))
		thumb := size(st.imagePath(plans[0].key))
		view := size(st.imagePath(plans[1].key))
		if info && thumb {
			thumbs++
			if view {
				done++
			}
		}
	}
	return total, thumbs, done
}

// union keeps the order of a and adds what only b has.
func union(a, b []string) []string {
	seen := make(map[string]bool, len(a))
	out := append([]string(nil), a...)
	for _, v := range a {
		seen[v] = true
	}
	for _, v := range b {
		if !seen[v] {
			out = append(out, v)
		}
	}
	return out
}

// sizeLabel writes a size the way the interface does: "600 Mo", "1,5 Go".
func sizeLabel(n int64) string {
	if n >= 1<<30 {
		return strings.Replace(fmt.Sprintf("%.1f Go", float64(n)/(1<<30)), ".", ",", 1)
	}
	return fmt.Sprintf("%d Mo", (n+(1<<19))>>20)
}

// roomFor tells, before a pin starts, whether anything can be written, and
// why not in words for the user.
func (st *pinStore) roomFor() string {
	st.mu.Lock()
	full := st.total >= st.cap
	st.mu.Unlock()
	if full {
		return "Limite hors ligne de " + sizeLabel(st.cap) + " atteinte : retirez d'abord un album dans Hors ligne."
	}
	if freeSpace(st.dir) < minFree {
		return "Moins de " + sizeLabel(minFree) + " libres sur la tablette : rien n'est téléchargé."
	}
	return ""
}
