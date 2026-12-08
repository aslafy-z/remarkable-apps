package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Link cards: what a story's link is, told in a line for the list and in a
// few facts at the top of the article. They come from public APIs (GitHub,
// arXiv, Wikipedia, oEmbed) or from the linked page's own metadata.

const (
	// Cards are fetched again once older than this, when online.
	cardTTL = 24 * time.Hour
	// Bounds of the card cache, apart from the story store.
	maxCardFiles = 3000
	maxCardBytes = 5 << 20
	// Time limit of one card.
	cardTimeout = 20 * time.Second
	// Cards fetched at the same time for the list.
	cardWorkers = 3
	// How long an article opened online waits for its card.
	liveCardWait = 6 * time.Second
	// Longest abstract or summary kept in a card.
	maxCardText = 1500
	// Largest part of a PDF read to count its pages.
	maxPDFBytes = 4 << 20
	// Largest video page read to find its duration.
	maxVideoPageBytes = 2 << 20
	// Reading speed used for the reading time of a page.
	wordsPerMinute = 230
)

// card describes a linked page. Kind is "github", "arxiv", "wikipedia",
// "video", "pdf" or "page". Line is the compact summary shown in the list;
// Title, Facts and Text make the card at the top of the article.
type card struct {
	Kind  string   `json:"kind"`
	Line  string   `json:"line"`
	Title string   `json:"title,omitempty"`
	Facts []string `json:"facts,omitempty"`
	Text  string   `json:"text,omitempty"`
}

// bounded cuts the fields of a card that come from the linked page, so
// that a list of cards always fits in one socket record.
func (c *card) bounded() *card {
	if c == nil {
		return nil
	}
	b := *c
	b.Line = clip(b.Line, 200)
	b.Title = clip(b.Title, 300)
	b.Text = clip(b.Text, maxCardText)
	b.Facts = make([]string, len(c.Facts))
	for i, f := range c.Facts {
		b.Facts[i] = clip(f, 300)
	}
	return &b
}

// listCard is the part of a card that the list shows.
func (c *card) listCard() *card {
	if c == nil || c.Line == "" {
		return nil
	}
	return &card{Kind: c.Kind, Line: c.Line}
}

// blocks renders a card as the first blocks of an article.
func (c *card) blocks() []block {
	if c == nil {
		return nil
	}
	lines := []string{}
	if c.Title != "" {
		lines = append(lines, c.Title)
	}
	lines = append(lines, c.Facts...)
	if c.Text != "" {
		lines = append(lines, c.Text)
	}
	if len(lines) == 0 {
		return nil
	}
	return []block{{Kind: kindCard, Text: strings.Join(lines, "\n")}}
}

var errRateLimited = errors.New("GitHub API rate limit reached")

// metaClient fetches cards. The API addresses are fields so that tests can
// point them at a local server.
type metaClient struct {
	http          *http.Client
	githubAPI     string
	arxivAPI      string
	wikipediaAPI  func(lang, title string) string
	youtubeOEmbed string
	vimeoOEmbed   string
	// Where a YouTube watch page is read from; empty for the link itself.
	youtubeWatch string

	mu sync.Mutex
	// No GitHub API call before this: 60 requests an hour without a token.
	githubBlockedUntil time.Time
}

func newMetaClient(client *http.Client) *metaClient {
	return &metaClient{
		http:      client,
		githubAPI: "https://api.github.com",
		arxivAPI:  "https://export.arxiv.org/api/query",
		wikipediaAPI: func(lang, title string) string {
			return "https://" + lang + ".wikipedia.org/api/rest_v1/page/summary/" + url.PathEscape(title)
		},
		youtubeOEmbed: "https://www.youtube.com/oembed",
		vimeoOEmbed:   "https://vimeo.com/api/oembed.json",
	}
}

