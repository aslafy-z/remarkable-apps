package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Feeds shaped like BookOrbit 3.10 (server/src/modules/opds/opds.service.ts)
// and the Streamline OPDS extension 2.0 (feed.go, catalog.go).
const bookorbitRoot = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/terms/" xmlns:opds="http://opds-spec.org/2010/catalog" xmlns:opensearch="http://a9.com/-/spec/opensearch/1.1/">
  <title>BookOrbit</title>
  <id>urn:bookorbit:root</id>
  <link rel="self" href="/api/v1/opds" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>
  <link rel="search" href="/api/v1/opds/search.opds" type="application/opensearchdescription+xml"/>
  <link rel="search" href="/api/v1/opds/catalog?q={searchTerms}" type="application/atom+xml" title="Search"/>
  <entry>
    <title>Authors</title><id>urn:bookorbit:authors</id>
    <content type="text">Browse by author</content>
    <link rel="subsection" href="/api/v1/opds/authors" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>
  </entry>
  <entry>
    <title>All books</title><id>urn:bookorbit:all</id>
    <content type="text">Everything</content>
    <link rel="subsection" href="/api/v1/opds/catalog" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>
  </entry>
</feed>`

const bookorbitCatalog = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/terms/" xmlns:opds="http://opds-spec.org/2010/catalog" xmlns:opensearch="http://a9.com/-/spec/opensearch/1.1/">
  <title>All books</title>
  <id>urn:bookorbit:catalog</id>
  <opensearch:totalResults>120</opensearch:totalResults>
  <link rel="next" href="/api/v1/opds/catalog?page=2&amp;size=50" type="application/atom+xml;profile=opds-catalog;kind=acquisition"/>
  <link rel="search" href="/api/v1/opds/catalog?q={searchTerms}" type="application/atom+xml" title="Search"/>
  <entry>
    <title>Le Comte de Monte-Cristo</title>
    <id>urn:bookorbit:book:42</id>
    <author><name>Alexandre Dumas</name></author>
    <content type="text">Edmond Dantès, marin.
Emprisonné au château d'If.</content>
    <link rel="http://opds-spec.org/sort/series" href="/api/v1/opds/catalog?seriesId=7" title="Romans #2"/>
    <dc:language>fr</dc:language>
    <dc:publisher>Pétion</dc:publisher>
    <link rel="http://opds-spec.org/image" href="/api/v1/opds/42/cover?t=1.abc" type="image/jpeg"/>
    <link rel="http://opds-spec.org/image/thumbnail" href="/api/v1/opds/42/thumbnail?t=1.abc" type="image/jpeg"/>
    <link rel="http://opds-spec.org/acquisition" href="/api/v1/opds/42/download?fileId=1" type="application/epub+zip" title="EPUB"/>
    <link rel="http://opds-spec.org/acquisition" href="/api/v1/opds/42/download?fileId=2" type="application/pdf" title="PDF"/>
    <link rel="http://opds-spec.org/acquisition" href="/api/v1/opds/42/download?fileId=3" type="application/x-mobipocket-ebook" title="MOBI"/>
  </entry>
</feed>`

const streamlineRoot = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <id>urn:streamline:opds:root</id>
  <title>Streamline</title>
  <link rel="self" href="/extensions/opds/" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>
  <link rel="search" href="/extensions/opds/search.xml" type="application/opensearchdescription+xml"/>
  <entry>
    <id>urn:streamline:opds:authors</id><title>Authors</title>
    <link rel="subsection" href="/extensions/opds/authors" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>
  </entry>
  <entry>
    <id>urn:streamline:opds:recent</id><title>Recently added</title>
    <link rel="http://opds-spec.org/sort/new" href="/extensions/opds/recent" type="application/atom+xml;profile=opds-catalog;kind=acquisition"/>
  </entry>
</feed>`

const streamlineSearch = `<?xml version="1.0" encoding="UTF-8"?>
<OpenSearchDescription xmlns="http://a9.com/-/spec/opensearch/1.1/">
  <ShortName>Streamline</ShortName>
  <Url type="application/atom+xml;profile=opds-catalog;kind=acquisition" template="/extensions/opds/search?q={searchTerms}"/>
