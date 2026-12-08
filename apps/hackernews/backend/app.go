package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	requestTimeout = 45 * time.Second
	// Budget for rendering the images of an article, after its text is sent.
	imagesTimeout = 4 * time.Minute
	// Text bytes per "doc" message. JSON escaping at most doubles them,
	// which stays well under maxRecordLength.
	docChunkBytes = 24 << 10
	defaultCount  = 10
	maxCount      = 30
	// Feed of the stories kept on the tablet, pinned ones first.
	storedFeedName = "cached"
)

// request is a message from the frontend. Req is echoed in every answer so
// that the frontend can drop answers to requests it has moved on from.
type request struct {
	Op      string `json:"op"`
	Req     int    `json:"req"`
	Feed    string `json:"feed"`
	Offset  int    `json:"offset"`
	Count   int    `json:"count"`
	Refresh bool   `json:"refresh"`
	ID      int    `json:"id"`
	// Largest box an article image may take, in pixels. Images are left
	// out when either is zero.
	ImgW int `json:"imgw"`
	ImgH int `json:"imgh"`
	// Offline asks for the stored copy first: the list on screen already
	// came from the cache, so the network is likely down.
	Offline bool `json:"offline"`
	// On is the new state of a pin.
	On bool `json:"on"`
	// IDs are the stories on screen, for "meta".
	IDs []int `json:"ids"`
}

type storyView struct {
	ID    int    `json:"id"`
	Rank  int    `json:"rank"`
	Title string `json:"title"`
	Host  string `json:"host"`
	// Address of the linked page, empty for a post without a link.
	URL      string `json:"url,omitempty"`
	Points   int    `json:"points"`
	Comments int    `json:"comments"`
	By       string `json:"by"`
	Age      string `json:"age"`
	// What can be read without network, see storyStore.availability.
	Off    string `json:"off,omitempty"`
	Pinned bool   `json:"pinned,omitempty"`
	// What the link is, when known: kind and one line.
	Card *card `json:"card,omitempty"`
}

// metaEvent brings the card of a story's link to the list. It is not tied
// to a request.
type metaEvent struct {
	Ev   string `json:"ev"`
	ID   int    `json:"id"`
	Card *card  `json:"card"`
}

type readyEvent struct {
	Ev string `json:"ev"`
}

type storiesEvent struct {
	Ev     string      `json:"ev"`
	Req    int         `json:"req"`
	Feed   string      `json:"feed"`
	Offset int         `json:"offset"`
	Total  int         `json:"total"`
	Items  []storyView `json:"items"`
	// Offline is set when the items come from the disk cache because the
	// network failed. SyncedAt is when they were fetched, in Unix seconds.
	Offline  bool  `json:"offline"`
	SyncedAt int64 `json:"syncedAt"`
}

