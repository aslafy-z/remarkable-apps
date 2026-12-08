package main

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// The offline pack: the first stories of some feeds, each with its story
// item, article (text and images) and comments, stored so that they can be
// read without network.

const (
	// Stories packed per feed, in this order.
	packTop  = 60
	packBest = 30
	// Stories fetched at the same time. Their images are decoded and
	// rendered one at a time whatever this is (packRender).
	packWorkers = 2
	// Time limit of one story: a server that trickles its answer must not
	// hold a worker for ever.
	packStoryTimeout = 4 * time.Minute
	// Consecutive Hacker News API failures that pause the pack: the
	// network is gone.
	packMaxNetFailures = 3
	// A paused pack is not resumed on its own sooner than this.
	packResumeDelay = 2 * time.Minute
	packStateKey    = "pack"
)

var packFeeds = []struct {
	name  string
	count int
}{{"top", packTop}, {"best", packBest}}

var errLowSpace = errors.New("low disk space")

// packRender lets one pack image be decoded and rendered at a time: a
// decoded image can take tens of megabytes, and the tablet has two cores.
var packRender sync.Mutex

// packState is saved after every change, so that a pack interrupted by a
// UI restart resumes with the same stories.
type packState struct {
	// Story ids per feed, in ranking order, as fetched when the pack
	// started.
	Feeds     map[string][]int `json:"feeds,omitempty"`
	ImgW      int              `json:"imgw,omitempty"`
	ImgH      int              `json:"imgh,omitempty"`
	StartedAt int64            `json:"startedAt,omitempty"`
	// The stories in Feeds are all stored.
	Finished bool `json:"finished,omitempty"`
	// When the last pack finished, and its summary: stories whose page
	// could not be read, and the size of the whole store.
	FinishedAt int64 `json:"finishedAt,omitempty"`
	NoArticle  int   `json:"noArticle,omitempty"`
	Bytes      int64 `json:"bytes,omitempty"`
	// Stopped by the user: no automatic start until a manual one.
	Cancelled bool `json:"cancelled,omitempty"`
	// Why the last run stopped early, and when.
	Error    string `json:"error,omitempty"`
	PausedAt int64  `json:"pausedAt,omitempty"`
}

// packEvent reports the pack's progress. It is not tied to a request.
// State is "idle" (never run), "running", "paused" (stopped by an error,
// resumable), "cancelled" (stopped by the user) or "done".
type packEvent struct {
	Ev         string `json:"ev"`
	State      string `json:"state"`
	Done       int    `json:"done"`
	Total      int    `json:"total"`
	FinishedAt int64  `json:"finishedAt,omitempty"`
	NoArticle  int    `json:"noArticle"`
	Bytes      int64  `json:"bytes"`
	Error      string `json:"error,omitempty"`
}

type packer struct {
	cache *diskCache

	mu         sync.Mutex
	loaded     bool
	state      packState
	running    bool
	cancel     context.CancelFunc
	userCancel bool
	queue      []int
	done       int
}

func newPacker(cache *diskCache) *packer {
	return &packer{cache: cache}
}

func (p *packer) loadLocked() {
	if !p.loaded {
		p.cache.load(packStateKey, &p.state)
		p.loaded = true
	}
}

func (p *packer) saveLocked() {
	if err := p.cache.save(packStateKey, p.state); err != nil {
		log.Printf("pack: %v", err)
	}
}

// feedIDs returns the stories of a packed feed and when they were
// listed.
func (p *packer) feedIDs(feed string) ([]int, int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked()
	return p.state.Feeds[feed], p.state.StartedAt
}

// runningIDs returns the stories of the running pack, none when idle.
func (p *packer) runningIDs() []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.running {
		return nil
	}
	return p.queue
}

func (p *packer) eventLocked() packEvent {
	p.loadLocked()
	s := p.state
	ev := packEvent{Ev: "pack", FinishedAt: s.FinishedAt, NoArticle: s.NoArticle, Bytes: s.Bytes,
		Done: p.done, Total: len(p.queue), Error: s.Error}
	switch {
	case p.running:
		ev.State = "running"
		ev.Error = ""
	case s.Cancelled:
		ev.State = "cancelled"
	case len(s.Feeds) > 0 && !s.Finished, s.Error != "":
		ev.State = "paused"
	case s.FinishedAt > 0:
		ev.State = "done"
	default:
		ev.State = "idle"
	}
	return ev
}

func (a *app) emitPackStatus() {
	if a.pack == nil {
		return
	}
	a.pack.mu.Lock()
	ev := a.pack.eventLocked()
	a.pack.mu.Unlock()
	a.emitSide(ev)
}