</OpenSearchDescription>`

const streamlineBooks = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <id>urn:streamline:opds:search</id>
  <title>Search: dune</title>
  <entry>
    <id>urn:streamline:book:9</id>
    <title>Dune</title>
    <author><name>Frank Herbert</name></author>
    <content type="text">Arrakis.</content>
    <link rel="http://opds-spec.org/image" href="/extensions/opds/cover/9" type="image/jpeg"/>
    <link rel="http://opds-spec.org/acquisition" href="/extensions/opds/download/9/epub" type="application/epub+zip"/>
  </entry>
</feed>`

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 300, 450))
	for y := 0; y < 450; y++ {
		for x := 0; x < 300; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y / 2), 120, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// opdsServer plays both catalogs behind Basic auth.
func opdsServer(t *testing.T) *httptest.Server {
	cover := tinyPNG(t)
	mux := http.NewServeMux()
	auth := func(user, pass string, h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			u, p, ok := r.BasicAuth()
			if !ok || u != user || p != pass {
				w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	xmlOf := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/atom+xml;profile=opds-catalog")
			io.WriteString(w, body)
		}
	}
	mux.HandleFunc("/api/v1/opds", auth("tablet", "secret-pass", xmlOf(bookorbitRoot)))
	mux.HandleFunc("/api/v1/opds/catalog", auth("tablet", "secret-pass", xmlOf(bookorbitCatalog)))
	mux.HandleFunc("/api/v1/opds/42/cover", auth("tablet", "secret-pass", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(cover)
	}))
	mux.HandleFunc("/api/v1/opds/42/download", auth("tablet", "secret-pass", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fileId") == "2" {
			io.WriteString(w, "%PDF-1.4 fake")
			return
		}
		io.WriteString(w, "PK\x03\x04 fake epub")
	}))
	mux.HandleFunc("/extensions/opds/", auth("me@example.org", "tok", xmlOf(streamlineRoot)))
	mux.HandleFunc("/extensions/opds/search.xml", auth("me@example.org", "tok", xmlOf(streamlineSearch)))
	mux.HandleFunc("/extensions/opds/search", auth("me@example.org", "tok", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "dune sable" {
			http.Error(w, "bad query "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		xmlOf(streamlineBooks)(w, r)
	}))
	mux.HandleFunc("/login-page", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "<!doctype html><html><body>sign in</body></html>")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestParseBookOrbit(t *testing.T) {
	base, _ := url.Parse("https://books.example.org/api/v1/opds/catalog")
	f, err := parseFeed([]byte(bookorbitCatalog), "application/atom+xml", base)
	if err != nil {
		t.Fatal(err)
	}
	if f.Total != 120 || f.Next != "https://books.example.org/api/v1/opds/catalog?page=2&size=50" {
		t.Fatalf("paging: total %d next %q", f.Total, f.Next)
	}
	if f.Search != "https://books.example.org/api/v1/opds/catalog?q={searchTerms}" {
		t.Fatalf("search %q", f.Search)
	}
	e := f.Entries[0]
	if e.Kind != "book" || e.Title != "Le Comte de Monte-Cristo" || e.Authors[0] != "Alexandre Dumas" {
		t.Fatalf("entry %+v", e)
	}
	if e.Series != "Romans" || e.Position != "2" || e.Language != "fr" || e.Publisher != "Pétion" {
		t.Fatalf("metadata %+v", e)
	}
	if !strings.Contains(e.Summary, "Emprisonné") || !strings.HasSuffix(e.Cover, "/42/cover?t=1.abc") {
		t.Fatalf("summary %q cover %q", e.Summary, e.Cover)
	}
	if len(e.Formats) != 3 || e.Formats[0].Label != "EPUB" || e.Formats[1].Type != typePDF {
		t.Fatalf("formats %+v", e.Formats)
	}
	if len(e.Related) != 1 || e.Related[0].Title != "Series: Romans" {
		t.Fatalf("related %+v", e.Related)
	}
}

func TestParseOPDS2(t *testing.T) {
	doc := `{"metadata":{"title":"Shelf","numberOfItems":3,"itemsPerPage":2,"currentPage":1},
	"links":[{"rel":"next","href":"?page=2"},{"rel":"search","href":"/s{?query}","templated":true}],
	"navigation":[{"href":"/authors","title":"Authors","type":"application/opds+json"}],
	"publications":[{"metadata":{"title":{"en":"Dune","fr":"Dune (fr)"},"author":[{"name":"Frank Herbert"}],
	"belongsTo":{"series":{"name":"Dune","position":1}},"language":"en"},
	"links":[{"rel":"http://opds-spec.org/acquisition/open-access","href":"/b/1.epub","type":"application/epub+zip"}],
	"images":[{"href":"/c/1.jpg","type":"image/jpeg"}]}]}`
	base, _ := url.Parse("https://x.example/opds/root.json")
	f, err := parseFeed([]byte(doc), "application/opds+json", base)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 2 || f.Entries[0].Kind != "nav" || f.Entries[1].Kind != "book" {
		t.Fatalf("entries %+v", f.Entries)
	}
	b := f.Entries[1]
	if b.Title != "Dune (fr)" || b.Authors[0] != "Frank Herbert" || b.Series != "Dune" || b.Position != "1" {
		t.Fatalf("book %+v", b)
	}
	if f.Search != "https://x.example/s?query={searchTerms}" || f.Next != "https://x.example/opds/root.json?page=2" {
		t.Fatalf("links search %q next %q", f.Search, f.Next)
	}
	if b.Cover != "https://x.example/c/1.jpg" || b.Formats[0].Href != "https://x.example/b/1.epub" {
		t.Fatalf("hrefs %+v", b)
	}
}

func TestHTMLPageIsNotACatalog(t *testing.T) {
	base, _ := url.Parse("https://x.example/")
	if _, err := parseFeed([]byte("<!DOCTYPE html><html><head></head></html>"), "text/html", base); err == nil {
		t.Fatal("a web page parsed as a catalog")
	}
}

func TestPlainText(t *testing.T) {
	got := plainText("&lt;p&gt;Un &amp;amp; deux&lt;/p&gt;&lt;p&gt;Trois&lt;br/&gt;quatre&lt;/p&gt;")
	if got != "Un & deux\n\nTrois\n\nquatre" {
		t.Fatalf("got %q", got)
	}
}

func TestNumericEntities(t *testing.T) {
	// Streamline escapes the newlines of its overviews once more.
	got := plainText("Paul Atreides.&#xA;&#xA;Arrakis &#233;t&#xe9; &amp; &quot;spice&quot;")
	if got != "Paul Atreides.\n\nArrakis été & \"spice\"" {
		t.Fatalf("got %q", got)
	}
}

func TestFileName(t *testing.T) {
	if got := fileName(`L'Étranger: tome 1/2 "édition" ?`); got != "L'Étranger tome 1 2 édition" {
		t.Fatalf("got %q", got)
	}
	if fileName("...") != "Book" {
		t.Fatal("empty name")
	}
}

type harness struct {
	t    *testing.T
	srv  *server
	http *httptest.Server
	opds *httptest.Server
}

func writeDoc(t *testing.T, id, name string) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"visibleName": name, "parent": "", "type": "DocumentType"})
	if err := os.WriteFile(filepath.Join(os.Getenv("LIBRARY_RM_XOCHITL"), id+".metadata"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func newHarness(t *testing.T) *harness {
	opds := opdsServer(t)
	home := t.TempDir()
	presets := []Preset{
		{ID: "bookorbit", Name: "BookOrbit", URL: opds.URL + "/api/v1/opds"},
		{ID: "streamline", Name: "Streamline", URL: opds.URL + "/extensions/opds"},
	}
	raw, _ := json.Marshal(map[string]any{"presets": presets})
	os.WriteFile(filepath.Join(home, "config.json"), raw, 0o600)
	t.Setenv("LIBRARY_RM_WEB", "http://127.0.0.1:1")
	t.Setenv("LIBRARY_RM_XOCHITL", t.TempDir())
	t.Setenv("LIBRARY_RM_UI_START", fmt.Sprint(time.Now().Add(-time.Hour).Unix()))
	coverDir = t.TempDir()
	st := &store{home: home}
	s := &server{store: st, jobs: newJobs(st, t.TempDir())}
	s.jobs.confirmWait = 3 * time.Second
	s.rotateNonce()
	h := &harness{t: t, srv: s, opds: opds}
	h.http = httptest.NewServer(s.routes())
	t.Cleanup(h.http.Close)
	return h
}

func (h *harness) local(method, path string, body any, out any) int {
	h.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, h.http.URL+path, rd)
	req.Header.Set(localHeader, "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		raw, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(raw, out); err != nil {
			h.t.Fatalf("%s %s: %v: %s", method, path, err, raw)
		}
	}
	return resp.StatusCode
}

