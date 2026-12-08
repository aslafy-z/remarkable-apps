package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	requestTimeout = 45 * time.Second
	// Text bytes per "doc" message. JSON escaping at most doubles them,
	// which stays well under maxRecordLength.
	docChunkBytes = 24 << 10
	defaultPer    = 12
	maxPer        = 40
)

// request is a message from the frontend. Req is echoed in every answer so
// that the frontend can drop answers to requests it has moved on from.
type request struct {
	Op  string `json:"op"`
	Req int    `json:"req"`

	// list: List is inbox, pulls, issues, repos or explore; Filter narrows
	// it (see inbox, searchQuery, repos and explore), Query is the text of
	// an explore search, a language, a login, a topic, a collection, a
	// star list id or owner/repo (see explore). release: Query is the tag.
	// Page counts from 1. State is open or closed for issues and pull
	// requests.
	List   string `json:"list"`
	Filter string `json:"filter"`
	Page   int    `json:"page"`
	Per    int    `json:"per"`
	State  string `json:"state"`
	Query  string `json:"query"`

	// Repo is owner/name.
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	// Box an image may take in a document, in pixels.
	ImgW int `json:"imgW"`
	ImgH int `json:"imgH"`

	// act: Action is comment, approve, request (changes), close, reopen,
	// merge, read, done or readall. Thread is a notification thread id.
	Action string `json:"action"`
	Body   string `json:"body"`
	Method string `json:"method"`
	Thread string `json:"thread"`
	// Kind (pr or issue) and Title of the target, kept with the text
	// when a comment or review becomes a draft.
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// The pull request's head commit as read (see threadHead.HeadOid) and
	// when it was read, Unix seconds.
	Commit string `json:"commit"`
	ReadAt int64  `json:"readAt"`
	// The pull request can be reviewed: a comment draft may become a
	// review later.
	CanReview bool `json:"canReview"`

	// home: the frontend's Recent entries, to mark which are stored
	// when the page is replayed offline.
	Refs []docRef `json:"refs"`
	// prep: start only when the pack is older than packMaxAge.
	Auto bool `json:"auto"`
	// saveDraft: the draft, with an ID to replace one. deleteDraft and
	// sendDraft: ID.
	Draft *draft `json:"draft"`
	ID    string `json:"id"`
	// network: turn the offline switch on or off.
	Offline bool `json:"offline"`
	// bookmark: the row to keep (On) or let go.
	Item *row `json:"item"`
	On   bool `json:"on"`
}

// docRef names what a row of the frontend opens.
type docRef struct {
	Key    string `json:"key"`
	Type   string `json:"type"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
}

// networkEvent reports the offline switch.
type networkEvent struct {
	Ev      string `json:"ev"`
	Offline bool   `json:"offline"`
}

// setOffline turns the offline switch on or off.
func (a *app) setOffline(on bool) error {
	path := a.gh.offlineFile
	if path == "" {
		return errors.New("no offline switch")
	}
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, nil, 0o600)
}

type readyEvent struct {
	Ev string `json:"ev"`
}

type doneEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Action  string `json:"action"`
	Message string `json:"message"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Op      string `json:"op"`
	Message string `json:"message"`
	// Code is auth, notfound, ratelimit, network or api.
	Code string `json:"code,omitempty"`
}

type app struct {
	gh     *github
	store  *store
	images *imageStore
	// Last good answers of read requests; nil disables the cache and the
	// offline pack.
	cache  *viewCache
	drafts *draftStore
	// Signets and Historique, see saved.go.
	bookmarks, history *savedStore
	prep               prefetcher
	// A draft is being sent; one at a time, see sendDraft.
	sending bool
	// A frontend is attached: progress events are only sent then.
	attached bool
	// emit delivers one event to the frontend.
	emit func(v any) error

	mu sync.Mutex
	// One request in flight per slot, see slotOf.
	cancels map[string]context.CancelFunc

	cursorMu sync.Mutex
	// See cursorPage.
	cursors map[string]string
}

func newApp(gh *github, st *store) *app {
	a := &app{gh: gh, store: st, images: newImageStore(), cancels: map[string]context.CancelFunc{},
		drafts:    &draftStore{path: filepath.Join(st.dir, "drafts.json")},
		bookmarks: &savedStore{path: filepath.Join(st.dir, "bookmarks.json"), max: maxBookmarks},
		history:   &savedStore{path: filepath.Join(st.dir, "history.json"), max: maxHistory}}
	gh.token = st.token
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

// slotOf groups the operations that replace each other on screen: a new
// document makes the previous one pointless, but must not cancel the list
// behind it or an action being sent.
func slotOf(op string) string {
	switch op {
	case "login", "cancelLogin":
		return "auth"
	case "thread", "files", "repo", "release":
		return "doc"
	}
	return op
}

// handle starts a request in the background, cancelling the one of the
// same slot still running.
func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("bad request: %v", err)
		return
	}
	switch r.Op {
	case "prep", "cancelPrep", "prepStatus":
		a.prepOp(r)
		return
	case "sendDraft":
		a.startSendDraft(r)
		return
	}
	slot := slotOf(r.Op)
	timeout := requestTimeout
	if slot == "auth" {
		// The device code lives 15 minutes.
		timeout = 20 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	a.mu.Lock()
	if previous := a.cancels[slot]; previous != nil {
		previous()
	}
	a.cancels[slot] = cancel
	a.mu.Unlock()
	go func() {
		defer cancel()
		if err := a.run(ctx, r); err != nil && ctx.Err() != context.Canceled {
			code, message := describeError(err)
			a.emit(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: message, Code: code})
		}
	}()
}

