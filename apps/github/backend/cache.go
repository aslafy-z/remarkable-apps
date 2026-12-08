package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// viewCache keeps on disk the last good answer of each read request (home,
// lists, documents), so that the frontend still shows something without
// network. Answers can describe private repositories, so the directory is
// readable by root only. It never holds credentials.
type viewCache struct {
	dir string
	// The offline pack prunes itself at the end of a run, not on each
	// save.
	pack bool
}

// Bounds of the cache: one file per request, the most recent kept.
const (
	maxCachedViews     = 300
	maxCachedViewBytes = 30 << 20
)

// Free space kept on the filesystem of the cache: nothing large is
// written that would leave less. freeBytes is a variable so that tests
// fake it.
var (
	minFreeBytes int64 = 1536 << 20
	freeBytes          = func(dir string) (int64, error) {
		var st syscall.Statfs_t
		if err := syscall.Statfs(dir, &st); err != nil {
			return 0, err
		}
		return int64(st.Bavail) * int64(st.Bsize), nil
	}
	// The browsing cache logs a refused write once.
	lowSpaceLogged sync.Once
)

// errLowSpace refuses a write that would leave too little free space.
var errLowSpace = errors.New("low space")

// roomFor tells whether n more bytes fit in dir's filesystem above
// minFreeBytes. The nearest existing parent is measured when dir does
// not exist yet; a filesystem that cannot be measured counts as roomy.
func roomFor(dir string, n int64) bool {
	for {
		free, err := freeBytes(dir)
		if err == nil {
			return free-n >= minFreeBytes
		}
		parent := filepath.Dir(dir)
		if !errors.Is(err, os.ErrNotExist) || parent == dir {
			return true
		}
		dir = parent
	}
}

// cacheDir is $GITHUB_RM_CACHE, or ~/.cache/github-rm.
func cacheDir(home string) string {
	if dir := os.Getenv("GITHUB_RM_CACHE"); dir != "" {
		return dir
	}
	return filepath.Join(home, ".cache", "github-rm")
}

// cachedView is one cache file: the events of an answer and when GitHub
// sent them.
type cachedView struct {
	SyncedAt int64             `json:"syncedAt"`
	Events   []json.RawMessage `json:"events"`
	// The first event sent, even by an answer too incomplete to keep:
	// what the history records of it. Never written.
	First json.RawMessage `json:"-"`
}

// cacheKey names the file of a request from what selects its content.
// Req and the image box are left out: they do not change the text.
func cacheKey(r request) string {
	id, _ := json.Marshal([]any{r.Op, r.List, r.Filter, r.Page, r.Per, r.State, r.Query, r.Repo, r.Number})
	sum := sha256.Sum256(id)
	return r.Op + "-" + hex.EncodeToString(sum[:12]) + ".json"
}

func (c *viewCache) load(r request) (*cachedView, error) {
	data, err := os.ReadFile(filepath.Join(c.dir, cacheKey(r)))
	if err != nil {
		return nil, err
	}
	var v cachedView
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// save replaces the file of a request by a temporary file and a rename,
// so that a reader never sees half of it.
func (c *viewCache) save(r request, v cachedView) error {
	_, err := c.saveSized(r, v)
	return err
}

// saveSized is save, returning the size of the file written.
func (c *viewCache) saveSized(r request, v cachedView) (int64, error) {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return 0, err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return 0, err
	}
	if !roomFor(c.dir, int64(len(data))) {
		if !c.pack {
			lowSpaceLogged.Do(func() { log.Printf("cache: less than %d MB free, answers not stored", minFreeBytes>>20) })
		}
		return 0, errLowSpace
	}
	f, err := os.CreateTemp(c.dir, ".tmp-*")
	if err != nil {
		return 0, err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(c.dir, cacheKey(r)))
	}
	if err != nil {
		os.Remove(tmp)
		return 0, err
	}
	if !c.pack {
		pruneDir(c.dir, maxCachedViews, maxCachedViewBytes)
	}
	return int64(len(data)), nil
}

// has tells whether a request has a stored answer.
func (c *viewCache) has(r request) bool {
	_, err := os.Stat(filepath.Join(c.dir, cacheKey(r)))
	return err == nil
}