func (h *harness) pair(preset, user, pass string) *http.Response {
	h.t.Helper()
	form := url.Values{"preset": {preset}, "user": {user}, "password": {pass}}
	resp, err := http.PostForm(h.http.URL+"/p/"+h.srv.currentNonce(), form)
	if err != nil {
		h.t.Fatal(err)
	}
	return resp
}

func TestLocalRoutesNeedTheHeader(t *testing.T) {
	h := newHarness(t)
	resp, _ := http.Get(h.http.URL + "/local/state")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", resp.StatusCode)
	}
	req, _ := http.NewRequest("GET", h.http.URL+"/local/state", nil)
	req.Header.Set(localHeader, "1")
	req.Header.Set("Origin", "http://evil.example")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("with origin: status %d", resp.StatusCode)
	}
}

func TestPairBrowseSearchAndCover(t *testing.T) {
	h := newHarness(t)
	var state struct {
		Catalogs []catalogView `json:"catalogs"`
	}
	h.local("GET", "/local/state", nil, &state)
	if len(state.Catalogs) != 2 || state.Catalogs[0].Paired {
		t.Fatalf("presets not offered: %+v", state.Catalogs)
	}
	bo := state.Catalogs[0].ID

	if code := h.local("GET", "/local/feed?cat="+bo, nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("unpaired feed: %d", code)
	}

	resp := h.pair("bookorbit", "tablet", "wrong")
	page, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(page), "refused") {
		t.Fatalf("bad login accepted: %d %s", resp.StatusCode, page)
	}
	resp = h.pair("bookorbit", "tablet", "secret-pass")
	page, _ = io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(page), "BookOrbit added") {
		t.Fatalf("pairing failed: %d %s", resp.StatusCode, page)
	}
	if strings.Contains(string(page), "secret-pass") {
		t.Fatal("the password is echoed")
	}
	info, _ := os.Stat(filepath.Join(h.srv.store.home, "catalogs.json"))
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("credentials mode %v", info.Mode())
	}
	resp = h.pair("streamline", "me@example.org", "tok")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second pairing failed: %d", resp.StatusCode)
	}

	var root Feed
	h.local("GET", "/local/feed?cat="+bo, nil, &root)
	if root.Title != "BookOrbit" || len(root.Entries) != 2 || root.Entries[1].Href == "" {
		t.Fatalf("root %+v", root)
	}
	var all Feed
	h.local("GET", "/local/feed?cat="+bo+"&url="+url.QueryEscape(root.Entries[1].Href), nil, &all)
	if len(all.Entries) != 1 || all.Entries[0].Kind != "book" {
		t.Fatalf("catalog %+v", all)
	}

	// Another host never receives the login.
	var refused map[string]string
	h.local("GET", "/local/feed?cat="+bo+"&url="+url.QueryEscape("https://evil.example/x"), nil, &refused)
	if !strings.Contains(refused["message"], "refusing") {
		t.Fatalf("foreign url: %v", refused)
	}

	sl := catalogID(h.opds.URL + "/extensions/opds")
	var found Feed
	if code := h.local("GET", "/local/search?cat="+sl+"&q="+url.QueryEscape("dune sable"), nil, &found); code != 200 {
		t.Fatalf("search: %d %+v", code, found)
	}
	if len(found.Entries) != 1 || found.Entries[0].Title != "Dune" {
		t.Fatalf("search result %+v", found)
	}

	var cov map[string]string
	h.local("GET", "/local/cover?cat="+bo+"&w=120&h=180&url="+url.QueryEscape(all.Entries[0].Cover), nil, &cov)
	f, err := os.Open(cov["path"])
	if err != nil {
		t.Fatalf("cover %v: %v", cov, err)
	}
	img, format, err := image.Decode(f)
	f.Close()
	if err != nil || format != "jpeg" || img.Bounds().Dx() != 120 || img.Bounds().Dy() != 180 {
		t.Fatalf("cover image %v %s %v", err, format, img.Bounds())
	}
	if _, gray := img.(*image.Gray); !gray {
		t.Fatalf("cover is %T, not gray", img)
	}
}

