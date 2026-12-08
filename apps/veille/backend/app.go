package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// A refresh starts when a window opens and the last one is older than
	// this, and runs every refreshEvery while a window stays open.
	refreshAfter = 30 * time.Minute
	refreshEvery = time.Hour
	// Feeds fetched at once. The tablet has two cores and a shared link.
	feedWorkers = 6
	// Pool window: stories older than this are dropped.
	poolMaxAge = 4 * 24 * time.Hour
	// Stories per section list.
	maxListRows = 120
	// Text bytes per "doc" message, see docEvent.
	docChunkBytes = 24 << 10
	requestTimeout = 45 * time.Second
	imagesTimeout  = 4 * time.Minute
)

// app is the backend state shared by the socket loop, requests and the
// background refresh.
type app struct {
	paths paths
	http  *http.Client
	ep    endpoints
	base  []source
	llm   *summarizer
	// emit delivers one event to the frontend; nil in the cli.
	emit func(v any) error
	now  func() time.Time

	mu       sync.Mutex
	cfg      sourceConfig
	feeds    map[string]*feedState
	votes    map[string][]rawItem
	voteErr  map[string]string
	pool     map[string]*story
	ed       edition
	fb       *feedback
	reads    map[string]time.Time
	saved    []savedStory
	lastSync time.Time
	offline  bool
	attached bool
	// Image box of the reader, from the latest request that carried one.
	imgW, imgH int

	// Background jobs.
	syncing    bool
	syncDone   int
	syncTotal  int
	prefetching bool
	preDone    int
	preTotal   int
	mining     bool
	mineMsg    string
	lastError  string

	cancel context.CancelFunc
	ticker *time.Ticker

	// Ranking of the discovery candidates, loaded once.
	mineMu sync.Mutex
	rank   *ranking
}

func newApp(p paths) *app {
	a := &app{paths: p, ep: defaultEndpoints, now: time.Now, feeds: map[string]*feedState{},
		votes: map[string][]rawItem{}, voteErr: map[string]string{}, pool: map[string]*story{},
		reads: map[string]time.Time{}, imgW: 1064, imgH: 1600}
	a.http = newHTTPClient(false, p.data("proxy"))
	a.base, _ = parseOPML(baseOPML)
	a.llm = newSummarizer(p.KeyFile, p.data("llm.json"), a.http)
	a.load()
	return a
}

// load reads the state files; missing files leave defaults.
func (a *app) load() {
	readJSONFile(a.paths.data("sources.json"), &a.cfg)
	a.cfg.init()
	a.fb = newFeedback()
	if readJSONFile(a.paths.data("feedback.json"), a.fb) {
		f := newFeedback()
		for k, v := range a.fb.Sections {
			f.Sections[k] = v
		}
		for k, v := range a.fb.Sources {
			f.Sources[k] = v
		}
		for k, v := range a.fb.Topics {
			f.Topics[k] = v
		}
		for k, v := range a.fb.Hidden {
			f.Hidden[k] = v
		}
		for k, v := range a.fb.Marks {
			f.Marks[k] = v
		}
		a.fb = f
	}
	readJSONFile(a.paths.data("reads.json"), &a.reads)
	if a.reads == nil {
		a.reads = map[string]time.Time{}
	}
	readJSONFile(a.paths.data("saved.json"), &a.saved)
	readJSONFile(a.paths.cache("feeds.json"), &a.feeds)
	if a.feeds == nil {
		a.feeds = map[string]*feedState{}
	}
	readJSONFile(a.paths.cache("votes.json"), &a.votes)
	if a.votes == nil {
		a.votes = map[string][]rawItem{}
	}
	var pool []*story
	readJSONFile(a.paths.cache("pool.json"), &pool)
	for _, s := range pool {
		a.pool[s.ID] = s
	}
	readJSONFile(a.paths.cache("edition.json"), &a.ed)
	var meta struct {
		LastSync time.Time `json:"lastSync"`
		Offline  bool      `json:"offline"`
		ImgW     int       `json:"imgW"`
		ImgH     int       `json:"imgH"`
	}
	if readJSONFile(a.paths.cache("meta.json"), &meta) {
		a.lastSync, a.offline = meta.LastSync, meta.Offline
		if meta.ImgW > 0 && meta.ImgH > 0 {
			a.imgW, a.imgH = meta.ImgW, meta.ImgH
		}
	}
}

