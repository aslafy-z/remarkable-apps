package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// The last good answer of every GET is kept on the tablet, so that the app
// shows the last known state when the BMC or the network is unreachable.
// The answer says so with X-Bmc-Cached (the Unix time it was fetched),
// and the frontend shows "hors ligne" with that time.

const (
	maxCachedBody  = 2 << 20
	maxCachedFiles = 300
	cachedHeader   = "X-Bmc-Cached"
)

type cachedAnswer struct {
	Server  string          `json:"server"`
	Fetched int64           `json:"fetched"`
	Body    json.RawMessage `json:"body"`
}

func (s *server) cacheDir() string { return filepath.Join(s.home, "cache") }

func (s *server) cachePath(uri string) string {
	sum := sha256.Sum256([]byte(uri))
	return filepath.Join(s.cacheDir(), hex.EncodeToString(sum[:12])+".json")
}

func (s *server) storeCached(uri, server string, body []byte) {
	if !json.Valid(body) {
		return
	}
	if err := os.MkdirAll(s.cacheDir(), 0o700); err != nil {
		return
	}
	raw, err := json.Marshal(cachedAnswer{Server: server, Fetched: time.Now().Unix(), Body: body})
	if err != nil {
		return
	}
	path := s.cachePath(uri)
	tmp := path + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, path)
	}
	s.pruneCache()
}

// pruneCache keeps the newest maxCachedFiles answers.
func (s *server) pruneCache() {
	entries, err := os.ReadDir(s.cacheDir())
	if err != nil || len(entries) <= maxCachedFiles {
		return
	}
	type file struct {
		name string
		mod  time.Time
	}
	files := make([]file, 0, len(entries))
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			files = append(files, file{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for _, f := range files[min(len(files), maxCachedFiles):] {
		_ = os.Remove(filepath.Join(s.cacheDir(), f.name))
	}
}

// serveCached writes the last good answer for uri from the same BMC, and
// reports whether there was one.
func (s *server) serveCached(w http.ResponseWriter, uri, server string) bool {
	raw, err := os.ReadFile(s.cachePath(uri))
	if err != nil {
		return false
	}
	var a cachedAnswer
	if json.Unmarshal(raw, &a) != nil || a.Server != server {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set(cachedHeader, strconv.FormatInt(a.Fetched, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(a.Body)
	return true
}

// clearCache drops every stored answer, when the tablet is unpaired or an action changed the state.
func (s *server) clearCache() { _ = os.RemoveAll(s.cacheDir()) }
