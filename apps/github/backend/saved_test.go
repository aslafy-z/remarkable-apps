package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBookmarksPersistDedupAndSurviveSignOut(t *testing.T) {
	h := cachedHarness(t)
	inbox := row{Key: "n7", Type: "pr", Repo: "o/r", Number: 12, Title: "Fix it", Unread: true, Thread: "7",
		Reason: "review requested", Meta: "review requested · 3d ago"}
	h.run(t, request{Op: "bookmark", Req: 4, Item: &inbox, On: true})
	if ev := h.last(); ev["ev"] != "done" || ev["action"] != "bookmark" || ev["message"] != "Ajouté aux signets." || ev["req"] != 4.0 {
		t.Fatalf("done %v", ev)
	}
	if ev := h.lastOf("bookmarks"); fmt.Sprint(ev["keys"]) != "[o/r#12]" {
		t.Fatalf("keys %v", ev)
	}
	// Kept again from another list: still one entry.
	again := row{Key: "o/r#12", Type: "pr", Repo: "o/r", Number: 12, Title: "Fix it", Meta: "ann · now · 2 comments"}
	h.run(t, request{Op: "bookmark", Item: &again, On: true})
	h.run(t, request{Op: "bookmark", Item: &row{Key: "u:ann", Type: "user", Login: "ann", Title: "ann"}, On: true})
	entries := h.app.bookmarks.entries()
	if len(entries) != 2 || entries[0].Key != "u:ann" || entries[1].Key != "o/r#12" {
		t.Fatalf("entries %+v", entries)
	}
	if e := entries[1]; e.Unread || e.Thread != "" || e.Meta != "ann · 2 comments" || e.SavedAt == 0 {
		t.Fatalf("snapshot %+v", e)
	}
	info, err := os.Stat(h.app.bookmarks.path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("bookmarks file %v %v", info, err)
	}

	h.run(t, request{Op: "list", List: "explore", Filter: "saved", State: "open", Page: 1, Per: 15})
	ev := h.last()
	items := ev["items"].([]any)
	if len(items) != 2 || !strings.HasPrefix(items[1].(map[string]any)["meta"].(string), "gardé le ") {
		t.Fatalf("saved list %v", ev)
	}
	if ev["kept"].(map[string]any)["o/r#12"] != true || ev["avail"].(map[string]any)["u:ann"] != false {
		t.Fatalf("marks %v", ev)
	}

	// A list row that names a kept item is marked by its own key.
	h.run(t, request{Op: "list", List: "inbox", State: "open", Page: 1, Per: 15})
	if kept := h.last()["kept"].(map[string]any); kept["n7"] != true || kept["n8"] != nil {
		t.Fatalf("inbox kept %v", kept)
	}

	h.run(t, request{Op: "bookmark", Item: &inbox, On: false})
	if ev := h.last(); ev["message"] != "Retiré des signets." {
		t.Fatalf("done %v", ev)
	}
	h.run(t, request{Op: "logout"})
	h.run(t, request{Op: "bookmarks", Req: 9})
	if ev := h.last(); ev["req"] != 9.0 || fmt.Sprint(ev["keys"]) != "[u:ann]" {
		t.Fatalf("after sign-out %v", ev)
	}
}

func TestSavedKeys(t *testing.T) {
	cases := map[string]row{
		"o/r#12":   {Type: "issue", Repo: "o/r", Number: 12},
		"o/r":      {Type: "release", Repo: "o/r"},
		"o/r@v1.0": {Type: "release", Repo: "o/r", Ref: "v1.0"},
		"o/lib":    {Type: "commit", Repo: "o/lib"},
		"u:ann":    {Type: "user", Login: "ann"},
		"t:go":     {Type: "topic", Ref: "go"},
		"c:music":  {Type: "collection", Ref: "music"},
		"l:L1":     {Type: "starlist", Ref: "L1"},
	}
	for want, rw := range cases {
		if got := savedKey(rw); got != want {
			t.Errorf("%+v: key %q, want %q", rw, got, want)
		}
	}
}

