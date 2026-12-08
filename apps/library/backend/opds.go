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
)

// Feed is an OPDS feed (1.x Atom or 2.0 JSON) reduced to what the tablet
// shows: a list of entries that either open another feed or describe a book.
type Feed struct {
	Title   string  `json:"title"`
	Self    string  `json:"self"`
	Next    string  `json:"next,omitempty"`
	Prev    string  `json:"prev,omitempty"`
	Search  string  `json:"search,omitempty"`
	Total   int     `json:"total"`
	PerPage int     `json:"per_page"`
	StartAt int     `json:"start_at"`
	Entries []Entry `json:"entries"`
	Facets  []Link  `json:"facets,omitempty"`
	// Synced is when this copy was read from the server (Unix seconds);
	// Offline marks a copy served from the tablet's cache, with the reason.
	Synced   int64  `json:"synced"`
	Offline  bool   `json:"offline,omitempty"`
	Problem  string `json:"problem,omitempty"`
	openHref string
}

// Entry is one line of a feed.
type Entry struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"` // "nav" or "book"
	Title     string   `json:"title"`
	Href      string   `json:"href,omitempty"`
	Authors   []string `json:"authors,omitempty"`
	Summary   string   `json:"summary,omitempty"`
	Series    string   `json:"series,omitempty"`
	Position  string   `json:"position,omitempty"`
	Published string   `json:"published,omitempty"`
	Publisher string   `json:"publisher,omitempty"`
	Language  string   `json:"language,omitempty"`
	Subjects  []string `json:"subjects,omitempty"`
	Cover     string   `json:"cover,omitempty"`
	Count     int      `json:"count,omitempty"`
	Formats   []Format `json:"formats,omitempty"`
	Related   []Link   `json:"related,omitempty"`
	// Have marks a book already imported on this tablet.
	Have bool `json:"have,omitempty"`
}

// Format is a downloadable file of a book.
type Format struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Href  string `json:"href"`
	Size  int64  `json:"size,omitempty"`
}

// Link is a feed reachable from an entry or a facet of the feed.
type Link struct {
	Title string `json:"title"`
	Href  string `json:"href"`
	Group string `json:"group,omitempty"`
}

const (
	typeEPUB = "application/epub+zip"
	typePDF  = "application/pdf"
)

// importable reports whether xochitl can open a file of this media type.
func importable(mediaType string) bool {
	t := baseType(mediaType)
	return t == typeEPUB || t == typePDF
}

func baseType(mediaType string) string {
	t, _, _ := strings.Cut(mediaType, ";")
	return strings.ToLower(strings.TrimSpace(t))
}

func formatLabel(mediaType string) string {
	switch baseType(mediaType) {
	case typeEPUB:
		return "EPUB"
	case typePDF:
		return "PDF"
	case "application/x-mobipocket-ebook":
		return "MOBI"
	case "application/vnd.amazon.ebook", "application/x-mobi8-ebook":
		return "AZW3"
	case "application/x-cbz", "application/vnd.comicbook+zip":
		return "CBZ"
	case "application/x-cbr", "application/vnd.comicbook-rar":
		return "CBR"
	case "application/kepub+zip":
		return "KEPUB"
	case "audio/mpeg":
		return "MP3"
	case "audio/mp4", "audio/x-m4b":
		return "M4B"
	case "application/fb2", "application/x-fictionbook+xml":
		return "FB2"
	}
	t := baseType(mediaType)
	if i := strings.LastIndexAny(t, "/+."); i >= 0 {
		t = t[i+1:]
	}
	return strings.ToUpper(t)
}

// parseFeed decodes an OPDS document fetched from base.
func parseFeed(body []byte, contentType string, base *url.URL) (*Feed, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, errors.New("empty answer")
	}
	ct := baseType(contentType)
	if trimmed[0] == '{' || strings.HasSuffix(ct, "json") {
		return parseOPDS2(trimmed, base)
	}
	if trimmed[0] == '<' {
		if bytes.Contains(bytes.ToLower(trimmed[:min(len(trimmed), 512)]), []byte("<html")) {
			return nil, errors.New("the server answered with a web page, not a catalog")
		}
		return parseAtom(trimmed, base)
	}
	return nil, fmt.Errorf("not an OPDS catalog (%s)", ct)
}

func resolve(base *url.URL, href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}
	u, err := base.Parse(href)
	if err != nil {
		return ""
	}
	return u.String()
}

// ---- OPDS 1.x (Atom)