func (h *harness) waitJob(id string, states ...string) Job {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var list struct{ Jobs []Job }
		h.local("GET", "/local/jobs", nil, &list)
		for _, j := range list.Jobs {
			if j.ID != id {
				continue
			}
			for _, s := range states {
				if j.State == s {
					return j
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.t.Fatalf("job %s never reached %v", id, states)
	return Job{}
}

func TestNativeImportFlow(t *testing.T) {
	h := newHarness(t)
	h.pair("bookorbit", "tablet", "secret-pass")
	bo := catalogID(h.opds.URL + "/api/v1/opds")
	var all Feed
	h.local("GET", "/local/feed?cat="+bo+"&url="+url.QueryEscape(h.opds.URL+"/api/v1/opds/catalog"), nil, &all)
	book := all.Entries[0]

	var job Job
	code := h.local("POST", "/local/download", downloadRequest{Catalog: bo, Book: book.ID, Title: book.Title,
		Href: book.Formats[0].Href, Type: book.Formats[0].Type, Native: true}, &job)
	if code != 200 {
		t.Fatalf("download: %d %+v", code, job)
	}
	ready := h.waitJob(job.ID, "ready", "failed")
	if ready.State != "ready" || filepath.Base(ready.Path) != "Le Comte de Monte-Cristo.epub" {
		t.Fatalf("job %+v", ready)
	}
	if code := h.local("POST", "/local/jobs/finish", map[string]any{"id": job.ID, "ok": true}, nil); code != http.StatusNoContent {
		t.Fatalf("finish: %d", code)
	}
	// xochitl writes the document a moment later.
	time.Sleep(100 * time.Millisecond)
	writeDoc(t, "0000-aaaa", "Le Comte de Monte-Cristo")
	if done := h.waitJob(job.ID, "done", "failed"); done.State != "done" || done.Document != "0000-aaaa" {
		t.Fatalf("job %+v", done)
	}
	var again Feed
	h.local("GET", "/local/feed?cat="+bo+"&url="+url.QueryEscape(h.opds.URL+"/api/v1/opds/catalog"), nil, &again)
	if !again.Entries[0].Have {
		t.Fatal("imported book not marked")
	}

	var refused map[string]string
	h.local("POST", "/local/download", downloadRequest{Catalog: bo, Book: book.ID, Href: book.Formats[2].Href, Type: book.Formats[2].Type}, &refused)
	if !strings.Contains(refused["message"], "MOBI") {
		t.Fatalf("mobi accepted: %v", refused)
	}
}

func TestWebInterfaceImport(t *testing.T) {
	var got struct {
		name, ctype string
		body        []byte
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/documents/":
			io.WriteString(w, "[]")
		case "/upload":
			mr, err := r.MultipartReader()
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			part, err := mr.NextPart()
			if err != nil || part.FormName() != "file" {
				http.Error(w, "no file", 400)
				return
			}
			got.name, got.ctype = part.FileName(), part.Header.Get("Content-Type")
			got.body, _ = io.ReadAll(part)
			io.WriteString(w, "{}")
		default:
			http.NotFound(w, r)
		}
	}))
	defer web.Close()
	h := newHarness(t)
	h.srv.jobs.web = web.URL
	writeDoc(t, "1111-bbbb", "Monte-Cristo")
	h.pair("bookorbit", "tablet", "secret-pass")
	bo := catalogID(h.opds.URL + "/api/v1/opds")
	var job Job
	h.local("POST", "/local/download", downloadRequest{Catalog: bo, Book: "urn:bookorbit:book:42", Title: "Monte-Cristo",
		Href: h.opds.URL + "/api/v1/opds/42/download?fileId=2", Type: typePDF}, &job)
	done := h.waitJob(job.ID, "done", "failed")
	if done.State != "done" || done.Method != "web" {
		t.Fatalf("job %+v", done)
	}
	if got.name != "Monte-Cristo.pdf" || got.ctype != typePDF || !bytes.HasPrefix(got.body, []byte("%PDF")) {
		t.Fatalf("upload %q %q %q", got.name, got.ctype, got.body)
	}
}

