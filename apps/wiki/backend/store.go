package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Articles kept in the history.
const maxHistory = 200

// visit is an article in the history or the bookmarks.
type visit struct {
	Book   string `json:"zim"`
	Path   string `json:"path"`
	Title  string `json:"title"`
	Source string `json:"source"`
	// Unix seconds of the last visit, or of the bookmarking.
	Time int64 `json:"time"`
}

// visitList is a list of visits saved as JSON, most recent first, one
// entry per article.
type visitList struct {
	path  string
	limit int

	mu    sync.Mutex
	items []visit
	read  bool
}

func newVisitList(path string, limit int) *visitList {
	return &visitList{path: path, limit: limit}
}

func (v *visitList) loadLocked() {
	if v.read {
		return
	}
	v.read = true
	if data, err := os.ReadFile(v.path); err == nil {
		json.Unmarshal(data, &v.items)
	}
}

func (v *visitList) saveLocked() error {
	data, err := json.Marshal(v.items)
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(v.path), 0o755)
	return writeFileAtomic(v.path, data)
}

func (v *visitList) list() []visit {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.loadLocked()
	return append([]visit{}, v.items...)
}

// add puts the article first, replacing an older entry for it.
func (v *visitList) add(it visit) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.loadLocked()
	if it.Time == 0 {
		it.Time = time.Now().Unix()
	}
	kept := []visit{it}
	for _, old := range v.items {
		if old.Book != it.Book || old.Path != it.Path {
			kept = append(kept, old)
		}
	}
	if v.limit > 0 && len(kept) > v.limit {
		kept = kept[:v.limit]
	}
	v.items = kept
	return v.saveLocked()
}

func (v *visitList) remove(bookID, path string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.loadLocked()
	kept := v.items[:0:0]
	for _, old := range v.items {
		if old.Book != bookID || old.Path != path {
			kept = append(kept, old)
		}
	}
	v.items = kept
	return v.saveLocked()
}

func (v *visitList) has(bookID, path string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.loadLocked()
	for _, old := range v.items {
		if old.Book == bookID && old.Path == path {
			return true
		}
	}
	return false
}
