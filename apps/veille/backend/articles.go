package main

import (
	"context"
	"syscall"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	articleFile = "article.json"
	// Bounds of the article store: stories outside the pool, the edition
	// and "À lire" are removed beyond them, oldest first.
	maxStoredDocs = 300
	// Budget of the whole app on the tablet (cache and user state), set by
	// the user for the shared /home partition; stored documents get what
	// the other files leave.
	appBudgetBytes = 200 << 20
	// No large write when /home would drop below this much free space.
	minFreeBytes = 1536 << 20
)

// storedDoc is a document kept on the tablet: an article or a discussion.
type storedDoc struct {
	Title    string         `json:"title"`
	Source   string         `json:"source"`
	Blocks   []block        `json:"blocks"`
	Images   map[int]string `json:"images,omitempty"`
	SyncedAt int64          `json:"syncedAt"`
	// Complete is false while images are missing for a passing reason.
	Complete bool `json:"complete"`
	// Failed says why the page could not be read.
	Failed string `json:"failed,omitempty"`
	ImgW   int    `json:"imgW,omitempty"`
	ImgH   int    `json:"imgH,omitempty"`
}

// docEvent carries one slice of a document. Title, Source, Offline and
// SyncedAt come with the first slice only.
type docEvent struct {
	Ev       string  `json:"ev"`
	Req      int     `json:"req"`
	Seq      int     `json:"seq"`
	Last     bool    `json:"last"`
	Mode     string  `json:"mode"`
	Title    string  `json:"title,omitempty"`
	Source   string  `json:"source,omitempty"`
	Blocks   []block `json:"blocks"`
	Offline  bool    `json:"offline,omitempty"`
	SyncedAt int64   `json:"syncedAt,omitempty"`
	Failed   string  `json:"failed,omitempty"`
}

func (a *app) loadDoc(id, name string) (storedDoc, bool) {
	var d storedDoc
	ok := readJSONFile(filepath.Join(a.paths.docDir(id), name), &d)
	return d, ok
}

func (a *app) saveDoc(id, name string, d storedDoc) {
	dir := a.paths.docDir(id)
	if old, ok := a.loadDoc(id, name); ok && old.Complete && !d.Complete && old.Failed == "" {
		return
	}
	if err := writeJSONFile(filepath.Join(dir, name), d); err != nil {
		return
	}
	now := time.Now()
	_ = os.Chtimes(dir, now, now)
}

// storedState is "ok" when the article is stored complete, "fail" when it
// could not be read, "" otherwise. It only reads files.
func (a *app) storedState(id string) string {
	d, ok := a.loadDoc(id, articleFile)
	switch {
	case !ok:
		return ""
	case d.Failed != "":
		return "fail"
	case d.Complete:
		return "ok"
	}
	return ""
}

func newImageToken() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *app) imagePath(id, token string, n int) string {
	return filepath.Join(a.paths.docDir(id), fmt.Sprintf("img-%s-%d.jpg", token, n))
}

// article sends the readable text of a story's link: the stored copy when
// there is a complete one, else a fresh fetch whose images are rendered
// after the text is shown. Opening an article marks it read.
func (a *app) article(ctx context.Context, r request) error {
	a.mu.Lock()
	s := a.storyByIDLocked(r.ID)
	a.reads[r.ID] = a.now()
	a.saveUserLocked()
	offline := a.offline
	a.mu.Unlock()
	if s == nil {
		return fmt.Errorf("article inconnu")
	}
	a.side(a.storyEvent(r.ID))
	if d, ok := a.loadDoc(r.ID, articleFile); ok && (d.Complete || d.Failed != "" || offline) {
		return a.sendStored(ctx, r, s.ID, "article", d, offline)
	}
	err := a.fetchArticle(ctx, r, s)
	if err != nil && !isPageError(err) {
		if d, ok := a.loadDoc(r.ID, articleFile); ok {
			return a.sendStored(ctx, r, s.ID, "article", d, true)
		}
	}
	return err
}