func (a *app) saveMetaLocked() {
	_ = writeJSONFile(a.paths.cache("meta.json"), map[string]any{"lastSync": a.lastSync, "offline": a.offline,
		"imgW": a.imgW, "imgH": a.imgH})
}

func (a *app) saveUserLocked() {
	_ = writeJSONFile(a.paths.data("sources.json"), a.cfg)
	_ = writeJSONFile(a.paths.data("feedback.json"), a.fb)
	_ = writeJSONFile(a.paths.data("reads.json"), a.reads)
	_ = writeJSONFile(a.paths.data("saved.json"), a.saved)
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

// send delivers an answer to a request.
func (a *app) send(v any) {
	if a.emit == nil {
		return
	}
	if err := a.emit(v); err != nil {
		log.Printf("send: %v", err)
	}
}

// side delivers an event that answers no request, only while a frontend
// is attached: with no reader on AppLoad's side, events could fill the
// socket buffer and block every later send.
func (a *app) side(v any) {
	a.mu.Lock()
	attached := a.attached
	a.mu.Unlock()
	if attached {
		a.send(v)
	}
}

// frontendAppeared is called on AppLoad's -2: a window opened. It answers
// "ready", refreshes when the last refresh is old, and starts the hourly
// refresh while a window stays open.
func (a *app) frontendAppeared() {
	a.mu.Lock()
	a.attached = true
	due := a.now().Sub(a.lastSync) > refreshAfter
	if a.ticker == nil {
		a.ticker = time.NewTicker(refreshEvery)
		go func(t *time.Ticker) {
			for range t.C {
				a.mu.Lock()
				attached := a.attached
				a.mu.Unlock()
				if attached {
					a.startRefresh()
				}
			}
		}(a.ticker)
	}
	a.mu.Unlock()
	a.send(map[string]any{"ev": "ready"})
	if due {
		a.startRefresh()
	}
}

func (a *app) frontendGone() {
	a.mu.Lock()
	a.attached = false
	a.mu.Unlock()
	a.cancelCurrent()
}

func (a *app) cancelCurrent() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.mu.Unlock()
}

