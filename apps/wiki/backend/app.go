package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

const (
	// Estimated JSON bytes of the first "doc" message, small so that the
	// first page shows early, then of each later one; under
	// maxRecordLength even with the largest block.
	firstChunkBytes = 16 << 10
	docChunkBytes   = 64 << 10
	// Entries sent in one history or bookmarks list.
	maxListed = 400
	maxResults      = 60
	maxBrowse       = 40
)

// request is a message from the frontend. Req is echoed in every answer so
// that the frontend can drop answers to requests it has moved on from.
type request struct {
	Op   string `json:"op"`
	Req  int    `json:"req"`
	Book string `json:"zim"`
	// Entry key "ns/path"; empty for the main page.
	Path string `json:"path"`
	// Link target written in an article's StyledText; replaces Path.
	Link  string `json:"link"`
	Query string `json:"q"`
	Limit int    `json:"limit"`
	// Browse: position in the title order, or a prefix to jump to.
	Pos    int    `json:"pos"`
	Letter string `json:"letter"`
	// Bookmark: add (true) or remove.
	On     bool   `json:"on"`
	Title  string `json:"title"`
	Source string `json:"source"`
	// Images: the ones wanted, most wanted last.
	IDs []int `json:"ids"`
	// Largest box an article image may take, in pixels. Images are left
	// out when either is zero.
	ImgW int `json:"imgw"`
	ImgH int `json:"imgh"`
}

type readyEvent struct {
	Ev string `json:"ev"`
}

type libraryEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Books   []book `json:"books"`
	Battery int    `json:"battery"`
}

// docEvent carries one slice of an article. The fields after Blocks come
// with the first slice only.
type docEvent struct {
	Ev     string  `json:"ev"`
	Req    int     `json:"req"`
	Seq    int     `json:"seq"`
	Last   bool    `json:"last"`
	Blocks []block `json:"blocks"`

	Book       string `json:"zim,omitempty"`
	Path       string `json:"path,omitempty"`
	Title      string `json:"title,omitempty"`
	Source     string `json:"source,omitempty"`
	Frag       string `json:"frag,omitempty"`
	Bookmarked bool   `json:"bookmarked,omitempty"`
	Battery    int    `json:"battery,omitempty"`
}

type result struct {
	Book   string `json:"zim"`
	Source string `json:"source"`
	Title  string `json:"title"`
	Path   string `json:"path"`
	// Title of the article a redirect leads to.
	To string `json:"to,omitempty"`

	key string
}

type resultsEvent struct {
	Ev    string   `json:"ev"`
	Req   int      `json:"req"`
	Query string   `json:"q"`
	Items []result `json:"items"`
}

type browseItem struct {
	Title string `json:"title"`
	Path  string `json:"path"`
}

type browseEvent struct {
	Ev    string       `json:"ev"`
	Req   int          `json:"req"`
	Book  string       `json:"zim"`
	Pos   int          `json:"pos"`
	Next  int          `json:"next"`
	Total int          `json:"total"`
	Items []browseItem `json:"items"`
}

type listEvent struct {
	Ev    string  `json:"ev"`
	Req   int     `json:"req"`
	Kind  string  `json:"kind"`
	Items []visit `json:"items"`
}

