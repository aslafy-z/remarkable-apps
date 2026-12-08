package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// packHarness is a cached harness with fast prefetch settings.
func packHarness(t *testing.T) *harness {
	t.Helper()
	h := cachedHarness(t)
	h.app.gh.offlineFile = filepath.Join(t.TempDir(), "offline")
	h.app.attached = true
	pace, wait, netWait := searchPace, rateLimitWait, networkRetryWait
	searchPace, rateLimitWait, networkRetryWait = 0, 0, 0
	t.Cleanup(func() { searchPace, rateLimitWait, networkRetryWait = pace, wait, netWait })
	return h
}

// prep runs a prefetch to its end.
func (h *harness) prep(t *testing.T, auto bool) {
	t.Helper()
	h.prepPer(t, auto, 15)
}

// prepPer runs a prefetch of per rows a page to its end.
func (h *harness) prepPer(t *testing.T, auto bool, per int) {
	t.Helper()
	if !h.app.startPrep(auto, per) {
		t.Fatal("the prefetch did not start")
	}
	h.app.prep.mu.Lock()
	finished := h.app.prep.finished
	h.app.prep.mu.Unlock()
	select {
	case <-finished:
	case <-time.After(20 * time.Second):
		t.Fatal("the prefetch did not end")
	}
}

func (h *harness) lastOf(ev string) map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.evs) - 1; i >= 0; i-- {
		if h.evs[i]["ev"] == ev {
			return h.evs[i]
		}
	}
	return nil
}

// writes lists the requests that change something on GitHub. GraphQL
// posts are reads here.
func (f *fakeGitHub) writes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if !strings.HasPrefix(c, "GET ") && !strings.HasPrefix(c, "POST /graphql") && !strings.HasPrefix(c, "POST /login/") {
			out = append(out, c)
		}
	}
	return out
}

func TestPrefetchFillsThePackWithTheWorkSet(t *testing.T) {
	h := packHarness(t)
	h.prep(t, false)
	pack := h.app.packCache()
	// The keys main.qml's requestList and loadDoc produce.
	list := func(l, filter string, page int) request {
		return request{Op: "list", List: l, Filter: filter, State: "open", Page: page, Per: 15}
	}
	want := map[string]request{
		"home":           {Op: "home"},
		"inbox p1":       list("inbox", "", 1),
		"inbox p8":       list("inbox", "", 8),
		"review":         list("pulls", "review", 1),
		"mine":           list("pulls", "created", 1),
		"assigned":       list("issues", "assigned", 1),
		"repos":          list("repos", "", 1),
		"conversation":   {Op: "thread", Repo: "o/r", Number: 12},
		"diff":           {Op: "files", Repo: "o/r", Number: 12},
		"linked issue":   {Op: "thread", Repo: "o/r", Number: 3},
		"readme":         {Op: "repo", Repo: "o/r"},
		"readme 2":       {Op: "repo", Repo: "o/lib"},
		"release's repo": {Op: "repo", Repo: "o/r"},
	}
	for name, r := range want {
		if !pack.has(r) {
			t.Errorf("%s not in the pack", name)
		}
	}
	if pack.has(list("inbox", "", 9)) {
		t.Error("the inbox went past its page cap")
	}
	if entries, _ := os.ReadDir(h.app.cache.dir); len(entries) != 1 || entries[0].Name() != "pack" {
		t.Errorf("the prefetch wrote to the browsing cache: %v", entries)
	}
	ev := h.lastOf("prep")
	if ev["running"] != false || ev["items"].(float64) < 10 || ev["bytes"].(float64) <= 0 || ev["at"].(float64) == 0 {
		t.Fatalf("final event %v", ev)
	}
	if w := h.fake.writes(); len(w) != 0 {
		t.Fatalf("the prefetch wrote to GitHub: %v", w)
	}

	// Offline, a prefetched view replays like a visited one, and lists
	// say which rows open a stored document.
	h.server.Close()
	h.clearEvents()
	h.run(t, request{Op: "files", Req: 5, Repo: "o/r", Number: 12})
	if ev := h.last(); ev["offline"] != true || ev["req"].(float64) != 5 {
		t.Fatalf("diff offline: %v", ev)
	}
	h.run(t, request{Op: "list", Req: 6, List: "inbox", State: "open", Page: 1, Per: 15})
	avail := h.last()["avail"].(map[string]any)
	if avail["n7"] != true || avail["n8"] != true {
		t.Fatalf("avail %v", avail)
	}
	h.run(t, request{Op: "home", Req: 7, Refs: []docRef{{Key: "o/r#12", Type: "pr", Repo: "o/r", Number: 12}, {Key: "x/y#1", Type: "issue", Repo: "x/y", Number: 1}}})
	avail = h.last()["avail"].(map[string]any)
	if avail["o/r#12"] != true || avail["x/y#1"] != false {
		t.Fatalf("home avail %v", avail)
	}
}

