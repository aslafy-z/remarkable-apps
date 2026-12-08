package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPIs plays GitHub, arXiv, Wikipedia, YouTube, Vimeo and a few
// linked pages.
type fakeAPIs struct {
	server *httptest.Server
	mu     sync.Mutex
	hits   map[string]int
}

func (f *fakeAPIs) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[path]
}

func newFakeAPIs(t *testing.T) (*fakeAPIs, *metaClient, *fetcher) {
	t.Helper()
	f := &fakeAPIs{hits: map[string]int{}}
	mux := http.NewServeMux()
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits[r.URL.Path]++
		f.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.server.Close)

	mux.HandleFunc("/gh/repos/acme/rocket", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "59")
		fmt.Fprint(w, `{"full_name":"acme/rocket","description":"A fast rocket.","stargazers_count":12345,
			"language":"Go","open_issues_count":42,"pushed_at":"`+time.Now().Add(-72*time.Hour).UTC().Format(time.RFC3339)+`",
			"license":{"spdx_id":"MIT"}}`)
	})
	mux.HandleFunc("/gh/repos/acme/rocket/pulls/5", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"number":5,"title":"Add boosters","state":"closed","merged":true,"comments":3,
			"created_at":"2026-11-30T10:00:00Z","additions":120,"deletions":30,"user":{"login":"ada"}}`)
	})
	mux.HandleFunc("/gh/repos/acme/rocket/issues/7", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"number":7,"title":"Engine stalls","state":"open","comments":9,
			"created_at":"2026-12-01T10:00:00Z","user":{"login":"bob"}}`)
	})
	mux.HandleFunc("/gh/repos/acme/rocket/releases/tags/v1.2.0", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v1.2.0","name":"Liftoff","published_at":"2026-12-02T08:00:00Z","body":"Faster."}`)
	})
	mux.HandleFunc("/gh/repos/acme/limited", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Now().Add(30*time.Minute).Unix()))
		http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
	})
	mux.HandleFunc("/gh/repos/acme/blocked", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "55")
		http.Error(w, `{"message":"Repository access blocked"}`, http.StatusForbidden)
	})
	mux.HandleFunc("/flaky", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
	})
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("/arxiv", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id_list") != "2412.01234" {
			http.Error(w, "bad id", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><entry>
			<title>Attention   Is Still
			All You Need</title><summary>We show that attention works.</summary>
			<published>2026-12-01T18:00:00Z</published>
			<author><name>A. One</name></author><author><name>B. Two</name></author><author><name>C. Three</name></author>
			<category term="cs.LG"/><category term="cs.AI"/><category term="stat.ML"/></entry></feed>`)
	})
	mux.HandleFunc("/wiki/en/Ada_Lovelace", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"title":"Ada Lovelace","description":"English mathematician (1815–1852)","extract":"Ada Lovelace was a mathematician."}`)
	})
	mux.HandleFunc("/yt/oembed", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"title":"How rockets work","author_name":"Space Channel"}`)
	})
	mux.HandleFunc("/yt/watch", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><script>var ytInitialPlayerResponse = {"videoDetails":{"lengthSeconds":"754"}};</script></html>`)
	})
	mux.HandleFunc("/vimeo/oembed", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"title":"Short film","author_name":"Studio","duration":3725}`)
	})
	pdf := "%PDF-1.4\n1 0 obj << /Type /Catalog /Pages 2 0 R >> endobj\n2 0 obj << /Type /Pages /Kids [3 0 R] /Count 12 >> endobj\n" +
		strings.Repeat("x", 2<<20)
	mux.HandleFunc("/paper.pdf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		fmt.Fprint(w, pdf)
	})
	mux.HandleFunc("/paper", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		fmt.Fprint(w, pdf)
	})
	mux.HandleFunc("/blog/post", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<html><head><title>Post</title>
			<meta property="og:site_name" content="The Blog">
			<script type="application/ld+json">{"@context":"https://schema.org","@graph":[
				{"@type":"BlogPosting","datePublished":"2026-11-20T09:00:00+01:00","author":[{"@type":"Person","name":"Jane Doe"}]}]}</script>
			</head><body><article><h1>Post</h1><p>%s</p></article></body></html>`, strings.Repeat("word ", 460))
	})

	client := newHTTPClient(true)
	m := newMetaClient(client)
	m.githubAPI = f.server.URL + "/gh"
	m.arxivAPI = f.server.URL + "/arxiv"
	m.wikipediaAPI = func(lang, title string) string { return f.server.URL + "/wiki/" + lang + "/" + title }
	m.youtubeOEmbed = f.server.URL + "/yt/oembed"
	m.youtubeWatch = f.server.URL + "/yt/watch"
	m.vimeoOEmbed = f.server.URL + "/vimeo/oembed"
	return f, m, &fetcher{http: client}
}

