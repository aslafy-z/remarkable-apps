package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseTrendingFixtures(t *testing.T) {
	data, err := os.ReadFile("testdata/trending.html")
	if err != nil {
		t.Fatal(err)
	}
	rows := parseTrending(string(data), "cette semaine")
	if len(rows) != 3 {
		t.Fatalf("got %d rows", len(rows))
	}
	first := rows[0]
	if first.Key != "backnotprop/plannotator" || first.Type != "repo" || first.Repo != first.Key || first.State != "" {
		t.Fatalf("row %+v", first)
	}
	if !strings.HasPrefix(first.Meta, "TypeScript · 16 352 stars · +1 153 cette semaine · The workspace") {
		t.Fatalf("meta %q", first.Meta)
	}

	data, err = os.ReadFile("testdata/trending-developers.html")
	if err != nil {
		t.Fatal(err)
	}
	devs := parseTrendingDevelopers(string(data))
	if len(devs) != 3 {
		t.Fatalf("got %d developers", len(devs))
	}
	if d := devs[0]; d.Key != "u:SaladDay" || d.Type != "user" || d.Login != "SaladDay" || d.Repo != "" ||
		!strings.HasPrefix(d.Meta, "SaladDay/cc-switch-cli · ") {
		t.Fatalf("developer %+v", d)
	}
	// The name shows when it differs from the login.
	if d := devs[2]; d.Login != "tiensonqin" || !strings.HasPrefix(d.Meta, "Tienson Qin · ") {
		t.Fatalf("developer %+v", d)
	}
}

func TestTrendingPagesAreAnonymous(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "list", List: "explore", Filter: "", Query: "c++", Page: 1, Per: 2})
	ev := h.last()
	if len(ev["items"].([]any)) != 2 || ev["more"] != true || ev["total"] != 3.0 {
		t.Fatalf("page 1 %v", ev)
	}
	h.run(t, request{Op: "list", List: "explore", Filter: "", Query: "c++", Page: 2, Per: 2})
	if items := h.last()["items"].([]any); len(items) != 1 || h.last()["more"] != false {
		t.Fatalf("page 2 %v", items)
	}
	h.run(t, request{Op: "list", List: "explore", Filter: "developers-day", Per: 10})
	if items := h.last()["items"].([]any); items[0].(map[string]any)["type"] != "user" {
		t.Fatalf("developers %v", items)
	}
	h.run(t, request{Op: "list", List: "explore", Filter: "collections", Per: 10})
	calls := strings.Join(h.fake.calls, "\n")
	for _, want := range []string{"GET /trending/c++?since=weekly", "GET /trending/developers?since=daily", "GET /raw/github/explore/main/collections/music/index.md"} {
		if !strings.Contains(calls, want) {
			t.Errorf("no %s in\n%s", want, calls)
		}
	}
	if h.fake.webCalls == 0 || h.fake.webAuth != 0 {
		t.Fatalf("%d web pages, %d with the token", h.fake.webCalls, h.fake.webAuth)
	}
}

func TestOfflineSwitchBlocksWebPages(t *testing.T) {
	h := newHarness(t, true)
	h.app.gh.offlineFile = filepath.Join(t.TempDir(), "offline")
	if err := h.app.setOffline(true); err != nil {
		t.Fatal(err)
	}
	_, err := h.app.gh.page(context.Background(), h.app.gh.trendingURL("repos", "", "weekly"))
	if code, _ := describeError(err); code != "network" {
		t.Fatalf("got %v", err)
	}
	err = h.app.run(context.Background(), request{Op: "list", List: "explore", Filter: "collection", Query: "music", Per: 10})
	if code, _ := describeError(err); code != "network" {
		t.Fatalf("got %v", err)
	}
	if h.fake.webCalls != 0 || len(h.fake.calls) != 0 {
		t.Fatalf("requests sent: %v", h.fake.calls)
	}
}