// linkKind classifies a link by its address alone.
func linkKind(u *url.URL) string {
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	parts := pathParts(u)
	switch {
	case host == "github.com" && len(parts) >= 2 && !githubReserved[parts[0]]:
		return "github"
	case host == "arxiv.org" && len(parts) >= 2 && (parts[0] == "abs" || parts[0] == "pdf"):
		return "arxiv"
	case strings.HasSuffix(host, ".wikipedia.org") && len(parts) >= 2 && parts[0] == "wiki":
		return "wikipedia"
	case host == "youtube.com" || host == "m.youtube.com" || host == "youtu.be":
		return "youtube"
	case host == "vimeo.com" && len(parts) >= 1:
		return "vimeo"
	case strings.HasSuffix(strings.ToLower(u.Path), ".pdf"):
		return "pdf"
	}
	return "page"
}

// First path segments of github.com that are not an owner.
var githubReserved = map[string]bool{
	"features": true, "topics": true, "orgs": true, "settings": true, "marketplace": true,
	"sponsors": true, "collections": true, "trending": true, "explore": true, "about": true,
	"enterprise": true, "pricing": true, "login": true, "search": true, "apps": true,
}

func pathParts(u *url.URL) []string {
	var parts []string
	for _, p := range strings.Split(u.Path, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

// apiCard fetches the card of a link that an API describes better than
// the page itself. It returns nil, nil when the link has no such card.
func (m *metaClient) apiCard(ctx context.Context, f *fetcher, rawURL string) (*card, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, nil
	}
	switch linkKind(u) {
	case "github":
		return m.githubCard(ctx, u)
	case "arxiv":
		return m.arxivCard(ctx, u)
	case "wikipedia":
		return m.wikipediaCard(ctx, u)
	case "youtube":
		return m.youtubeCard(ctx, f, u)
	case "vimeo":
		return m.vimeoCard(ctx, u)
	case "pdf":
		return m.pdfCard(ctx, rawURL)
	}
	return nil, nil
}

func (m *metaClient) getJSON(ctx context.Context, rawURL string, v any) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp, httpError(fmt.Sprintf("%s: HTTP %d", req.URL.Host, resp.StatusCode), resp.StatusCode)
	}
	return resp, json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

// GitHub.

type githubRepo struct {
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	Stars       int    `json:"stargazers_count"`
	Language    string `json:"language"`
	OpenIssues  int    `json:"open_issues_count"`
	PushedAt    string `json:"pushed_at"`
	Archived    bool   `json:"archived"`
	License     *struct {
		SPDX string `json:"spdx_id"`
		Name string `json:"name"`
	} `json:"license"`
}