func TestLinkKind(t *testing.T) {
	tests := map[string]string{
		"https://github.com/acme/rocket":               "github",
		"https://github.com/acme/rocket/pull/5":        "github",
		"https://github.com/features/copilot":          "page",
		"https://github.com/acme":                      "page",
		"https://arxiv.org/abs/2412.01234v2":           "arxiv",
		"https://arxiv.org/pdf/2412.01234":             "arxiv",
		"https://en.wikipedia.org/wiki/Ada_Lovelace":   "wikipedia",
		"https://en.m.wikipedia.org/wiki/Ada_Lovelace": "wikipedia",
		"https://www.youtube.com/watch?v=abc":          "youtube",
		"https://youtu.be/abc":                         "youtube",
		"https://vimeo.com/123":                        "vimeo",
		"https://example.com/papers/paper.PDF":         "pdf",
		"https://example.com/blog/post":                "page",
	}
	for link, want := range tests {
		if got := linkKindOf(link); got != want {
			t.Errorf("%s: %q, want %q", link, got, want)
		}
	}
}

func TestGitHubCards(t *testing.T) {
	_, m, f := newFakeAPIs(t)
	ctx := context.Background()
	tests := []struct {
		link, line string
		facts      []string
	}{
		{"https://github.com/acme/rocket", "GitHub · 12 k étoiles · Go · MIT · push il y a 3 j",
			[]string{"12 k étoiles · Go · MIT", "push il y a 3 j · 42 tickets ouverts"}},
		{"https://github.com/acme/rocket/pull/5", "GitHub PR #5 · fusionnée · acme/rocket · 3 commentaires",
			[]string{"PR #5 de acme/rocket · fusionnée", "par ada · 30 nov. 2026 · 3 commentaires", "+120 -30 lignes"}},
		{"https://github.com/acme/rocket/issues/7", "GitHub Issue #7 · ouverte · acme/rocket · 9 commentaires", nil},
		{"https://github.com/acme/rocket/releases/tag/v1.2.0", "GitHub version v1.2.0 · 2 déc. 2026 · acme/rocket · 12 k étoiles",
			[]string{"Version v1.2.0 · Liftoff · 2 déc. 2026", "12 k étoiles · Go · MIT"}},
	}
	for _, tt := range tests {
		c, err := m.apiCard(ctx, f, tt.link)
		if err != nil || c == nil {
			t.Fatalf("%s: %v %v", tt.link, c, err)
		}
		if c.Kind != "github" || c.Line != tt.line {
			t.Errorf("%s: line %q, want %q", tt.link, c.Line, tt.line)
		}
		if tt.facts != nil && fmt.Sprint(c.Facts) != fmt.Sprint(tt.facts) {
			t.Errorf("%s: facts %q, want %q", tt.link, c.Facts, tt.facts)
		}
	}
}