func TestForYouRanksByFollowersThenRecency(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "list", List: "explore", Filter: "foryou", Per: 10})
	items := h.last()["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("got %v", items)
	}
	lib, fresh := items[0].(map[string]any), items[1].(map[string]any)
	if lib["key"] != "o/lib" || lib["meta"] != "Go · 1 234 stars · starred by bob, ann · About o/lib" || lib["labels"].([]any)[0] != "cli" {
		t.Fatalf("first %v", lib)
	}
	// x/new is unknown to GraphQL: it keeps what the feed says.
	if fresh["key"] != "x/new" || fresh["meta"] != "starred by cy" {
		t.Fatalf("second %v", fresh)
	}
	h.run(t, request{Op: "list", List: "explore", Filter: "releases", Per: 10})
	items = h.last()["items"].([]any)
	rel := items[0].(map[string]any)
	if len(items) != 1 || rel["type"] != "release" || rel["ref"] != "v1.0" || rel["key"] != "o/r@v1.0" || rel["title"] != "First" ||
		strings.Contains(rel["meta"].(string), "o/r") {
		t.Fatalf("releases %v", items)
	}
	pages := 0
	for _, c := range h.fake.calls {
		if strings.Contains(c, "received_events?per_page=100") {
			pages++
		}
	}
	if pages != 2 {
		t.Fatalf("feed pages read: %d, want 1 per list (the fake has fewer than 100 events)", pages)
	}
}

// listOf runs an explore list and returns its event.
func (h *harness) listOf(t *testing.T, filter, query string, page int) map[string]any {
	t.Helper()
	h.run(t, request{Op: "list", List: "explore", Filter: filter, Query: query, State: "open", Page: page, Per: 15})
	return h.last()
}

func keysOf(ev map[string]any) []string {
	var keys []string
	for _, it := range ev["items"].([]any) {
		keys = append(keys, it.(map[string]any)["key"].(string))
	}
	return keys
}

func TestDiscoveryListShapes(t *testing.T) {
	h := newHarness(t, true)
	cases := []struct {
		filter, query string
		keys          string
		title, note   string
	}{
		{"topics", "", "t:go t:rust", "", ""},
		{"topic", "go", "o/r", "go", "106 523 dépôts, par étoiles"},
		{"collections", "", "c:made-in-africa c:music", "", ""},
		{"collection", "music", "o/r o/lib", "Music", "Drop the code bass."},
		{"lists", "", "l:L1", "", ""},
		{"starlist", "L1", "o/r o/lib", "Lecture", "To read"},
		{"user", "octocat", "o/r o/lib", "octocat", "The Octocat · 25 490 followers · San Francisco"},
		{"user-repos", "octocat", "octocat/hello", "octocat", ""},
		{"user-following", "octocat", "u:ann", "octocat", ""},
		{"user", "kube", "kube/kube kube/web", "kube", "Kube · Container things"},
		{"user-repos", "kube", "kube/web kube/kube", "kube", ""},
		{"user-following", "kube", "", "kube", "Une organisation ne suit personne."},
		{"repo-releases", "o/r", "o/r@v1.0 o/r@v0.9", "o/r", ""},
	}
	for _, c := range cases {
		ev := h.listOf(t, c.filter, c.query, 1)
		if got := strings.Join(keysOf(ev), " "); got != c.keys {
			t.Errorf("%s: keys %q, want %q", c.filter, got, c.keys)
		}
		if title, _ := ev["title"].(string); title != c.title {
			t.Errorf("%s: title %q", c.filter, title)
		}
		if note, _ := ev["note"].(string); note != c.note {
			t.Errorf("%s: note %q", c.filter, note)
		}
	}
	first := func(filter, query string) map[string]any {
		return h.listOf(t, filter, query, 1)["items"].([]any)[0].(map[string]any)
	}
	if r := first("topics", ""); r["type"] != "topic" || r["ref"] != "go" || r["title"] != "Go" || r["repo"] != "" {
		t.Errorf("topic row %v", r)
	}
	if r := first("collections", ""); r["type"] != "collection" || r["ref"] != "made-in-africa" || r["title"] != "Made in Africa" || r["meta"] != "Local projects" {
		t.Errorf("collection row %v", r)
	}
	if r := first("lists", ""); r["type"] != "starlist" || r["ref"] != "L1" || r["meta"] != "2 dépôts · To read" {
		t.Errorf("star list row %v", r)
	}
	if r := first("user", "octocat"); !strings.Contains(r["meta"].(string), "épinglé") {
		t.Errorf("pinned row %v", r)
	}
	if r := first("user", "kube"); !strings.Contains(r["meta"].(string), "épinglé") {
		t.Errorf("org pinned row %v", r)
	}
	if r := h.listOf(t, "user", "kube", 1)["items"].([]any)[1].(map[string]any); !strings.HasPrefix(r["meta"].(string), "Go · 3 stars") ||
		strings.Contains(r["meta"].(string), "étoilé") {
		t.Errorf("org repository row %v", r)
	}
	if r := first("user-following", "octocat"); r["type"] != "user" || r["login"] != "ann" || r["meta"] != "Ann · Builds things" {
		t.Errorf("person row %v", r)
	}
	if r := first("repo-releases", "o/r"); r["type"] != "release" || r["ref"] != "v1.0" || r["repo"] != "o/r" {
		t.Errorf("release row %v", r)
	}

	// Page 2 of a topic starts after the cursor of page 1.
	if got := keysOf(h.listOf(t, "topic", "go", 2)); len(got) != 1 || got[0] != "o/lib" {
		t.Fatalf("topic page 2 %v", got)
	}
	if !strings.Contains(h.fake.bodies["POST /graphql"], `"after":"c1"`) {
		t.Fatalf("page 2 query %s", h.fake.bodies["POST /graphql"])
	}
	// Without the cursor, page 2 reads page 1 first.
	fresh := newHarness(t, true)
	if got := keysOf(fresh.listOf(t, "topic", "go", 2)); len(got) != 1 || got[0] != "o/lib" {
		t.Fatalf("topic page 2 without cursor %v", got)
	}
}