func TestWithoutWebInterfaceTheDocumentIsWritten(t *testing.T) {
	h := newHarness(t)
	h.pair("bookorbit", "tablet", "secret-pass")
	bo := catalogID(h.opds.URL + "/api/v1/opds")
	var job Job
	h.local("POST", "/local/download", downloadRequest{Catalog: bo, Book: "urn:bookorbit:book:42", Title: "Le Comte",
		Authors: []string{"Alexandre Dumas"}, Href: h.opds.URL + "/api/v1/opds/42/download?fileId=1", Type: typeEPUB}, &job)
	done := h.waitJob(job.ID, "done", "failed")
	if done.State != "done" || done.Method != "files" || done.Document == "" {
		t.Fatalf("job %+v", done)
	}
	dir := os.Getenv("LIBRARY_RM_XOCHITL")
	var meta map[string]any
	raw, _ := os.ReadFile(filepath.Join(dir, done.Document+".metadata"))
	if err := json.Unmarshal(raw, &meta); err != nil || meta["visibleName"] != "Le Comte" || meta["type"] != "DocumentType" {
		t.Fatalf("metadata %s", raw)
	}
	var content map[string]any
	raw, _ = os.ReadFile(filepath.Join(dir, done.Document+".content"))
	if err := json.Unmarshal(raw, &content); err != nil || content["fileType"] != "epub" {
		t.Fatalf("content %s", raw)
	}
	book, _ := os.ReadFile(filepath.Join(dir, done.Document+".epub"))
	if !bytes.HasPrefix(book, []byte("PK")) {
		t.Fatalf("epub %q", book)
	}
	var state struct {
		Pending []pendingDoc `json:"pending"`
	}
	h.local("GET", "/local/state", nil, &state)
	if len(state.Pending) != 1 || state.Pending[0].ID != done.Document {
		t.Fatalf("pending %+v", state.Pending)
	}
}

