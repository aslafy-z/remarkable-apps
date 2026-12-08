package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Catalog pages are kept on the tablet so that the app still shows the last
// good copy when the network or the server is down. A refused login or a
// missing page is never answered from the cache.

type cachedFeed struct {
	At   int64 `json:"at"`
	Feed *Feed `json:"feed"`
}

func (s *store) cachePath(c Catalog, key string) string {
	sum := sha256.Sum256([]byte(c.ID + "\x00" + c.User + "\x00" + key))
	return filepath.Join(s.home, "cache", hex.EncodeToString(sum[:16])+".json")
}

// cached runs load and keeps its result under key. When load fails for a
// reason other than an HTTP answer, the last good copy is returned instead,
// marked offline.
func (s *store) cached(ctx context.Context, c Catalog, key string, load func(context.Context) (*Feed, error)) (*Feed, error) {
	path := s.cachePath(c, key)
	f, err := load(ctx)
	if err == nil {
		f.Synced = time.Now().Unix()
		if raw, merr := json.Marshal(cachedFeed{At: f.Synced, Feed: f}); merr == nil {
			if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
				tmp := path + ".tmp"
				if os.WriteFile(tmp, raw, 0o600) == nil {
					_ = os.Rename(tmp, path)
				}
			}
		}
		return f, nil
	}
	var se *statusError
	if errors.As(err, &se) {
		return nil, err
	}
	raw, rerr := os.ReadFile(path)
	if rerr != nil {
		return nil, err
	}
	var cf cachedFeed
	if json.Unmarshal(raw, &cf) != nil || cf.Feed == nil {
		return nil, err
	}
	cf.Feed.Synced = cf.At
	cf.Feed.Offline = true
	cf.Feed.Problem = err.Error()
	return cf.Feed, nil
}

// pruneDir removes files older than age, so caches do not grow forever.
func pruneDir(dir string, age time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() && time.Since(info.ModTime()) > age {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