type atomFeed struct {
	Title   string      `xml:"title"`
	Links   []atomLink  `xml:"link"`
	Entries []atomEntry `xml:"entry"`
	Total   int         `xml:"totalResults"`
	PerPage int         `xml:"itemsPerPage"`
	Start   int         `xml:"startIndex"`
}

type atomLink struct {
	Rel        string `xml:"rel,attr"`
	Href       string `xml:"href,attr"`
	Type       string `xml:"type,attr"`
	Title      string `xml:"title,attr"`
	Length     int64  `xml:"length,attr"`
	FacetGroup string `xml:"http://opds-spec.org/2010/catalog facetGroup,attr"`
	ActiveFct  string `xml:"http://opds-spec.org/2010/catalog activeFacet,attr"`
	Count      int    `xml:"http://purl.org/syndication/thread/1.0 count,attr"`
}

type atomText struct {
	Type  string `xml:"type,attr"`
	Inner string `xml:",innerxml"`
}

type atomEntry struct {
	ID         string         `xml:"id"`
	Title      string         `xml:"title"`
	Authors    []atomPerson   `xml:"author"`
	Summary    atomText       `xml:"summary"`
	Content    atomText       `xml:"content"`
	Links      []atomLink     `xml:"link"`
	Categories []atomCategory `xml:"category"`
	Issued     string         `xml:"http://purl.org/dc/terms/ issued"`
	DCDate     string         `xml:"http://purl.org/dc/elements/1.1/ date"`
	Published  string         `xml:"published"`
	Publisher  []string       `xml:"http://purl.org/dc/terms/ publisher"`
	Language   []string       `xml:"http://purl.org/dc/terms/ language"`
	Series     []atomSeries   `xml:"http://schema.org/ Series"`
	CalSeries  string         `xml:"series"`
	CalIndex   string         `xml:"series_index"`
}

type atomPerson struct {
	Name string `xml:"name"`
}

type atomCategory struct {
	Term  string `xml:"term,attr"`
	Label string `xml:"label,attr"`
}

type atomSeries struct {
	Name     string `xml:"name,attr"`
	Position string `xml:"position,attr"`
	Inner    string `xml:",chardata"`
}

func isAcquisition(rel string) bool {
	return strings.HasPrefix(rel, "http://opds-spec.org/acquisition")
}

func isNavigation(l atomLink) bool {
	t := strings.ToLower(l.Type)
	if strings.Contains(t, "opds-catalog") || strings.Contains(t, "atom+xml") || strings.Contains(t, "opds+json") {
		return true
	}
	return l.Rel == "subsection" || strings.HasPrefix(l.Rel, "http://opds-spec.org/sort/") ||
		l.Rel == "http://opds-spec.org/featured" || l.Rel == "http://opds-spec.org/recommended"
}

func parseAtom(body []byte, base *url.URL) (*Feed, error) {
	var af atomFeed
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := dec.Decode(&af); err != nil {
		return nil, fmt.Errorf("unreadable catalog: %w", err)
	}
	f := &Feed{Title: clean(af.Title), Self: base.String(), Total: af.Total, PerPage: af.PerPage, StartAt: af.Start}
	for _, l := range af.Links {
		href := resolve(base, l.Href)
		switch {
		case l.Rel == "next":
			f.Next = href
		case l.Rel == "previous" || l.Rel == "prev":
			f.Prev = href
		case l.Rel == "search":
			// An OpenSearch description is resolved later; a direct
			// template wins.
			if strings.Contains(l.Href, "{searchTerms}") {
				f.Search = templateURL(base, l.Href)
			} else if f.Search == "" {
				f.openHref = href
			}
		case l.Rel == "http://opds-spec.org/facet":
			f.Facets = append(f.Facets, Link{Title: clean(l.Title), Href: href, Group: clean(l.FacetGroup)})
		}
	}
	for _, ae := range af.Entries {
		f.Entries = append(f.Entries, atomToEntry(ae, base))
	}
	return f, nil
}

