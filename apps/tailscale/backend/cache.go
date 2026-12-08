package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// defaultCacheDir holds the last good status on the tablet;
// TAILSCALE_RM_CACHE overrides it.
const defaultCacheDir = "/home/root/.cache/tailscale-rm"

func cacheDir() string {
	if dir := os.Getenv("TAILSCALE_RM_CACHE"); dir != "" {
		return dir
	}
	return defaultCacheDir
}

// statusCache keeps the last status read from tailscaled in one file, so
// that the screen still shows it while tailscaled is unreachable.
type statusCache struct {
	path string
}

func newStatusCache(dir string) *statusCache {
	return &statusCache{path: filepath.Join(dir, "status.json")}
}

// save replaces the cached status atomically: a reader sees the previous
// copy or the new one, never part of a file.
func (c *statusCache) save(ev statusEvent) error {
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(c.path), ".status-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), c.path)
}

// load returns the cached status, false when there is none.
func (c *statusCache) load() (statusEvent, bool) {
	body, err := os.ReadFile(c.path)
	if err != nil {
		return statusEvent{}, false
	}
	var ev statusEvent
	if err := json.Unmarshal(body, &ev); err != nil || ev.SyncedAt == 0 {
		return statusEvent{}, false
	}
	return ev, true
}
