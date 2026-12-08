package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"
)

// diskCache keeps the last good answer of the cluster for each view, so
// that the tablet still shows something, marked offline, when the cluster
// cannot be reached (no WiFi, away from home).
type diskCache struct {
	dir string
}

type cacheEntry struct {
	Saved time.Time       `json:"saved"`
	Data  json.RawMessage `json:"data"`
}

func (c diskCache) path(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:8])+".json")
}

// save stores v under key. A failure only costs the offline copy.
func (c diskCache) save(key string, v any, at time.Time) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("cache: %v", err)
		return
	}
	entry, err := json.Marshal(cacheEntry{Saved: at, Data: data})
	if err != nil {
		log.Printf("cache: %v", err)
		return
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		log.Printf("cache: %v", err)
		return
	}
	// Written aside then renamed, so a reader never sees half a file.
	tmp := c.path(key) + ".tmp"
	if err := os.WriteFile(tmp, entry, 0o600); err != nil {
		log.Printf("cache: %v", err)
		return
	}
	if err := os.Rename(tmp, c.path(key)); err != nil {
		log.Printf("cache: %v", err)
	}
}

// load reads what save stored under key into v and returns when it was
// fetched from the cluster.
func (c diskCache) load(key string, v any) (time.Time, bool) {
	data, err := os.ReadFile(c.path(key))
	if err != nil {
		return time.Time{}, false
	}
	var entry cacheEntry
	if json.Unmarshal(data, &entry) != nil || json.Unmarshal(entry.Data, v) != nil {
		return time.Time{}, false
	}
	return entry.Saved, true
}

// unreachable tells a failure to reach the cluster, which the cached copy
// covers, from an answer of the cluster, which it must not hide.
func unreachable(err error) bool {
	code, _ := describeError(err)
	return code == "network"
}

// syncLabel says when data was fetched: the time of day, with the date
// when it was not today.
func syncLabel(at, now time.Time) string {
	if y, m, d := at.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return at.Format("15:04")
	}
	return at.Format("Jan 2 15:04")
}