func TestReleaseDocumentAndRepositoryHead(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "release", Repo: "o/r", Query: "v1.0"})
	doc := h.last()
	head := doc["head"].(map[string]any)
	if head["kind"] != "release" || head["tag"] != "v1.0" || head["title"] != "First" || head["author"] != "ann" || head["repo"] != "o/r" {
		t.Fatalf("head %v", head)
	}
	if b := doc["blocks"].([]any)[0].(map[string]any); b["t"] != "Notes" {
		t.Fatalf("blocks %v", doc["blocks"])
	}
	h.run(t, request{Op: "repo", Repo: "o/r"})
	head = h.last()["head"].(map[string]any)
	if head["owner"] != "o" || head["pulls"] != 4.0 || head["releases"] != 2.0 || len(head["topics"].([]any)) != 2 {
		t.Fatalf("repo head %v", head)
	}
	for _, c := range h.fake.calls {
		if strings.HasPrefix(c, "GET /search/") {
			t.Fatalf("the repository used the search bucket: %s", c)
		}
	}
	if got := slotOf("release"); got != "doc" {
		t.Fatalf("release slot %s", got)
	}
}

func TestOpensRequestForEveryRowType(t *testing.T) {
	list := func(filter, query string) request {
		return request{Op: "list", List: "explore", Filter: filter, Query: query, State: "open", Page: 1, Per: 15}
	}
	cases := []struct {
		rw   row
		want request
	}{
		{row{Type: "pr", Repo: "o/r", Number: 12}, request{Op: "thread", Repo: "o/r", Number: 12}},
		{row{Type: "release", Repo: "o/r"}, request{Op: "repo", Repo: "o/r"}},
		{row{Type: "release", Repo: "o/r", Ref: "v1.0"}, request{Op: "release", Repo: "o/r", Query: "v1.0"}},
		{row{Type: "user", Login: "octocat"}, list("user", "octocat")},
		{row{Type: "topic", Ref: "go"}, list("topic", "go")},
		{row{Type: "collection", Ref: "music"}, list("collection", "music")},
		{row{Type: "starlist", Ref: "L1"}, list("starlist", "L1")},
		{row{Type: "section", Ref: ""}, list("", "")},
	}
	for _, c := range cases {
		if got := opensRequest(c.rw, 15); cacheKey(got) != cacheKey(c.want) {
			t.Errorf("%+v opens %+v, want %+v", c.rw, got, c.want)
		}
	}
}

