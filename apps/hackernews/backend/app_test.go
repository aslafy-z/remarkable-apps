package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeHN serves a minimal Hacker News: a feed, items, an Algolia tree and a
// linked page.
type fakeHN struct {
	server       *httptest.Server
	algoliaFails bool

	mu sync.Mutex
	// Requests served, by path.
	hits map[string]int
	// Item requests answer HTTP 503, as when the API cannot be reached.
	itemsFail bool
}

func (f *fakeHN) hitCount(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[path]
}

func (f *fakeHN) setItemsFail(on bool) {
	f.mu.Lock()
	f.itemsFail = on
	f.mu.Unlock()
}

func newFakeHN(t *testing.T) *fakeHN {
	t.Helper()
	f := &fakeHN{hits: map[string]int{}}
	mux := http.NewServeMux()
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits[r.URL.Path]++
		fail := f.itemsFail && strings.HasPrefix(r.URL.Path, "/fb/item/")
		f.mu.Unlock()
		if fail {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.server.Close)

	now := time.Now().Unix()
	items := map[int]item{
		4:  {ID: 4, Type: "story", By: "alice", Time: now, Title: "Illustrated", URL: f.server.URL + "/illustrated"},
		1:  {ID: 1, Type: "story", By: "alice", Time: now - 7200, Title: "Linked story", URL: f.server.URL + "/page", Score: 120, Descendants: 3, Kids: []int{11, 10}},
		2:  {ID: 2, Type: "story", By: "bob", Time: now - 60, Title: "Ask HN: a question", Text: "The <i>question</i> body.", Score: 5},
		3:  {ID: 3, Type: "story", Dead: true, Title: "Dead story"},
		10: {ID: 10, Type: "comment", By: "carol", Time: now - 3600, Text: "Second ranked", Kids: []int{12}},
		11: {ID: 11, Type: "comment", By: "dave", Time: now - 1800, Text: "First ranked"},
		12: {ID: 12, Type: "comment", By: "erin", Time: now - 600, Text: "A reply<p>in two paragraphs"},
		5:  {ID: 5, Type: "story", By: "frank", Time: now - 300, Title: "A PDF", URL: f.server.URL + "/pdf", Descendants: 1, Kids: []int{14}},
		14: {ID: 14, Type: "comment", By: "grace", Time: now - 200, Text: "Comment on a PDF"},
	}
	mux.HandleFunc("/fb/beststories.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "[4,5,3]")
	})
	mux.HandleFunc("/fb/topstories.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "[1,2,3]")
	})
	mux.HandleFunc("/fb/item/", func(w http.ResponseWriter, r *http.Request) {
		var id int
		fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/fb/item/"), "%d.json", &id)
		it, ok := items[id]
		if !ok {
			fmt.Fprint(w, "null")
			return
		}
		json.NewEncoder(w).Encode(it)
	})
	mux.HandleFunc("/algolia/items/1", func(w http.ResponseWriter, r *http.Request) {
		if f.algoliaFails {
			http.NotFound(w, r)
			return
		}
		// Children in creation order, unlike the Hacker News ranking.
		fmt.Fprintf(w, `{"id":1,"children":[
			{"id":10,"author":"carol","text":"Second ranked","created_at_i":%d,"children":[
				{"id":12,"author":"erin","text":"A reply<p>in two paragraphs","created_at_i":%d,"children":[]}]},
			{"id":11,"author":"dave","text":"First ranked","created_at_i":%d,"children":[]},
			{"id":13,"author":null,"text":null,"created_at_i":0,"children":[]}]}`,
			now-3600, now-600, now-1800)
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<html><head><title>Page title</title></head><body><p>Page text.</p></body></html>")
	})
	mux.HandleFunc("/illustrated", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		text := strings.Repeat("This sentence is part of the article body and carries meaning. ", 8)
		fmt.Fprintf(w, `<html><head><title>Illustrated</title></head><body><article><h1>Illustrated</h1>
			<p>%[1]s</p><img src="/photo.png" alt="A  photo"><p>%[1]s</p>
			<img src="/icon.png" width="16" height="16"><img src="/missing.png"><img src="/drawing.svg">
			<p>%[1]s</p><img src="/photo.png"></article></body></html>`, text)
	})
	mux.HandleFunc("/photo.png", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") == "" {
			http.Error(w, "hotlinking", http.StatusForbidden)
			return
		}
		img := image.NewNRGBA(image.Rect(0, 0, 400, 200))
		for i := range img.Pix {
			img.Pix[i] = 0x80
		}
		png.Encode(w, img)
	})
	mux.HandleFunc("/pdf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		fmt.Fprint(w, "%PDF-1.7")
	})
	return f
}