// sendStored streams a stored document, then the paths of its images.
func (a *app) sendStored(ctx context.Context, r request, id, mode string, d storedDoc, offline bool) error {
	blocks := fitStoredImages(d.Blocks, r.ImgW, r.ImgH)
	if err := a.sendDoc(ctx, r.Req, mode, storedDoc{Title: d.Title, Source: d.Source, Blocks: blocks,
		SyncedAt: d.SyncedAt, Failed: d.Failed}, offline); err != nil {
		return err
	}
	for _, b := range blocks {
		if b.Kind != kindImage || ctx.Err() != nil {
			continue
		}
		ev := imageEvent{Ev: "image", Req: r.Req, ID: b.ID, Failed: true}
		if name, ok := d.Images[b.ID]; ok {
			path := filepath.Join(a.paths.docDir(id), name)
			if fileExists(path) {
				ev.Path, ev.Failed = path, false
			}
		}
		a.send(ev)
	}
	return nil
}

// fitStoredImages shrinks image boxes larger than the reader's box.
func fitStoredImages(blocks []block, maxW, maxH int) []block {
	if maxW <= 0 || maxH <= 0 {
		return blocks
	}
	out := make([]block, len(blocks))
	for i, b := range blocks {
		if b.Kind == kindImage && b.W > 0 && b.H > 0 && (b.W > maxW || b.H > maxH) {
			scale := min(float64(maxW)/float64(b.W), float64(maxH)/float64(b.H))
			b.W, b.H = max(1, int(float64(b.W)*scale)), max(1, int(float64(b.H)*scale))
		}
		out[i] = b
	}
	return out
}

func failedDoc(s *story, reason string) storedDoc {
	return storedDoc{Title: s.Title, Source: s.Host, SyncedAt: time.Now().Unix(), Complete: true, Failed: reason,
		Blocks: []block{{Kind: kindMeta, Text: "Texte illisible sur cette page : " + reason}}}
}

func articleBlocks(fetched *page, s *story, content []block) []block {
	var blocks []block
	meta := []string{s.Host}
	if fetched.Byline != "" {
		meta = append(meta, fetched.Byline)
	}
	if !s.Published.IsZero() {
		meta = append(meta, frenchDate(s.Published))
	}
	blocks = append(blocks, block{Kind: kindMeta, Text: strings.Join(meta, " · ")})
	blocks = append(blocks, content...)
	if len(content) == 0 {
		blocks = append(blocks, block{Kind: kindMeta, Text: "(Aucun texte lisible sur cette page.)"})
	}
	return blocks
}

// fetchArticle fetches the page, sends its text with image boxes, then
// renders the images and stores the document.
func (a *app) fetchArticle(ctx context.Context, r request, s *story) error {
	fctx, cancel := context.WithTimeout(ctx, requestTimeout)
	fetched, err := (&fetcher{http: a.http}).fetch(fctx, s.URL)
	cancel()
	if err != nil {
		if isPageError(err) {
			d := failedDoc(s, friendlyError(err))
			a.saveDoc(s.ID, articleFile, d)
			return a.sendStored(ctx, r, s.ID, "article", d, false)
		}
		return err
	}
	imagesCtx, cancelImages := context.WithTimeout(ctx, imagesTimeout)
	defer cancelImages()
	var jobs []*imageJob
	content := fetched.Blocks
	if r.ImgW > 0 && r.ImgH > 0 {
		jobs = downloadImages(imagesCtx, a.http, fetched.URL, fetched.Images)
		waitForImages(ctx, jobs, imageSizeWait)
		content = placeImages(content, jobs, r.ImgW, r.ImgH)
	} else {
		content = withoutImages(content)
	}
	d := storedDoc{Title: s.Title, Source: s.Host, Blocks: articleBlocks(fetched, s, content),
		SyncedAt: time.Now().Unix(), ImgW: r.ImgW, ImgH: r.ImgH, Images: map[int]string{}}
	token := newImageToken()
	pathOf := func(n int) string { return a.imagePath(s.ID, token, n) }
	for i, job := range jobs {
		if job.boxW > 0 {
			d.Images[i+1] = filepath.Base(pathOf(i + 1))
		}
	}
	d.Complete = len(d.Images) == 0
	a.saveDoc(s.ID, articleFile, d)
	if err := a.sendDoc(ctx, r.Req, "article", d, false); err != nil {
		return err
	}
	if len(d.Images) == 0 {
		return nil
	}
	rendered := a.deliverImages(imagesCtx, r.Req, jobs, pathOf)
	if imagesCtx.Err() != nil {
		return nil
	}
	d.Complete = true
	for n := range d.Images {
		if !rendered[n] {
			delete(d.Images, n)
			if isTransient(jobs[n-1].err) {
				d.Complete = false
			}
		}
	}
	a.saveDoc(s.ID, articleFile, d)
	return nil
}