func TestPackIncludesDiscovery(t *testing.T) {
	h := packHarness(t)
	h.run(t, request{Op: "bookmark", Item: &row{Key: "t:go", Type: "topic", Ref: "go", Title: "Go"}, On: true})
	h.app.visit(row{Type: "user", Login: "octocat", Title: "octocat"})
	// Two rows a page, so that the three trending rows make a page 2.
	h.prepPer(t, false, 2)
	pack := h.app.packCache()
	list := func(filter, query string, page int) request {
		return request{Op: "list", List: "explore", Filter: filter, Query: query, State: "open", Page: page, Per: 2}
	}
	want := map[string]request{
		"trending":         list("", "", 1),
		"trending page 2":  list("", "", 2),
		"foryou":           list("foryou", "", 1),
		"releases":         list("releases", "", 1),
		"lists":            list("lists", "", 1),
		"topics":           list("topics", "", 1),
		"collections":      list("collections", "", 1),
		"star list":        list("starlist", "L1", 1),
		"bookmarked topic": list("topic", "go", 1),
		"visited user":     list("user", "octocat", 1),
		"trending readme":  {Op: "repo", Repo: "backnotprop/plannotator"},
		"foryou readme":    {Op: "repo", Repo: "x/new"},
		"star list readme": {Op: "repo", Repo: "o/lib"},
		"release notes":    {Op: "release", Repo: "o/r", Query: "v1.0"},
	}
	for name, r := range want {
		if !pack.has(r) {
			t.Errorf("%s not in the pack", name)
		}
	}
	if pack.has(list("hub", "", 1)) || pack.has(list("saved", "", 1)) {
		t.Error("a local list went to the pack")
	}
	if w := h.fake.writes(); len(w) != 0 {
		t.Fatalf("the prefetch wrote to GitHub: %v", w)
	}
	if h.fake.webAuth != 0 {
		t.Fatal("a web page got the token")
	}
	// The prefetch opened lists and documents: none went to the history.
	if got := h.app.history.entries(); len(got) != 1 || got[0].Key != "u:octocat" || got[0].Visits != 1 {
		t.Fatalf("history after the prefetch %+v", got)
	}
}

func TestPrepRefusedOnLowSpace(t *testing.T) {
	h := packHarness(t)
	old := freeBytes
	t.Cleanup(func() { freeBytes = old })
	freeBytes = func(string) (int64, error) { return 1 << 30, nil }
	h.prep(t, false)
	if st := h.app.loadPackState(); st.Outcome != "failed" || st.At != 0 {
		t.Fatalf("state %+v", st)
	}
	if ev := h.lastOf("prep"); ev["message"] != "Espace insuffisant : moins de 1,5 Go libre sur la tablette." {
		t.Fatalf("message %v", ev["message"])
	}
	if n, _ := dirUsage(h.app.packCache().dir); n != 0 {
		t.Fatalf("%d answers written", n)
	}
}

func TestPrepStopsWhenSpaceDrops(t *testing.T) {
	h := packHarness(t)
	old := freeBytes
	t.Cleanup(func() { freeBytes = old })
	var calls atomic.Int32
	freeBytes = func(string) (int64, error) {
		if calls.Add(1) > 5 {
			return 1 << 30, nil
		}
		return 8 << 30, nil
	}
	h.prep(t, false)
	if st := h.app.loadPackState(); st.Outcome != "failed" {
		t.Fatalf("state %+v", st)
	}
	if ev := h.lastOf("prep"); !strings.HasPrefix(ev["message"].(string), "Espace insuffisant") {
		t.Fatalf("message %v", ev["message"])
	}
	if n, _ := dirUsage(h.app.packCache().dir); n == 0 || n > 4 {
		t.Fatalf("%d answers written before the stop", n)
	}
}

func TestBrowsingCacheSkipsWritesOnLowSpace(t *testing.T) {
	h := cachedHarness(t)
	old := freeBytes
	t.Cleanup(func() { freeBytes = old })
	freeBytes = func(string) (int64, error) { return 1 << 30, nil }
	h.run(t, request{Op: "thread", Repo: "o/r", Number: 12})
	if h.last()["ev"] != "doc" {
		t.Fatalf("got %v", h.last())
	}
	if n, _ := dirUsage(h.app.cache.dir); n != 0 {
		t.Fatalf("%d answers cached with too little space", n)
	}
}
