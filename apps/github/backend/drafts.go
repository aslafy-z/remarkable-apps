package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Drafts are comments and reviews written while GitHub was out of reach.
// They are only ever sent by sendDraft, which the frontend calls from a
// confirmation naming the target; nothing sends them on its own. They hold
// the user's text and no credentials, and stay at sign-out.

// draft is one comment or review waiting to be sent.
type draft struct {
	ID     string `json:"id"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	// Kind is pr or issue.
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Action is comment, approve or request (changes), as in act.
	Action string `json:"action"`
	Body   string `json:"body"`
	// The account it was written under; another account cannot send it.
	Login string `json:"login"`
	// The pull request can be reviewed (someone else opened it).
	CanReview bool `json:"canReview,omitempty"`
	// Head commit when the pull request was read, and when: a review
	// applies to that commit, not to what was pushed since.
	Commit  string `json:"commit,omitempty"`
	ReadAt  int64  `json:"readAt,omitempty"`
	Created int64  `json:"created"`
	Updated int64  `json:"updated"`
	// A send failed after the request may have reached GitHub.
	Uncertain bool `json:"uncertain,omitempty"`
	// List entries carry an excerpt of the body; Long says it is cut.
	Long bool `json:"long,omitempty"`
}

// Largest draft body, and the excerpts sent in lists: the list goes in
// one socket record (maxRecordLength, 120 kB); 100 entries of at most
// about 600 bytes each fit.
const (
	maxDraftBody   = 16 << 10
	draftExcerpt   = 300
	titleExcerpt   = 120
	maxDraftsShown = 100
)

// draftStore keeps the drafts in one JSON file, readable by root only.
type draftStore struct {
	path string
	mu   sync.Mutex
}

func (d *draftStore) read() ([]draft, error) {
	data, err := os.ReadFile(d.path)
	if errors.Is(err, os.ErrNotExist) {
		return []draft{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []draft
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("drafts file: %w", err)
	}
	return items, nil
}

func (d *draftStore) write(items []draft) error {
	if err := os.MkdirAll(filepath.Dir(d.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	tmp := d.path + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, d.path)
}

// list returns the drafts, most recently changed first.
func (d *draftStore) list() ([]draft, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	items, err := d.read()
	sort.SliceStable(items, func(i, j int) bool { return items[i].Updated > items[j].Updated })
	return items, err
}

func (d *draftStore) get(id string) (draft, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	items, err := d.read()
	for _, it := range items {
		if it.ID == id {
			return it, true, nil
		}
	}
	return draft{}, false, err
}

// put adds a draft, or replaces the one with the same id, and returns it
// as stored.
func (d *draftStore) put(dr draft) (draft, error) {
	if err := dr.check(); err != nil {
		return draft{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	items, err := d.read()
	if err != nil {
		return draft{}, err
	}
	now := time.Now().Unix()
	dr.Updated = now
	for i, it := range items {
		if dr.ID != "" && it.ID == dr.ID {
			dr.Created = it.Created
			items[i] = dr
			return dr, d.write(items)
		}
	}
	if dr.ID == "" {
		var b [6]byte
		rand.Read(b[:])
		dr.ID = hex.EncodeToString(b[:])
	}
	dr.Created = now
	return dr, d.write(append(items, dr))
}

func (d *draftStore) remove(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	items, err := d.read()
	if err != nil {
		return err
	}
	kept := items[:0]
	for _, it := range items {
		if it.ID != id {
			kept = append(kept, it)
		}
	}
	return d.write(kept)
}

func (dr draft) check() error {
	if _, _, err := splitRepo(dr.Repo); err != nil || dr.Number <= 0 {
		return errors.New("a draft needs a pull request or an issue")
	}
	switch dr.Action {
	case "comment":
	case "approve", "request":
		if dr.Kind != "pr" {
			return errors.New("only a pull request takes a review")
		}
	default:
		return fmt.Errorf("unknown draft action %q", dr.Action)
	}
	if dr.Action != "approve" && strings.TrimSpace(dr.Body) == "" {
		return errors.New("the draft is empty")
	}
	if len(dr.Body) > maxDraftBody {
		return fmt.Errorf("the draft is longer than %d kB", maxDraftBody>>10)
	}
	return nil
}

// excerpt cuts a draft's body and title for a list.
func (dr draft) excerpt() draft {
	if len(dr.Body) > draftExcerpt {
		dr.Body, dr.Long = cutUTF8(dr.Body, draftExcerpt), true
	}
	dr.Title = cutUTF8(dr.Title, titleExcerpt)
	return dr
}

// cutUTF8 keeps at most n bytes of s, on a character boundary.
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// draftOf turns a comment or review request into a draft.
func (a *app) draftOf(r request) draft {
	dr := draft{Repo: r.Repo, Number: r.Number, Kind: firstNonEmpty(r.Kind, "issue"), Title: r.Title, Action: r.Action, Body: r.Body,
		CanReview: r.CanReview || r.Action != "comment", Commit: r.Commit, ReadAt: r.ReadAt}
	if c := a.store.load(); c != nil {
		dr.Login = c.Login
	}
	return dr
}

// draftsEvent lists the drafts with excerpts; draftEvent carries one in
// full, for the editor.
type draftsEvent struct {
	Ev    string  `json:"ev"`
	Req   int     `json:"req"`
	Items []draft `json:"items"`
	Error string  `json:"error,omitempty"`
}

type draftEvent struct {
	Ev    string `json:"ev"`
	Req   int    `json:"req"`
	Draft draft  `json:"draft"`
}

func (a *app) draftsEvent(req int) draftsEvent {
	items, err := a.drafts.list()
	ev := draftsEvent{Ev: "drafts", Req: req, Items: []draft{}}
	for i, it := range items {
		if i == maxDraftsShown {
			break
		}
		ev.Items = append(ev.Items, it.excerpt())
	}
	if err != nil {
		ev.Error = err.Error()
	}
	return ev
}

// runDrafts answers drafts, draft, saveDraft and deleteDraft.
func (a *app) runDrafts(ctx context.Context, r request) error {
	switch r.Op {
	case "draft":
		dr, ok, err := a.drafts.get(r.ID)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("ce brouillon n'existe plus")
		}
		return a.emit(draftEvent{Ev: "draft", Req: r.Req, Draft: dr})
	case "saveDraft":
		if r.Draft == nil {
			return errors.New("no draft")
		}
		dr := *r.Draft
		// The target, the account and the commit stay those of the
		// first save; the editor only changes the text and the verdict.
		if old, ok, _ := a.drafts.get(dr.ID); ok {
			dr.Repo, dr.Number, dr.Kind, dr.Title = old.Repo, old.Number, old.Kind, old.Title
			dr.Login, dr.CanReview, dr.Commit, dr.ReadAt = old.Login, old.CanReview, old.Commit, old.ReadAt
			dr.Uncertain = old.Uncertain
		} else {
			dr.ID = ""
			if c := a.store.load(); c != nil {
				dr.Login = c.Login
			}
		}
		if (dr.Action == "approve" || dr.Action == "request") && !dr.CanReview {
			return errors.New("only a pull request someone else opened takes a review")
		}
		if _, err := a.drafts.put(dr); err != nil {
			return err
		}
		a.emit(a.draftsEvent(r.Req))
		return a.emit(doneEvent{Ev: "done", Req: r.Req, Action: "draft", Message: "Brouillon enregistré."})
	case "deleteDraft":
		if err := a.drafts.remove(r.ID); err != nil {
			return err
		}
		a.emit(a.draftsEvent(r.Req))
		return a.emit(doneEvent{Ev: "done", Req: r.Req, Action: "deleteDraft", Message: "Brouillon supprimé."})
	}
	return a.emit(a.draftsEvent(r.Req))
}

// startSendDraft sends one draft, the only path that posts one, called by
// the frontend from a confirmation that names the target. It runs outside
// the request slots so that neither another request nor closing the
// window cancels a post in flight, and one at a time.
func (a *app) startSendDraft(r request) {
	a.mu.Lock()
	busy := a.sending
	a.sending = true
	a.mu.Unlock()
	if busy {
		a.emit(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: "Un brouillon part déjà, attends sa réponse.", Code: "api"})
		return
	}
	go func() {
		defer func() {
			a.mu.Lock()
			a.sending = false
			a.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		if err := a.sendDraft(ctx, r); err != nil {
			code, message := describeError(err)
			a.emit(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: message, Code: code})
		}
	}()
}

func (a *app) sendDraft(ctx context.Context, r request) error {
	dr, ok, err := a.drafts.get(r.ID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("ce brouillon n'existe plus")
	}
	if c := a.store.load(); c == nil || (dr.Login != "" && c.Login != dr.Login) {
		return fmt.Errorf("brouillon écrit sous le compte %s : reconnecte-toi avec ce compte pour l'envoyer", dr.Login)
	}
	message, err := a.perform(ctx, request{Action: dr.Action, Body: dr.Body, Repo: dr.Repo, Number: dr.Number, Commit: dr.Commit})
	if err != nil {
		var ae *apiError
		if !isUnreachable(err) && !errors.As(err, &ae) {
			// No answer came back: GitHub may have taken it.
			dr.Uncertain = true
			if _, perr := a.drafts.put(dr); perr != nil {
				log.Printf("drafts: %v", perr)
			}
			a.emit(a.draftsEvent(r.Req))
			return errors.New("pas de réponse de GitHub : le brouillon est peut-être déjà envoyé, vérifie la conversation avant de renvoyer")
		}
		return err
	}
	if err := a.drafts.remove(dr.ID); err != nil {
		return err
	}
	a.emit(a.draftsEvent(r.Req))
	return a.emit(doneEvent{Ev: "done", Req: r.Req, Action: "sendDraft", Message: message})
}