func withoutImages(blocks []block) []block {
	kept := blocks[:0:0]
	for _, b := range blocks {
		if b.Kind != kindImage {
			kept = append(kept, b)
		}
	}
	return kept
}

// storeStory stores, for offline reading, the article of a story with its
// images rendered one at a time, and its discussions. Parts stored less
// than six hours ago are skipped.
func (a *app) storeStory(ctx context.Context, s *story, w, h int) {
	if !a.roomToWrite() {
		return
	}
	if d, ok := a.loadDoc(s.ID, articleFile); !ok || (!d.Complete && d.Failed == "") {
		fetched, err := (&fetcher{http: a.http}).fetch(ctx, s.URL)
		switch {
		case err != nil && isPageError(err):
			a.saveDoc(s.ID, articleFile, failedDoc(s, friendlyError(err)))
		case err == nil:
			token := newImageToken()
			pathOf := func(n int) string { return a.imagePath(s.ID, token, n) }
			jobs := fetchImagesInTurn(ctx, a.http, fetched.URL, fetched.Images, w, h, pathOf, func() func() { return func() {} })
			content := placeImages(fetched.Blocks, jobs, w, h)
			d := storedDoc{Title: s.Title, Source: s.Host, Blocks: articleBlocks(fetched, s, content),
				SyncedAt: time.Now().Unix(), ImgW: w, ImgH: h, Images: map[int]string{}, Complete: true}
			for i, job := range jobs {
				if job.boxW > 0 && job.err == nil {
					d.Images[i+1] = filepath.Base(pathOf(i + 1))
				} else if job.err != nil && isTransient(job.err) {
					d.Complete = false
				}
			}
			// placeImages kept boxes for images that failed to render:
			// drop them.
			kept := d.Blocks[:0:0]
			for _, b := range d.Blocks {
				if b.Kind == kindImage {
					if _, ok := d.Images[b.ID]; !ok {
						continue
					}
				}
				kept = append(kept, b)
			}
			d.Blocks = kept
			a.saveDoc(s.ID, articleFile, d)
		}
	}
	for _, sig := range s.Signals {
		if (sig.Kind != kindHN && sig.Kind != kindLobsters) || sig.DiscussID == "" {
			continue
		}
		path := filepath.Join(a.paths.docDir(s.ID), sig.Kind+".json")
		if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < 6*time.Hour {
			continue
		}
		if d, err := a.discussionDoc(ctx, s, sig); err == nil {
			a.saveDoc(s.ID, sig.Kind+".json", d)
		}
	}
}

func (a *app) discussionDoc(ctx context.Context, s *story, sig signal) (storedDoc, error) {
	var title string
	var points int
	var tree []*comment
	var err error
	name := "Hacker News"
	if sig.Kind == kindHN {
		title, points, tree, err = hnComments(ctx, a.http, a.ep, sig.DiscussID)
	} else {
		name = "Lobsters"
		title, points, tree, err = lobstersComments(ctx, a.http, a.ep, sig.DiscussID)
	}
	if err != nil {
		return storedDoc{}, err
	}
	if title == "" {
		title = s.Title
	}
	n := 0
	for _, c := range tree {
		n += 1 + countReplies(c)
	}
	meta := fmt.Sprintf("Discussion %s · %d points · %d commentaires", name, points, n)
	return storedDoc{Title: title, Source: "Discussion " + name, Blocks: commentBlocks(meta, tree, time.Now()),
		SyncedAt: time.Now().Unix(), Complete: true}, nil
}