// newTestApp wires an app to the fake server and records emitted events.
func newTestApp(t *testing.T, f *fakeHN) (*app, *[]any) {
	t.Helper()
	client := newHTTPClient(true)
	hn := newHNClient(client)
	hn.firebase = f.server.URL + "/fb"
	hn.algolia = f.server.URL + "/algolia"
	var mu sync.Mutex
	var events []any
	cache := &diskCache{dir: t.TempDir()}
	a := &app{
		hn:      hn,
		fetcher: &fetcher{http: client},
		cache:   cache,
		store:   newStoryStore(cache.dir),
		pack:    newPacker(cache),
		// As if a frontend were open, so that pack and pin events flow.
		attached: true,
	}
	// The machine running the tests may have less free space than the
	// tablet's floor.
	a.store.minFree = 0
	a.emit = func(v any) error {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, v)
		return nil
	}
	return a, &events
}

func docText(t *testing.T, events []any) (docEvent, []string) {
	t.Helper()
	var first docEvent
	var lines []string
	for i, ev := range events {
		doc, ok := ev.(docEvent)
		if !ok {
			t.Fatalf("event %d is %T, want docEvent", i, ev)
		}
		if doc.Seq != i {
			t.Errorf("event %d has seq %d", i, doc.Seq)
		}
		if doc.Last != (i == len(events)-1) {
			t.Errorf("event %d has last=%v", i, doc.Last)
		}
		if i == 0 {
			first = doc
		}
		for _, b := range doc.Blocks {
			lines = append(lines, fmt.Sprintf("%s%d:%s", b.Kind, b.Depth, b.Text))
		}
	}
	return first, lines
}

func TestStories(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	if err := a.run(context.Background(), request{Op: "stories", Req: 7, Feed: "top", Count: 10}); err != nil {
		t.Fatal(err)
	}
	ev := (*events)[0].(storiesEvent)
	if ev.Req != 7 || ev.Total != 3 || len(ev.Items) != 2 {
		t.Fatalf("got req=%d total=%d items=%d", ev.Req, ev.Total, len(ev.Items))
	}
	first := ev.Items[0]
	if first.Rank != 1 || first.Title != "Linked story" || first.Host != "127.0.0.1" ||
		first.Points != 120 || first.Comments != 3 || first.Age != "2 h" {
		t.Errorf("first story: %+v", first)
	}
	if second := ev.Items[1]; second.Rank != 2 || second.Host != "" || second.Age != "1 min" {
		t.Errorf("second story: %+v", second)
	}
}

func TestStoriesOffsetPastTheEnd(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	if err := a.run(context.Background(), request{Op: "stories", Feed: "top", Offset: 50}); err != nil {
		t.Fatal(err)
	}
	if ev := (*events)[0].(storiesEvent); len(ev.Items) != 0 || ev.Total != 3 {
		t.Errorf("got %+v", ev)
	}
}

func TestArticleFromLink(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	if err := a.run(context.Background(), request{Op: "article", Req: 3, ID: 1}); err != nil {
		t.Fatal(err)
	}
	first, lines := docText(t, *events)
	if first.Req != 3 || first.Title != "Page title" || first.Source != "127.0.0.1" {
		t.Errorf("header: %+v", first)
	}
	if want := []string{"p0:Page text."}; fmt.Sprint(lines) != fmt.Sprint(want) {
		t.Errorf("got %q, want %q", lines, want)
	}
}

func TestArticleFromTextPost(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	if err := a.run(context.Background(), request{Op: "article", ID: 2}); err != nil {
		t.Fatal(err)
	}
	first, lines := docText(t, *events)
	if first.Title != "Ask HN: a question" {
		t.Errorf("title: %q", first.Title)
	}
	if len(lines) != 2 || lines[1] != "p0:The question body." {
		t.Errorf("got %q", lines)
	}
}

func TestComments(t *testing.T) {
	for _, algoliaFails := range []bool{false, true} {
		t.Run(fmt.Sprintf("algoliaFails=%v", algoliaFails), func(t *testing.T) {
			f := newFakeHN(t)
			f.algoliaFails = algoliaFails
			a, events := newTestApp(t, f)
			if err := a.run(context.Background(), request{Op: "comments", ID: 1}); err != nil {
				t.Fatal(err)
			}
			_, lines := docText(t, *events)
			want := []string{
				"c0:dave · 30 min", "p0:First ranked",
				"c0:carol · 1 h", "p0:Second ranked",
				"c1:erin · 10 min", "p1:A reply", "p1:in two paragraphs",
			}
			if got := lines[1:]; fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("got  %q\nwant %q", got, want)
			}
		})
	}
}

