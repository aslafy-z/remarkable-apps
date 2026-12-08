package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testFeed(title string, entries ...string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><feed xmlns="http://www.w3.org/2005/Atom"><title>` + title + `</title><id>urn:` + title + `</id>` + strings.Join(entries, "") + `</feed>`
}

func navEntry(title, href string) string {
	return fmt.Sprintf(`<entry><title>%s</title><id>urn:nav:%s</id><link rel="subsection" href="%s" type="application/atom+xml;profile=opds-catalog;kind=navigation"/></entry>`, title, title, href)
}

func bookEntry(id, author string) string {
	return fmt.Sprintf(`<entry><title>Book %s</title><id>urn:book:%s</id><author><name>%s</name></author><link rel="http://opds-spec.org/acquisition" href="/opds/dl/%s" type="application/epub+zip"/></entry>`, id, id, author, id)
}

// Streamline's shape: a root with Authors then Recently added, one feed per
// author. The flat list holds each book once, recent ones first.
func TestAllBooksWalksTheCatalog(t *testing.T) {
	feeds := map[string]string{
		"/opds":           testFeed("Streamline", navEntry("Authors", "/opds/authors"), navEntry("Recently added", "/opds/recent"), navEntry("Elsewhere", "https://other.example/opds")),
		"/opds/authors":   testFeed("Authors", navEntry("Ann", "/opds/authors/1"), navEntry("Bob", "/opds/authors/2")),
		"/opds/recent":    testFeed("Recent", bookEntry("2", "Bob"), bookEntry("1", "Ann")),
		"/opds/authors/1": testFeed("Ann", bookEntry("1", "Ann"), bookEntry("3", "Ann")),
	}
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		body, ok := feeds[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/atom+xml")
		io.WriteString(w, body)
	}))
	defer srv.Close()

	s := newServer(t.TempDir(), 0)
	f, err := s.allBooks(context.Background(), Catalog{ID: "t", Name: "T", URL: srv.URL + "/opds"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range f.Entries {
		ids = append(ids, e.ID)
	}
	if got := strings.Join(ids, ","); got != "urn:book:2,urn:book:1,urn:book:3" {
		t.Fatalf("books %s, feeds read %v", got, asked)
	}
	if f.Title != "Streamline" || f.Total != 3 || f.Synced == 0 {
		t.Fatalf("feed %+v", f)
	}
	// Author 2 answers 404: the list still comes, with the problem noted.
	if f.Problem == "" {
		t.Fatal("the failed feed is not reported")
	}
	for _, p := range asked {
		if strings.Contains(p, "other.example") {
			t.Fatal("followed another host")
		}
	}
}