// discussion sends the Hacker News or Lobsters thread of a story (r.Site),
// fresh when online, stored otherwise.
func (a *app) discussion(ctx context.Context, r request) error {
	a.mu.Lock()
	s := a.storyByIDLocked(r.ID)
	a.reads[r.ID] = a.now()
	a.saveUserLocked()
	offline := a.offline
	a.mu.Unlock()
	if s == nil {
		return fmt.Errorf("article inconnu")
	}
	var sig signal
	for _, x := range s.Signals {
		if x.Kind == r.Site && x.DiscussID != "" {
			sig = x
		}
	}
	if sig.Kind == "" {
		return fmt.Errorf("pas de discussion %s pour cet article", r.Site)
	}
	name := sig.Kind + ".json"
	if !offline {
		fctx, cancel := context.WithTimeout(ctx, requestTimeout)
		d, err := a.discussionDoc(fctx, s, sig)
		cancel()
		if err == nil {
			a.saveDoc(s.ID, name, d)
			return a.sendDoc(ctx, r.Req, r.Site, d, false)
		}
		if isPageError(err) {
			return err
		}
	}
	if d, ok := a.loadDoc(s.ID, name); ok {
		return a.sendDoc(ctx, r.Req, r.Site, d, true)
	}
	return fmt.Errorf("discussion non stockée")
}

// sendDoc streams a document in slices of docChunkBytes of text, each one
// well under the socket record limit.
func (a *app) sendDoc(ctx context.Context, req int, mode string, d storedDoc, offline bool) error {
	blocks := d.Blocks
	start := 0
	for seq := 0; ; seq++ {
		end, size := start, 0
		for end < len(blocks) && (end == start || size+len(blocks[end].Text) <= docChunkBytes) {
			size += len(blocks[end].Text)
			end++
		}
		ev := docEvent{Ev: "doc", Req: req, Seq: seq, Last: end >= len(blocks), Mode: mode, Blocks: blocks[start:end]}
		if ev.Blocks == nil {
			ev.Blocks = []block{}
		}
		if seq == 0 {
			ev.Title, ev.Source, ev.Offline, ev.SyncedAt, ev.Failed = d.Title, d.Source, offline, d.SyncedAt, d.Failed
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if a.emit != nil {
			if err := a.emit(ev); err != nil {
				return err
			}
		}
		if ev.Last {
			return nil
		}
		start = end
	}
}

// pruneDocsLocked removes stored documents of stories that are no longer
// in the pool, the edition or "À lire", oldest first, beyond the bounds.
func (a *app) pruneDocsLocked() {
	root := a.paths.cache("docs")
	maxStoredBytes := int64(appBudgetBytes) - (dirSize(a.paths.Cache) - dirSize(root)) - dirSize(a.paths.Data)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	protected := map[string]bool{}
	for _, id := range a.ed.IDs {
		protected[safeName(id)] = true
	}
	for _, sv := range a.saved {
		protected[safeName(sv.Story.ID)] = true
	}
	type entry struct {
		name string
		mod  time.Time
		size int64
	}
	var list []entry
	var total int64
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !e.IsDir() {
			continue
		}
		size := dirSize(filepath.Join(root, e.Name()))
		total += size
		list = append(list, entry{e.Name(), info.ModTime(), size})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mod.Before(list[j].mod) })
	count := len(list)
	for _, e := range list {
		stale := a.pool[e.name] == nil && time.Since(e.mod) > 7*24*time.Hour
		if protected[e.name] || (!stale && count <= maxStoredDocs && total <= maxStoredBytes) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, e.name)); err == nil {
			count--
			total -= e.size
		}
	}
}

var frenchMonths = []string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}

func frenchDate(t time.Time) string {
	t = t.Local()
	return fmt.Sprintf("%d %s", t.Day(), frenchMonths[t.Month()-1])
}

// roomToWrite reports whether /home has more than minFreeBytes free.
// Below that, nothing large is written and État says why.
func (a *app) roomToWrite() bool {
	var st syscall.Statfs_t
	if err := syscall.Statfs(a.paths.Cache, &st); err != nil {
		if err := syscall.Statfs(filepath.Dir(a.paths.Cache), &st); err != nil {
			return true
		}
	}
	free := int64(st.Bavail) * int64(st.Bsize)
	if free >= minFreeBytes {
		return true
	}
	a.mu.Lock()
	a.lastError = "Stockage refusé : moins de 1,5 Go libres sur la tablette."
	a.mu.Unlock()
	return false
}