func TestHistoryRecordsWhatTheFrontendOpens(t *testing.T) {
	h := cachedHarness(t)
	h.run(t, request{Op: "thread", Repo: "o/r", Number: 12})
	h.run(t, request{Op: "list", List: "explore", Filter: "user", Query: "octocat", State: "open", Page: 1, Per: 15})
	h.run(t, request{Op: "thread", Repo: "o/r", Number: 12})
	h.run(t, request{Op: "release", Repo: "o/r", Query: "v1.0"})
	// Lists that are not a place do not count.
	h.run(t, request{Op: "list", List: "explore", Filter: "topics", State: "open", Page: 1, Per: 15})
	entries := h.app.history.entries()
	var keys []string
	for _, e := range entries {
		keys = append(keys, e.Key)
	}
	if strings.Join(keys, " ") != "o/r@v1.0 o/r#12 u:octocat" {
		t.Fatalf("history %v", keys)
	}
	if e := entries[1]; e.Type != "pr" || e.Title != "Fix it" || e.Visits != 2 || e.VisitedAt == 0 {
		t.Fatalf("thread entry %+v", e)
	}
	if e := entries[2]; e.Type != "user" || e.Login != "octocat" || !strings.HasPrefix(e.Meta, "The Octocat") {
		t.Fatalf("user entry %+v", e)
	}

	// A replay counts too.
	h.server.Close()
	h.run(t, request{Op: "thread", Repo: "o/r", Number: 12})
	if e := h.app.history.entries()[0]; e.Key != "o/r#12" || e.Visits != 3 {
		t.Fatalf("after a replay %+v", e)
	}

	h.run(t, request{Op: "list", List: "explore", Filter: "history", State: "open", Page: 1, Per: 2})
	ev := h.last()
	if keysOf(ev)[0] != "o/r#12" || ev["more"] != true || !strings.HasPrefix(ev["items"].([]any)[0].(map[string]any)["meta"].(string), "vu le ") {
		t.Fatalf("history list %v", ev)
	}
	h.run(t, request{Op: "list", List: "explore", Filter: "mostviewed", State: "open", Page: 1, Per: 15})
	ev = h.last()
	if strings.Join(keysOf(ev), " ") != "o/r#12 o/r@v1.0 u:octocat" || !strings.Contains(ev["items"].([]any)[0].(map[string]any)["meta"].(string), "3 visites") {
		t.Fatalf("most viewed %v", ev)
	}
	if ev["avail"].(map[string]any)["o/r#12"] != true {
		t.Fatalf("avail %v", ev["avail"])
	}

	// The home page carries them as Recent, with marks, even replayed.
	h.run(t, request{Op: "home", Req: 2})
	home := h.lastOf("home")
	recent := home["recent"].([]any)
	if len(recent) != 3 || recent[0].(map[string]any)["key"] != "o/r#12" || home["avail"].(map[string]any)["o/r#12"] != true {
		t.Fatalf("home %v", home)
	}
}

func TestHistoryIsCapped(t *testing.T) {
	h := newHarness(t, true)
	for i := range maxHistory + 5 {
		h.app.visit(row{Type: "issue", Repo: "o/r", Number: i + 1, Title: "x"})
	}
	entries := h.app.history.entries()
	if len(entries) != maxHistory || entries[0].Number != maxHistory+5 {
		t.Fatalf("%d entries, newest %d", len(entries), entries[0].Number)
	}
}

func TestPrefetchWritesNoHistory(t *testing.T) {
	h := packHarness(t)
	h.prep(t, false)
	if got := h.app.history.entries(); len(got) != 0 {
		t.Fatalf("the prefetch wrote history: %+v", got)
	}
	if _, err := os.Stat(h.app.history.path); !os.IsNotExist(err) {
		t.Fatal("history file created by the prefetch")
	}
}

