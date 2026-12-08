package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
)

// feedItem is one entry of an RSS, Atom, RDF or JSON feed, reduced to what
// the ranking needs.
type feedItem struct {
	Title     string
	URL       string
	Summary   string
	Author    string
	Published time.Time
	// Discussion page given by the feed (RSS <comments>).
	Comments string
}

type parsedFeed struct {
	Title string
	Link  string
	Items []feedItem
}

var errNotAFeed = errors.New("not a feed")

// Longest summary kept per item: enough for the one-line excerpt and the
// LLM prompt.
const maxSummaryRunes = 700

// parseFeed reads a feed in any of the four formats. base resolves
// relative item links.
func parseFeed(data []byte, base *url.URL) (*parsedFeed, error) {
	trimmed := bytes.TrimLeft(data, " \t\r\n\ufeff")
	if len(trimmed) > 0 && trimmed[0] == '{' {
		return parseJSONFeed(trimmed, base)
	}
	return parseXMLFeed(data, base)
}

// The XML structs accept RSS 2.0, RSS 1.0 (RDF) and Atom at once: the
// decoder only fills what is present.
type xmlFeed struct {
	XMLName xml.Name
	// RSS 2.0
	Channel *struct {
		Title string    `xml:"title"`
		Link  []xmlLink `xml:"link"`
		Items []xmlItem `xml:"item"`
	} `xml:"channel"`
	// RSS 1.0: items are siblings of the channel.
	RDFItems []xmlItem `xml:"item"`
	// Atom
	Title   string    `xml:"title"`
	Links   []xmlLink `xml:"link"`
	Entries []xmlItem `xml:"entry"`
}

type xmlLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}

