package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Each source's last good answer is kept on disk, so that the app shows it
// at startup or when the lab is unreachable, marked with its time.

type freshness struct {
	At      time.Time
	Offline bool
	Err     string
}

// sourceOf maps a cache key to the source shown to the user.
func sourceOf(key string) string {
	if i := strings.IndexByte(key, '/'); i >= 0 {
		return key[:i]
	}
	return key
}

func (l *lab) cacheDir() string { return filepath.Join(l.store.home, "cache") }

func (l *lab) cacheFile(key string) string {
	name := strings.NewReplacer("/", "_", ",", "-").Replace(key)
	return filepath.Join(l.cacheDir(), name+".json")
}

type diskEntry[T any] struct {
	At   time.Time `json:"at"`
	Data T         `json:"data"`
}

func saveDisk[T any](l *lab, key string, at time.Time, v T) {
	raw, err := json.Marshal(diskEntry[T]{At: at, Data: v})
	if err != nil {
		return
	}
	if os.MkdirAll(l.cacheDir(), 0o700) != nil {
		return
	}
	tmp := l.cacheFile(key) + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, l.cacheFile(key))
	}
}

func loadDisk[T any](l *lab, key string) (T, time.Time, bool) {
	var e diskEntry[T]
	raw, err := os.ReadFile(l.cacheFile(key))
	if err != nil || json.Unmarshal(raw, &e) != nil {
		return e.Data, time.Time{}, false
	}
	return e.Data, e.At, true
}

func (l *lab) setFresh(src string, f freshness) {
	l.mu.Lock()
	l.fresh[src] = f
	l.mu.Unlock()
}

func (l *lab) freshness(src string) (freshness, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, ok := l.fresh[src]
	return f, ok
}

// fetch runs fn through the short memory cache. A success is written to
// disk; a network failure falls back to the disk copy, which is returned
// without error and recorded as offline. Missing credentials never fall
// back: stale data would hide that the source is no longer paired.
func fetch[T any](l *lab, key string, fn func() (T, error)) (T, error) {
	src := sourceOf(key)
	v, err := l.cachedCall(key, func() (any, error) {
		got, err := fn()
		if err == nil {
			now := time.Now()
			saveDisk(l, key, now, got)
			l.setFresh(src, freshness{At: now})
			return got, nil
		}
		if errors.Is(err, errNotPaired) || errors.Is(err, errNoKubeconfig) {
			l.setFresh(src, freshness{Offline: true, Err: err.Error()})
			return got, err
		}
		if old, at, ok := loadDisk[T](l, key); ok {
			l.setFresh(src, freshness{At: at, Offline: true, Err: err.Error()})
			return old, nil
		}
		l.setFresh(src, freshness{Offline: true, Err: err.Error()})
		return got, err
	})
	t, _ := v.(T)
	return t, err
}

// syncLabel says how fresh a source's data is: "synchro 06:40",
// "hors ligne · 06:40", or "hors ligne" when nothing was ever fetched.
func (l *lab) syncLabel(src string) string {
	if src == "ntfy" {
		return l.ntfySyncLabel()
	}
	f, ok := l.freshness(src)
	if !ok {
		return ""
	}
	if !f.Offline {
		return "synchro " + l.clock(f.At)
	}
	if f.At.IsZero() {
		return "hors ligne"
	}
	return "hors ligne · " + l.clock(f.At)
}

func (l *lab) clock(t time.Time) string {
	t = t.In(l.loc)
	now := time.Now().In(l.loc)
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("2 Jan 15:04")
}

func (l *lab) ntfySyncLabel() string {
	s := l.ntfy.snapshot()
	switch {
	case !s.Configured:
		return ""
	case s.Live:
		return "synchro live"
	case s.LastLive.IsZero():
		return "hors ligne"
	}
	return "hors ligne · " + l.clock(s.LastLive)
}
