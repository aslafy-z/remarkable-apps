package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cachedHarness is a signed-in harness whose read answers are cached in a
// temporary directory.
func cachedHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, true)
	h.app.cache = &viewCache{dir: filepath.Join(t.TempDir(), "cache")}
	return h
}

func (h *harness) clearEvents() {
	h.mu.Lock()
	h.evs = nil
	h.mu.Unlock()
}

func TestCacheDirFromEnvironment(t *testing.T) {
	t.Setenv("GITHUB_RM_CACHE", "/tmp/x")
	if got := cacheDir("/home/root"); got != "/tmp/x" {
		t.Fatalf("got %s", got)
	}
	t.Setenv("GITHUB_RM_CACHE", "")
	if got := cacheDir("/home/root"); got != "/home/root/.cache/github-rm" {
		t.Fatalf("got %s", got)
	}
}

func TestOfflineAnswersFromCache(t *testing.T) {
	h := cachedHarness(t)
	requests := []request{
		{Op: "home", Req: 1},
		{Op: "list", Req: 2, List: "pulls", Filter: "review", State: "open", Page: 1, Per: 12},
		{Op: "thread", Req: 3, Repo: "o/r", Number: 12},
		{Op: "files", Req: 4, Repo: "o/r", Number: 12},
	}
	online := map[string]map[string]any{}
	before := time.Now().Unix()
	for _, r := range requests {
		h.run(t, r)
		ev := h.last()
		if ev["offline"] != false {
			t.Fatalf("%s online: offline=%v", r.Op, ev["offline"])
		}
		if at := int64(ev["syncedAt"].(float64)); at < before || at > time.Now().Unix() {
			t.Fatalf("%s online: syncedAt %d", r.Op, at)
		}
		online[r.Op] = ev
	}

	h.server.Close()
	h.clearEvents()
	for _, r := range requests {
		r.Req += 100
		h.run(t, r)
		ev := h.last()
		if ev["offline"] != true {
			t.Fatalf("%s offline: offline=%v", r.Op, ev["offline"])
		}
		if ev["req"] != float64(r.Req) {
			t.Fatalf("%s offline: req %v, want %d", r.Op, ev["req"], r.Req)
		}
		if ev["syncedAt"] != online[r.Op]["syncedAt"] {
			t.Fatalf("%s offline: syncedAt %v, want the first fetch's %v", r.Op, ev["syncedAt"], online[r.Op]["syncedAt"])
		}
	}
	h.mu.Lock()
	home := h.evs[0]
	h.mu.Unlock()
	if tiles := home["tiles"].([]any); tiles[1].(map[string]any)["count"] != 31.0 || tiles[1].(map[string]any)["error"] != nil {
		t.Fatalf("cached home tiles %v", tiles)
	}
}

func TestOfflineWithoutCacheReportsNetwork(t *testing.T) {
	h := cachedHarness(t)
	h.server.Close()
	err := h.app.run(context.Background(), request{Op: "list", List: "inbox", Page: 1})
	if code, _ := describeError(err); code != "network" {
		t.Fatalf("got %v", err)
	}
	// The home page still comes, with each tile saying why it is empty.
	h.run(t, request{Op: "home", Req: 1})
	ev := h.last()
	if ev["offline"] != true || ev["syncedAt"] != nil {
		t.Fatalf("home without cache: %v", ev)
	}
	if msg, _ := ev["tiles"].([]any)[0].(map[string]any)["error"].(string); !strings.Contains(msg, "network") {
		t.Fatalf("tile error %q", msg)
	}
	if entries, _ := os.ReadDir(h.app.cache.dir); len(entries) != 0 {
		t.Fatalf("an incomplete answer was cached: %v", entries)
	}
}

func TestWritesAreNotCachedAndFailOffline(t *testing.T) {
	h := cachedHarness(t)
	h.run(t, request{Op: "act", Action: "comment", Body: "hi", Repo: "o/r", Number: 12})
	if entries, _ := os.ReadDir(h.app.cache.dir); len(entries) != 0 {
		t.Fatalf("an action was cached: %v", entries)
	}
	h.server.Close()
	// A comment becomes a draft; a change of state fails as before.
	h.run(t, request{Op: "act", Action: "comment", Body: "hi", Repo: "o/r", Number: 12, Kind: "pr"})
	if ev := h.last(); ev["ev"] != "done" || ev["action"] != "draft" {
		t.Fatalf("got %v", ev)
	}
	err := h.app.run(context.Background(), request{Op: "act", Action: "close", Repo: "o/r", Number: 12})
	if code, _ := describeError(err); code != "network" {
		t.Fatalf("got %v", err)
	}
}

func TestCacheHoldsNoTokenAndIsPrivate(t *testing.T) {
	h := cachedHarness(t)
	h.run(t, request{Op: "home", Req: 1})
	entries, err := os.ReadDir(h.app.cache.dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries %v err %v", entries, err)
	}
	info, _ := os.Stat(h.app.cache.dir)
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("cache dir mode %v", info.Mode())
	}
	data, _ := os.ReadFile(filepath.Join(h.app.cache.dir, entries[0].Name()))
	if strings.Contains(string(data), testToken) {
		t.Fatal("the token reached the cache")
	}
	h.run(t, request{Op: "logout"})
	if _, err := os.Stat(h.app.cache.dir); !os.IsNotExist(err) {
		t.Fatalf("cache kept after sign-out: %v", err)
	}
}