type xmlItem struct {
	Title       string    `xml:"title"`
	Links       []xmlLink `xml:"link"`
	GUID        string    `xml:"guid"`
	ID          string    `xml:"id"`
	Description string    `xml:"description"`
	Summary     string    `xml:"summary"`
	Content     string    `xml:"content"`
	Encoded     string    `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
	PubDate     string    `xml:"pubDate"`
	Published   string    `xml:"published"`
	Updated     string    `xml:"updated"`
	Date        string    `xml:"http://purl.org/dc/elements/1.1/ date"`
	Creator     string    `xml:"http://purl.org/dc/elements/1.1/ creator"`
	Author      struct {
		Name string `xml:"name"`
		Text string `xml:",chardata"`
	} `xml:"author"`
	Comments string `xml:"comments"`
}

func parseXMLFeed(data []byte, base *url.URL) (*parsedFeed, error) {
	dec := xml.NewDecoder(bytes.NewReader(stripControl(data)))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = charset.NewReaderLabel
	var f xmlFeed
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errNotAFeed
		}
		return nil, fmt.Errorf("%w: %v", errNotAFeed, err)
	}
	out := &parsedFeed{}
	var items []xmlItem
	switch strings.ToLower(f.XMLName.Local) {
	case "rss":
		if f.Channel == nil {
			return nil, errNotAFeed
		}
		out.Title = f.Channel.Title
		out.Link = pickLink(f.Channel.Link, base)
		items = f.Channel.Items
	case "rdf":
		items = f.RDFItems
		out.Title = f.Title
	case "feed":
		out.Title = f.Title
		out.Link = pickLink(f.Links, base)
		items = f.Entries
	default:
		return nil, errNotAFeed
	}
	out.Title = cleanText(out.Title)
	for _, it := range items {
		fi := feedItem{
			Title:    cleanText(it.Title),
			URL:      pickLink(it.Links, base),
			Author:   cleanText(firstNonEmpty(it.Creator, it.Author.Name, it.Author.Text)),
			Comments: strings.TrimSpace(it.Comments),
		}
		if fi.URL == "" && looksLikeURL(it.GUID) {
			fi.URL = strings.TrimSpace(it.GUID)
		}
		if fi.URL == "" && looksLikeURL(it.ID) {
			fi.URL = strings.TrimSpace(it.ID)
		}
		fi.Summary = summarize(firstNonEmpty(it.Description, it.Summary, it.Encoded, it.Content))
		fi.Published = parseDate(firstNonEmpty(it.PubDate, it.Published, it.Date, it.Updated))
		if fi.URL == "" || (fi.Title == "" && fi.Summary == "") {
			continue
		}
		if fi.Title == "" {
			fi.Title = truncateRunes(fi.Summary, 120)
		}
		out.Items = append(out.Items, fi)
	}
	return out, nil
}

// pickLink chooses the alternate HTML link among Atom links, or the text
// of an RSS <link>.
func pickLink(links []xmlLink, base *url.URL) string {
	best := ""
	for _, l := range links {
		href := strings.TrimSpace(l.Href)
		if href == "" {
			href = strings.TrimSpace(l.Text)
		}
		if href == "" {
			continue
		}
		switch l.Rel {
		case "", "alternate":
			if l.Type == "" || strings.Contains(l.Type, "html") {
				return resolve(base, href)
			}
			if best == "" {
				best = href
			}
		}
	}
	if best == "" {
		return ""
	}
	return resolve(base, best)
}

func resolve(base *url.URL, href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}

func looksLikeURL(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

type jsonFeed struct {
	Title       string `json:"title"`
	HomePageURL string `json:"home_page_url"`
	Items       []struct {
		ID            string `json:"id"`
		URL           string `json:"url"`
		ExternalURL   string `json:"external_url"`
		Title         string `json:"title"`
		Summary       string `json:"summary"`
		ContentText   string `json:"content_text"`
		ContentHTML   string `json:"content_html"`
		DatePublished string `json:"date_published"`
		DateModified  string `json:"date_modified"`
		Authors       []struct {
			Name string `json:"name"`
		} `json:"authors"`
	} `json:"items"`
}

func parseJSONFeed(data []byte, base *url.URL) (*parsedFeed, error) {
	var f jsonFeed
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%w: %v", errNotAFeed, err)
	}
	if f.Items == nil {
		return nil, errNotAFeed
	}
	out := &parsedFeed{Title: cleanText(f.Title), Link: f.HomePageURL}
	for _, it := range f.Items {
		fi := feedItem{
			Title:     cleanText(it.Title),
			URL:       resolve(base, firstNonEmpty(it.URL, it.ExternalURL, it.ID)),
			Summary:   summarize(firstNonEmpty(it.Summary, it.ContentText, it.ContentHTML)),
			Published: parseDate(firstNonEmpty(it.DatePublished, it.DateModified)),
		}
		if len(it.Authors) > 0 {
			fi.Author = it.Authors[0].Name
		}
		if fi.URL == "" {
			continue
		}
		if fi.Title == "" {
			fi.Title = truncateRunes(fi.Summary, 120)
		}
		out.Items = append(out.Items, fi)
	}
	return out, nil
}

var dateLayouts = []string{
	time.RFC1123Z,
	time.RFC1123,
	time.RFC3339,
	time.RFC3339Nano,
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"Mon, 02 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04 -0700",
	"Mon, 2 Jan 2006 15:04:05",
	"2 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04:05 MST",
	"Mon, 2 Jan 06 15:04:05 -0700",
	"Monday, 02 Jan 2006 15:04:05 MST",
	"2006-01-02T15:04:05-0700",
	"2006-01-02T15:04:05Z0700",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04:05 MST",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04Z07:00",
	"2006-01-02",
	"Mon Jan 2 15:04:05 MST 2006",
}

// parseDate tries the date formats seen in the wild. A zero time means
// unknown; the caller then uses the time the item was first seen.
func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	// Some feeds write "GMT+2" or "UT".
	s = strings.Replace(s, " UT", " UTC", 1)
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

var (
	tagPattern   = regexp.MustCompile(`(?s)<(script|style)[^>]*>.*?</(script|style)>|<[^>]*>`)
	spacePattern = regexp.MustCompile(`\s+`)
	// WordPress appends "The post X appeared first on Y." to excerpts.
	wpFooter = regexp.MustCompile(`\s*The post .{1,300} appeared first on .{1,120}$`)
)

// cleanText removes markup and entities from a title.
func cleanText(s string) string {
	s = tagPattern.ReplaceAllString(s, " ")
	s = html.UnescapeString(html.UnescapeString(s))
	return strings.TrimSpace(spacePattern.ReplaceAllString(s, " "))
}

// summarize turns an HTML description into a short plain-text excerpt.
func summarize(s string) string {
	s = cleanText(s)
	s = wpFooter.ReplaceAllString(s, "")
	for _, cut := range []string{"Continue reading", "Read more", "[…]", "[...]"} {
		if i := strings.LastIndex(s, cut); i > 80 {
			s = strings.TrimSpace(s[:i])
		}
	}
	return truncateRunes(s, maxSummaryRunes)
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	cut := n
	for i := n; i > n*3/4; i-- {
		if r[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimSpace(string(r[:cut])) + "…"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// stripControl replaces the control characters XML forbids, which some
// feeds carry inside their text, by spaces.
func stripControl(data []byte) []byte {
	out := data
	copied := false
	for i, c := range data {
		if c < 0x20 && c != '\t' && c != '\n' && c != '\r' {
			if !copied {
				out = append([]byte(nil), data...)
				copied = true
			}
			out[i] = ' '
		}
	}
	return out
}