func atomToEntry(ae atomEntry, base *url.URL) Entry {
	e := Entry{ID: strings.TrimSpace(ae.ID), Title: clean(ae.Title)}
	for _, a := range ae.Authors {
		if n := clean(a.Name); n != "" {
			e.Authors = append(e.Authors, n)
		}
	}
	summary := ae.Summary
	if strings.TrimSpace(summary.Inner) == "" {
		summary = ae.Content
	}
	e.Summary = plainText(summary.Inner)
	e.Published = firstNonEmpty(ae.Issued, ae.DCDate, ae.Published)
	if len(ae.Publisher) > 0 {
		e.Publisher = clean(ae.Publisher[0])
	}
	if len(ae.Language) > 0 {
		e.Language = clean(ae.Language[0])
	}
	for _, s := range ae.Series {
		e.Series = clean(firstNonEmpty(s.Name, s.Inner))
		e.Position = clean(s.Position)
	}
	if e.Series == "" && ae.CalSeries != "" {
		e.Series, e.Position = clean(ae.CalSeries), clean(ae.CalIndex)
	}
	for _, c := range ae.Categories {
		if l := clean(firstNonEmpty(c.Label, c.Term)); l != "" && !strings.Contains(l, "://") {
			e.Subjects = append(e.Subjects, l)
		}
	}
	var thumb, image string
	for _, l := range ae.Links {
		href := resolve(base, l.Href)
		switch {
		case isAcquisition(l.Rel):
			if l.Rel == "http://opds-spec.org/acquisition/buy" || l.Rel == "http://opds-spec.org/acquisition/subscribe" {
				continue
			}
			e.Formats = append(e.Formats, Format{Type: baseType(l.Type), Label: firstNonEmpty(clean(l.Title), formatLabel(l.Type)), Href: href, Size: l.Length})
		case l.Rel == "http://opds-spec.org/image/thumbnail" || l.Rel == "http://opds-spec.org/thumbnail" || l.Rel == "x-stanza-cover-image-thumbnail":
			thumb = href
		case l.Rel == "http://opds-spec.org/image" || l.Rel == "http://opds-spec.org/cover" || l.Rel == "x-stanza-cover-image":
			image = href
		case l.Rel == "http://opds-spec.org/sort/series":
			// BookOrbit: the series feed of the book, titled "Name #2".
			name, pos := splitSeries(clean(l.Title))
			if e.Series == "" {
				e.Series, e.Position = name, pos
			}
			if name != "" {
				e.Related = append(e.Related, Link{Title: "Series: " + name, Href: href})
			}
		case l.Rel == "related" || l.Rel == "alternate" && isNavigation(l) && strings.Contains(strings.ToLower(l.Type), "opds"):
			if l.Title != "" {
				e.Related = append(e.Related, Link{Title: clean(l.Title), Href: href})
			}
		case isNavigation(l):
			if e.Href == "" {
				e.Href = href
				e.Count = l.Count
			}
		}
	}
	// The full image looks better on e-ink once scaled down; thumbnails are
	// often 100 px wide.
	e.Cover = firstNonEmpty(image, thumb)
	if len(e.Formats) > 0 {
		e.Kind = "book"
	} else {
		e.Kind = "nav"
	}
	return e
}

// ---- OPDS 2.0 (JSON)

type o2Link struct {
	Href       string          `json:"href"`
	Rel        json.RawMessage `json:"rel"`
	Type       string          `json:"type"`
	Title      string          `json:"title"`
	Templated  bool            `json:"templated"`
	Properties struct {
		NumberOfItems int `json:"numberOfItems"`
		IndirectAcq   []struct {
			Type string `json:"type"`
		} `json:"indirectAcquisition"`
	} `json:"properties"`
}

func (l o2Link) rels() []string {
	var one string
	if json.Unmarshal(l.Rel, &one) == nil {
		return []string{one}
	}
	var many []string
	_ = json.Unmarshal(l.Rel, &many)
	return many
}

func (l o2Link) has(rel string) bool {
	for _, r := range l.rels() {
		if r == rel {
			return true
		}
	}
	return false
}

func (l o2Link) hasPrefix(prefix string) bool {
	for _, r := range l.rels() {
		if strings.HasPrefix(r, prefix) {
			return true
		}
	}
	return false
}

type o2Publication struct {
	Metadata struct {
		Identifier  string          `json:"identifier"`
		Title       json.RawMessage `json:"title"`
		Author      json.RawMessage `json:"author"`
		Description string          `json:"description"`
		Published   string          `json:"published"`
		Publisher   json.RawMessage `json:"publisher"`
		Language    json.RawMessage `json:"language"`
		Subject     json.RawMessage `json:"subject"`
		BelongsTo   struct {
			Series json.RawMessage `json:"series"`
		} `json:"belongsTo"`
	} `json:"metadata"`
	Links  []o2Link `json:"links"`
	Images []o2Link `json:"images"`
}