// request is a message from the frontend. Req is echoed in the answers so
// that the frontend can drop answers to a request it has moved on from.
type request struct {
	Op      string `json:"op"`
	Req     int    `json:"req"`
	ID      string `json:"id"`
	Section string `json:"section"`
	Site    string `json:"site"`
	Kind    string `json:"kind"`
	Feed    string `json:"feed"`
	Tier    int    `json:"tier"`
	On      bool   `json:"on"`
	ImgW    int    `json:"imgw"`
	ImgH    int    `json:"imgh"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Message string `json:"message"`
}

func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("bad request: %v", err)
		return
	}
	switch r.Op {
	case "edition":
		a.send(a.editionEvent(r.Req))
		a.send(a.statusEvent())
	case "section":
		a.send(a.listEvent(r.Req, r.Section))
	case "saved":
		a.send(a.listEvent(r.Req, "saved"))
	case "status":
		a.send(a.statusEvent())
	case "refresh":
		a.startRefresh()
		a.send(a.statusEvent())
	case "prefetch":
		go a.prefetch(context.Background())
	case "article", "discussion":
		a.cancelCurrent()
		ctx, cancel := context.WithCancel(context.Background())
		a.mu.Lock()
		a.cancel = cancel
		if r.ImgW > 0 && r.ImgH > 0 {
			a.imgW, a.imgH = r.ImgW, r.ImgH
			a.saveMetaLocked()
		}
		a.mu.Unlock()
		go func() {
			var err error
			if r.Op == "article" {
				err = a.article(ctx, r)
			} else {
				err = a.discussion(ctx, r)
			}
			if err != nil && ctx.Err() == nil {
				a.send(errorEvent{Ev: "error", Req: r.Req, Message: friendlyError(err)})
			}
		}()
	case "feedback":
		a.setFeedback(r)
	case "save":
		a.setSaved(r.ID, r.On)
	case "read":
		a.setRead(r.ID, r.On)
	case "discover":
		a.send(a.discoverEvent(r.Req))
	case "sources":
		a.send(a.sourcesEvent(r.Req))
	case "addSource":
		go a.addSource(r)
	case "sourceSet":
		a.setSource(r)
		a.send(a.sourcesEvent(r.Req))
	case "mine":
		go a.runMine(context.Background())
	default:
		log.Printf("unknown op %q", r.Op)
	}
}

// storyByID finds a story in the pool or in "À lire".
func (a *app) storyByIDLocked(id string) *story {
	if s := a.pool[id]; s != nil {
		return s
	}
	for _, sv := range a.saved {
		if sv.Story.ID == id {
			return sv.Story
		}
	}
	return nil
}

// row is a story as the lists show it.
type row struct {
	ID      string   `json:"id"`
	Title   string   `json:"t"`
	URL     string   `json:"u"`
	Source  string   `json:"src"`
	Section string   `json:"sec"`
	Why     string   `json:"why,omitempty"`
	Excerpt string   `json:"ex,omitempty"`
	Brief   []string `json:"brief,omitempty"`
	HN      int      `json:"hn,omitempty"`
	Lob     int      `json:"lob,omitempty"`
	GH      int      `json:"gh,omitempty"`
	Papers  int      `json:"pp,omitempty"`
	NSrc    int      `json:"n"`
	HNID    string   `json:"hnId,omitempty"`
	HNCom   int      `json:"hnCom,omitempty"`
	LobID   string   `json:"lobId,omitempty"`
	LobCom  int      `json:"lobCom,omitempty"`
	Read    bool     `json:"read,omitempty"`
	Saved   bool     `json:"saved,omitempty"`
	Mark    string   `json:"mark,omitempty"`
	Hidden  bool     `json:"hidden,omitempty"`
	// "ok", "fail", "" (not stored).
	Stored  string   `json:"stored,omitempty"`
	Pub     int64    `json:"pub"`
	Score   int      `json:"score"`
	Topics  []string `json:"topics,omitempty"`
	HideKey string   `json:"hideKey"`
	SavedAt int64    `json:"savedAt,omitempty"`
}

func (a *app) rowLocked(s *story, withBrief bool) row {
	r := row{ID: s.ID, Title: s.Title, URL: s.URL, Source: sourceLabel(s), Section: s.Section,
		Pub: s.Published.Unix(), Score: int(s.Score + 0.5), Topics: s.Topics, HideKey: hideKey(s)}
	r.HN, r.Lob, r.GH, r.Papers, r.NSrc = badges(s)
	for _, sig := range s.Signals {
		switch sig.Kind {
		case kindHN:
			r.HNID, r.HNCom = sig.DiscussID, sig.Comments
		case kindLobsters:
			r.LobID, r.LobCom = sig.DiscussID, sig.Comments
		}
	}
	if n, ok := a.llm.noteFor(s); ok {
		r.Why = n.Why
		if withBrief {
			r.Brief = n.Brief
		}
	}
	if r.Why == "" {
		r.Excerpt = truncateRunes(s.Summary, 160)
	}
	_, r.Read = a.reads[s.ID]
	for _, sv := range a.saved {
		if sv.Story.ID == s.ID {
			r.Saved, r.SavedAt = true, sv.At.Unix()
		}
	}
	if m, ok := a.fb.Marks[s.ID]; ok {
		r.Mark = m.Kind
	}
	r.Hidden = a.fb.hidden(s)
	r.Stored = a.storedState(s.ID)
	return r
}

type listEvent struct {
	Ev       string         `json:"ev"`
	Req      int            `json:"req"`
	Section  string         `json:"section"`
	Date     string         `json:"date,omitempty"`
	BuiltAt  int64          `json:"builtAt,omitempty"`
	SyncedAt int64          `json:"syncedAt"`
	Offline  bool           `json:"offline"`
	LLM      bool           `json:"llm"`
	Stories  []row          `json:"stories"`
	Counts   map[string]int `json:"counts,omitempty"`
}

func (a *app) editionEvent(req int) listEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	ev := listEvent{Ev: "edition", Req: req, Section: "une", Date: a.ed.Date, BuiltAt: a.ed.BuiltAt.Unix(),
		SyncedAt: a.lastSync.Unix(), Offline: a.offline, LLM: a.llm.enabled(), Counts: map[string]int{}}
	for _, id := range a.ed.IDs {
		if s := a.storyByIDLocked(id); s != nil {
			ev.Stories = append(ev.Stories, a.rowLocked(s, true))
		}
	}
	if ev.Stories == nil {
		ev.Stories = []row{}
	}
	for _, s := range a.pool {
		if now.Sub(s.Published).Hours() <= sectionListAgeH && s.Section != "" {
			ev.Counts[s.Section]++
		}
	}
	return ev
}

func (a *app) listEvent(req int, section string) listEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	ev := listEvent{Ev: "list", Req: req, Section: section, SyncedAt: a.lastSync.Unix(), Offline: a.offline,
		LLM: a.llm.enabled(), Stories: []row{}}
	if section == "saved" {
		list := append([]savedStory(nil), a.saved...)
		sort.SliceStable(list, func(i, j int) bool { return list[i].At.After(list[j].At) })
		for _, sv := range list {
			ev.Stories = append(ev.Stories, a.rowLocked(sv.Story, false))
		}
		return ev
	}
	var pool []*story
	for _, s := range a.pool {
		pool = append(pool, s)
	}
	for i, s := range sectionStories(pool, section, a.fb, a.now()) {
		if i >= maxListRows {
			break
		}
		ev.Stories = append(ev.Stories, a.rowLocked(s, false))
	}
	return ev
}

// storyEvent reports a change of one story's state.
func (a *app) storyEvent(id string) map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.storyByIDLocked(id)
	if s == nil {
		return map[string]any{"ev": "story", "id": id}
	}
	return map[string]any{"ev": "story", "id": id, "row": a.rowLocked(s, true)}
}

func (a *app) setFeedback(r request) {
	a.mu.Lock()
	s := a.storyByIDLocked(r.ID)
	if s == nil {
		a.mu.Unlock()
		return
	}
	kind := r.Kind
	if kind != "more" && kind != "less" && kind != "hide" {
		kind = ""
	}
	a.fb.apply(s, kind, a.now())
	a.saveUserLocked()
	a.mu.Unlock()
	a.send(a.storyEvent(r.ID))
}

func (a *app) setRead(id string, on bool) {
	a.mu.Lock()
	if on {
		a.reads[id] = a.now()
	} else {
		delete(a.reads, id)
	}
	for k, t := range a.reads {
		if a.now().Sub(t) > 30*24*time.Hour {
			delete(a.reads, k)
		}
	}
	a.saveUserLocked()
	a.mu.Unlock()
	a.send(a.storyEvent(id))
}

// setSaved adds a story to "À lire" or removes it. A saved story is
// stored for offline reading in the background.
func (a *app) setSaved(id string, on bool) {
	a.mu.Lock()
	s := a.storyByIDLocked(id)
	kept := a.saved[:0]
	for _, sv := range a.saved {
		if sv.Story.ID != id {
			kept = append(kept, sv)
		}
	}
	a.saved = kept
	if on && s != nil {
		a.saved = append(a.saved, savedStory{Story: s, At: a.now()})
	}
	a.saveUserLocked()
	w, h := a.imgW, a.imgH
	a.mu.Unlock()
	a.send(a.storyEvent(id))
	if on && s != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), imagesTimeout)
			defer cancel()
			a.storeStory(ctx, s, w, h)
			a.side(a.storyEvent(id))
		}()
	}
}

type statusEvent struct {
	Ev          string       `json:"ev"`
	Syncing     bool         `json:"syncing"`
	SyncDone    int          `json:"syncDone"`
	SyncTotal   int          `json:"syncTotal"`
	LastSync    int64        `json:"lastSync"`
	Offline     bool         `json:"offline"`
	Sources     int          `json:"sources"`
	SourcesOK   int          `json:"sourcesOk"`
	Failed      []failedFeed `json:"failed"`
	VoteErrors  []string     `json:"voteErrors,omitempty"`
	Prefetching bool         `json:"prefetching"`
	PreDone     int          `json:"preDone"`
	PreTotal    int          `json:"preTotal"`
	UneStored   int          `json:"uneStored"`
	UneTotal    int          `json:"uneTotal"`
	SavedStored int          `json:"savedStored"`
	SavedTotal  int          `json:"savedTotal"`
	DiscStored  int          `json:"discStored"`
	DiscTotal   int          `json:"discTotal"`
	CacheBytes  int64        `json:"cacheBytes"`
	LLM         bool         `json:"llm"`
	LLMIn       int          `json:"llmIn"`
	LLMOut      int          `json:"llmOut"`
	LLMInMax    int          `json:"llmInMax"`
	LLMOutMax   int          `json:"llmOutMax"`
	LLMCalls    int          `json:"llmCalls"`
	LLMNotes    int          `json:"llmNotes"`
	LLMError    string       `json:"llmError,omitempty"`
	Mining      bool         `json:"mining"`
	MineMsg     string       `json:"mineMsg,omitempty"`
	LastError   string       `json:"lastError,omitempty"`
}

type failedFeed struct {
	Name  string `json:"name"`
	Feed  string `json:"feed"`
	Error string `json:"error"`
	Since int64  `json:"since"`
}

func (a *app) statusEvent() statusEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	ev := statusEvent{Ev: "status", Syncing: a.syncing, SyncDone: a.syncDone, SyncTotal: a.syncTotal,
		LastSync: a.lastSync.Unix(), Offline: a.offline, Prefetching: a.prefetching, PreDone: a.preDone,
		PreTotal: a.preTotal, Mining: a.mining, MineMsg: a.mineMsg, LastError: a.lastError, Failed: []failedFeed{},
		LLMInMax: llmDailyInput, LLMOutMax: llmDailyOutput}
	for _, s := range a.cfg.active(a.base) {
		ev.Sources++
		fs := a.feeds[s.Feed]
		if fs == nil {
			continue
		}
		if fs.Error == "" {
			ev.SourcesOK++
		} else {
			ev.Failed = append(ev.Failed, failedFeed{Name: s.Name, Feed: s.Feed, Error: fs.Error, Since: fs.ErrorSince.Unix()})
		}
	}
	sort.Slice(ev.Failed, func(i, j int) bool { return ev.Failed[i].Since < ev.Failed[j].Since })
	for k, e := range a.voteErr {
		if e != "" {
			ev.VoteErrors = append(ev.VoteErrors, k+" : "+e)
		}
	}
	sort.Strings(ev.VoteErrors)
	for _, id := range a.ed.IDs {
		ev.UneTotal++
		if a.storedState(id) == "ok" {
			ev.UneStored++
		}
		if s := a.storyByIDLocked(id); s != nil {
			for _, sig := range s.Signals {
				if (sig.Kind == kindHN || sig.Kind == kindLobsters) && sig.DiscussID != "" {
					ev.DiscTotal++
					if fileExists(a.paths.docDir(id) + "/" + sig.Kind + ".json") {
						ev.DiscStored++
					}
				}
			}
		}
	}
	for _, sv := range a.saved {
		ev.SavedTotal++
		if a.storedState(sv.Story.ID) == "ok" {
			ev.SavedStored++
		}
	}
	ev.CacheBytes = dirSize(a.paths.cache("docs"))
	ev.LLM = a.llm.enabled()
	ev.LLMIn, ev.LLMOut, ev.LLMCalls, ev.LLMError = a.llm.usage(a.now())
	for _, id := range a.ed.IDs {
		if s := a.storyByIDLocked(id); s != nil {
			if _, ok := a.llm.noteFor(s); ok {
				ev.LLMNotes++
			}
		}
	}
	return ev
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func dirSize(dir string) int64 {
	var total int64
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		if e.IsDir() {
			total += dirSize(dir + "/" + e.Name())
			continue
		}
		if info, err := e.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

// hostOfFeed returns the site key of a feed address, for "followed".
func followedSites(list []source) map[string]bool {
	out := map[string]bool{}
	for _, s := range list {
		out[siteKey(s.Feed)] = true
		if s.Site != "" {
			out[siteKey(s.Site)] = true
		}
		// feeds.example.com and example.com are the same site.
		k := siteKey(s.Feed)
		for _, p := range []string{"feeds.", "feed.", "rss.", "blog."} {
			if strings.HasPrefix(k, p) {
				out[strings.TrimPrefix(k, p)] = true
			}
		}
	}
	return out
}