// docEvent carries one slice of a document. Title, Source, Offline and
// SyncedAt (see storiesEvent) come with the first slice only.
type docEvent struct {
	Ev     string  `json:"ev"`
	Req    int     `json:"req"`
	Seq    int     `json:"seq"`
	Last   bool    `json:"last"`
	Title  string  `json:"title,omitempty"`
	Source string  `json:"source,omitempty"`
	Blocks []block `json:"blocks"`

	Offline  bool  `json:"offline,omitempty"`
	SyncedAt int64 `json:"syncedAt,omitempty"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Message string `json:"message"`
}

// storyEvent reports a change in what is stored of a story: pinned or
// unpinned, or its documents fetched. It is not tied to a request.
type storyEvent struct {
	Ev     string `json:"ev"`
	ID     int    `json:"id"`
	Off    string `json:"off"`
	Pinned bool   `json:"pinned"`
	Error  string `json:"error,omitempty"`
}

type app struct {
	hn      *hnClient
	fetcher *fetcher
	// Small state files and feed pages. Nil disables them.
	cache *diskCache
	// Stored stories: read documents and the offline pack. Nil disables
	// storing.
	store *storyStore
	pack  *packer
	// Link cards; nil disables them.
	meta  *metaClient
	cards *cardCache
	// emit delivers one event to the frontend.
	emit func(v any) error

	mu     sync.Mutex
	cancel context.CancelFunc
	// Image box of the reader, from the latest request that carried one.
	imgW, imgH int
	// Story open in the reader; never pruned.
	openID int
	// Cancels the card fetches of the previous list page.
	cardsCancel context.CancelFunc
	// Set when a frontend appears; the first list fetched online then
	// checks whether the pack is due.
	autoArmed bool
	// A frontend is open. Events that answer no request (pack progress,
	// pins) are only sent then: with no reader on AppLoad's side they
	// could fill the socket's buffer and block every later send.
	attached bool

	// Requests from the reader in flight. The pack's image renders wait
	// while there is one: the tablet has two cores.
	live atomic.Int32
}

func encodeEvent(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// frontendAppeared is called when a frontend connects.
func (a *app) frontendAppeared() {
	a.mu.Lock()
	a.autoArmed = true
	a.attached = true
	a.mu.Unlock()
	if err := a.emit(readyEvent{Ev: "ready"}); err != nil {
		log.Printf("send: %v", err)
	}
	a.emitPackStatus()
}

// frontendGone is called when the last frontend closed.
func (a *app) frontendGone() {
	a.mu.Lock()
	a.attached = false
	a.mu.Unlock()
}

// emitSide sends an event that answers no request, if a frontend is open.
func (a *app) emitSide(v any) {
	a.mu.Lock()
	attached := a.attached
	a.mu.Unlock()
	if attached {
		a.emit(v)
	}
}

// handle starts serving a frontend request. The frontend shows one view at
// a time, so a new view request cancels the one in flight. Pack and pin
// requests run beside it.
func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("invalid request: %v", err)
		return
	}
	a.mu.Lock()
	if r.ImgW > 0 && r.ImgH > 0 {
		a.imgW, a.imgH = r.ImgW, r.ImgH
	}
	a.mu.Unlock()

	switch r.Op {
	case "pack":
		a.startPack(true)
		return
	case "packCancel":
		a.cancelPack()
		return
	case "packStatus":
		a.emitPackStatus()
		return
	case "pin":
		go a.pin(r.ID, r.On)
		return
	case "meta":
		a.fetchCards(r.IDs)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.cancel = cancel
	if r.Op == "article" || r.Op == "comments" {
		a.openID = r.ID
		// The reader needs the network more than the list's cards.
		if a.cardsCancel != nil {
			a.cardsCancel()
		}
	}
	a.mu.Unlock()

	go func() {
		defer cancel()
		a.live.Add(1)
		defer a.live.Add(-1)
		err := a.run(ctx, r)
		if err == nil || errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		log.Printf("%s failed: %v", r.Op, err)
		a.emit(errorEvent{Ev: "error", Req: r.Req, Message: friendlyError(err)})
	}()
}

// cancelCurrent aborts the request in flight, if any. A running pack goes
// on: it is meant to finish while the app is closed.
func (a *app) cancelCurrent() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.mu.Unlock()
}

func (a *app) imageBox() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.imgW, a.imgH
}

func (a *app) openStory() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.openID
}

// run serves one request. ctx ends when the request is superseded; each
// operation sets its own time limits. A document asked for with Offline
// is served from the store when it is there. When an operation fails, the
// stored answer to the same request is sent instead, marked offline, if
// there is one.
func (a *app) run(parent context.Context, r request) error {
	if r.Offline && r.Op != "stories" && a.serveCached(parent, r) {
		return nil
	}
	err := a.runLive(parent, r)
	if err == nil || parent.Err() != nil {
		return err
	}
	if a.serveCached(parent, r) {
		log.Printf("%s failed, served from cache: %v", r.Op, err)
		return nil
	}
	return err
}

// serveCached sends the stored answer to r. It reports false when there is
// none.
func (a *app) serveCached(ctx context.Context, r request) bool {
	switch r.Op {
	case "stories":
		ev, ok := a.cachedStories(r)
		if !ok {
			return false
		}
		return a.emit(ev) == nil
	case "article", "comments":
		if a.store == nil {
			return false
		}
		var d storedDoc
		name := commentsFile
		if r.Op == "article" {
			name = articleFile
		}
		if !a.store.load(r.ID, name, &d) && (r.Op != "article" || !a.store.load(r.ID, failedFile, &d)) {
			return false
		}
		a.store.touch(r.ID)
		d.Blocks = fitStoredImages(d.Blocks, r.ImgW, r.ImgH)
		if r.Op == "article" {
			it, known := a.store.loadStory(r.ID)
			if sc, ok := a.cards.load(r.ID); ok && known && sc.URL == it.URL {
				d = withCard(d, sc.Card)
			}
		}
		if a.sendStoredDoc(ctx, r.Req, d, true) != nil {
			return false
		}
		a.replayImages(ctx, r, d)
		return true
	}
	return false
}

// cachedStories builds an offline answer to a stories request: from the
// stored stories for the "cached" feed and the feeds of the offline pack,
// from the last page fetched otherwise.
func (a *app) cachedStories(r request) (storiesEvent, bool) {
	if r.Feed == storedFeedName {
		return a.storedFeed(r), a.store != nil
	}
	if a.pack != nil {
		if ids, at := a.pack.feedIDs(r.Feed); len(ids) > 0 {
			ev := a.pageOfStored(r, ids, at)
			ev.Offline = true
			return ev, true
		}
	}
	var ev storiesEvent
	if !a.cache.load(storiesKey(r.Feed, r.Offset), &ev) {
		return ev, false
	}
	ev.Req = r.Req
	ev.Offline = true
	a.annotate(ev.Items)
	return ev, true
}

// pageOfStored lists the stories of ids that the store has, in that
// order, ranked by their position in ids.
func (a *app) pageOfStored(r request, ids []int, syncedAt int64) storiesEvent {
	now := time.Now()
	var views []storyView
	for i, id := range ids {
		it, ok := a.store.loadStory(id)
		if !ok {
			continue
		}
		views = append(views, viewOf(it, i+1, now))
	}
	a.annotate(views)
	count := r.Count
	if count <= 0 {
		count = defaultCount
	}
	count = min(count, maxCount)
	offset := min(max(r.Offset, 0), len(views))
	return storiesEvent{
		Ev:       "stories",
		Req:      r.Req,
		Feed:     r.Feed,
		Offset:   offset,
		Total:    len(views),
		Items:    views[offset:min(offset+count, len(views))],
		SyncedAt: syncedAt,
	}
}

// storedFeed lists every stored story with something to read: pinned ones
// first, most recently pinned first, then the most recently fetched.
func (a *app) storedFeed(r request) storiesEvent {
	ev := storiesEvent{Ev: "stories", Req: r.Req, Feed: r.Feed, SyncedAt: time.Now().Unix()}
	if a.store == nil {
		return ev
	}
	ids := a.store.pinnedIDs()
	seen := map[int]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	type stored struct {
		id int
		at int64
	}
	var others []stored
	entries, _ := os.ReadDir(a.store.dir)
	for _, e := range entries {
		var id int
		if _, err := fmt.Sscanf(e.Name(), "%d", &id); err != nil || seen[id] || a.store.availability(id) == "" {
			continue
		}
		var st storedStory
		if a.store.load(id, storyFile, &st) {
			others = append(others, stored{id, st.FetchedAt})
		}
	}
	sort.Slice(others, func(i, j int) bool {
		if others[i].at != others[j].at {
			return others[i].at > others[j].at
		}
		return others[i].id < others[j].id
	})
	for _, s := range others {
		ids = append(ids, s.id)
	}
	page := a.pageOfStored(r, ids, ev.SyncedAt)
	// Read from the store: stories open from it first, network or not.
	page.Offline = true
	return page
}

// annotate marks what of each story can be read offline.
func (a *app) annotate(views []storyView) {
	if a.store == nil {
		return
	}
	for i := range views {
		views[i].Off = a.store.availability(views[i].ID)
		views[i].Pinned = a.store.pinned(views[i].ID)
		if sc, ok := a.cards.load(views[i].ID); ok && sc.URL == views[i].URL {
			views[i].Card = sc.Card.listCard()
		}
	}
}

func (a *app) runLive(parent context.Context, r request) error {
	ctx, cancel := context.WithTimeout(parent, requestTimeout)
	defer cancel()
	switch r.Op {
	case "stories":
		return a.stories(ctx, r)
	case "article":
		// Images outlive the time limit of the text, not the request.
		imagesCtx, cancelImages := context.WithTimeout(parent, imagesTimeout)
		defer cancelImages()
		return a.article(ctx, imagesCtx, r)
	case "comments":
		return a.comments(ctx, r)
	}
	return fmt.Errorf("unknown operation %q", r.Op)
}

func viewOf(it *item, rank int, now time.Time) storyView {
	return storyView{
		ID:       it.ID,
		Rank:     rank,
		Title:    it.Title,
		Host:     hostOf(it.URL),
		URL:      it.URL,
		Points:   it.Score,
		Comments: it.Descendants,
		By:       it.By,
		Age:      age(it.Time, now),
	}
}

func (a *app) stories(ctx context.Context, r request) error {
	if r.Feed == storedFeedName {
		return a.emit(a.storedFeed(r))
	}
	ids, err := a.hn.feedIDs(ctx, r.Feed, r.Refresh)
	if err != nil {
		return err
	}
	count := r.Count
	if count <= 0 {
		count = defaultCount
	}
	count = min(count, maxCount)
	offset := min(max(r.Offset, 0), len(ids))
	pageIDs := ids[offset:min(offset+count, len(ids))]

	items, err := a.hn.itemsByID(ctx, pageIDs)
	if err != nil {
		return err
	}
	rank := make(map[int]int, len(pageIDs))
	for i, id := range pageIDs {
		rank[id] = offset + i + 1
	}
	now := time.Now()
	views := make([]storyView, 0, len(items))
	for _, it := range items {
		if it.Deleted || it.Dead {
			continue
		}
		views = append(views, viewOf(it, rank[it.ID], now))
	}
	ev := storiesEvent{
		Ev:       "stories",
		Req:      r.Req,
		Feed:     r.Feed,
		Offset:   offset,
		Total:    len(ids),
		Items:    views,
		SyncedAt: now.Unix(),
	}
	// Keyed by the requested offset, the one an offline request asks for.
	if err := a.cache.save(storiesKey(r.Feed, r.Offset), ev); err != nil {
		log.Printf("cache: %v", err)
	}
	a.annotate(ev.Items)
	err = a.emit(ev)
	a.networkUp()
	return err
}

// textPostBlocks is the article of a story without a link: its own text.
func textPostBlocks(story *item) []block {
	blocks := []block{{Kind: kindMeta, Text: storyMeta(story, time.Now())}}
	blocks = append(blocks, fragmentToBlocks(story.Text, 0)...)
	if story.Text == "" {
		blocks = append(blocks, block{Kind: kindMeta, Text: "(Ce message n'a pas de texte.)"})
	}
	return blocks
}

// articleBlocks puts the byline before the content of a page.
func articleBlocks(fetched *page, content []block) []block {
	var blocks []block
	if fetched.Byline != "" {
		blocks = append(blocks, block{Kind: kindMeta, Text: fetched.Byline})
	}
	blocks = append(blocks, content...)
	if len(content) == 0 {
		blocks = append(blocks, block{Kind: kindMeta, Text: "(Aucun texte lisible sur cette page.)"})
	}
	return blocks
}

// failedArticle is what is stored and shown for a page that cannot be read.
func failedArticle(story *item, reason string) storedDoc {
	return storedDoc{
		Title:    story.Title,
		Source:   hostOf(story.URL),
		SyncedAt: time.Now().Unix(),
		Complete: true,
		Failed:   reason,
		Blocks: []block{
			{Kind: kindMeta, Text: "L'article n'a pas pu être lu : " + reason},
			{Kind: kindMeta, Text: "Les commentaires restent disponibles."},
		},
	}
}

// article sends the text of the page a story links to, or the text of the
// story itself when it has no link, stores it, then renders its images
// into the story's directory under imagesCtx.
func (a *app) article(ctx, imagesCtx context.Context, r request) error {
	story, err := a.hn.item(ctx, r.ID)
	if err != nil {
		return err
	}
	a.saveStory(story)
	if story.URL == "" {
		d := storedDoc{Title: story.Title, Source: "news.ycombinator.com", Blocks: textPostBlocks(story),
			SyncedAt: time.Now().Unix(), Complete: true, ImgW: r.ImgW, ImgH: r.ImgH}
		a.storeDoc(r.ID, articleFile, d)
		return a.sendStoredDoc(ctx, r.Req, d, false)
	}

	// A card from an API is fetched while the page loads; a page's own
	// card comes from the page.
	var apiCard chan *card
	if linkKindOf(story.URL) != "page" {
		apiCard = make(chan *card, 1)
		go func() {
			cctx, cancel := context.WithTimeout(ctx, liveCardWait)
			defer cancel()
			apiCard <- a.cardFor(cctx, story, nil, nil)
		}()
	}
	fetched, err := a.fetcher.fetch(ctx, story.URL)
	if err != nil {
		if isPageError(err) {
			a.storeFailedArticle(story, friendlyError(err))
			if apiCard != nil {
				<-apiCard
			} else if isPDF(err) {
				cctx, cancel := context.WithTimeout(ctx, liveCardWait)
				a.cardFor(cctx, story, nil, err)
				cancel()
			}
		}
		// run serves the stored failure, with its card, when there is one.
		return err
	}
	var linkCard *card
	if apiCard != nil {
		linkCard = <-apiCard
	} else {
		linkCard = a.cardFor(ctx, story, fetched, nil)
	}
	title := fetched.Title
	if title == "" {
		title = story.Title
	}
	// Image downloads run while the text is prepared. The text waits a
	// little for them, so that most boxes get the real size of their image.
	var jobs []*imageJob
	content := fetched.Blocks
	if r.ImgW > 0 && r.ImgH > 0 {
		jobs = downloadImages(imagesCtx, a.fetcher.http, fetched.URL, fetched.Images)
		waitForImages(ctx, jobs, imageSizeWait)
		content = placeImages(content, jobs, r.ImgW, r.ImgH)
	} else {
		content = withoutImages(content)
	}
	d := storedDoc{Title: title, Source: hostOf(story.URL), Blocks: articleBlocks(fetched, content),
		SyncedAt: time.Now().Unix(), ImgW: r.ImgW, ImgH: r.ImgH, Images: map[int]string{}}
	token := newImageToken()
	// Decided once, so that every image of the article lands in one place.
	imageDir := filepath.Dir(a.imagePath(r.ID, token, 0))
	if a.store == nil || imageDir != a.store.storyDir(r.ID) {
		// Outside the store, only the article on screen keeps its images.
		os.RemoveAll(imageDir)
	}
	pathOf := func(n int) string { return filepath.Join(imageDir, token+"-"+strconv.Itoa(n)+".jpg") }
	for i, job := range jobs {
		if job.boxW > 0 {
			d.Images[i+1] = baseName(pathOf(i + 1))
		}
	}
	// With images to render, the text alone is stored only when nothing
	// is: storeDoc keeps a complete copy over an incomplete one.
	d.Complete = len(d.Images) == 0
	a.storeDoc(r.ID, articleFile, d)
	if err := a.sendStoredDoc(ctx, r.Req, withCard(d, linkCard), false); err != nil {
		return err
	}
	if len(d.Images) == 0 {
		return nil
	}
	rendered := a.deliverImages(imagesCtx, r.Req, jobs, pathOf)
	if imagesCtx.Err() != nil {
		return nil
	}
	// Every image is rendered or failed: the stored copy is complete,
	// unless an image failed for a passing reason.
	d.Complete = true
	for n := range d.Images {
		if !rendered[n] {
			delete(d.Images, n)
			if isTransient(jobs[n-1].err) {
				d.Complete = false
			}
		}
	}
	a.storeDoc(r.ID, articleFile, d)
	return nil
}

// withCard puts a link card at the top of an article.
func withCard(d storedDoc, c *card) storedDoc {
	if top := c.blocks(); len(top) > 0 {
		d.Blocks = append(top, d.Blocks...)
	}
	return d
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

// commentsDoc fetches the comment tree of a story as a document.
func (a *app) commentsDoc(ctx context.Context, story *item) (storedDoc, error) {
	tree, complete, err := a.hn.comments(ctx, story)
	if err != nil {
		return storedDoc{}, err
	}
	now := time.Now()
	blocks := []block{{Kind: kindMeta, Text: storyMeta(story, now)}}
	blocks = append(blocks, fragmentToBlocks(story.Text, 0)...)
	shown := 0
	blocks = appendComments(blocks, tree, 0, now, &shown)
	switch {
	case shown == 0:
		blocks = append(blocks, block{Kind: kindMeta, Text: "(Pas encore de commentaires.)"})
	case shown >= maxComments:
		blocks = append(blocks, block{Kind: kindMeta, Text: fmt.Sprintf("[Commentaires coupés après %d]", maxComments)})
	}
	return storedDoc{Title: story.Title, Source: "Commentaires", Blocks: blocks, SyncedAt: now.Unix(), Complete: complete}, nil
}

func (a *app) comments(ctx context.Context, r request) error {
	story, err := a.hn.item(ctx, r.ID)
	if err != nil {
		return err
	}
	a.saveStory(story)
	d, err := a.commentsDoc(ctx, story)
	if err != nil {
		return err
	}
	a.storeDoc(r.ID, commentsFile, d)
	return a.sendStoredDoc(ctx, r.Req, d, false)
}

// appendComments flattens a comment tree depth first. Each comment is a
// header block followed by its text, indented by its nesting level.
func appendComments(blocks []block, tree []*comment, depth int, now time.Time, shown *int) []block {
	for _, c := range tree {
		if *shown >= maxComments {
			break
		}
		*shown++
		by := c.By
		if by == "" {
			by = "[supprimé]"
		}
		blocks = append(blocks, block{
			Kind:    kindComment,
			Depth:   depth,
			Text:    by + " · " + age(c.Time, now),
			Replies: countReplies(c),
		})
		body := fragmentToBlocks(c.HTML, depth)
		if len(body) == 0 {
			body = []block{{Kind: kindMeta, Depth: depth, Text: "[supprimé]"}}
		}
		blocks = append(blocks, body...)
		blocks = appendComments(blocks, c.Children, depth+1, now, shown)
	}
	return blocks
}

func countReplies(c *comment) int {
	total := len(c.Children)
	for _, child := range c.Children {
		total += countReplies(child)
	}
	return total
}

// Storing.

func (a *app) saveStory(it *item) {
	if a.store == nil {
		return
	}
	if err := a.store.saveStory(it); err != nil {
		log.Printf("store: %v", err)
	}
}

// storeDoc saves a freshly fetched document of a story, then keeps the
// store within its bounds.
func (a *app) storeDoc(id int, name string, d storedDoc) {
	if a.store == nil {
		return
	}
	if !d.Complete {
		var stored storedDoc
		if a.store.load(id, name, &stored) && stored.Complete {
			return
		}
	}
	if !a.store.roomFor(storyWriteBytes) {
		log.Printf("store: less than %d MB would stay free, %s of %d not stored", minFreeBytes>>20, name, id)
		return
	}
	if err := a.store.save(id, name, d); err != nil {
		log.Printf("store: %v", err)
		return
	}
	if name == articleFile {
		os.Remove(a.store.storyDir(id) + "/" + failedFile)
		// The reader loads the images of the open story lazily, by path.
		if id != a.openStory() {
			a.store.dropOrphanImages(id)
		}
	}
	a.store.prune(a.protected())
}

// storeFailedArticle records that the page of a story cannot be read,
// unless a readable copy is already stored.
func (a *app) storeFailedArticle(story *item, reason string) {
	if a.store == nil || a.store.has(story.ID, articleFile) {
		return
	}
	if err := a.store.save(story.ID, failedFile, failedArticle(story, reason)); err != nil {
		log.Printf("store: %v", err)
	}
}

// protected lists the stories that pruning must keep: the one open in the
// reader and those of a running pack.
func (a *app) protected() map[int]bool {
	ids := map[int]bool{a.openStory(): true}
	if a.pack != nil {
		for _, id := range a.pack.runningIDs() {
			ids[id] = true
		}
	}
	return ids
}

// imagePath is where a live article's image is rendered: the story's
// directory, or a temporary file when the store is off or /home is short
// of space.
func (a *app) imagePath(id int, token string, n int) string {
	if a.store == nil || !a.store.roomFor(storyWriteBytes) {
		return filepath.Join(os.TempDir(), "hackernews-images", token+"-"+strconv.Itoa(n)+".jpg")
	}
	return a.store.imagePath(id, token, n)
}

// replayImages tells the frontend where the stored images of a document
// are, or that they are missing.
func (a *app) replayImages(ctx context.Context, r request, d storedDoc) {
	for _, b := range d.Blocks {
		if b.Kind != kindImage || ctx.Err() != nil {
			continue
		}
		ev := imageEvent{Ev: "image", Req: r.Req, ID: b.ID, Failed: true}
		if name, ok := d.Images[b.ID]; ok {
			path := a.store.storyDir(r.ID) + "/" + name
			if _, err := os.Stat(path); err == nil {
				ev.Path, ev.Failed = path, false
			}
		}
		a.emit(ev)
	}
}

// fitStoredImages shrinks the image boxes of a stored document that are
// larger than the reader's box, keeping their proportions.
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

// Pins.

// pin pins or unpins a story. A pinned story that is not fully stored is
// fetched in the background, article and comments.
func (a *app) pin(id int, on bool) {
	if a.store == nil {
		return
	}
	ev := storyEvent{Ev: "story", ID: id, Pinned: on}
	if on && !a.store.roomFor(storyWriteBytes) {
		ev.Pinned = a.store.pinned(id)
		ev.Off = a.store.availability(id)
		ev.Error = "Espace disque insuffisant : moins de 1,5 Go libre sur la tablette."
		a.emitSide(ev)
		return
	}
	if err := a.store.setPinned(id, on); err != nil {
		ev.Pinned = a.store.pinned(id)
		ev.Error = "Impossible de garder l'article : " + err.Error()
		if errors.Is(err, errPinLimit) {
			ev.Error = "Limite atteinte : les articles gardés occupent déjà la moitié du cache."
		}
		ev.Off = a.store.availability(id)
		a.emitSide(ev)
		return
	}
	ev.Off = a.store.availability(id)
	a.emitSide(ev)
	if !on || ev.Off == "full" {
		return
	}
	w, h := a.imageBox()
	ctx, cancel := context.WithTimeout(context.Background(), imagesTimeout)
	defer cancel()
	if err := a.storeStory(ctx, id, w, h); err != nil {
		log.Printf("pin %d: %v", id, err)
	}
	// Read again: another tap may have unpinned it meanwhile.
	ev.Off = a.store.availability(id)
	ev.Pinned = a.store.pinned(id)
	a.emitSide(ev)
}

// sendStoredDoc streams a document to the frontend in slices of
// docChunkBytes.
func (a *app) sendStoredDoc(ctx context.Context, req int, d storedDoc, offline bool) error {
	title, source, blocks := d.Title, d.Source, d.Blocks
	start := 0
	for seq := 0; ; seq++ {
		end := start
		size := 0
		for end < len(blocks) && (end == start || size+len(blocks[end].Text) <= docChunkBytes) {
			size += len(blocks[end].Text)
			end++
		}
		ev := docEvent{
			Ev:     "doc",
			Req:    req,
			Seq:    seq,
			Last:   end >= len(blocks),
			Blocks: blocks[start:end],
		}
		if seq == 0 {
			ev.Title = title
			ev.Source = source
			ev.Offline = offline
			ev.SyncedAt = d.SyncedAt
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := a.emit(ev); err != nil {
			return err
		}
		if ev.Last {
			return nil
		}
		start = end
	}
}

// sendDoc streams a freshly fetched document that is not stored.
func (a *app) sendDoc(ctx context.Context, req int, title, source string, blocks []block) error {
	return a.sendStoredDoc(ctx, req, storedDoc{Title: title, Source: source, Blocks: blocks, SyncedAt: time.Now().Unix()}, false)
}

func storyMeta(story *item, now time.Time) string {
	parts := []string{
		fmt.Sprintf("%d points", story.Score),
		"par " + story.By,
		age(story.Time, now),
		fmt.Sprintf("%d commentaires", story.Descendants),
	}
	return strings.Join(parts, " · ")
}

// hostOf returns the host of a link without its "www." prefix.
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

func baseName(path string) string {
	return path[strings.LastIndexByte(path, '/')+1:]
}

// age formats the time elapsed since a Unix timestamp, e.g. "5 min",
// "3 h", "2 j".
func age(unix int64, now time.Time) string {
	d := now.Sub(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "à l'instant"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	case d < 730*24*time.Hour:
		return fmt.Sprintf("%d j", int(d.Hours()/24))
	}
	return fmt.Sprintf("%d ans", int(d.Hours()/24/365))
}
