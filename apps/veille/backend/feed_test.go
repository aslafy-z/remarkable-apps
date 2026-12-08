package main

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

const rssFixture = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:atom="http://www.w3.org/2005/Atom">
<channel>
  <title>Krebs on Security</title>
  <atom:link href="https://krebsonsecurity.com/feed/" rel="self" type="application/rss+xml" />
  <link>https://krebsonsecurity.com</link>
  <item>
    <title>Patch Tuesday, December &amp;amp; More</title>
    <link>https://krebsonsecurity.com/2026/12/patch-tuesday/?utm_source=rss</link>
    <comments>https://krebsonsecurity.com/2026/12/patch-tuesday/#comments</comments>
    <dc:creator><![CDATA[BrianKrebs]]></dc:creator>
    <pubDate>Tue, 01 Dec 2026 22:10:03 +0000</pubDate>
    <description><![CDATA[<p>Microsoft fixed <b>58</b> flaws.</p> The post Patch Tuesday appeared first on Krebs.]]></description>
    <content:encoded><![CDATA[<p>Long body</p>]]></content:encoded>
  </item>
  <item>
    <title>No date here</title>
    <link>/relative/path</link>
    <description>Bell` + "\x08" + ` character inside.</description>
  </item>
</channel>
</rss>`

const atomFixture = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Julia Evans</title>
  <link href="https://jvns.ca/atom.xml" rel="self"/>
  <link href="https://jvns.ca"/>
  <entry>
    <title type="html">Notes on &lt;code&gt;git&lt;/code&gt;</title>
    <link rel="replies" href="https://jvns.ca/comments"/>
    <link href="https://jvns.ca/blog/2026/11/30/git/"/>
    <id>https://jvns.ca/blog/2026/11/30/git/</id>
    <published>2026-11-30T09:00:00+00:00</published>
    <updated>2026-12-01T09:00:00+00:00</updated>
    <author><name>Julia Evans</name></author>
    <summary type="html">&lt;p&gt;Some notes.&lt;/p&gt;</summary>
  </entry>
</feed>`

const rdfFixture = `<?xml version="1.0"?>
<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <channel><title>Slashdot-like</title></channel>
  <item rdf:about="https://example.org/a">
    <title>RDF item</title>
    <link>https://example.org/a</link>
    <dc:date>2026-12-02T10:00:00Z</dc:date>
    <description>Plain text.</description>
  </item>
</rdf:RDF>`

const jsonFixture = `{"version":"https://jsonfeed.org/version/1.1","title":"JSON blog","home_page_url":"https://json.example/",
"items":[{"id":"1","url":"https://json.example/post","title":"","content_html":"<p>Only content here, no title.</p>","date_published":"2026-12-03T08:00:00Z"}]}`

func TestParseRSS(t *testing.T) {
	base, _ := url.Parse("https://krebsonsecurity.com/feed/")
	f, err := parseFeed([]byte(rssFixture), base)
	if err != nil {
		t.Fatal(err)
	}
	if f.Title != "Krebs on Security" || f.Link != "https://krebsonsecurity.com" {
		t.Errorf("channel = %q %q", f.Title, f.Link)
	}
	if len(f.Items) != 2 {
		t.Fatalf("items = %d", len(f.Items))
	}
	it := f.Items[0]
	if it.Title != "Patch Tuesday, December & More" {
		t.Errorf("title = %q", it.Title)
	}
	if it.Author != "BrianKrebs" || it.Comments == "" {
		t.Errorf("author/comments = %q %q", it.Author, it.Comments)
	}
	if !it.Published.Equal(time.Date(2026, 12, 1, 22, 10, 3, 0, time.UTC)) {
		t.Errorf("date = %v", it.Published)
	}
	if it.Summary != "Microsoft fixed 58 flaws." {
		t.Errorf("summary = %q", it.Summary)
	}
	if f.Items[1].URL != "https://krebsonsecurity.com/relative/path" || !f.Items[1].Published.IsZero() {
		t.Errorf("second item = %+v", f.Items[1])
	}
}