type githubIssue struct {
	Number    int    `json:"number"`
	Title     string `json:"title"`
	State     string `json:"state"`
	Comments  int    `json:"comments"`
	CreatedAt string `json:"created_at"`
	Merged    bool   `json:"merged"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	PublishedAt string `json:"published_at"`
	Body        string `json:"body"`
}

// githubGet calls the GitHub API without a token, keeping to its rate
// limit: once the remaining count reaches zero or the API refuses, no call
// is made until the reset time it announced.
func (m *metaClient) githubGet(ctx context.Context, path string, v any) error {
	m.mu.Lock()
	blocked := time.Now().Before(m.githubBlockedUntil)
	m.mu.Unlock()
	if blocked {
		return errRateLimited
	}
	resp, err := m.getJSON(ctx, m.githubAPI+path, v)
	if resp == nil {
		return err
	}
	remaining := resp.Header.Get("X-RateLimit-Remaining")
	retry := resp.Header.Get("Retry-After")
	// A 403 alone is a refused repository, not the limit.
	limited := resp.StatusCode == http.StatusTooManyRequests ||
		(resp.StatusCode == http.StatusForbidden && (remaining == "0" || retry != ""))
	if remaining == "0" || limited {
		until := time.Now().Add(time.Hour)
		if reset, perr := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); perr == nil {
			until = time.Unix(reset, 0)
		} else if secs, perr := strconv.Atoi(retry); perr == nil {
			until = time.Now().Add(time.Duration(secs) * time.Second)
		}
		// The reset time is GitHub's clock; the tablet's may be off.
		if lo := time.Now().Add(time.Minute); until.Before(lo) {
			until = lo
		} else if hi := time.Now().Add(time.Hour); until.After(hi) {
			until = hi
		}
		m.mu.Lock()
		m.githubBlockedUntil = until
		m.mu.Unlock()
		log.Printf("github: rate limited until %v", until.Format(time.TimeOnly))
		if limited {
			return errRateLimited
		}
	}
	return err
}

func (m *metaClient) githubCard(ctx context.Context, u *url.URL) (*card, error) {
	parts := pathParts(u)
	owner, name := parts[0], strings.TrimSuffix(parts[1], ".git")
	repoPath := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
	full := owner + "/" + name

	if len(parts) >= 4 && (parts[2] == "pull" || parts[2] == "issues") {
		if n, err := strconv.Atoi(parts[3]); err == nil {
			var is githubIssue
			kind, label := "issues", "Issue"
			if parts[2] == "pull" {
				kind, label = "pulls", "PR"
			}
			if err := m.githubGet(ctx, fmt.Sprintf("%s/%s/%d", repoPath, kind, n), &is); err != nil {
				return nil, err
			}
			state := map[string]string{"open": "ouverte", "closed": "fermée"}[is.State]
			if is.Merged {
				state = "fusionnée"
			}
			c := &card{Kind: "github", Title: is.Title}
			c.Line = joinDot(fmt.Sprintf("GitHub %s #%d", label, n), state, full, fmt.Sprintf("%d commentaires", is.Comments))
			c.Facts = []string{
				joinDot(fmt.Sprintf("%s #%d de %s", label, n, full), state),
				joinDot("par "+is.User.Login, frenchDate(is.CreatedAt), fmt.Sprintf("%d commentaires", is.Comments)),
			}
			if label == "PR" {
				c.Facts = append(c.Facts, fmt.Sprintf("+%d -%d lignes", is.Additions, is.Deletions))
			}
			return c, nil
		}
	}

	var repo githubRepo
	if err := m.githubGet(ctx, repoPath, &repo); err != nil {
		return nil, err
	}
	if repo.FullName != "" {
		full = repo.FullName
	}
	license := ""
	if repo.License != nil && repo.License.SPDX != "" && repo.License.SPDX != "NOASSERTION" {
		license = repo.License.SPDX
	}
	stars := shortCount(repo.Stars) + " étoiles"
	pushed := ""
	if t, err := time.Parse(time.RFC3339, repo.PushedAt); err == nil {
		pushed = "push il y a " + age(t.Unix(), time.Now())
	}

	if len(parts) >= 5 && parts[2] == "releases" && parts[3] == "tag" {
		var rel githubRelease
		if err := m.githubGet(ctx, repoPath+"/releases/tags/"+url.PathEscape(parts[4]), &rel); err != nil {
			return nil, err
		}
		c := &card{Kind: "github", Title: full + " " + rel.TagName}
		c.Line = joinDot("GitHub version "+rel.TagName, frenchDate(rel.PublishedAt), full, stars)
		c.Facts = []string{
			joinDot("Version "+rel.TagName, rel.Name, frenchDate(rel.PublishedAt)),
			joinDot(stars, repo.Language, license),
		}
		c.Text = clip(rel.Body, maxCardText)
		return c, nil
	}

	c := &card{Kind: "github", Title: full, Text: repo.Description}
	c.Line = joinDot("GitHub", stars, repo.Language, license, pushed)
	c.Facts = []string{
		joinDot(stars, repo.Language, license),
		joinDot(pushed, fmt.Sprintf("%d tickets ouverts", repo.OpenIssues)),
	}
	if repo.Archived {
		c.Facts = append(c.Facts, "Archivé")
	}
	return c, nil
}

// arXiv.

type arxivFeed struct {
	Entries []struct {
		Title     string `xml:"title"`
		Summary   string `xml:"summary"`
		Published string `xml:"published"`
		Authors   []struct {
			Name string `xml:"name"`
		} `xml:"author"`
		Categories []struct {
			Term string `xml:"term,attr"`
		} `xml:"category"`
	} `xml:"entry"`
}

var arxivVersion = regexp.MustCompile(`v\d+$`)

func (m *metaClient) arxivCard(ctx context.Context, u *url.URL) (*card, error) {
	parts := pathParts(u)
	id := strings.TrimSuffix(strings.Join(parts[1:], "/"), ".pdf")
	id = arxivVersion.ReplaceAllString(id, "")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.arxivAPI+"?id_list="+url.QueryEscape(id), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpError(fmt.Sprintf("arXiv: HTTP %d", resp.StatusCode), resp.StatusCode)
	}
	var feed arxivFeed
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&feed); err != nil {
		return nil, err
	}
	if len(feed.Entries) == 0 || strings.TrimSpace(feed.Entries[0].Title) == "" {
		return nil, nil
	}
	e := feed.Entries[0]
	var authors []string
	for _, a := range e.Authors {
		authors = append(authors, a.Name)
	}
	var cats []string
	for _, c := range e.Categories {
		cats = append(cats, c.Term)
	}
	byline := strings.Join(authors, ", ")
	short := ""
	switch {
	case len(authors) > 6:
		byline = strings.Join(authors[:6], ", ") + fmt.Sprintf(" et %d autres", len(authors)-6)
		short = authors[0] + " et al."
	case len(authors) > 2:
		short = authors[0] + " et al."
	default:
		short = strings.Join(authors, ", ")
	}
	date := frenchDate(e.Published)
	c := &card{Kind: "arxiv", Title: squash(e.Title), Text: clip(squash(e.Summary), maxCardText)}
	c.Line = joinDot("arXiv "+id, strings.Join(firstN(cats, 2), ", "), date, short)
	c.Facts = []string{byline, joinDot("arXiv "+id, date, strings.Join(cats, ", "))}
	return c, nil
}

// Wikipedia.

func (m *metaClient) wikipediaCard(ctx context.Context, u *url.URL) (*card, error) {
	lang := strings.SplitN(strings.ToLower(u.Hostname()), ".", 2)[0]
	title := strings.Join(pathParts(u)[1:], "/")
	var summary struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Extract     string `json:"extract"`
	}
	if _, err := m.getJSON(ctx, m.wikipediaAPI(lang, title), &summary); err != nil {
		return nil, err
	}
	if summary.Extract == "" {
		return nil, nil
	}
	c := &card{Kind: "wikipedia", Title: summary.Title, Text: clip(summary.Extract, maxCardText)}
	c.Line = joinDot("Wikipédia ("+lang+")", summary.Description)
	c.Facts = []string{joinDot("Wikipédia ("+lang+")", summary.Description)}
	return c, nil
}

// Videos.

type oEmbed struct {
	Title      string `json:"title"`
	AuthorName string `json:"author_name"`
	Duration   int    `json:"duration"`
}

var (
	youtubeLength   = regexp.MustCompile(`"lengthSeconds":"(\d+)"`)
	youtubeDuration = regexp.MustCompile(`itemprop="duration" content="PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?"`)
)

func (m *metaClient) youtubeCard(ctx context.Context, f *fetcher, u *url.URL) (*card, error) {
	var o oEmbed
	if _, err := m.getJSON(ctx, m.youtubeOEmbed+"?format=json&url="+url.QueryEscape(u.String()), &o); err != nil {
		return nil, err
	}
	// oEmbed has no duration; the watch page states it.
	seconds := 0
	watch := u.String()
	if m.youtubeWatch != "" {
		watch = m.youtubeWatch
	}
	if page, err := readLimited(ctx, f.http, watch, maxVideoPageBytes); err == nil {
		if mm := youtubeLength.FindSubmatch(page); mm != nil {
			seconds, _ = strconv.Atoi(string(mm[1]))
		} else if mm := youtubeDuration.FindSubmatch(page); mm != nil {
			h, _ := strconv.Atoi(string(mm[1]))
			mi, _ := strconv.Atoi(string(mm[2]))
			s, _ := strconv.Atoi(string(mm[3]))
			seconds = h*3600 + mi*60 + s
		}
	}
	return videoCard("YouTube", o.Title, o.AuthorName, seconds), nil
}

func (m *metaClient) vimeoCard(ctx context.Context, u *url.URL) (*card, error) {
	var o oEmbed
	if _, err := m.getJSON(ctx, m.vimeoOEmbed+"?url="+url.QueryEscape(u.String()), &o); err != nil {
		return nil, err
	}
	return videoCard("Vimeo", o.Title, o.AuthorName, o.Duration), nil
}

func videoCard(site, title, channel string, seconds int) *card {
	length := ""
	if seconds > 0 {
		length = clock(seconds)
	}
	return &card{
		Kind:  "video",
		Title: title,
		Line:  joinDot("Vidéo "+site, channel, length),
		Facts: []string{joinDot("Vidéo "+site, channel, length), "La vidéo ne se lit pas sur la tablette."},
	}
}

// clock formats a duration in seconds as 1:02:03 or 12:34.
func clock(seconds int) string {
	h, m, s := seconds/3600, seconds/60%60, seconds%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// PDF.

var (
	pdfPage  = regexp.MustCompile(`/Type\s*/Page[^s]`)
	pdfCount = regexp.MustCompile(`/Type\s*/Pages[^>]*?/Count\s+(\d+)|/Count\s+(\d+)[^>]*?/Type\s*/Pages`)
)

// pdfSlot lets one PDF be read at a time: each takes up to maxPDFBytes of
// memory and a regexp pass.
var pdfSlot = make(chan struct{}, 1)

// pdfCard reads the start of a PDF to state its size and, when its page
// tree is readable there without decompressing, its number of pages.
func (m *metaClient) pdfCard(ctx context.Context, rawURL string) (*card, error) {
	select {
	case pdfSlot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-pdfSlot }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpError(fmt.Sprintf("HTTP %d", resp.StatusCode), resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPDFBytes))
	if err != nil {
		return nil, err
	}
	size := int64(len(data))
	if resp.ContentLength > size {
		size = resp.ContentLength
	}
	pages := pdfPageCount(data)
	count := ""
	if pages > 0 {
		count = fmt.Sprintf("%d pages", pages)
		if pages == 1 {
			count = "1 page"
		}
	}
	c := &card{Kind: "pdf", Line: joinDot("PDF", count, megabytes(size))}
	c.Facts = []string{c.Line, "Le PDF ne s'affiche pas ici : Partager l'envoie au téléphone."}
	return c, nil
}

// pdfPageCount reads the page count of a PDF from its page tree, or
// counts its page objects. It returns 0 when both are compressed.
func pdfPageCount(data []byte) int {
	best := 0
	for _, mm := range pdfCount.FindAllSubmatch(data, -1) {
		for _, g := range mm[1:] {
			if n, err := strconv.Atoi(string(g)); err == nil && n > best {
				best = n
			}
		}
	}
	if best > 0 {
		return best
	}
	return len(pdfPage.FindAllIndex(data, -1))
}

// Other pages.

// pageMeta is what a page says about itself in its head: OpenGraph and
// JSON-LD.
type pageMeta struct {
	SiteName    string
	Author      string
	Published   string
	Description string
}

// pageCard describes an ordinary page from its metadata and its text.
func pageCard(p *page, host string) *card {
	if p == nil {
		return nil
	}
	words := 0
	for _, b := range p.Blocks {
		words += len(strings.FieldsFunc(b.Text, unicode.IsSpace))
	}
	reading := ""
	if words > 0 {
		reading = fmt.Sprintf("%d min de lecture", max(1, int(math.Round(float64(words)/wordsPerMinute))))
	}
	site := p.Meta.SiteName
	if site == "" {
		site = host
	}
	date := frenchDate(p.Meta.Published)
	c := &card{Kind: "page", Line: joinDot(site, p.Meta.Author, date, reading)}
	c.Facts = []string{joinDot(site, p.Meta.Author, date), reading}
	return c
}

// readMeta collects the OpenGraph, meta and JSON-LD descriptions of a
// page.
func readMeta(doc *html.Node) pageMeta {
	var m pageMeta
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Meta:
				key := strings.ToLower(attribute(n, "property"))
				if key == "" {
					key = strings.ToLower(attribute(n, "name"))
				}
				if key == "" {
					key = strings.ToLower(attribute(n, "itemprop"))
				}
				value := strings.TrimSpace(attribute(n, "content"))
				switch key {
				case "og:site_name":
					setOnce(&m.SiteName, value)
				case "author", "article:author", "parsely-author", "sailthru.author":
					if !strings.HasPrefix(value, "http") {
						setOnce(&m.Author, value)
					}
				case "article:published_time", "datepublished", "date", "parsely-pub-date", "og:published_time":
					setOnce(&m.Published, value)
				case "og:description", "description":
					setOnce(&m.Description, value)
				}
			case atom.Script:
				if strings.Contains(strings.ToLower(attribute(n, "type")), "ld+json") && n.FirstChild != nil {
					readJSONLD(n.FirstChild.Data, &m)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	return m
}

// readJSONLD fills what is still missing from a JSON-LD block: an object,
// a list of objects or an @graph.
func readJSONLD(text string, m *pageMeta) {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return
	}
	var walk func(any, int)
	walk = func(v any, depth int) {
		if depth > 4 {
			return
		}
		switch t := v.(type) {
		case []any:
			for _, e := range t {
				walk(e, depth+1)
			}
		case map[string]any:
			if g, ok := t["@graph"]; ok {
				walk(g, depth+1)
			}
			if s, ok := t["datePublished"].(string); ok {
				setOnce(&m.Published, s)
			}
			setOnce(&m.Author, jsonLDName(t["author"]))
			if p, ok := t["publisher"].(map[string]any); ok && strings.Contains(fmt.Sprint(t["@type"]), "Article") {
				setOnce(&m.SiteName, jsonLDName(p))
			}
		}
	}
	walk(v, 0)
}

// jsonLDName reads the name of a JSON-LD person or organisation, or of the
// first of a list of them.
func jsonLDName(v any) string {
	switch t := v.(type) {
	case string:
		if !strings.HasPrefix(t, "http") {
			return t
		}
	case map[string]any:
		if s, ok := t["name"].(string); ok {
			return s
		}
	case []any:
		if len(t) > 0 {
			name := jsonLDName(t[0])
			if name != "" && len(t) > 1 {
				name += " et al."
			}
			return name
		}
	}
	return ""
}

func setOnce(dst *string, value string) {
	if *dst == "" {
		*dst = strings.TrimSpace(value)
	}
}

// Formatting.

var frenchMonths = []string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}

// frenchDate formats an RFC 3339 or ISO date as "2 déc. 2026", or returns
// "" when it cannot be read.
func frenchDate(s string) string {
	s = strings.TrimSpace(s)
	t, err := time.Parse(time.RFC3339, s)
	if err != nil && len(s) >= 10 {
		// The calendar date of any ISO 8601 form.
		t, err = time.Parse("2006-01-02", s[:10])
	}
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d %s %d", t.Day(), frenchMonths[t.Month()-1], t.Year())
}

// shortCount formats a count as 950, 1,2 k or 12 k.
func shortCount(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n)
	case n < 10000:
		return strings.Replace(fmt.Sprintf("%.1f k", float64(n)/1000), ".", ",", 1)
	}
	return fmt.Sprintf("%d k", n/1000)
}

func megabytes(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d ko", max(1, n>>10))
	}
	return strings.Replace(fmt.Sprintf("%.1f Mo", float64(n)/(1<<20)), ".", ",", 1)
}

// joinDot joins the non-empty parts with " · ".
func joinDot(parts ...string) string {
	kept := parts[:0:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " · ")
}

func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	cut := strings.LastIndex(s[:n], " ")
	if cut < n/2 {
		cut = n
	}
	for cut > 0 && !utf8RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + " […]"
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }

func firstN(s []string, n int) []string { return s[:min(n, len(s))] }

// readLimited downloads at most limit bytes of a page.
func readLimited(ctx context.Context, client *http.Client, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "en")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpError(fmt.Sprintf("HTTP %d", resp.StatusCode), resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// Card cache: one small JSON file per story in cards/, apart from the
// story store and bounded like the caches of the other tablet apps.

type storedCard struct {
	URL       string `json:"url"`
	Card      *card  `json:"card"`
	FetchedAt int64  `json:"fetchedAt"`
}

type cardCache struct {
	dir string
}

func (c *cardCache) path(id int) string {
	return filepath.Join(c.dir, strconv.Itoa(id)+".json")
}

func (c *cardCache) load(id int) (storedCard, bool) {
	var sc storedCard
	if c == nil {
		return sc, false
	}
	data, err := os.ReadFile(c.path(id))
	if err != nil || json.Unmarshal(data, &sc) != nil {
		return sc, false
	}
	return sc, true
}

// save records the card of a story, nil when its link has none, then
// keeps the cache within its bounds.
func (c *cardCache) save(id int, rawURL string, cd *card) {
	if c == nil {
		return
	}
	sc := storedCard{URL: rawURL, Card: cd, FetchedAt: time.Now().Unix()}
	if err := writeJSONAtomic(c.dir, strconv.Itoa(id)+".json", sc); err != nil {
		log.Printf("cards: %v", err)
		return
	}
	pruneDir(c.dir, maxCardFiles, maxCardBytes)
}

// fresh reports whether a stored card is recent enough not to be fetched
// again.
func (sc storedCard) fresh() bool {
	return time.Since(time.Unix(sc.FetchedAt, 0)) < cardTTL
}

// linkKindOf classifies a link given as text.
func linkKindOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "page"
	}
	return linkKind(u)
}

// cardFor returns the card of a story's link: the cached one while fresh,
// otherwise a new one, which is cached. fetched is the linked page when
// the caller already has it, fetchErr why fetching it failed. An ordinary
// page is fetched for its card when neither is given. It returns nil when
// there is no card, or when it cannot be fetched now (the last cached one
// then, if any).
func (a *app) cardFor(ctx context.Context, story *item, fetched *page, fetchErr error) *card {
	if a.meta == nil || story == nil || story.URL == "" {
		return nil
	}
	sc, cached := a.cards.load(story.ID)
	cached = cached && sc.URL == story.URL
	if cached && sc.fresh() && (fetched == nil || sc.Card != nil) {
		return sc.Card
	}
	var c *card
	var err error
	switch {
	case linkKindOf(story.URL) != "page":
		c, err = a.meta.apiCard(ctx, a.fetcher, story.URL)
	case fetched != nil:
		c = pageCard(fetched, hostOf(story.URL))
	case isPDF(fetchErr):
		c, err = a.meta.pdfCard(ctx, story.URL)
	case fetchErr != nil:
		err = fetchErr
	default:
		var p *page
		if p, err = a.fetcher.fetch(ctx, story.URL); err == nil {
			c = pageCard(p, hostOf(story.URL))
		} else if isPDF(err) {
			c, err = a.meta.pdfCard(ctx, story.URL)
		}
	}
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, errRateLimited) {
			log.Printf("card %d: %v", story.ID, err)
		}
		// A link that answered "no such thing" has no card; any other
		// failure leaves the last one, which is fetched again later.
		if !isPermanent(err) {
			if cached {
				return sc.Card
			}
			return nil
		}
	}
	c = c.bounded()
	a.cards.save(story.ID, story.URL, c)
	return c
}

// fetchCards fetches the missing or stale cards of the stories on screen
// in the background and sends each to the list as it comes. A new call,
// or a document opened in the reader, cancels the previous one.
func (a *app) fetchCards(ids []int) {
	if a.meta == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.cardsCancel != nil {
		a.cardsCancel()
	}
	a.cardsCancel = cancel
	a.mu.Unlock()
	go func() {
		defer cancel()
		sem := make(chan struct{}, cardWorkers)
		var wg sync.WaitGroup
		for _, id := range ids {
			// Fresh cards came with the list; cardFor checks the link too.
			if sc, ok := a.cards.load(id); ok && sc.fresh() && sc.Card != nil {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
				case <-ctx.Done():
					return
				}
				defer func() { <-sem }()
				cctx, cancelCard := context.WithTimeout(ctx, cardTimeout)
				defer cancelCard()
				story, err := a.hn.item(cctx, id)
				if err != nil {
					return
				}
				c := a.cardFor(cctx, story, nil, nil)
				if lc := c.listCard(); lc != nil && ctx.Err() == nil {
					a.emitSide(metaEvent{Ev: "meta", ID: id, Card: lc})
				}
			}()
		}
		wg.Wait()
	}()
}