type bookmarkEvent struct {
	Ev   string `json:"ev"`
	Book string `json:"zim"`
	Path string `json:"path"`
	On   bool   `json:"on"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Op      string `json:"op"`
	Message string `json:"message"`
}

type app struct {
	lib       *library
	images    *imageSet
	history   *visitList
	bookmarks *visitList
	summaries *summarizer
	// emit delivers one event to the frontend.
	emit func(v any) error

	mu sync.Mutex
	// Cancels the request in flight of each lane.
	cancel map[string]context.CancelFunc
}

func newApp(zimDir, cacheDir, stateDir, imageDir string) *app {
	a := &app{
		lib:       newLibrary(zimDir, cacheDir),
		history:   newVisitList(filepath.Join(stateDir, "history.json"), maxHistory),
		bookmarks: newVisitList(filepath.Join(stateDir, "bookmarks.json"), 0),
		cancel:    map[string]context.CancelFunc{},
		summaries: newSummarizer(cacheDir, stateDir),
	}
	a.images = newImageSet(imageDir)
	a.images.emit = func(v any) error { return a.emit(v) }
	return a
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

// lane groups the operations a newer request supersedes: opening an
// article cancels the article being opened, typing cancels the previous
// search. Other operations are quick and never cancelled.
func lane(op string) string {
	switch op {
	case "article", "random":
		return "article"
	case "search":
		return "search"
	case "browse":
		return "browse"
	case "summary":
		return "summary"
	}
	return ""
}

// handle starts serving a frontend request.
func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("invalid request: %v", err)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	if l := lane(r.Op); l != "" {
		a.mu.Lock()
		if prev := a.cancel[l]; prev != nil {
			prev()
		}
		a.cancel[l] = cancel
		a.mu.Unlock()
	}
	go func() {
		defer cancel()
		defer func() {
			if p := recover(); p != nil {
				log.Printf("%s: panic: %v", r.Op, p)
				a.emit(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: "Erreur interne."})
			}
		}()
		err := a.run(ctx, r)
		if err == nil || errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		log.Printf("%s failed: %v", r.Op, err)
		a.emit(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: friendlyError(err)})
	}()
}

// cancelCurrent aborts every request in flight.
func (a *app) cancelCurrent() {
	a.mu.Lock()
	for l, c := range a.cancel {
		c()
		delete(a.cancel, l)
	}
	a.mu.Unlock()
}

func friendlyError(err error) string {
	switch {
	case errors.Is(err, errNotFound):
		return "Article introuvable dans ce fichier."
	case errors.Is(err, os.ErrNotExist):
		return "Fichier introuvable."
	}
	return "Erreur : " + err.Error()
}

func (a *app) run(ctx context.Context, r request) error {
	switch r.Op {
	case "library":
		start := time.Now()
		books := a.lib.scan()
		log.Printf("library: %d files in %v", len(books), time.Since(start).Round(time.Millisecond))
		a.lib.buildMissingIndexes()
		return a.emit(libraryEvent{Ev: "library", Req: r.Req, Books: books, Battery: batteryLevel()})
	case "article":
		return a.article(ctx, r)
	case "random":
		return a.random(ctx, r)
	case "search":
		items, err := a.search(ctx, r.Query, r.Book, r.Limit)
		if err != nil {
			return err
		}
		return a.emit(resultsEvent{Ev: "results", Req: r.Req, Query: r.Query, Items: items})
	case "browse":
		return a.browse(ctx, r)
	case "images":
		a.images.request(r.Req, r.IDs)
		return nil
	case "summary":
		return a.summarize(ctx, r)
	case "history":
		return a.emit(listEvent{Ev: "list", Req: r.Req, Kind: "history", Items: firstVisits(a.history.list())})
	case "bookmarks":
		return a.emit(listEvent{Ev: "list", Req: r.Req, Kind: "bookmarks", Items: firstVisits(a.bookmarks.list())})
	case "bookmark":
		var err error
		if r.On {
			err = a.bookmarks.add(visit{Book: r.Book, Path: r.Path, Title: r.Title, Source: r.Source})
		} else {
			err = a.bookmarks.remove(r.Book, r.Path)
		}
		if err != nil {
			return err
		}
		return a.emit(bookmarkEvent{Ev: "bookmark", Book: r.Book, Path: r.Path, On: r.On})
	}
	return fmt.Errorf("unknown operation %q", r.Op)
}

// firstVisits keeps what one message can carry.
func firstVisits(items []visit) []visit {
	return items[:min(len(items), maxListed)]
}

// splitKey splits an entry key "ns/path".
func splitKey(key string) (byte, string, bool) {
	ns, p, ok := strings.Cut(key, "/")
	if !ok || len(ns) != 1 || p == "" {
		return 0, "", false
	}
	return ns[0], p, true
}

func entryKey(d *dirent) string { return string(d.Namespace) + "/" + d.Path }

// article opens an entry of a book and streams it as blocks.
func (a *app) article(ctx context.Context, r request) error {
	start := time.Now()
	b, ok := a.lib.get(r.Book)
	if !ok {
		return errNotFound
	}
	z, err := a.lib.open(r.Book)
	if err != nil {
		return err
	}
	var d *dirent
	frag := ""
	switch {
	case r.Link != "":
		ns, p, f, ok := parseLink(r.Link)
		if !ok {
			return errNotFound
		}
		frag = f
		d, err = z.findPath(ns, p)
	case r.Path != "":
		ns, p, ok := splitKey(r.Path)
		if !ok {
			return errNotFound
		}
		d, err = z.findPath(ns, p)
	default:
		d, err = z.mainEntry()
	}
	if err != nil {
		return err
	}
	if d, err = z.resolve(d); err != nil {
		return err
	}
	return a.sendArticle(ctx, r, b, z, d, frag, start)
}

func (a *app) sendArticle(ctx context.Context, r request, b book, z *zimFile, d *dirent, frag string, start time.Time) error {
	data, mime, err := z.content(d)
	if err != nil {
		return err
	}
	title := d.title()
	var blocks []block
	var refs []imageRef
	if strings.HasPrefix(mime, "text/html") {
		doc, err := html.Parse(bytes.NewReader(data))
		if err != nil {
			return err
		}
		if t := documentTitle(doc); d.Title == "" && t != "" {
			title = t
		}
		links := linkResolver{newScheme: z.newNamespaces(), ns: d.Namespace, path: d.Path}
		blocks, refs = articleToBlocks(doc, links, title)
	} else if strings.HasPrefix(mime, "text/") {
		w := &blockWriter{seen: map[string]int{}}
		w.emit(kindCode, string(data[:min(len(data), maxDocBytes)]), 0)
		blocks = w.blocks
	} else {
		blocks = []block{{Kind: kindMeta, Text: "Ce contenu (" + escapeText(mime) + ") ne se lit pas ici."}}
	}
	if r.ImgW > 0 && r.ImgH > 0 {
		blocks = placeImages(z, blocks, refs, r.ImgW, r.ImgH)
	} else {
		blocks = withoutImages(blocks)
	}
	if len(blocks) == 0 {
		blocks = []block{{Kind: kindMeta, Text: "(Article vide.)"}}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	a.images.reset(z, r.Req, refs, blocks)
	key := entryKey(d)
	if err := a.history.add(visit{Book: b.ID, Path: key, Title: title, Source: b.Short}); err != nil {
		log.Printf("history: %v", err)
	}
	prepared := time.Since(start)
	err = a.sendDoc(ctx, r.Req, blocks, docEvent{
		Book: b.ID, Path: key, Title: title, Source: b.Short, Frag: frag,
		Bookmarked: a.bookmarks.has(b.ID, key), Battery: batteryLevel(),
	})
	log.Printf("article %s %s: %d blocks, %d images, prepared in %v, sent in %v", b.ID, key, len(blocks), len(refs),
		prepared.Round(time.Millisecond), time.Since(start).Round(time.Millisecond))
	return err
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

// blockCost estimates the JSON size of a block: escaping at most doubles
// the text, plus the field names and numbers.
func blockCost(b block) int {
	return 2*(len(b.Text)+len(b.Anchors)) + 64
}

// sendDoc streams blocks in slices; head fills the first one.
func (a *app) sendDoc(ctx context.Context, req int, blocks []block, head docEvent) error {
	start := 0
	for seq := 0; ; seq++ {
		limit := docChunkBytes
		if seq == 0 {
			limit = firstChunkBytes
		}
		end, size := start, 0
		for end < len(blocks) && (end == start || size+blockCost(blocks[end]) <= limit) {
			size += blockCost(blocks[end])
			end++
		}
		ev := docEvent{Ev: "doc", Req: req, Seq: seq, Last: end >= len(blocks), Blocks: blocks[start:end]}
		if seq == 0 {
			head.Ev, head.Req, head.Seq, head.Last, head.Blocks = ev.Ev, ev.Req, ev.Seq, ev.Last, ev.Blocks
			ev = head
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

// random opens a random article of one book, or of any book weighted by
// its number of articles.
func (a *app) random(ctx context.Context, r request) error {
	start := time.Now()
	var candidates []book
	for _, b := range a.lib.list() {
		if b.Error == "" && (r.Book == "" || b.ID == r.Book) && b.Articles > 0 {
			candidates = append(candidates, b)
		}
	}
	if len(candidates) == 0 {
		return errNotFound
	}
	total := 0
	for _, b := range candidates {
		total += b.Articles
	}
	pick := rand.IntN(total)
	chosen := candidates[0]
	for _, b := range candidates {
		if pick < b.Articles {
			chosen = b
			break
		}
		pick -= b.Articles
	}
	z, err := a.lib.open(chosen.ID)
	if err != nil {
		return err
	}
	count := z.titleCount()
	for range 60 {
		d, err := z.titleAt(uint32(rand.IntN(int(count))))
		if err != nil {
			return err
		}
		if !z.isArticle(d) {
			continue
		}
		if d, err = z.resolve(d); err != nil {
			continue
		}
		// Skip the main page and tiny technical pages.
		if z.mainPage != noEntry && d.Index == z.mainPage {
			continue
		}
		r.Book = chosen.ID
		return a.sendArticle(ctx, r, chosen, z, d, "", start)
	}
	return errNotFound
}

// search finds articles whose title starts with the query, ignoring case
// and accents where the book has an index, in one book or in all.
func (a *app) search(ctx context.Context, query, bookID string, limit int) ([]result, error) {
	query = strings.TrimSpace(query)
	if limit <= 0 || limit > maxResults {
		limit = maxResults
	}
	if query == "" {
		return []result{}, nil
	}
	var items []result
	for _, b := range a.lib.list() {
		if b.Error != "" || (bookID != "" && b.ID != bookID) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		z, err := a.lib.open(b.ID)
		if err != nil {
			continue
		}
		entries, err := a.bookSearch(b, z, query, limit)
		if err != nil {
			log.Printf("search %s: %v", b.ID, err)
		}
		for _, d := range entries {
			res := result{Book: b.ID, Source: b.Short, Title: d.title(), Path: entryKey(d), key: fold(d.title())}
			if d.isRedirect() {
				if target, err := z.resolve(d); err == nil {
					res.To = target.title()
				}
			}
			items = append(items, res)
		}
	}
	// Exact matches first, articles before redirects to them, then shorter
	// titles, then alphabetical.
	folded := fold(query)
	sort.SliceStable(items, func(i, j int) bool {
		ei, ej := items[i].key == folded, items[j].key == folded
		if ei != ej {
			return ei
		}
		if ri, rj := items[i].To != "", items[j].To != ""; ei && ri != rj {
			return rj
		}
		if len(items[i].key) != len(items[j].key) {
			return len(items[i].key) < len(items[j].key)
		}
		return items[i].key < items[j].key
	})
	if len(items) > limit {
		items = items[:limit]
	}
	if items == nil {
		items = []result{}
	}
	return items, nil
}

// bookSearch searches one book: through its folded index when present,
// else through the title list with the usual capitalisations of the query.
func (a *app) bookSearch(b book, z *zimFile, query string, limit int) ([]*dirent, error) {
	if x := a.lib.foldIndex(b); x != nil {
		ids, err := x.prefix(query, limit)
		var out []*dirent
		for _, id := range ids {
			if d, err := z.entry(id); err == nil {
				out = append(out, d)
			}
		}
		return out, err
	}
	seen := map[uint32]bool{}
	var out []*dirent
	for _, q := range caseVariants(query) {
		entries, err := z.titlePrefix(q, limit)
		if err != nil {
			return out, err
		}
		for _, d := range entries {
			if !seen[d.Index] {
				seen[d.Index] = true
				out = append(out, d)
			}
		}
	}
	return out, nil
}

// caseVariants returns the query as typed, with a capital first letter,
// with every word capitalised, and in lower case.
func caseVariants(q string) []string {
	upperFirst := func(s string) string {
		if s == "" {
			return s
		}
		r := []rune(s)
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		return string(r)
	}
	words := strings.Fields(strings.ToLower(q))
	for i := range words {
		words[i] = upperFirst(words[i])
	}
	variants := []string{q, upperFirst(q), strings.Join(words, " "), strings.ToLower(q)}
	var out []string
	seen := map[string]bool{}
	for _, v := range variants {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// browse lists a page of a book's articles in title order: the folded
// order of its search index when it has one, so that "É" titles sit under
// E, else the archive's own order.
func (a *app) browse(ctx context.Context, r request) error {
	b, ok := a.lib.get(r.Book)
	if !ok {
		return errNotFound
	}
	z, err := a.lib.open(r.Book)
	if err != nil {
		return err
	}
	count := r.Limit
	if count <= 0 || count > maxBrowse {
		count = maxBrowse
	}
	ev := browseEvent{Ev: "browse", Req: r.Req, Book: r.Book, Items: []browseItem{}}
	if x := a.lib.foldIndex(b); x != nil {
		ev.Total = int(x.count)
		ev.Pos = max(0, min(r.Pos, ev.Total))
		if r.Letter != "" {
			if ev.Pos, err = x.position(fold(r.Letter)); err != nil {
				return err
			}
		}
		i := ev.Pos
		for ; i < ev.Total && len(ev.Items) < count; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			rec, err := x.record(uint32(i))
			if err != nil {
				return err
			}
			d, err := z.entry(rec.entry)
			if err != nil {
				return err
			}
			ev.Items = append(ev.Items, browseItem{Title: d.title(), Path: entryKey(d)})
		}
		ev.Next = i
		return a.emit(ev)
	}
	ev.Total = int(z.titleCount())
	ev.Pos = max(0, min(r.Pos, ev.Total))
	if r.Letter != "" {
		if ev.Pos, err = z.titlePosition(r.Letter); err != nil {
			return err
		}
	}
	i := ev.Pos
	for ; i < ev.Total && len(ev.Items) < count; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		d, err := z.titleAt(uint32(i))
		if err != nil {
			return err
		}
		if !z.isArticle(d) {
			continue
		}
		ev.Items = append(ev.Items, browseItem{Title: d.title(), Path: entryKey(d)})
	}
	ev.Next = i
	return a.emit(ev)
}

// batteryLevel returns the charge in percent, -1 when unknown.
func batteryLevel() int {
	paths, _ := filepath.Glob("/sys/class/power_supply/*/capacity")
	for _, p := range paths {
		typ, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "type"))
		if strings.TrimSpace(string(typ)) != "Battery" {
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var v int
		if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &v); err == nil {
			return v
		}
	}
	return -1
}