// startPack starts a pack unless one runs. A pack left unfinished less
// than freshFor ago resumes with the same stories; otherwise the feeds are
// listed again. manual clears a cancellation by the user.
func (a *app) startPack(manual bool) {
	p := a.pack
	if p == nil || a.store == nil {
		return
	}
	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		a.emitPackStatus()
		return
	}
	p.loadLocked()
	if manual {
		p.state.Cancelled = false
	}
	resume := len(p.state.Feeds) > 0 && !p.state.Finished &&
		time.Since(time.Unix(p.state.StartedAt, 0)) < freshFor
	w, h := a.imageBox()
	if w <= 0 || h <= 0 {
		w, h = p.state.ImgW, p.state.ImgH
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.running, p.cancel, p.userCancel = true, cancel, false
	p.queue, p.done = nil, 0
	p.state.Error = ""
	if resume {
		p.queue = packQueue(p.state.Feeds)
	}
	ev := p.eventLocked()
	p.mu.Unlock()
	a.emitSide(ev)
	go a.runPack(ctx, resume, w, h)
}

// cancelPack stops a running pack at the user's request.
func (a *app) cancelPack() {
	p := a.pack
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.running {
		p.userCancel = true
		p.cancel()
	}
	p.mu.Unlock()
}

// networkUp is called after a list was fetched online. It resumes a pack
// that stopped on an error, and starts one when the app was just opened
// and the last pack is older than freshFor. A pack is only ever started on
// its own once the user has run one.
func (a *app) networkUp() {
	p := a.pack
	if p == nil {
		return
	}
	a.mu.Lock()
	armed := a.autoArmed
	a.autoArmed = false
	a.mu.Unlock()

	p.mu.Lock()
	p.loadLocked()
	s := p.state
	running := p.running
	p.mu.Unlock()
	if running || s.Cancelled {
		return
	}
	unfinished := len(s.Feeds) > 0 && !s.Finished || s.Error != ""
	switch {
	case unfinished && time.Since(time.Unix(s.PausedAt, 0)) >= packResumeDelay:
		a.startPack(false)
	case armed && s.FinishedAt > 0 && time.Since(time.Unix(s.FinishedAt, 0)) >= freshFor:
		a.startPack(false)
	}
}

// packQueue lists the stories of the packed feeds once each, in feed
// order.
func packQueue(feeds map[string][]int) []int {
	seen := map[int]bool{}
	var queue []int
	for _, f := range packFeeds {
		for _, id := range feeds[f.name] {
			if !seen[id] {
				seen[id] = true
				queue = append(queue, id)
			}
		}
	}
	return queue
}

func (a *app) runPack(ctx context.Context, resume bool, w, h int) {
	p := a.pack
	start := time.Now()
	err := a.packStories(ctx, resume, w, h)

	p.mu.Lock()
	p.running = false
	p.cancel()
	switch {
	case err == nil:
		p.state.Finished = true
		p.state.FinishedAt = time.Now().Unix()
		p.state.Error = ""
		p.state.NoArticle = 0
		for _, id := range p.queue {
			if a.store.has(id, failedFile) && !a.store.has(id, articleFile) {
				p.state.NoArticle++
			}
		}
		_, p.state.Bytes = a.store.usage()
		log.Printf("pack: %d stories in %v, store %d bytes", len(p.queue), time.Since(start).Round(time.Second), p.state.Bytes)
	case p.userCancel:
		p.state.Cancelled = true
		p.state.Error = ""
	default:
		p.state.Error = packErrorText(err)
		p.state.PausedAt = time.Now().Unix()
		log.Printf("pack paused: %v", err)
	}
	p.saveLocked()
	ev := p.eventLocked()
	p.mu.Unlock()
	a.emitSide(ev)
}

func packErrorText(err error) string {
	if errors.Is(err, errLowSpace) {
		return "Espace disque insuffisant : moins de 1,5 Go libre sur la tablette."
	}
	return friendlyError(err)
}

