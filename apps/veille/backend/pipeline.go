package main

import (
	"context"
	"errors"
	"log"
	"net"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// startRefresh runs a refresh in the background unless one is running.
func (a *app) startRefresh() {
	a.mu.Lock()
	if a.syncing {
		a.mu.Unlock()
		return
	}
	a.syncing = true
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		err := a.refresh(ctx)
		a.mu.Lock()
		a.syncing = false
		if err != nil {
			a.lastError = friendlyError(err)
		} else {
			a.lastError = ""
		}
		a.mu.Unlock()
		a.side(a.statusEvent())
		if err == nil {
			a.side(map[string]any{"ev": "editionReady"})
			a.prefetch(ctx)
		}
	}()
}

// isNetworkDown tells a missing network from a failing site.
func isNetworkDown(err error) bool {
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr) || errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETDOWN)
}

// refresh fetches every source, rebuilds the pool of stories, the edition
// of the day and the LLM notes of the edition.
func (a *app) refresh(ctx context.Context) error {
	now := a.now()
	a.mu.Lock()
	sources := a.cfg.active(a.base)
	a.syncDone, a.syncTotal = 0, len(sources)+4
	// Feed errors before this run: restored if the network turns out to be
	// down, which is not the feeds' fault.
	type errState struct {
		msg   string
		since time.Time
	}
	before := map[string]errState{}
	for feed, fs := range a.feeds {
		before[feed] = errState{fs.Error, fs.ErrorSince}
	}
	a.mu.Unlock()

	var wg sync.WaitGroup
	var netDown, feedOK int
	var countMu sync.Mutex
	sem := make(chan struct{}, feedWorkers)
	lastStatus := time.Now()
	tick := func() {
		a.mu.Lock()
		a.syncDone++
		a.mu.Unlock()
		countMu.Lock()
		due := time.Since(lastStatus) > 5*time.Second
		if due {
			lastStatus = time.Now()
		}
		countMu.Unlock()
		if due {
			a.side(a.statusEvent())
		}
	}
	for _, src := range sources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			defer tick()
			a.mu.Lock()
			fs := a.feeds[src.Feed]
			if fs == nil {
				fs = &feedState{}
				a.feeds[src.Feed] = fs
			}
			validators := fs.Validators
			// A feed without items kept must be fetched in full.
			if len(fs.Items) == 0 {
				validators = feedValidators{}
			}
			a.mu.Unlock()
			fctx, cancel := context.WithTimeout(ctx, 40*time.Second)
			f, next, notModified, err := fetchFeed(fctx, a.http, src.Feed, validators)
			cancel()
			a.mu.Lock()
			defer a.mu.Unlock()
			fs.FetchedAt = now
			if err != nil {
				if isNetworkDown(err) {
					countMu.Lock()
					netDown++
					countMu.Unlock()
				}
				if fs.Error == "" {
					fs.ErrorSince = now
				}
				fs.Error = friendlyError(err)
				return
			}
			countMu.Lock()
			feedOK++
			countMu.Unlock()
			fs.Error, fs.OKAt = "", now
			if notModified {
				return
			}
			fs.Validators = next
			fs.Items = mergeFeedItems(fs.Items, f.Items, src, now, !fs.SeenBefore)
			fs.SeenBefore = true
		}()
	}
	// Vote sources, in parallel with the feeds.
	type voteJob struct {
		kind string
		run  func(context.Context) ([]rawItem, error)
	}
	jobs := []voteJob{
		{kindHN, func(c context.Context) ([]rawItem, error) { return fetchHN(c, a.http, a.ep, now) }},
		{kindLobsters, func(c context.Context) ([]rawItem, error) { return fetchLobsters(c, a.http, a.ep) }},
		{kindGitHub, func(c context.Context) ([]rawItem, error) { return fetchGitHub(c, a.http, a.ep, now) }},
		{kindPapers, func(c context.Context) ([]rawItem, error) { return fetchPapers(c, a.http, a.ep) }},
	}
	for _, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer tick()
			vctx, cancel := context.WithTimeout(ctx, 60*time.Second)
			items, err := j.run(vctx)
			cancel()
			a.mu.Lock()
			defer a.mu.Unlock()
			if err != nil {
				a.voteErr[j.kind] = friendlyError(err)
				if isNetworkDown(err) {
					countMu.Lock()
					netDown++
					countMu.Unlock()
				}
				return
			}
			a.voteErr[j.kind] = ""
			a.votes[j.kind] = items
		}()
	}
	wg.Wait()

	a.mu.Lock()
	// No feed answered: the network is down (or every site is, which
	// reads the same from here).
	if feedOK == 0 && (netDown > 0 || len(sources) > 0) {
		for feed, fs := range a.feeds {
			b := before[feed]
			fs.Error, fs.ErrorSince = b.msg, b.since
		}
		a.offline = true
		a.saveMetaLocked()
		a.mu.Unlock()
		return errors.New("Pas de réseau. Vérifiez le Wi-Fi.")
	}
	a.offline = false
	a.lastSync = now
	a.rebuildLocked(now)
	a.saveCacheLocked()
	a.saveMetaLocked()
	var une []*story
	for _, id := range a.ed.IDs {
		if s := a.pool[id]; s != nil {
			une = append(une, s)
		}
	}
	a.mu.Unlock()

	if n, err := a.llm.summarize(ctx, une, now, nil); err != nil {
		log.Printf("llm: %d notes, %v", n, err)
	}
	return nil
}