type o2Feed struct {
	Metadata struct {
		Title         string `json:"title"`
		NumberOfItems int    `json:"numberOfItems"`
		ItemsPerPage  int    `json:"itemsPerPage"`
		CurrentPage   int    `json:"currentPage"`
	} `json:"metadata"`
	Links        []o2Link        `json:"links"`
	Navigation   []o2Link        `json:"navigation"`
	Publications []o2Publication `json:"publications"`
	Facets       []struct {
		Metadata struct {
			Title string `json:"title"`
		} `json:"metadata"`
		Links []o2Link `json:"links"`
	} `json:"facets"`
	Groups []struct {
		Metadata struct {
			Title string `json:"title"`
		} `json:"metadata"`
		Links        []o2Link        `json:"links"`
		Navigation   []o2Link        `json:"navigation"`
		Publications []o2Publication `json:"publications"`
	} `json:"groups"`
}

// names reads a contributor or subject field, which may be a string, an
// object with a name, or a list of either.
func names(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if s = clean(s); s != "" {
			return []string{s}
		}
		return nil
	}
	var obj struct {
		Name json.RawMessage `json:"name"`
		Code string          `json:"code"`
	}
	if raw[0] == '{' && json.Unmarshal(raw, &obj) == nil {
		if n := localized(obj.Name); n != "" {
			return []string{n}
		}
		return nil
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		var out []string
		for _, item := range list {
			out = append(out, names(item)...)
		}
		return out
	}
	return nil
}

// localized reads a string or a language map, preferring French then English.
func localized(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return clean(s)
	}
	var m map[string]string
	if json.Unmarshal(raw, &m) == nil {
		for _, k := range []string{"fr", "en", "und"} {
			if v := clean(m[k]); v != "" {
				return v
			}
		}
		for _, v := range m {
			return clean(v)
		}
	}
	return ""
}

func parseOPDS2(body []byte, base *url.URL) (*Feed, error) {
	var of o2Feed
	if err := json.Unmarshal(body, &of); err != nil {
		return nil, fmt.Errorf("unreadable catalog: %w", err)
	}
	f := &Feed{Title: clean(of.Metadata.Title), Self: base.String(), Total: of.Metadata.NumberOfItems, PerPage: of.Metadata.ItemsPerPage}
	if of.Metadata.CurrentPage > 0 && of.Metadata.ItemsPerPage > 0 {
		f.StartAt = (of.Metadata.CurrentPage-1)*of.Metadata.ItemsPerPage + 1
	}
	for _, l := range of.Links {
		href := resolve(base, l.Href)
		switch {
		case l.has("next"):
			f.Next = href
		case l.has("previous") || l.has("prev"):
			f.Prev = href
		case l.has("search"):
			if l.Templated || strings.Contains(l.Href, "{") {
				f.Search = templateURL(base, l.Href)
			} else if f.Search == "" {
				f.openHref = href
			}
		}
	}
	for _, fc := range of.Facets {
		for _, l := range fc.Links {
			f.Facets = append(f.Facets, Link{Title: clean(l.Title), Href: resolve(base, l.Href), Group: clean(fc.Metadata.Title)})
		}
	}
	addNav := func(links []o2Link) {
		for _, l := range links {
			f.Entries = append(f.Entries, Entry{ID: l.Href, Kind: "nav", Title: clean(l.Title), Href: resolve(base, l.Href), Count: l.Properties.NumberOfItems})
		}
	}
	addPubs := func(pubs []o2Publication) {
		for _, p := range pubs {
			f.Entries = append(f.Entries, o2ToEntry(p, base))
		}
	}
	addNav(of.Navigation)
	addPubs(of.Publications)
	for _, g := range of.Groups {
		addNav(g.Navigation)
		addPubs(g.Publications)
		// A group with a "self" link leads to its full list.
		for _, l := range g.Links {
			if l.has("self") && g.Metadata.Title != "" {
				f.Entries = append(f.Entries, Entry{ID: l.Href, Kind: "nav", Title: clean(g.Metadata.Title), Href: resolve(base, l.Href)})
			}
		}
	}
	return f, nil
}