func TestPrefetchReplacesThePackAndKeepsFailedItems(t *testing.T) {
	h := packHarness(t)
	pack := h.app.packCache()
	gone := request{Op: "thread", Repo: "old/gone", Number: 1}
	if err := pack.save(gone, cachedView{SyncedAt: 1, Events: nil}); err != nil {
		t.Fatal(err)
	}
	h.prep(t, false)
	if pack.has(gone) {
		t.Fatal("an answer no longer in the work set stayed in the pack")
	}
	// A rerun where one item fails keeps its previous copy.
	h.fake.mu.Lock()
	h.fake.failPath = "/repos/o/lib/readme"
	h.fake.mu.Unlock()
	h.prep(t, false)
	if !pack.has(request{Op: "repo", Repo: "o/lib"}) {
		t.Fatal("the previous copy of a failed item was removed")
	}
	if ev := h.lastOf("prep"); ev["failed"].(float64) != 1 {
		t.Fatalf("failed count: %v", ev)
	}
}

func TestFailedListKeepsThePreviousPack(t *testing.T) {
	h := packHarness(t)
	h.prep(t, false)
	pack := h.app.packCache()
	doc := request{Op: "thread", Repo: "o/r", Number: 12}
	before := h.app.loadPackState().At
	h.fake.mu.Lock()
	h.fake.failPath = "/notifications"
	h.fake.mu.Unlock()
	h.prep(t, false)
	if !pack.has(doc) || !pack.has(request{Op: "repo", Repo: "o/r"}) {
		t.Fatal("a failed list removed documents of the previous pack")
	}
	st := h.app.loadPackState()
	if st.Outcome != "failed" || st.At != before {
		t.Fatalf("state %+v, previous run at %d", st, before)
	}
	if ev := h.lastOf("prep"); !strings.Contains(ev["message"].(string), "pack précédent gardé") {
		t.Fatalf("message %v", ev["message"])
	}
}

// tests/keys.json holds the requests the frontend sends for the views the
// pack covers, as tst_app.qml checks them; the pack must hold each.
func TestPackKeysMatchTheFrontendRequests(t *testing.T) {
	data, err := os.ReadFile("../tests/keys.json")
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatal(err)
	}
	h := packHarness(t)
	// The explore lists the pack covers through the bookmarks and the
	// history.
	h.run(t, request{Op: "bookmark", Item: &row{Type: "topic", Ref: "go", Title: "Go"}, On: true})
	h.app.visit(row{Type: "user", Login: "octocat", Title: "octocat"})
	h.prep(t, false)
	for name, raw := range keys {
		var r request
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		if !h.app.packCache().has(r) {
			t.Errorf("%s: the frontend's request %s is not in the pack", name, raw)
		}
	}
}

func TestPackStaysWithinItsBound(t *testing.T) {
	h := packHarness(t)
	old := maxPackBytes
	maxPackBytes = 4 << 10
	t.Cleanup(func() { maxPackBytes = old })
	h.prep(t, false)
	ev := h.lastOf("prep")
	if !strings.Contains(ev["message"].(string), "Pack plein") {
		t.Fatalf("message %v", ev["message"])
	}
	files, size := dirUsage(h.app.packCache().dir)
	if files == 0 || size > maxPackBytes {
		t.Fatalf("pack %d files, %d bytes over %d", files, size, maxPackBytes)
	}
	// The first answers fetched are the most wanted: they stay.
	pack := h.app.packCache()
	for _, r := range []request{{Op: "home"}, {Op: "list", List: "inbox", State: "open", Page: 1, Per: 15}} {
		if !pack.has(r) {
			t.Fatalf("%s %s dropped by the bound", r.Op, r.List)
		}
	}
	// A bound stop is still a complete run.
	if h.app.loadPackState().At == 0 {
		t.Fatal("a run stopped by the bound was not recorded")
	}
}