// packStories lists the packed feeds unless resuming, then stores every
// story of the queue that is not fresh.
func (a *app) packStories(ctx context.Context, resume bool, w, h int) error {
	p := a.pack
	if !a.store.roomFor(storyWriteBytes) {
		return errLowSpace
	}
	if !resume {
		feeds := map[string][]int{}
		for _, f := range packFeeds {
			ids, err := a.hn.feedIDs(ctx, f.name, true)
			if err != nil {
				return err
			}
			// A copy: ids is the client's cached feed, shared with lists.
			feeds[f.name] = slices.Clone(ids[:min(f.count, len(ids))])
		}
		queue := packQueue(feeds)
		items, err := a.hn.itemsByID(ctx, queue)
		if err != nil {
			return err
		}
		live := map[int]bool{}
		for _, it := range items {
			if !it.Deleted && !it.Dead {
				a.saveStory(it)
				live[it.ID] = true
			}
		}
		for name, ids := range feeds {
			kept := ids[:0]
			for _, id := range ids {
				if live[id] {
					kept = append(kept, id)
				}
			}
			feeds[name] = kept
		}
		p.mu.Lock()
		p.state.Feeds = feeds
		p.state.StartedAt = time.Now().Unix()
		p.state.Finished = false
		p.state.ImgW, p.state.ImgH = w, h
		p.queue = packQueue(feeds)
		p.saveLocked()
		ev := p.eventLocked()
		p.mu.Unlock()
		a.emitSide(ev)
	}

	p.mu.Lock()
	queue := p.queue
	p.mu.Unlock()

	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	next := make(chan int)
	var netFailures atomic.Int32
	var wg sync.WaitGroup
	for range packWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range next {
				if !a.store.roomFor(storyWriteBytes) {
					stop(errLowSpace)
					continue
				}
				storyCtx, cancel := context.WithTimeout(ctx, packStoryTimeout)
				err := a.storeStory(storyCtx, id, w, h)
				cancel()
				switch {
				case err == nil:
					netFailures.Store(0)
				case ctx.Err() != nil:
					continue
				default:
					log.Printf("pack %d: %v", id, err)
					if netFailures.Add(1) >= packMaxNetFailures {
						stop(err)
					}
				}
				p.mu.Lock()
				p.done++
				ev := p.eventLocked()
				p.mu.Unlock()
				a.emitSide(ev)
			}
		}()
	}
	for _, id := range queue {
		if ctx.Err() != nil {
			break
		}
		next <- id
	}
	close(next)
	wg.Wait()
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return nil
}

// storeStory stores the item, comments and article of a story, skipping
// documents stored less than freshFor ago. An error means the Hacker News
// API could not be reached. A page that cannot be read is stored as such;
// one that fails for a passing reason (timeout) is left for the next run.
func (a *app) storeStory(ctx context.Context, id, w, h int) error {
	if a.store.fresh(id, commentsFile, 0, 0) && a.store.fresh(id, articleFile, w, h) {
		a.store.touch(id)
		if sc, ok := a.cards.load(id); a.meta != nil && (!ok || !sc.fresh()) {
			if story, err := a.hn.item(ctx, id); err == nil {
				a.cardFor(ctx, story, nil, nil)
			}
		}
		return nil
	}
	story, err := a.hn.item(ctx, id)
	if err != nil {
		return err
	}
	a.saveStory(story)
	if !a.store.fresh(id, commentsFile, 0, 0) {
		d, err := a.commentsDoc(ctx, story)
		if err != nil {
			return err
		}
		a.storeDoc(id, commentsFile, d)
	}
	if a.store.fresh(id, articleFile, w, h) {
		return nil
	}
	if story.URL == "" {
		a.storeDoc(id, articleFile, storedDoc{Title: story.Title, Source: "news.ycombinator.com",
			Blocks: textPostBlocks(story), SyncedAt: time.Now().Unix(), Complete: true, ImgW: w, ImgH: h})
		return nil
	}
	fetched, err := a.fetcher.fetch(ctx, story.URL)
	if err != nil {
		if isPageError(err) {
			a.storeFailedArticle(story, friendlyError(err))
			a.cardFor(ctx, story, nil, err)
		} else if ctx.Err() == nil {
			log.Printf("pack %d: page: %v", id, err)
		}
		return nil
	}
	a.cardFor(ctx, story, fetched, nil)
	title := fetched.Title
	if title == "" {
		title = story.Title
	}
	d := storedDoc{Title: title, Source: hostOf(story.URL), ImgW: w, ImgH: h, Images: map[int]string{}}
	content := withoutImages(fetched.Blocks)
	if w > 0 && h > 0 {
		token := newImageToken()
		pathOf := func(n int) string { return a.store.imagePath(id, token, n) }
		jobs := fetchImagesInTurn(ctx, a.fetcher.http, fetched.URL, fetched.Images, w, h, pathOf, func() func() {
			a.waitForReader(ctx)
			packRender.Lock()
			return packRender.Unlock
		})
		if ctx.Err() != nil {
			return nil
		}
		content = placeImages(fetched.Blocks, jobs, w, h)
		d.Complete = true
		for i, job := range jobs {
			if job.err == nil && job.boxW > 0 {
				d.Images[i+1] = baseName(pathOf(i + 1))
			} else if isTransient(job.err) {
				// Stored, but fetched again by the next pack.
				d.Complete = false
			}
		}
	} else {
		d.Complete = true
	}
	d.Blocks = articleBlocks(fetched, content)
	d.SyncedAt = time.Now().Unix()
	a.storeDoc(id, articleFile, d)
	return nil
}

// waitForReader blocks while the reader has a request in flight, so that
// a pack's image render does not slow down what the user is waiting for.
func (a *app) waitForReader(ctx context.Context) {
	for a.live.Load() > 0 && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-time.After(300 * time.Millisecond):
		}
	}
}