func TestGitHubRateLimitStopsCalls(t *testing.T) {
	fake, m, f := newFakeAPIs(t)
	ctx := context.Background()
	if _, err := m.apiCard(ctx, f, "https://github.com/acme/limited"); err == nil {
		t.Fatal("want an error from a refused call")
	}
	// Until the announced reset, no call reaches GitHub at all.
	if _, err := m.apiCard(ctx, f, "https://github.com/acme/rocket"); err != errRateLimited {
		t.Fatalf("got %v, want errRateLimited", err)
	}
	if fake.count("/gh/repos/acme/rocket") != 0 {
		t.Error("called GitHub while rate limited")
	}
}

func TestArxivCard(t *testing.T) {
	_, m, f := newFakeAPIs(t)
	c, err := m.apiCard(context.Background(), f, "https://arxiv.org/abs/2412.01234v2")
	if err != nil || c == nil {
		t.Fatal(c, err)
	}
	if c.Title != "Attention Is Still All You Need" || c.Text != "We show that attention works." {
		t.Errorf("card: %+v", c)
	}
	if c.Line != "arXiv 2412.01234 · cs.LG, cs.AI · 1 déc. 2026 · A. One et al." {
		t.Errorf("line: %q", c.Line)
	}
	if c.Facts[0] != "A. One, B. Two, C. Three" {
		t.Errorf("authors: %q", c.Facts[0])
	}
}

func TestWikipediaCard(t *testing.T) {
	_, m, f := newFakeAPIs(t)
	c, err := m.apiCard(context.Background(), f, "https://en.wikipedia.org/wiki/Ada_Lovelace")
	if err != nil || c == nil {
		t.Fatal(c, err)
	}
	if c.Line != "Wikipédia (en) · English mathematician (1815–1852)" || c.Text != "Ada Lovelace was a mathematician." {
		t.Errorf("card: %+v", c)
	}
}

func TestVideoCards(t *testing.T) {
	_, m, f := newFakeAPIs(t)
	c, err := m.apiCard(context.Background(), f, "https://www.youtube.com/watch?v=abc")
	if err != nil || c == nil || c.Line != "Vidéo YouTube · Space Channel · 12:34" || c.Title != "How rockets work" {
		t.Errorf("youtube: %+v %v", c, err)
	}
	c, err = m.apiCard(context.Background(), f, "https://vimeo.com/123")
	if err != nil || c == nil || c.Line != "Vidéo Vimeo · Studio · 1:02:05" {
		t.Errorf("vimeo: %+v %v", c, err)
	}
}

func TestPDFCard(t *testing.T) {
	fake, m, f := newFakeAPIs(t)
	c, err := m.apiCard(context.Background(), f, fake.server.URL+"/paper.pdf")
	if err != nil || c == nil || c.Kind != "pdf" || c.Line != "PDF · 12 pages · 2,0 Mo" {
		t.Errorf("pdf: %+v %v", c, err)
	}
	if got := pdfPageCount([]byte("<< /Type /Page >> << /Type /Page >> << /Type /Pages >>")); got != 2 {
		t.Errorf("page objects counted: %d", got)
	}
}

func TestPageCard(t *testing.T) {
	fake, _, f := newFakeAPIs(t)
	p, err := f.fetch(context.Background(), fake.server.URL+"/blog/post")
	if err != nil {
		t.Fatal(err)
	}
	c := pageCard(p, "blog.example")
	if c.Kind != "page" || c.Line != "The Blog · Jane Doe · 20 nov. 2026 · 2 min de lecture" {
		t.Errorf("page: %+v", c)
	}
	// Without metadata: the host and the reading time.
	c = pageCard(&page{Blocks: []block{{Text: strings.Repeat("w ", 50)}}}, "example.com")
	if c.Line != "example.com · 1 min de lecture" {
		t.Errorf("bare page: %q", c.Line)
	}
}