func TestHubIsLocalAndMarksStoredSections(t *testing.T) {
	h := packHarness(t)
	h.prep(t, false)
	h.run(t, request{Op: "network", Offline: true})
	h.fake.mu.Lock()
	calls := len(h.fake.calls)
	h.fake.mu.Unlock()
	h.run(t, request{Op: "list", List: "explore", Filter: "hub", State: "open", Page: 1, Per: 15})
	ev := h.last()
	items := ev["items"].([]any)
	if len(items) != len(hubSections) || ev["offline"] != true {
		t.Fatalf("hub %v", ev)
	}
	first := items[0].(map[string]any)
	if first["type"] != "section" || first["key"] != "s:trending" || first["title"] != "Tendances" || first["ref"] != nil {
		t.Fatalf("first section %v", first)
	}
	avail := ev["avail"].(map[string]any)
	if avail["s:trending"] != true || avail["s:foryou"] != true || avail["s:mostviewed"] != true || avail["s:developers"] != false {
		t.Fatalf("avail %v", avail)
	}
	h.fake.mu.Lock()
	defer h.fake.mu.Unlock()
	if len(h.fake.calls) != calls {
		t.Fatalf("the hub called GitHub: %v", h.fake.calls[calls:])
	}
	if entries, _ := os.ReadDir(h.app.cache.dir); len(entries) != 1 {
		t.Fatalf("the hub was cached: %v", entries)
	}
}

func TestSavedPageFitsOneRecord(t *testing.T) {
	h := newHarness(t, true)
	long := strings.Repeat("é\"", 400)
	for i := range maxPer {
		h.run(t, request{Op: "bookmark", Item: &row{Type: "repo", Repo: fmt.Sprintf("%s/%d", strings.Repeat("o", 39), i),
			Title: long, Meta: long, Labels: []string{long, long, long, long, long, long}}, On: true})
	}
	h.clearEvents()
	h.run(t, request{Op: "list", List: "explore", Filter: "saved", Page: 1, Per: maxPer})
	body, _ := encodeEvent(h.last())
	if len(h.last()["items"].([]any)) != maxPer || len(body) > maxRecordLength {
		t.Fatalf("%d bytes for %d rows", len(body), len(h.last()["items"].([]any)))
	}
	if err := h.app.run(context.Background(), request{Op: "bookmark", Item: &row{}, On: true}); err == nil {
		t.Fatal("an empty row was kept")
	}
}

func TestServedRowKeptAgainStoresCleanMeta(t *testing.T) {
	h := cachedHarness(t)
	h.run(t, request{Op: "thread", Repo: "o/r", Number: 12})
	h.run(t, request{Op: "thread", Repo: "o/r", Number: 12})
	h.run(t, request{Op: "list", List: "explore", Filter: "mostviewed", State: "open", Page: 1, Per: 15})
	served := h.last()["items"].([]any)[0].(map[string]any)
	meta := served["meta"].(string)
	if !strings.HasPrefix(meta, "vu le ") || !strings.Contains(meta, "2 visites") {
		t.Fatalf("served meta %q", meta)
	}
	want := h.app.history.entries()[0].Meta
	rw := row{Key: served["key"].(string), Type: served["type"].(string), Repo: "o/r", Number: 12, Title: "Fix it", Meta: meta}
	h.run(t, request{Op: "bookmark", Item: &rw, On: true})
	if got := h.app.bookmarks.entries()[0].Meta; got != want {
		t.Fatalf("kept meta %q, want %q", got, want)
	}

	// Retirer then Garder from the Signets list adds no second prefix.
	h.run(t, request{Op: "list", List: "explore", Filter: "saved", State: "open", Page: 1, Per: 15})
	saved := h.last()["items"].([]any)[0].(map[string]any)["meta"].(string)
	if !strings.HasPrefix(saved, "gardé le ") {
		t.Fatalf("saved meta %q", saved)
	}
	rw.Meta = saved
	h.run(t, request{Op: "bookmark", Item: &rw, On: false})
	h.run(t, request{Op: "bookmark", Item: &rw, On: true})
	if got := h.app.bookmarks.entries()[0].Meta; got != want {
		t.Fatalf("kept again meta %q, want %q", got, want)
	}
}

func TestCorruptSavedFileIsSetAside(t *testing.T) {
	h := newHarness(t, true)
	path := h.app.bookmarks.path
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`[{"key":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := h.app.bookmarks.entries(); len(got) != 0 {
		t.Fatalf("entries of a corrupt file %+v", got)
	}
	if data, err := os.ReadFile(path + ".bad"); err != nil || string(data) != `[{"key":` {
		t.Fatalf("set aside %q %v", data, err)
	}
	h.run(t, request{Op: "bookmark", Item: &row{Type: "user", Login: "ann", Title: "ann"}, On: true})
	if got := h.app.bookmarks.entries(); len(got) != 1 || got[0].Key != "u:ann" {
		t.Fatalf("entries after a write %+v", got)
	}
}
