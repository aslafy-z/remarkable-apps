package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeWeb serves feeds, the vote APIs and article pages for the app
// tests. Every URL points back at the server.
func fakeWeb(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	now := time.Now().UTC()
	rss := func(items string) string {
		return `<?xml version="1.0"?><rss version="2.0"><channel><title>T</title><link>` + srv.URL + `</link>` + items + `</channel></rss>`
	}
	rssItem := func(title, path string, age time.Duration) string {
		return fmt.Sprintf(`<item><title>%s</title><link>%s%s</link><pubDate>%s</pubDate><description>Excerpt of %s.</description></item>`,
			title, srv.URL, path, now.Add(-age).Format(time.RFC1123Z), title)
	}
	mux.HandleFunc("/infra.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"v1"`)
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		fmt.Fprint(w, rss(rssItem("Cluster outage postmortem in detail", "/outage", 3*time.Hour)+
			rssItem("Talos 1.12 brings TPM disk encryption", "/talos", 5*time.Hour)))
	})
	mux.HandleFunc("/secu.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, rss(rssItem("A container escape in runc explained", "/runc", 2*time.Hour)))
	})
	mux.HandleFunc("/broken.xml", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gone", http.StatusNotFound)
	})
	mux.HandleFunc("/algolia/search", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"hits":[{"objectID":"101","title":"Cluster outage postmortem in detail","url":"%s/outage","points":640,"num_comments":210,"created_at_i":%d},
			{"objectID":"102","title":"Off-topic business news","url":"%s/biz","points":300,"num_comments":10,"created_at_i":%d}]}`,
			srv.URL, now.Add(-4*time.Hour).Unix(), srv.URL, now.Add(-4*time.Hour).Unix())
	})
	mux.HandleFunc("/algolia/search_by_date", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"hits":[]}`)
	})
	mux.HandleFunc("/algolia/items/101", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"title":"Cluster outage postmortem in detail","points":640,"children":[
			{"author":"alice","text":"<p>Great write-up.</p>","created_at_i":%d,"children":[{"author":"bob","text":"Agreed","created_at_i":%d,"children":[]}]}]}`,
			now.Unix()-3600, now.Unix()-1800)
	})
	lob := func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `[{"short_id":"abc123","title":"A container escape in runc explained","url":"%s/runc","score":55,"comment_count":12,
			"created_at":"%s","comments_url":"https://lobste.rs/s/abc123","tags":["security","linux"]}]`, srv.URL, now.Add(-time.Hour).Format(time.RFC3339))
	}
	for _, p := range []string{"/lobsters/hottest.json", "/lobsters/page/2.json", "/lobsters/page/3.json", "/lobsters/newest.json"} {
		mux.HandleFunc(p, lob)
	}
	mux.HandleFunc("/lobsters/s/abc123.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"title":"A container escape in runc explained","score":55,"comments":[
			{"comment":"<p>Top</p>","depth":0,"created_at":"2026-12-04T07:00:00Z","commenting_user":"carol"},
			{"comment":"<p>Reply</p>","depth":1,"created_at":"2026-12-04T07:10:00Z","commenting_user":"dave"},
			{"comment":"<p>Second top</p>","depth":0,"created_at":"2026-12-04T07:20:00Z","commenting_user":"erin"}]}`)
	})
	mux.HandleFunc("/ghapi/search/repositories", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"items":[{"full_name":"acme/kubetui","html_url":"%s/acme/kubetui","description":"A terminal UI for Kubernetes clusters",
			"stargazers_count":800,"language":"Go","created_at":"%s","license":{"spdx_id":"Apache-2.0"}}]}`, srv.URL, now.Add(-30*time.Hour).Format(time.RFC3339))
	})
	mux.HandleFunc("/gh/trending", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><article class="Box-row"><h2><a href="/acme/rustdns">acme / rustdns</a></h2>
			<p>A DNS resolver CLI in Rust</p><span itemprop="programmingLanguage">Rust</span>
			<a href="/acme/rustdns/stargazers">1,204</a><span>150 stars today</span></article></body></html>`)
	})
	mux.HandleFunc("/hf/api/daily_papers", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"paper":{"id":"2512.01234","title":"Agents as infrastructure","summary":"We study agents.","upvotes":42},"publishedAt":"`+now.Add(-6*time.Hour).Format(time.RFC3339)+`"}]`)
	})
	page := func(title string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `<html><head><title>%s</title></head><body><article><h1>%s</h1>
				<p>%s</p><img src="/img.png" width="400" height="300"><p>%s</p></article></body></html>`,
				title, title, strings.Repeat("A long paragraph about the topic. ", 30), strings.Repeat("More text. ", 40))
		}
	}
	for _, p := range []string{"/outage", "/talos", "/runc", "/biz", "/acme/kubetui", "/gh/acme/rustdns", "/arxiv/abs/2512.01234"} {
		mux.HandleFunc(p, page("Page "+p))
	}
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		img := image.NewRGBA(image.Rect(0, 0, 400, 300))
		for x := 0; x < 400; x++ {
			img.Set(x, 150, color.Black)
		}
		png.Encode(w, img)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

type recorder struct {
	mu     sync.Mutex
	events []map[string]any
	sizes  []int
}

func (r *recorder) emit(v any) error {
	body, err := encodeEvent(v)
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	r.mu.Lock()
	r.events = append(r.events, m)
	r.sizes = append(r.sizes, len(body))
	r.mu.Unlock()
	return nil
}

func (r *recorder) find(ev string, req float64) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []map[string]any
	for _, e := range r.events {
		if e["ev"] == ev && (req < 0 || e["req"] == req) {
			out = append(out, e)
		}
	}
	return out
}

func (r *recorder) wait(t *testing.T, ev string, req float64, pred func(map[string]any) bool) map[string]any {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range r.find(ev, req) {
			if pred == nil || pred(e) {
				return e
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no %s event for req %v", ev, req)
	return nil
}

func testApp(t *testing.T, srv *httptest.Server) (*app, *recorder) {
	t.Helper()
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	os.WriteFile(key, []byte("test-key\n"), 0o600)
	a := newApp(paths{Data: filepath.Join(dir, "data"), Cache: filepath.Join(dir, "cache"), KeyFile: key})
	a.http = newHTTPClient(true, "")
	a.ep = endpoints{Algolia: srv.URL + "/algolia", Lobsters: srv.URL + "/lobsters", GitHubAPI: srv.URL + "/ghapi",
		GitHub: srv.URL + "/gh", HF: srv.URL + "/hf", Arxiv: srv.URL + "/arxiv"}
	a.base = []source{
		{Name: "Infra blog", Feed: srv.URL + "/infra.xml", Section: "infra", Tier: 1},
		{Name: "Secu blog", Feed: srv.URL + "/secu.xml", Section: "secu", Tier: 2},
		{Name: "Broken", Feed: srv.URL + "/broken.xml", Section: "dev", Tier: 2},
	}
	calls := 0
	a.llm.call = func(ctx context.Context, key, system, prompt string) (string, int, int, error) {
		calls++
		if key != "test-key" {
			t.Errorf("key = %q", key)
		}
		n := strings.Count(prompt, "titre:")
		var parts []string
		for i := 0; i < n; i++ {
			parts = append(parts, fmt.Sprintf(`{"id": %d, "why": "Raison %d", "brief": ["a", "b", "c"]}`, i, i))
		}
		return "Voici :\n[" + strings.Join(parts, ",") + "]", 1000, 200, nil
	}
	rec := &recorder{}
	a.emit = rec.emit
	a.attached = true
	return a, rec
}

func send(a *app, v map[string]any) {
	body, _ := json.Marshal(v)
	a.handle(body)
}

func TestAppEditionFlow(t *testing.T) {
	srv := fakeWeb(t)
	a, rec := testApp(t, srv)
	if err := a.refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	send(a, map[string]any{"op": "edition", "req": 1})
	ed := rec.wait(t, "edition", 1, nil)
	stories := ed["stories"].([]any)
	if len(stories) < 3 {
		t.Fatalf("edition has %d stories: %v", len(stories), ed)
	}
	var outage, runc map[string]any
	for _, s := range stories {
		row := s.(map[string]any)
		switch {
		case strings.HasPrefix(row["t"].(string), "Cluster outage"):
			outage = row
		case strings.HasPrefix(row["t"].(string), "A container escape"):
			runc = row
		}
		if strings.HasPrefix(row["t"].(string), "Off-topic") {
			t.Errorf("unclassified story in La Une: %v", row)
		}
	}
	if outage == nil || outage["hn"] != float64(640) || outage["n"] != float64(2) || outage["sec"] != "infra" {
		t.Fatalf("outage row = %v", outage)
	}
	if outage["why"] != nil {
		t.Errorf("a note was written from a short excerpt: %v", outage)
	}
	if runc == nil || runc["lob"] != float64(55) || runc["lobId"] != "abc123" {
		t.Errorf("runc row = %v", runc)
	}
	status := a.statusEvent()
	if status.Sources != 3 || status.SourcesOK != 2 || len(status.Failed) != 1 {
		t.Errorf("status = %+v", status)
	}

	// Feedback marks the row and survives a reload of the state.
	id := outage["id"].(string)
	send(a, map[string]any{"op": "feedback", "id": id, "kind": "more"})
	ev := rec.wait(t, "story", -1, func(e map[string]any) bool { return e["id"] == id })
	if ev["row"].(map[string]any)["mark"] != "more" {
		t.Errorf("story event = %v", ev)
	}
	again := newApp(a.paths)
	if again.fb.Marks[id].Kind != "more" || len(again.fb.Topics) == 0 {
		t.Errorf("feedback not persisted: %+v", again.fb)
	}

	// Article with its image, then a discussion of each site.
	send(a, map[string]any{"op": "article", "req": 2, "id": id, "imgw": 1000, "imgh": 1400})
	doc := rec.wait(t, "doc", 2, func(e map[string]any) bool { return e["last"] == true })
	_ = doc
	img := rec.wait(t, "image", 2, nil)
	if img["path"] == nil {
		t.Errorf("image event = %v", img)
	}
	send(a, map[string]any{"op": "discussion", "req": 3, "id": id, "site": "hn"})
	d := rec.wait(t, "doc", 3, func(e map[string]any) bool { return e["seq"] == float64(0) })
	if !strings.Contains(fmt.Sprint(d["blocks"]), "alice") || d["mode"] != "hn" {
		t.Errorf("hn discussion = %v", d)
	}
	send(a, map[string]any{"op": "discussion", "req": 4, "id": runc["id"], "site": "lobsters"})
	d = rec.wait(t, "doc", 4, nil)
	if !strings.Contains(fmt.Sprint(d["blocks"]), "dave") {
		t.Errorf("lobsters discussion = %v", d)
	}
	if !a.statusEvent().Offline && len(a.reads) == 0 {
		t.Error("opening did not mark read")
	}

	// Save, prefetch, then read everything with the network gone.
	send(a, map[string]any{"op": "save", "id": runc["id"], "on": true})
	a.prefetch(context.Background())
	st := a.statusEvent()
	if st.LLMNotes != st.UneTotal {
		t.Errorf("notes after prefetch: %d / %d", st.LLMNotes, st.UneTotal)
	}
	if note, ok := a.llm.noteFor(a.pool[id]); !ok || len(note.Brief) != 3 {
		t.Errorf("outage note = %+v", note)
	}
	if st.UneStored != st.UneTotal || st.SavedStored != 1 {
		t.Errorf("prefetch: une %d/%d saved %d/%d", st.UneStored, st.UneTotal, st.SavedStored, st.SavedTotal)
		for _, id := range a.ed.IDs {
			d, _ := a.loadDoc(id, articleFile)
			t.Logf("%s %q complete=%v failed=%q", id, a.pool[id].URL, d.Complete, d.Failed)
		}
	}
	srv.Close()
	if err := a.refresh(context.Background()); err == nil {
		t.Error("refresh without network succeeded")
	}
	if st := a.statusEvent(); !st.Offline || len(st.Failed) != 1 {
		t.Errorf("after an offline refresh: offline %v, %d failed feeds (want the 1 failing before)", st.Offline, len(st.Failed))
	}
	send(a, map[string]any{"op": "article", "req": 5, "id": runc["id"], "imgw": 1000, "imgh": 1400})
	doc = rec.wait(t, "doc", 5, func(e map[string]any) bool { return e["seq"] == float64(0) })
	if doc["offline"] != true || doc["failed"] != nil {
		t.Errorf("offline article = %v", doc)
	}
	rec.wait(t, "image", 5, func(e map[string]any) bool { return e["path"] != nil })
	send(a, map[string]any{"op": "discussion", "req": 6, "id": runc["id"], "site": "lobsters"})
	if d := rec.wait(t, "doc", 6, nil); d["offline"] != true {
		t.Errorf("offline discussion = %v", d)
	}
	send(a, map[string]any{"op": "saved", "req": 7})
	saved := rec.wait(t, "list", 7, nil)
	if rows := saved["stories"].([]any); len(rows) != 1 || rows[0].(map[string]any)["stored"] != "ok" {
		t.Errorf("saved list = %v", saved)
	}

	rec.mu.Lock()
	for i, n := range rec.sizes {
		if n > 170_000 {
			t.Errorf("event %d is %d bytes", i, n)
		}
	}
	rec.mu.Unlock()
}

func TestAppSectionAndSources(t *testing.T) {
	srv := fakeWeb(t)
	a, rec := testApp(t, srv)
	if err := a.refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	send(a, map[string]any{"op": "section", "req": 1, "section": "oss"})
	list := rec.wait(t, "list", 1, nil)
	text := fmt.Sprint(list["stories"])
	if !strings.Contains(text, "acme/kubetui") || !strings.Contains(text, "acme/rustdns") {
		t.Errorf("oss section = %v", text)
	}
	send(a, map[string]any{"op": "section", "req": 2, "section": "ia"})
	if !strings.Contains(fmt.Sprint(rec.wait(t, "list", 2, nil)["stories"]), "Agents as infrastructure") {
		t.Error("HF paper missing from IA")
	}
	// Tier, mute and remove of a source.
	feed := srv.URL + "/secu.xml"
	send(a, map[string]any{"op": "sourceSet", "req": 3, "kind": "tier", "feed": feed, "tier": 1})
	ev := rec.wait(t, "sources", 3, nil)
	if !strings.Contains(fmt.Sprint(ev["sources"]), "tier:1") {
		t.Errorf("sources = %v", ev)
	}
	send(a, map[string]any{"op": "sourceSet", "req": 4, "kind": "remove", "feed": feed, "on": true})
	rec.wait(t, "sources", 4, nil)
	if n := len(a.cfg.active(a.base)); n != 2 {
		t.Errorf("active sources = %d", n)
	}
	// Bytes of a large discovery event stay under the record limit.
	send(a, map[string]any{"op": "discover", "req": 5})
	d := rec.wait(t, "discover", 5, nil)
	if c := d["candidates"].([]any); len(c) == 0 {
		t.Errorf("no candidates from the seed")
	}
	rec.mu.Lock()
	for _, n := range rec.sizes {
		if n > 170_000 {
			t.Errorf("event of %d bytes", n)
		}
	}
	rec.mu.Unlock()
}

func TestLLMBudgetAndParse(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	os.WriteFile(key, []byte("k"), 0o600)
	s := newSummarizer(key, filepath.Join(dir, "llm.json"), nil)
	var stories []*story
	for i := 0; i < 25; i++ {
		stories = append(stories, &story{ID: itoa(i), Title: "Story " + itoa(i), URL: "https://x.example/" + itoa(i), Section: "dev", Summary: strings.Repeat("summary ", 20)})
	}
	calls := 0
	s.call = func(ctx context.Context, key, system, prompt string) (string, int, int, error) {
		calls++
		return `[{"id": "0", "why": "Première raison", "brief": ["1","2","3","4"]}, {"id": 1, "why": ""}]`, 125_000, 1000, nil
	}
	n, err := s.summarize(context.Background(), stories, now, nil)
	if calls != 2 || err != errBudget {
		t.Errorf("calls = %d err = %v: the budget should stop the third batch", calls, err)
	}
	if n != 2 {
		t.Errorf("notes = %d", n)
	}
	if note, ok := s.noteFor(stories[0]); !ok || note.Why != "Première raison" || len(note.Brief) != 3 {
		t.Errorf("note = %+v", note)
	}
	// Cached: a new run does not call again for those, and the next day
	// has a new budget.
	calls = 0
	s.summarize(context.Background(), stories[:1], now, nil)
	if calls != 0 {
		t.Error("cached note fetched again")
	}
	in, _, _, _ := s.usage(now.Add(24 * time.Hour))
	if in != 0 {
		t.Errorf("budget not reset: %d", in)
	}
	// Without a key nothing is called.
	off := newSummarizer(filepath.Join(dir, "missing"), "", nil)
	off.call = s.call
	calls = 0
	off.summarize(context.Background(), stories, now, nil)
	if calls != 0 || off.enabled() {
		t.Error("summarizer ran without a key")
	}
	if !bytes.Contains([]byte(llmPrompt(stories[:2])), []byte("titre: Story 1")) {
		t.Error("prompt")
	}
}