// clear drops every cached answer, at sign-out.
func (c *viewCache) clear() error {
	err := os.RemoveAll(c.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// recorder collects the events a read request sends, to cache them once
// the request succeeded.
type recorder struct {
	at int64
	// Quiet records without sending anything to the frontend: the
	// prefetch of the offline pack.
	quiet bool
	// The request, for the availability marks of what is sent.
	r request

	mu     sync.Mutex
	events []json.RawMessage
	first  json.RawMessage
	// The answer is incomplete (some parts failed): it is sent but not
	// cached.
	partial bool
}

type recorderKey struct{}

func recorderOf(ctx context.Context) *recorder {
	rec, _ := ctx.Value(recorderKey{}).(*recorder)
	return rec
}

// skipCache keeps the answer of the current request out of the cache.
func skipCache(ctx context.Context) {
	if rec := recorderOf(ctx); rec != nil {
		rec.mu.Lock()
		rec.partial = true
		rec.mu.Unlock()
	}
}

// withSync stamps a view event with its freshness.
func withSync(v any, offline bool, at int64) any {
	switch ev := v.(type) {
	case homeEvent:
		ev.Offline, ev.SyncedAt = offline, at
		return ev
	case listEvent:
		ev.Offline, ev.SyncedAt = offline, at
		return ev
	case docEvent:
		ev.Offline, ev.SyncedAt = offline, at
		return ev
	}
	return v
}

// emitView sends a home, list or doc event marked fresh, and records it
// when the request is cached.
func (a *app) emitView(ctx context.Context, v any) error {
	rec := recorderOf(ctx)
	if rec == nil {
		return a.emit(withSync(v, false, time.Now().Unix()))
	}
	rec.mu.Lock()
	partial, quiet, first := rec.partial, rec.quiet, rec.first == nil
	rec.mu.Unlock()
	if first {
		if data, err := json.Marshal(withoutImages(v)); err == nil {
			rec.mu.Lock()
			rec.first = data
			rec.mu.Unlock()
		}
	}
	if partial {
		if quiet {
			return nil
		}
		// Offline with no cached copy: no time to show.
		return a.emit(withSync(a.withAvail(v, rec.r), true, 0))
	}
	v = withSync(v, false, rec.at)
	if data, err := json.Marshal(withoutImages(v)); err == nil {
		rec.mu.Lock()
		rec.events = append(rec.events, data)
		rec.mu.Unlock()
	}
	if quiet {
		return nil
	}
	// Marks added after recording: they change as the pack fills.
	return a.emit(a.withAvail(v, rec.r))
}

// isQuiet tells a view that its answer goes to the offline pack only.
func isQuiet(ctx context.Context) bool {
	rec := recorderOf(ctx)
	return rec != nil && rec.quiet
}

// withoutImages drops the image boxes of a document: the rendered images
// live in a temporary directory and are not kept.
func withoutImages(v any) any {
	ev, ok := v.(docEvent)
	if !ok {
		return v
	}
	kept := make([]block, 0, len(ev.Blocks))
	for _, b := range ev.Blocks {
		if b.Kind != kindImage {
			kept = append(kept, b)
		}
	}
	ev.Blocks = kept
	return ev
}

// isCachedOp tells the read requests whose answers are cached.
func isCachedOp(op string) bool {
	switch op {
	case "home", "list", "thread", "files", "repo", "release":
		return true
	}
	return false
}

// runCached runs a read request of the frontend. A complete answer is
// cached; on a network failure the cached answer of the same request is
// sent instead, marked offline, and no error is reported. Either way what
// was shown goes to the history (see visitRow). Local lists are neither
// cached nor replayed.
func (a *app) runCached(ctx context.Context, r request, view func(context.Context, request) error) error {
	if a.cache == nil || isLocalList(r) {
		return view(ctx, r)
	}
	v, ok, err := a.record(ctx, r, view, false)
	if err == nil {
		if ok {
			if err := a.cache.save(r, v); err != nil && !errors.Is(err, errLowSpace) {
				log.Printf("cache %s: %v", r.Op, err)
			}
		}
		if ctx.Err() == nil {
			a.noteVisit(r, v.First)
		}
		return nil
	}
	if code, _ := describeError(err); code == "network" && a.replay(r) {
		if stored := a.stored(r); stored != nil && len(stored.Events) > 0 {
			a.noteVisit(r, stored.Events[0])
		}
		return nil
	}
	return err
}

// record runs a view with a recorder and returns what it sent, and
// whether that answer is complete enough to keep.
func (a *app) record(ctx context.Context, r request, view func(context.Context, request) error, quiet bool) (cachedView, bool, error) {
	rec := &recorder{at: time.Now().Unix(), quiet: quiet, r: r}
	err := view(context.WithValue(ctx, recorderKey{}, rec), r)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	keep := err == nil && !rec.partial && len(rec.events) > 0 && ctx.Err() == nil
	return cachedView{SyncedAt: rec.at, Events: rec.events, First: rec.first}, keep, err
}

// stored returns the newest saved answer of a request, from the browsing
// cache or the offline pack.
func (a *app) stored(r request) *cachedView {
	var best *cachedView
	for _, c := range []*viewCache{a.cache, a.packCache()} {
		if c == nil {
			continue
		}
		if v, err := c.load(r); err == nil && len(v.Events) > 0 && (best == nil || v.SyncedAt > best.SyncedAt) {
			best = v
		}
	}
	return best
}

// replay sends the stored answer of a request, marked offline, with the
// request's number. Rows of lists and of the home page say whether what
// they open is stored too. It reports whether there was an answer.
func (a *app) replay(r request) bool {
	if a.cache == nil {
		return false
	}
	v := a.stored(r)
	if v == nil {
		return false
	}
	events := make([]any, 0, len(v.Events))
	for _, raw := range v.Events {
		ev, err := decodeView(raw)
		if err != nil {
			log.Printf("cache %s: %v", r.Op, err)
			return false
		}
		events = append(events, a.withAvail(ev, r))
	}
	for _, ev := range events {
		if err := a.emit(withSync(withReq(ev, r.Req), true, v.SyncedAt)); err != nil {
			log.Printf("send: %v", err)
		}
	}
	return true
}

func decodeView(raw json.RawMessage) (any, error) {
	var kind struct {
		Ev string `json:"ev"`
	}
	if err := json.Unmarshal(raw, &kind); err != nil {
		return nil, err
	}
	switch kind.Ev {
	case "home":
		var ev homeEvent
		err := json.Unmarshal(raw, &ev)
		return ev, err
	case "list":
		var ev listEvent
		err := json.Unmarshal(raw, &ev)
		return ev, err
	case "doc":
		var ev docEvent
		err := json.Unmarshal(raw, &ev)
		return ev, err
	}
	return nil, fmt.Errorf("unexpected cached event %q", kind.Ev)
}

func withReq(v any, req int) any {
	switch ev := v.(type) {
	case homeEvent:
		ev.Req = req
		return ev
	case listEvent:
		ev.Req = req
		return ev
	case docEvent:
		ev.Req = req
		return ev
	}
	return v
}
