package main

import (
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
)

// Bookmarks (Signets) and history (Historique) are row snapshots kept in
// the config directory, readable by root only. They hold no token and
// stay at sign-out. History is written for what the frontend opened,
// never by the prefetch.

const (
	maxBookmarks = 500
	maxHistory   = 300
	// Rows of the home page's Recent part.
	recentRows = 6
	// Bounds of a snapshot, so that a page of them fits a socket record.
	snapshotTitle = 200
	snapshotMeta  = 300
)

// savedEntry is a row snapshot and when it was kept or last opened.
type savedEntry struct {
	row
	SavedAt   int64 `json:"savedAt,omitempty"`
	VisitedAt int64 `json:"visitedAt,omitempty"`
	Visits    int   `json:"visits,omitempty"`
}

// savedStore keeps entries in one JSON file, newest first.
type savedStore struct {
	path string
	max  int
	mu   sync.Mutex
}

func (s *savedStore) read() ([]savedEntry, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []savedEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []savedEntry
	if err := json.Unmarshal(data, &items); err != nil {
		// Set the corrupt file aside so that writes can start over.
		log.Printf("%s: %v, moved to %s.bad", filepath.Base(s.path), err, filepath.Base(s.path))
		if err := os.Rename(s.path, s.path+".bad"); err != nil {
			return nil, err
		}
		return []savedEntry{}, nil
	}
	return items, nil
}

func (s *savedStore) write(items []savedEntry) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	tmp := s.path + ".new"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, s.path)
}

// entries returns the entries, newest first.
func (s *savedStore) entries() []savedEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.read()
	if err != nil {
		return []savedEntry{}
	}
	return items
}