func TestReadMetaVariants(t *testing.T) {
	tests := []struct{ html, author, date, site string }{
		{`<meta name="author" content="Ann"><meta property="article:published_time" content="2026-01-05T10:00:00Z">`, "Ann", "2026-01-05T10:00:00Z", ""},
		{`<meta property="article:author" content="https://x/ann"><script type="application/ld+json">{"author":{"name":"Ann B"},"datePublished":"2025-03-04"}</script>`, "Ann B", "2025-03-04", ""},
		{`<script type="application/ld+json">[{"@type":"NewsArticle","author":"Cy","publisher":{"name":"Daily"}}]</script>`, "Cy", "", "Daily"},
		{`<script type="application/ld+json">not json</script>`, "", "", ""},
	}
	for _, tt := range tests {
		p, err := extractHTML(strings.NewReader("<html><head>"+tt.html+"</head><body><p>x</p></body></html>"), "text/html", mustURL("https://example.com/a"))
		if err != nil {
			t.Fatal(err)
		}
		if p.Meta.Author != tt.author || p.Meta.Published != tt.date || p.Meta.SiteName != tt.site {
			t.Errorf("%s: %+v", tt.html, p.Meta)
		}
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

func TestFormatting(t *testing.T) {
	for in, want := range map[string]string{"2026-12-02T08:00:00Z": "2 déc. 2026", "2025-03-04": "4 mars 2025", "yesterday": ""} {
		if got := frenchDate(in); got != want {
			t.Errorf("frenchDate(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[int]string{950: "950", 1234: "1,2 k", 12345: "12 k"} {
		if got := shortCount(in); got != want {
			t.Errorf("shortCount(%d) = %q, want %q", in, got, want)
		}
	}
	if got := clip("one two three four", 9); got != "one two […]" {
		t.Errorf("clip: %q", got)
	}
}

// cardApp is a test app whose stories link to the fake APIs.
func cardApp(t *testing.T) (*app, *[]any, *fakeAPIs, *fakeHN) {
	t.Helper()
	hn := newFakeHN(t)
	fake, m, f := newFakeAPIs(t)
	a, events := newTestApp(t, hn)
	a.meta = m
	a.fetcher = f
	a.cards = &cardCache{dir: t.TempDir()}
	return a, events, fake, hn
}

func TestArticleStartsWithItsCard(t *testing.T) {
	a, events, fake, _ := cardApp(t)
	// Story 1 links to a plain page of the fake Hacker News.
	if err := a.run(context.Background(), request{Op: "article", Req: 1, ID: 1}); err != nil {
		t.Fatal(err)
	}
	first := (*events)[0].(docEvent)
	if len(first.Blocks) == 0 || first.Blocks[0].Kind != kindCard || !strings.Contains(first.Blocks[0].Text, "min de lecture") {
		t.Fatalf("first block: %+v", first.Blocks)
	}
	// The stored article has no card; it is added when sent, offline too.
	var stored storedDoc
	a.store.load(1, articleFile, &stored)
	if len(stored.Blocks) > 0 && stored.Blocks[0].Kind == kindCard {
		t.Error("card stored inside the article")
	}
	*events = nil
	if !a.serveCached(context.Background(), request{Op: "article", Req: 2, ID: 1}) {
		t.Fatal("not served from the store")
	}
	if b := (*events)[0].(docEvent).Blocks[0]; b.Kind != kindCard {
		t.Errorf("offline first block: %+v", b)
	}
	_ = fake
}

func TestPDFStoryKeepsItsCard(t *testing.T) {
	a, events, _, _ := cardApp(t)
	// Story 5 of the fake Hacker News links to a PDF served without a
	// .pdf suffix.
	if err := a.run(context.Background(), request{Op: "article", Req: 1, ID: 5}); err != nil {
		t.Fatal(err)
	}
	first := (*events)[0].(docEvent)
	if first.Blocks[0].Kind != kindCard || !strings.Contains(first.Blocks[0].Text, "PDF") {
		t.Errorf("PDF article: %+v", first.Blocks)
	}
}

func TestListCardsComeWithTheListAndLazily(t *testing.T) {
	a, events, _, _ := cardApp(t)
	ctx := context.Background()
	if err := a.run(ctx, request{Op: "stories", Req: 1, Feed: "top", Count: 10}); err != nil {
		t.Fatal(err)
	}
	if card := (*events)[0].(storiesEvent).Items[0].Card; card != nil {
		t.Fatalf("card before any fetch: %+v", card)
	}
	metas := make(chan metaEvent, 4)
	emit := a.emit
	a.emit = func(v any) error {
		if me, ok := v.(metaEvent); ok {
			metas <- me
			return nil
		}
		return emit(v)
	}
	a.fetchCards([]int{1, 2})
	var got metaEvent
	select {
	case got = <-metas:
	case <-time.After(5 * time.Second):
		t.Fatal("no card sent")
	}
	a.emit = emit
	if got.ID != 1 || got.Card == nil || got.Card.Kind != "page" || got.Card.Facts != nil {
		t.Fatalf("meta event: %+v", got)
	}
	// The next list carries it from the cache.
	*events = nil
	if err := a.run(ctx, request{Op: "stories", Req: 2, Feed: "top", Count: 10}); err != nil {
		t.Fatal(err)
	}
	if card := (*events)[0].(storiesEvent).Items[0].Card; card == nil || card.Line == "" {
		t.Errorf("card in the list: %+v", card)
	}
}

func TestBlockedRepoIsNotTheRateLimit(t *testing.T) {
	_, m, f := newFakeAPIs(t)
	if _, err := m.apiCard(context.Background(), f, "https://github.com/acme/blocked"); err == nil {
		t.Fatal("want an error")
	}
	if c, err := m.apiCard(context.Background(), f, "https://github.com/acme/rocket"); err != nil || c == nil {
		t.Errorf("a refused repository blocked GitHub: %v", err)
	}
}

func TestOnlyPermanentFailuresAreRemembered(t *testing.T) {
	a, _, fake, _ := cardApp(t)
	ctx := context.Background()
	story := &item{ID: 77, URL: fake.server.URL + "/flaky"}
	good := &card{Kind: "page", Line: "kept"}
	a.cards.save(77, story.URL, good)
	// Make it stale, then fail with a 503: the old card stays.
	sc, _ := a.cards.load(77)
	sc.FetchedAt -= int64(cardTTL/time.Second) + 1
	writeJSONAtomic(a.cards.dir, "77.json", sc)
	if c := a.cardFor(ctx, story, nil, nil); c == nil || c.Line != "kept" {
		t.Errorf("after a 503: %+v", c)
	}
	if sc, _ := a.cards.load(77); sc.Card == nil {
		t.Error("a 503 erased the stored card")
	}
	// A 404 is remembered as "no card".
	gone := &item{ID: 78, URL: fake.server.URL + "/gone"}
	a.cardFor(ctx, gone, nil, nil)
	if sc, ok := a.cards.load(78); !ok || sc.Card != nil {
		t.Errorf("404 not remembered: %+v %v", sc, ok)
	}
}

func TestCardOfAnotherLinkIsNotShown(t *testing.T) {
	a, _, _, _ := cardApp(t)
	a.cards.save(1, "https://old.example/", &card{Kind: "page", Line: "old"})
	views := []storyView{{ID: 1, URL: "https://new.example/"}}
	a.annotate(views)
	if views[0].Card != nil {
		t.Errorf("card of the old link shown: %+v", views[0].Card)
	}
}

func TestCardFieldsAreBounded(t *testing.T) {
	c := (&card{Line: strings.Repeat("a ", 500), Facts: []string{strings.Repeat("b ", 500)}}).bounded()
	if len(c.Line) > 210 || len(c.Facts[0]) > 310 {
		t.Errorf("line %d, fact %d bytes", len(c.Line), len(c.Facts[0]))
	}
}