func TestBrowsingNeverEvictsThePack(t *testing.T) {
	h := packHarness(t)
	h.prep(t, false)
	before, _ := dirUsage(h.app.packCache().dir)
	for i := range maxCachedViews + 20 {
		if err := h.app.cache.save(request{Op: "thread", Repo: "a/b", Number: i + 1}, cachedView{SyncedAt: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if after, _ := dirUsage(h.app.packCache().dir); after != before {
		t.Fatalf("pack went from %d to %d answers", before, after)
	}
	if n, _ := dirUsage(h.app.cache.dir); n != maxCachedViews {
		t.Fatalf("browsing cache holds %d answers", n)
	}
}

func TestPackAndLogHoldNoToken(t *testing.T) {
	h := packHarness(t)
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	h.fake.mu.Lock()
	h.fake.failPath = "/repos/o/lib/readme"
	h.fake.mu.Unlock()
	h.prep(t, false)
	dir := h.app.packCache().dir
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		if strings.Contains(string(data), testToken) || strings.Contains(string(data), "Bearer") {
			t.Fatalf("token in %s", e.Name())
		}
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("pack mode %v", info.Mode())
	}
	if strings.Contains(logs.String(), testToken) || strings.Contains(logs.String(), "Bearer") {
		t.Fatalf("token in the log: %s", logs.String())
	}
	h.run(t, request{Op: "logout"})
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("pack kept after sign-out")
	}
}

func TestAutoPrepRunsOnlyWhenStale(t *testing.T) {
	now := time.Now()
	ago := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	cases := []struct {
		name  string
		st    packState
		stale bool
	}{
		{"never run", packState{}, true},
		{"fresh", packState{At: ago(time.Hour)}, false},
		{"old", packState{At: ago(7 * time.Hour)}, true},
		{"cancelled recently", packState{At: ago(7 * time.Hour), TriedAt: ago(time.Hour), Outcome: "cancelled"}, false},
		{"failed recently", packState{At: ago(7 * time.Hour), TriedAt: ago(5 * time.Minute), Outcome: "failed"}, false},
		{"failed a while ago", packState{At: ago(7 * time.Hour), TriedAt: ago(20 * time.Minute), Outcome: "failed"}, true},
	}
	for _, c := range cases {
		if got := packStale(c.st, now); got != c.stale {
			t.Errorf("%s: stale %t", c.name, got)
		}
	}
	h := packHarness(t)
	h.prep(t, true)
	if h.app.startPrep(true, 15) {
		t.Fatal("an auto run started right after a complete one")
	}
	if !h.app.startPrep(false, 15) {
		t.Fatal("a manual run was refused")
	}
	h.app.stopPrep()
	if st := h.app.loadPackState(); st.Outcome != "cancelled" {
		t.Fatalf("state after cancel %+v", st)
	}
}

func TestOfflineSwitchReplaysWithoutDialling(t *testing.T) {
	h := packHarness(t)
	h.prep(t, false)
	h.run(t, request{Op: "network", Offline: true})
	if ev := h.last(); ev["ev"] != "network" || ev["offline"] != true {
		t.Fatalf("got %v", ev)
	}
	h.fake.mu.Lock()
	calls := len(h.fake.calls)
	h.fake.mu.Unlock()
	h.run(t, request{Op: "thread", Req: 3, Repo: "o/r", Number: 12})
	if ev := h.last(); ev["offline"] != true || ev["head"].(map[string]any)["headOid"] != "abc123" {
		t.Fatalf("got %v", ev)
	}
	h.run(t, request{Op: "act", Action: "approve", Repo: "o/r", Number: 12, Kind: "pr", Title: "Fix it", CanReview: true, Commit: "abc123"})
	if ev := h.last(); ev["action"] != "draft" {
		t.Fatalf("got %v", ev)
	}
	if h.app.startPrep(false, 15) {
		t.Fatal("a prefetch started with the switch on")
	}
	h.fake.mu.Lock()
	if len(h.fake.calls) != calls {
		t.Fatalf("requests reached GitHub: %v", h.fake.calls[calls:])
	}
	h.fake.mu.Unlock()
	h.run(t, request{Op: "network", Offline: false})
	if h.app.gh.forcedOffline() {
		t.Fatal("the switch stayed on")
	}
}

func TestCaptivePortalCountsAsOffline(t *testing.T) {
	h := newHarness(t, true)
	var out map[string]any
	_, err := h.app.gh.do(context.Background(), http.MethodGet, "/html", nil, &out, "")
	if code, _ := describeError(err); code != "network" {
		t.Fatalf("got %v", err)
	}
}

func TestOneLostRequestDoesNotEndTheRun(t *testing.T) {
	h := packHarness(t)
	flaky := &flakyTransport{next: h.app.gh.http.Transport, path: "/repos/o/lib/readme"}
	h.app.gh.http.Transport = flaky
	h.prep(t, false)
	if flaky.failed != 1 {
		t.Fatalf("the dial error was injected %d times", flaky.failed)
	}
	if st := h.app.loadPackState(); st.At == 0 || st.Outcome != "" {
		t.Fatalf("state %+v", st)
	}
	if !h.app.packCache().has(request{Op: "repo", Repo: "o/lib"}) {
		t.Fatal("the retried item is missing")
	}
}

// flakyTransport fails the first request to path with a dial error.
type flakyTransport struct {
	next   http.RoundTripper
	path   string
	mu     sync.Mutex
	failed int
}

func (f *flakyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	fail := r.URL.Path == f.path && f.failed == 0
	if fail {
		f.failed++
	}
	f.mu.Unlock()
	if fail {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	}
	return f.next.RoundTrip(r)
}