// change rewrites the entries through edit, which gets them without the
// entry of key and returns the new list; old is that entry, if any.
func (s *savedStore) change(key string, edit func(rest []savedEntry, old *savedEntry) ([]savedEntry, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.read()
	if err != nil {
		return err
	}
	var old *savedEntry
	rest := make([]savedEntry, 0, len(items))
	for i := range items {
		if items[i].Key == key && old == nil {
			old = &items[i]
			continue
		}
		rest = append(rest, items[i])
	}
	next, err := edit(rest, old)
	if err != nil {
		return err
	}
	if len(next) > s.max {
		next = next[:s.max]
	}
	return s.write(next)
}

// savedKey names what a row opens, the same for every list it appears
// in: owner/repo#12 for an issue or a pull request, owner/repo@tag for a
// release opened as such, owner/repo for a repository (and a release
// row without a tag), u:login, t:topic, c:collection, l:list id and
// s:section for the rest.
func savedKey(rw row) string {
	switch rw.Type {
	case "pr", "issue":
		if rw.Number > 0 {
			return fmt.Sprintf("%s#%d", rw.Repo, rw.Number)
		}
	case "release":
		if rw.Ref != "" && rw.Repo != "" {
			return rw.Repo + "@" + rw.Ref
		}
	case "user":
		return "u:" + rw.Login
	case "topic":
		return "t:" + rw.Ref
	case "collection":
		return "c:" + rw.Ref
	case "starlist":
		return "l:" + rw.Ref
	case "section":
		return "s:" + rw.Ref
	}
	if rw.Repo != "" {
		return rw.Repo
	}
	return ""
}

// snapshot cleans a row for keeping: its key becomes savedKey, inbox
// marks go, and so do the parts of meta that age (3d ago, now) or that
// servedRow adds (gardé le, vu le, N visites).
func snapshot(rw row) row {
	rw.Key = savedKey(rw)
	rw.Unread, rw.Thread, rw.Reason = false, "", ""
	if rw.Type != "pr" && rw.Type != "issue" {
		rw.Number = 0
	}
	var kept []string
	for _, part := range strings.Split(rw.Meta, " · ") {
		part = strings.TrimSpace(part)
		if part == "" || part == "now" || strings.HasSuffix(part, " ago") ||
			strings.HasPrefix(part, "gardé le ") || strings.HasPrefix(part, "vu le ") ||
			strings.HasSuffix(part, " visite") || strings.HasSuffix(part, " visites") {
			continue
		}
		kept = append(kept, part)
	}
	rw.Meta = cutUTF8(strings.Join(kept, " · "), snapshotMeta)
	rw.Title = cutUTF8(rw.Title, snapshotTitle)
	labels := rw.Labels
	rw.Labels = nil
	for i, l := range labels {
		if i == 5 {
			break
		}
		rw.Labels = append(rw.Labels, cutUTF8(l, 50))
	}
	return rw
}

// bookmarksEvent lists the bookmark keys, for the Garder / Retirer
// choices.
type bookmarksEvent struct {
	Ev   string   `json:"ev"`
	Req  int      `json:"req"`
	Keys []string `json:"keys"`
}

func (a *app) bookmarksEvent(req int) bookmarksEvent {
	ev := bookmarksEvent{Ev: "bookmarks", Req: req, Keys: []string{}}
	for _, e := range a.bookmarks.entries() {
		ev.Keys = append(ev.Keys, e.Key)
	}
	return ev
}

// setBookmark keeps a row (on) or lets it go.
func (a *app) setBookmark(r request) error {
	if r.Item == nil {
		return errors.New("rien à garder")
	}
	rw := snapshot(*r.Item)
	if rw.Key == "" {
		return errors.New("rien à garder")
	}
	err := a.bookmarks.change(rw.Key, func(rest []savedEntry, old *savedEntry) ([]savedEntry, error) {
		if !r.On {
			return rest, nil
		}
		if old == nil && len(rest) >= maxBookmarks {
			return nil, fmt.Errorf("signets pleins (%d) : retires-en d'abord", maxBookmarks)
		}
		return append([]savedEntry{{row: rw, SavedAt: time.Now().Unix()}}, rest...), nil
	})
	if err != nil {
		return err
	}
	a.emit(a.bookmarksEvent(r.Req))
	message := "Retiré des signets."
	if r.On {
		message = "Ajouté aux signets."
	}
	return a.emit(doneEvent{Ev: "done", Req: r.Req, Action: "bookmark", Message: message})
}

// keptKeys is the set of bookmark keys.
func (a *app) keptKeys() map[string]bool {
	keys := map[string]bool{}
	for _, e := range a.bookmarks.entries() {
		keys[e.Key] = true
	}
	return keys
}

// visit records in the history that the frontend opened what rw names.
func (a *app) visit(rw row) {
	rw = snapshot(rw)
	if rw.Key == "" {
		return
	}
	now := time.Now().Unix()
	err := a.history.change(rw.Key, func(rest []savedEntry, old *savedEntry) ([]savedEntry, error) {
		e := savedEntry{row: rw, VisitedAt: now, Visits: 1}
		if old != nil {
			e.Visits = old.Visits + 1
			// A document read offline may say less than the row it was
			// opened from earlier.
			if e.Meta == "" {
				e.Meta = old.Meta
			}
		}
		return append([]savedEntry{e}, rest...), nil
	})
	if err != nil {
		log.Printf("history: %v", err)
	}
}

// visitRow describes what an answer shows, from its first event, for the
// history: a conversation, a repository, a release, or a person, topic,
// collection or star list. ok is false for anything else.
func visitRow(r request, first json.RawMessage) (row, bool) {
	var ev struct {
		Head *struct {
			Kind        string   `json:"kind"`
			Title       string   `json:"title"`
			State       string   `json:"state"`
			Author      string   `json:"author"`
			Description string   `json:"description"`
			Tag         string   `json:"tag"`
			Topics      []string `json:"topics"`
		} `json:"head"`
		Title string `json:"title"`
		Note  string `json:"note"`
	}
	if len(first) > 0 {
		json.Unmarshal(first, &ev)
	}
	h := ev.Head
	switch r.Op {
	case "thread":
		rw := row{Type: "issue", Repo: r.Repo, Number: r.Number, Title: fmt.Sprintf("%s#%d", r.Repo, r.Number)}
		if h != nil {
			rw.Type = firstNonEmpty(h.Kind, "issue")
			rw.Title, rw.State = firstNonEmpty(h.Title, rw.Title), strings.ToLower(h.State)
			rw.Meta = strings.Join(nonEmpty(fmt.Sprintf("%s#%d", r.Repo, r.Number), h.Author), " · ")
		}
		return rw, r.Repo != "" && r.Number > 0
	case "repo":
		rw := row{Type: "repo", Repo: r.Repo, Title: r.Repo}
		if h != nil {
			rw.Meta, rw.Labels = h.Description, h.Topics
		}
		return rw, r.Repo != ""
	case "release":
		rw := row{Type: "release", Repo: r.Repo, Ref: r.Query, Title: r.Query}
		if h != nil {
			rw.Title = firstNonEmpty(h.Title, r.Query)
			if rw.Title != r.Query {
				rw.Meta = r.Query
			}
		}
		return rw, r.Repo != "" && r.Query != ""
	case "list":
		if r.List != "explore" || r.Page > 1 || strings.TrimSpace(r.Query) == "" {
			return row{}, false
		}
		q := strings.TrimSpace(r.Query)
		rw := row{Type: r.Filter, Ref: q, Title: firstNonEmpty(ev.Title, q), Meta: ev.Note}
		switch r.Filter {
		case "user":
			rw.Login, rw.Ref = q, ""
		case "topic", "collection", "starlist":
		default:
			return row{}, false
		}
		return rw, true
	}
	return row{}, false
}

// noteVisit records a frontend request answered fresh or from storage.
func (a *app) noteVisit(r request, first json.RawMessage) {
	if rw, ok := visitRow(r, first); ok {
		a.visit(rw)
	}
}

// isLocalList tells the lists served from the backend's own files: never
// cached, and available offline.
func isLocalList(r request) bool {
	if r.Op != "list" || r.List != "explore" {
		return false
	}
	switch r.Filter {
	case "hub", "saved", "history", "mostviewed":
		return true
	}
	return false
}

// hubSections are the rows of the Explorer hub: title, filter and what
// the section shows.
var hubSections = []struct{ title, filter, meta string }{
	{"Tendances", "", "Les dépôts qui montent cette semaine"},
	{"Pour toi", "foryou", "Étoilés par les gens que tu suis"},
	{"Développeurs", "developers", "Les développeurs en vue cette semaine"},
	{"Sorties", "releases", "Nouvelles versions dans ton fil"},
	{"Activité", "activity", "Ce que font les gens et les dépôts suivis"},
	{"Mes listes", "lists", "Tes listes d'étoiles"},
	{"Sujets", "topics", "Les sujets mis en avant par GitHub"},
	{"Collections", "collections", "Les sélections thématiques de GitHub"},
	{"Les plus vus", "mostviewed", "Ce que tu ouvres le plus souvent"},
	{"Recherche", "search", "Chercher un dépôt par son nom"},
}

// localList fills a local list: the hub, the bookmarks, the history, or
// the history by visits.
func (a *app) localList(r request, page, per int, ev *listEvent) {
	var rows []row
	switch r.Filter {
	case "hub":
		for _, s := range hubSections {
			rows = append(rows, row{Key: "s:" + firstNonEmpty(s.filter, "trending"), Type: "section", Ref: s.filter, Title: s.title, Meta: s.meta})
		}
	case "saved":
		for _, e := range a.bookmarks.entries() {
			rows = append(rows, servedRow(e, "gardé le "+time.Unix(e.SavedAt, 0).Format("02/01")))
		}
	case "history":
		for _, e := range a.history.entries() {
			rows = append(rows, servedRow(e, "vu le "+time.Unix(e.VisitedAt, 0).Format("02/01 15:04")))
		}
	case "mostviewed":
		entries := a.history.entries()
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].Visits > entries[j].Visits })
		for _, e := range entries {
			rows = append(rows, servedRow(e, "vu le "+time.Unix(e.VisitedAt, 0).Format("02/01 15:04"), plural(max(e.Visits, 1), "visite")))
		}
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
}

// servedRow is an entry as a list row, its meta starting with when it
// was kept or seen.
func servedRow(e savedEntry, prefix ...string) row {
	rw := e.row
	rw.Meta = strings.Join(nonEmpty(append(prefix, rw.Meta)...), " · ")
	return rw
}

// recent is the Recent part of the home page: the newest history rows.
func (a *app) recent() []row {
	entries := a.history.entries()
	rows := make([]row, 0, recentRows)
	for _, e := range entries[:min(recentRows, len(entries))] {
		rows = append(rows, servedRow(e, "vu le "+time.Unix(e.VisitedAt, 0).Format("02/01 15:04")))
	}
	return rows
}