func TestArticleImages(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	if err := a.run(context.Background(), request{Op: "article", Req: 5, ID: 4, ImgW: 600, ImgH: 900}); err != nil {
		t.Fatal(err)
	}
	// The document comes first, then one event per image.
	var docs, images []any
	for _, ev := range *events {
		if _, ok := ev.(imageEvent); ok {
			images = append(images, ev)
		} else {
			docs = append(docs, ev)
		}
	}
	doc := docs[0].(docEvent)
	var boxes []block
	for _, b := range doc.Blocks {
		if b.Kind == kindImage {
			boxes = append(boxes, b)
		}
	}
	// The icon, the vector drawing, the repeated photo and the missing
	// image are left out. The photo is enlarged by the maximum zoom.
	if len(boxes) != 1 || boxes[0].W != 600 || boxes[0].H != 300 || boxes[0].Text != "A photo" {
		t.Fatalf("image blocks: %+v", boxes)
	}
	if len(images) != 1 {
		t.Fatalf("got %d image events, want 1: %+v", len(images), images)
	}
	ev := images[0].(imageEvent)
	if ev.Req != 5 || ev.ID != boxes[0].ID || ev.Failed {
		t.Fatalf("image event: %+v", ev)
	}
	f, err := os.Open(ev.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rendered, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, gray := rendered.(*image.Gray); !gray || rendered.Bounds().Dx() != 600 || rendered.Bounds().Dy() != 300 {
		t.Errorf("rendered image: %T %v", rendered, rendered.Bounds())
	}
}

func TestArticleWithoutImageBox(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	if err := a.run(context.Background(), request{Op: "article", ID: 4}); err != nil {
		t.Fatal(err)
	}
	_, lines := docText(t, *events)
	for _, line := range lines {
		if strings.HasPrefix(line, kindImage) {
			t.Errorf("unexpected image block %q", line)
		}
	}
}

func TestCommentHeadersCountReplies(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	if err := a.run(context.Background(), request{Op: "comments", ID: 1}); err != nil {
		t.Fatal(err)
	}
	replies := map[string]int{}
	for _, b := range (*events)[0].(docEvent).Blocks {
		if b.Kind == kindComment {
			replies[strings.Fields(b.Text)[0]] = b.Replies
		}
	}
	if replies["carol"] != 1 || replies["dave"] != 0 || replies["erin"] != 0 {
		t.Errorf("got %v", replies)
	}
}

func TestSendDocSplitsLargeDocuments(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	var blocks []block
	for range 40 {
		blocks = append(blocks, block{Kind: kindParagraph, Text: strings.Repeat(`"quoted" `, 600)})
	}
	if err := a.sendDoc(context.Background(), 1, "Title", "source", blocks); err != nil {
		t.Fatal(err)
	}
	if len(*events) < 2 {
		t.Fatalf("got %d messages, want several", len(*events))
	}
	total := 0
	for i, ev := range *events {
		body, err := encodeEvent(ev)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) > maxRecordLength {
			t.Errorf("message %d is %d bytes, over the record limit", i, len(body))
		}
		total += len(ev.(docEvent).Blocks)
	}
	if total != len(blocks) {
		t.Errorf("got %d blocks across messages, want %d", total, len(blocks))
	}
}

func TestSendDocWithoutBlocks(t *testing.T) {
	a, events := newTestApp(t, newFakeHN(t))
	if err := a.sendDoc(context.Background(), 1, "Title", "source", nil); err != nil {
		t.Fatal(err)
	}
	if len(*events) != 1 || !(*events)[0].(docEvent).Last {
		t.Errorf("got %+v", *events)
	}
}

func TestFetchRejectsNonText(t *testing.T) {
	f := newFakeHN(t)
	a, _ := newTestApp(t, f)
	_, err := a.fetcher.fetch(context.Background(), f.server.URL+"/pdf")
	if err == nil || !strings.Contains(err.Error(), "application/pdf") {
		t.Errorf("got %v, want an unsupported type error", err)
	}
}

func TestLocalAddressesAreRefused(t *testing.T) {
	f := newFakeHN(t)
	strict := &fetcher{http: newHTTPClient(false)}
	_, err := strict.fetch(context.Background(), f.server.URL+"/page")
	if err == nil || friendlyError(err) != "Ce lien mène à une adresse locale." {
		t.Errorf("got %v, want a local address refusal", err)
	}
}

func TestAge(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	tests := map[time.Duration]string{
		30 * time.Second:     "à l'instant",
		5 * time.Minute:      "5 min",
		3 * time.Hour:        "3 h",
		47 * time.Hour:       "47 h",
		72 * time.Hour:       "3 j",
		800 * 24 * time.Hour: "2 ans",
	}
	for elapsed, want := range tests {
		if got := age(now.Add(-elapsed).Unix(), now); got != want {
			t.Errorf("age(%v) = %q, want %q", elapsed, got, want)
		}
	}
}