func TestParseAtomRDFJSON(t *testing.T) {
	f, err := parseFeed([]byte(atomFixture), nil)
	if err != nil || len(f.Items) != 1 {
		t.Fatalf("atom: %v %v", err, f)
	}
	if f.Items[0].URL != "https://jvns.ca/blog/2026/11/30/git/" || f.Items[0].Title != "Notes on git" || f.Items[0].Author != "Julia Evans" {
		t.Errorf("atom item = %+v", f.Items[0])
	}
	if f.Link != "https://jvns.ca" {
		t.Errorf("atom link = %q", f.Link)
	}
	f, err = parseFeed([]byte(rdfFixture), nil)
	if err != nil || len(f.Items) != 1 || f.Items[0].Published.IsZero() {
		t.Fatalf("rdf: %v %+v", err, f)
	}
	f, err = parseFeed([]byte("\ufeff"+jsonFixture), nil)
	if err != nil || len(f.Items) != 1 {
		t.Fatalf("json: %v %+v", err, f)
	}
	if !strings.HasPrefix(f.Items[0].Title, "Only content here") {
		t.Errorf("json title from content = %q", f.Items[0].Title)
	}
	if _, err := parseFeed([]byte("<html><body>nope</body></html>"), nil); err == nil {
		t.Error("an HTML page parsed as a feed")
	}
}

func TestParseDate(t *testing.T) {
	for _, s := range []string{"Tue, 01 Dec 2026 22:10:03 +0000", "Tue, 1 Dec 2026 22:10:03 GMT", "2026-12-01T22:10:03Z",
		"2026-12-01T22:10:03.123+01:00", "2026-12-01 22:10:03", "Tue, 01 Dec 2026 22:10:03 UT"} {
		if parseDate(s).IsZero() {
			t.Errorf("parseDate(%q) failed", s)
		}
	}
	if !parseDate("someday").IsZero() {
		t.Error("garbage parsed")
	}
}

func TestOPMLRoundTripAndBaseList(t *testing.T) {
	base, err := parseOPML(baseOPML)
	if err != nil {
		t.Fatal(err)
	}
	if len(base) < 150 {
		t.Errorf("base list has %d feeds, want at least 150", len(base))
	}
	perSection := map[string]int{}
	seen := map[string]bool{}
	for _, s := range base {
		perSection[s.Section]++
		if seen[s.Feed] {
			t.Errorf("duplicate feed %s", s.Feed)
		}
		seen[s.Feed] = true
	}
	for _, sec := range sections {
		if perSection[sec.ID] < 10 {
			t.Errorf("section %s has %d feeds", sec.ID, perSection[sec.ID])
		}
	}
	out, err := writeOPML("x", base)
	if err != nil {
		t.Fatal(err)
	}
	again, err := parseOPML(out)
	if err != nil || len(again) != len(base) {
		t.Fatalf("round trip: %v, %d != %d", err, len(again), len(base))
	}
}

func TestMergeFeedItemsKeepsFirstSeen(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	src := source{Name: "S", Feed: "https://s/feed", Section: "dev", Tier: 1}
	// First fetch: the undated item is backlog, the old dated one is dropped.
	first := mergeFeedItems(nil, []feedItem{{Title: "a", URL: "https://s/a"}, {Title: "old", URL: "https://s/old", Published: now.AddDate(0, 0, -30)}}, src, now, true)
	if len(first) != 1 || !first[0].Published.Equal(now.Add(-backlogAge)) {
		t.Fatalf("first = %+v", first)
	}
	// Later: the backlog item keeps its date, a new undated item is new.
	later := mergeFeedItems(first, []feedItem{{Title: "a", URL: "https://s/a"}, {Title: "b", URL: "https://s/b"}}, src, now.Add(5*time.Hour), false)
	if len(later) != 2 || !later[0].Published.Equal(now.Add(5*time.Hour)) || !later[1].Published.Equal(now.Add(-backlogAge)) {
		t.Errorf("later = %+v", later)
	}
	rel := source{Name: "R", Feed: "https://r/releases.atom", Section: "oss", Tier: 2, Kind: "release"}
	got := mergeFeedItems(nil, []feedItem{{Title: "v1.38.0-alpha.3", URL: "https://r/1", Published: now}, {Title: "v1.37.2", URL: "https://r/2", Published: now},
		{Title: "v2.0.0rc1", URL: "https://r/3", Published: now}, {Title: "Talos v1.12.0-beta.1", URL: "https://r/4", Published: now}}, rel, now, false)
	if len(got) != 1 || got[0].Title != "v1.37.2" {
		t.Errorf("pre-releases kept: %+v", got)
	}
	blog := mergeFeedItems(nil, []feedItem{{Title: "Firefox beta adds a feature", URL: "https://b/1", Published: now}}, src, now, false)
	if len(blog) != 1 {
		t.Error("a blog title with 'beta' was dropped")
	}
}