// rebuildLocked clusters every kept item into stories, scores them and
// picks the edition of the day.
func (a *app) rebuildLocked(now time.Time) {
	var items []rawItem
	active := map[string]source{}
	for _, s := range a.cfg.active(a.base) {
		active[s.Feed] = s
	}
	for feed, fs := range a.feeds {
		src, ok := active[feed]
		if !ok {
			continue
		}
		for _, it := range fs.Items {
			if now.Sub(it.Published) > poolMaxAge {
				continue
			}
			// Tier and section follow the user's changes.
			it.Tier, it.Section, it.SourceName, it.Lang = src.Tier, src.Section, src.Name, src.Lang
			items = append(items, it)
		}
	}
	for _, list := range a.votes {
		for _, it := range list {
			if now.Sub(it.Published) <= poolMaxAge {
				items = append(items, it)
			}
		}
	}
	stories := clusterItems(items)
	pool := map[string]*story{}
	var list []*story
	for _, s := range stories {
		if a.mutedOnly(s) {
			continue
		}
		scoreStory(s, a.fb, now)
		pool[s.ID] = s
		list = append(list, s)
	}
	a.pool = pool
	keep := map[string]bool{}
	today := now.Format("2006-01-02")
	if a.ed.Date == today {
		for _, id := range a.ed.IDs {
			keep[id] = true
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Score > list[j].Score })
	chosen := selectEdition(list, a.fb, now, keep)
	a.ed = edition{Date: today, BuiltAt: now}
	for _, s := range chosen {
		a.ed.IDs = append(a.ed.IDs, s.ID)
	}
}

// mutedOnly reports whether every feed of a story is muted: muted sources
// are fetched but never ranked.
func (a *app) mutedOnly(s *story) bool {
	feeds := 0
	for _, sig := range s.Signals {
		if sig.Kind != kindFeed {
			return false
		}
		feeds++
		if !a.cfg.Muted[sig.SourceID] {
			return false
		}
	}
	return feeds > 0
}

func (a *app) saveCacheLocked() {
	_ = writeJSONFile(a.paths.cache("feeds.json"), a.feeds)
	_ = writeJSONFile(a.paths.cache("votes.json"), a.votes)
	var pool []*story
	for _, s := range a.pool {
		pool = append(pool, s)
	}
	_ = writeJSONFile(a.paths.cache("pool.json"), pool)
	_ = writeJSONFile(a.paths.cache("edition.json"), a.ed)
}

// prefetch stores the article, images and discussions of every story of La
// Une and of "À lire", two at a time, then prunes the store.
func (a *app) prefetch(ctx context.Context) {
	if !a.roomToWrite() {
		a.side(a.statusEvent())
		return
	}
	a.mu.Lock()
	if a.prefetching || a.offline {
		a.mu.Unlock()
		return
	}
	a.prefetching = true
	var todo []*story
	seen := map[string]bool{}
	for _, id := range a.ed.IDs {
		if s := a.pool[id]; s != nil && !seen[id] {
			seen[id] = true
			todo = append(todo, s)
		}
	}
	for _, sv := range a.saved {
		if !seen[sv.Story.ID] {
			seen[sv.Story.ID] = true
			todo = append(todo, sv.Story)
		}
	}
	a.preDone, a.preTotal = 0, len(todo)
	w, h := a.imgW, a.imgH
	a.mu.Unlock()

	var wg sync.WaitGroup
	sem := make(chan struct{}, 2)
	for _, s := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			sctx, cancel := context.WithTimeout(ctx, imagesTimeout)
			a.storeStory(sctx, s, w, h)
			cancel()
			a.mu.Lock()
			a.preDone++
			done := a.preDone
			a.mu.Unlock()
			a.side(a.storyEvent(s.ID))
			if done%5 == 0 {
				a.side(a.statusEvent())
			}
		}()
	}
	wg.Wait()
	a.mu.Lock()
	a.prefetching = false
	a.pruneDocsLocked()
	var une []*story
	for _, id := range a.ed.IDs {
		if s := a.pool[id]; s != nil {
			une = append(une, s)
		}
	}
	a.mu.Unlock()
	// Stories whose feed gave no usable excerpt (HN and Lobsters links)
	// get their note from the stored article.
	if n, err := a.llm.summarize(ctx, une, a.now(), a.noteText); err != nil {
		log.Printf("llm after prefetch: %d notes, %v", n, err)
	} else if n > 0 {
		for _, s := range une {
			a.side(a.storyEvent(s.ID))
		}
	}
	a.side(a.statusEvent())
}

// noteText is the text a note is written from: the feed summary when it
// says something, else the start of the stored article.
func (a *app) noteText(s *story) string {
	if len(s.Summary) >= 200 {
		return s.Summary
	}
	d, ok := a.loadDoc(s.ID, articleFile)
	if !ok || d.Failed != "" {
		return s.Summary
	}
	var b strings.Builder
	b.WriteString(s.Summary)
	for _, blk := range d.Blocks {
		if blk.Kind != kindParagraph && blk.Kind != kindListItem {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		b.WriteString(blk.Text)
		if b.Len() > 900 {
			break
		}
	}
	return truncateRunes(b.String(), 800)
}