func TestNativeFailureFallsBackToWriting(t *testing.T) {
	h := newHarness(t)
	h.pair("bookorbit", "tablet", "secret-pass")
	bo := catalogID(h.opds.URL + "/api/v1/opds")
	var job Job
	h.local("POST", "/local/download", downloadRequest{Catalog: bo, Title: "Z",
		Href: h.opds.URL + "/api/v1/opds/42/download?fileId=2", Type: typePDF, Native: true}, &job)
	h.waitJob(job.ID, "ready")
	h.local("POST", "/local/jobs/finish", map[string]any{"id": job.ID, "ok": false, "message": "no importer"}, nil)
	done := h.waitJob(job.ID, "done", "failed")
	if done.Method != "files" {
		t.Fatalf("job %+v", done)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("LIBRARY_RM_XOCHITL"), done.Document+".pdf")); err != nil {
		t.Fatal(err)
	}
}

func TestWrongFileIsRefused(t *testing.T) {
	h := newHarness(t)
	h.pair("bookorbit", "tablet", "secret-pass")
	bo := catalogID(h.opds.URL + "/api/v1/opds")
	// The login page served instead of the file.
	var job Job
	h.local("POST", "/local/download", downloadRequest{Catalog: bo, Title: "Y",
		Href: h.opds.URL + "/login-page", Type: typeEPUB, Native: true}, &job)
	failed := h.waitJob(job.ID, "failed", "ready")
	if failed.State != "failed" || !strings.Contains(failed.Message, "did not send a EPUB") {
		t.Fatalf("job %+v", failed)
	}
}

// TestAppLoadSocket plays AppLoad: a terminate message makes the companion
// leave. It runs the protocol helpers, not the process.
func TestAppLoadSocket(t *testing.T) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := &conn{fd: fds[0]}
	defer c.close()
	peer := &conn{fd: fds[1]}
	defer peer.close()
	// AppLoad sends the body record even when it is empty.
	header := make([]byte, 8)
	header[0] = 0xfe
	header[1], header[2], header[3] = 0xff, 0xff, 0xff
	peer.writeRecord(header)
	peer.writeRecord(nil)
	if err := peer.send(1, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	typ, body, err := c.recv()
	if err != nil || typ != msgNewCoordinator || len(body) != 0 {
		t.Fatalf("first: %d %q %v", typ, body, err)
	}
	typ, body, err = c.recv()
	if err != nil || typ != 1 || string(body) != "hello" {
		t.Fatalf("second: %d %q %v", typ, body, err)
	}
}