// cancelAll stops every request, when the frontend went away. A prefetch
// of the offline pack keeps running.
func (a *app) cancelAll() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for slot, cancel := range a.cancels {
		cancel()
		delete(a.cancels, slot)
	}
}

func (a *app) run(ctx context.Context, r request) error {
	switch r.Op {
	case "start":
		a.emit(networkEvent{Ev: "network", Offline: a.gh.forcedOffline()})
		return a.emit(a.authState())
	case "network":
		if err := a.setOffline(r.Offline); err != nil {
			return err
		}
		return a.emit(networkEvent{Ev: "network", Offline: a.gh.forcedOffline()})
	case "login":
		ev := a.deviceLogin(ctx)
		if ctx.Err() == context.Canceled {
			return nil
		}
		return a.emit(ev)
	case "cancelLogin":
		return a.emit(a.authState())
	case "logout":
		// A prefetch still writing would recreate the pack after it is
		// removed.
		a.stopPrep()
		if err := a.store.clear(); err != nil {
			return err
		}
		if a.cache != nil {
			if err := a.cache.clear(); err != nil {
				log.Printf("cache: %v", err)
			}
		}
		return a.emit(authEvent{Ev: "auth", State: "none", Message: "Signed out. The token stays valid on GitHub until you revoke it there."})
	case "home":
		return a.runCached(ctx, r, a.home)
	case "list":
		return a.runCached(ctx, r, a.list)
	case "thread":
		return a.runCached(ctx, r, a.thread)
	case "files":
		return a.runCached(ctx, r, a.files)
	case "repo":
		return a.runCached(ctx, r, a.repo)
	case "release":
		return a.runCached(ctx, r, a.release)
	case "bookmark":
		return a.setBookmark(r)
	case "bookmarks":
		return a.emit(a.bookmarksEvent(r.Req))
	case "act":
		return a.act(ctx, r)
	case "drafts", "draft", "saveDraft", "deleteDraft":
		return a.runDrafts(ctx, r)
	}
	log.Printf("unknown op %q", r.Op)
	return nil
}

// authState reports the stored sign-in without asking GitHub: the first
// request that fails with code "auth" sends the frontend back to sign-in.
func (a *app) authState() authEvent {
	if c := a.store.load(); c != nil {
		return authEvent{Ev: "auth", State: "ok", Login: c.Login}
	}
	ev := authEvent{Ev: "auth", State: "none"}
	if a.store.clientID() == "" {
		ev.NoClient = true
		ev.Message = "No OAuth App is configured. Run \"mise run client-id\" on the computer."
	}
	return ev
}

// sendDoc sends a document in slices that each fit in one socket record.
// The head goes with the first slice.
func (a *app) sendDoc(ctx context.Context, req int, head any, blocks []block) error {
	seq, size, start := 0, 0, 0
	flush := func(end int, last bool) error {
		ev := docEvent{Ev: "doc", Req: req, Seq: seq, Last: last, Blocks: blocks[start:end]}
		if seq == 0 {
			ev.Head = head
		}
		if ev.Blocks == nil {
			ev.Blocks = []block{}
		}
		seq++
		start, size = end, 0
		if ctx.Err() != nil {
			return nil
		}
		return a.emitView(ctx, ev)
	}
	for i, b := range blocks {
		if size > 0 && size+len(b.Text) > docChunkBytes {
			if err := flush(i, false); err != nil {
				return err
			}
		}
		size += len(b.Text) + 32
	}
	return flush(len(blocks), true)
}

// docEvent carries one slice of the blocks of an issue, a pull request, a
// diff or a README. Head describes the object and comes with the first
// slice only.
type docEvent struct {
	Ev     string  `json:"ev"`
	Req    int     `json:"req"`
	Seq    int     `json:"seq"`
	Last   bool    `json:"last"`
	Head   any     `json:"head,omitempty"`
	Blocks []block `json:"blocks"`
	// Offline marks an answer read from the cache; SyncedAt is when GitHub
	// sent it, in Unix seconds.
	Offline  bool  `json:"offline"`
	SyncedAt int64 `json:"syncedAt,omitempty"`
}