func o2ToEntry(p o2Publication, base *url.URL) Entry {
	m := p.Metadata
	e := Entry{
		ID:        m.Identifier,
		Kind:      "book",
		Title:     localized(m.Title),
		Authors:   names(m.Author),
		Summary:   plainText(m.Description),
		Published: m.Published,
		Subjects:  names(m.Subject),
	}
	if pubs := names(m.Publisher); len(pubs) > 0 {
		e.Publisher = pubs[0]
	}
	if langs := names(m.Language); len(langs) > 0 {
		e.Language = langs[0]
	}
	if len(m.BelongsTo.Series) > 0 {
		var one struct {
			Name     json.RawMessage `json:"name"`
			Position json.Number     `json:"position"`
		}
		raw := m.BelongsTo.Series
		if raw[0] == '[' {
			var list []json.RawMessage
			if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
				raw = list[0]
			}
		}
		if raw[0] == '{' && json.Unmarshal(raw, &one) == nil {
			e.Series, e.Position = localized(one.Name), one.Position.String()
		} else {
			e.Series = localized(raw)
		}
	}
	for _, l := range p.Links {
		href := resolve(base, l.Href)
		switch {
		case l.hasPrefix("http://opds-spec.org/acquisition"):
			if l.has("http://opds-spec.org/acquisition/buy") {
				continue
			}
			t := l.Type
			for _, ia := range l.Properties.IndirectAcq {
				t = ia.Type
			}
			e.Formats = append(e.Formats, Format{Type: baseType(t), Label: formatLabel(t), Href: href})
		case l.has("self") || l.has("alternate"):
			if e.Href == "" && strings.Contains(l.Type, "json") {
				e.Href = href
			}
		case l.has("related") || l.has("collection") || l.has("http://opds-spec.org/facet"):
			if l.Title != "" {
				e.Related = append(e.Related, Link{Title: clean(l.Title), Href: href})
			}
		}
	}
	for _, img := range p.Images {
		if e.Cover == "" || img.has("cover") {
			e.Cover = resolve(base, img.Href)
		}
	}
	return e
}

// ---- OpenSearch

type openSearchDesc struct {
	URLs []struct {
		Type     string `xml:"type,attr"`
		Template string `xml:"template,attr"`
	} `xml:"Url"`
}

// parseOpenSearch picks the template that returns a catalog.
func parseOpenSearch(body []byte, base *url.URL) (string, error) {
	var d openSearchDesc
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false
	if err := dec.Decode(&d); err != nil {
		return "", fmt.Errorf("unreadable search description: %w", err)
	}
	best := ""
	for _, u := range d.URLs {
		t := strings.ToLower(u.Type)
		if strings.Contains(t, "atom") || strings.Contains(t, "opds") || strings.Contains(t, "json") {
			if best == "" || strings.Contains(t, "acquisition") {
				best = u.Template
			}
		}
	}
	if best == "" && len(d.URLs) > 0 {
		best = d.URLs[0].Template
	}
	if best == "" {
		return "", errors.New("the catalog's search description has no template")
	}
	return templateURL(base, best), nil
}

// templateURL resolves a search template against base without letting the
// URL parser escape its braces.
func templateURL(base *url.URL, template string) string {
	const marker = "SEARCHTERMSMARKER"
	t := strings.ReplaceAll(template, "{searchTerms}", marker)
	t = strings.ReplaceAll(t, "{?query}", "?query="+marker)
	t = strings.ReplaceAll(t, "{query}", marker)
	t = optionalParam.ReplaceAllString(t, "")
	return strings.ReplaceAll(resolve(base, t), marker, "{searchTerms}")
}

var optionalParam = regexp.MustCompile(`[&?]?[a-zA-Z:]+=\{[a-zA-Z:]+\?\}`)

// fillTemplate puts the query in a search template.
func fillTemplate(template, query string) string {
	return strings.ReplaceAll(template, "{searchTerms}", url.QueryEscape(query))
}

// ---- text helpers

var (
	tagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRe = regexp.MustCompile(`[ \t\r\f\v]+`)
	blankRe = regexp.MustCompile(`\n\s*\n\s*`)
	breakRe = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/li|/h[1-6])\s*/?>`)
)

var seriesRe = regexp.MustCompile(`^(.*?)\s*#\s*([0-9.]+)$`)

// splitSeries reads "Name #2" into its name and position.
func splitSeries(s string) (string, string) {
	if m := seriesRe.FindStringSubmatch(s); m != nil {
		return m[1], m[2]
	}
	return s, ""
}

func clean(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// plainText reduces HTML or escaped XHTML to paragraphs of plain text.
func plainText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Atom "html" content arrives escaped inside the element.
	if strings.Contains(s, "&lt;") {
		s = htmlUnescape(s)
	}
	s = breakRe.ReplaceAllString(s, "\n\n")
	s = tagRe.ReplaceAllString(s, "")
	s = htmlUnescape(s)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaceRe.ReplaceAllString(l, " "))
	}
	s = strings.Join(lines, "\n")
	s = blankRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// htmlUnescape decodes named and numeric entities (&eacute;, &#xA;).
func htmlUnescape(s string) string { return html.UnescapeString(s) }

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
