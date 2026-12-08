package main

import (
	"crypto/sha1"
	"encoding/hex"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Kinds of signal an item can carry.
const (
	kindFeed     = "feed"
	kindHN       = "hn"
	kindLobsters = "lobsters"
	kindGitHub   = "github"
	kindPapers   = "papers"
)

// rawItem is one appearance of a link in one source.
type rawItem struct {
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Summary   string    `json:"summary,omitempty"`
	Published time.Time `json:"published"`
	// Source: Kind, SourceID (feed address, or the kind for vote sources),
	// name, section and tier of the source.
	Kind       string `json:"kind"`
	SourceID   string `json:"sourceId"`
	SourceName string `json:"sourceName"`
	Section    string `json:"section,omitempty"`
	Tier       int    `json:"tier,omitempty"`
	Lang       string `json:"lang,omitempty"`
	// Vote sources: points, comments, discussion address and id.
	Points   int      `json:"points,omitempty"`
	Comments int      `json:"comments,omitempty"`
	Discuss  string   `json:"discuss,omitempty"`
	DiscussID string  `json:"discussId,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

// signal is one source of a story, as shown to the reader.
type signal struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	SourceID  string `json:"sourceId"`
	Tier      int    `json:"tier,omitempty"`
	Points    int    `json:"points,omitempty"`
	Comments  int    `json:"comments,omitempty"`
	Discuss   string `json:"discuss,omitempty"`
	DiscussID string `json:"discussId,omitempty"`
}

// story is a cluster of items about the same link or event.
type story struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Host      string    `json:"host"`
	Section   string    `json:"section"`
	Lang      string    `json:"lang,omitempty"`
	Summary   string    `json:"summary,omitempty"`
	Published time.Time `json:"published"`
	Signals   []signal  `json:"signals"`
	Score     float64   `json:"score"`
	// Parts of the score, for the README and the tests.
	Parts scoreParts `json:"parts"`
	// Title words used by "plus/moins de ce genre".
	Topics []string `json:"topics,omitempty"`
	// Keys that merged the items: canonical URLs and release names.
	Keys []string `json:"keys,omitempty"`
}

// canonicalURL reduces a link to a comparison key: scheme, "www." and
// tracking parameters dropped, arXiv versions and formats folded.
func canonicalURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	host := strings.ToLower(u.Hostname())
	for _, p := range []string{"www.", "m.", "amp.", "mobile."} {
		host = strings.TrimPrefix(host, p)
	}
	path := u.EscapedPath()
	if host == "arxiv.org" || host == "export.arxiv.org" || host == "huggingface.co" {
		if m := arxivID.FindStringSubmatch(path); m != nil {
			return "arxiv:" + m[1]
		}
	}
	if host == "youtu.be" {
		return "youtube:" + strings.Trim(path, "/")
	}
	q := u.Query()
	if host == "youtube.com" && q.Get("v") != "" {
		return "youtube:" + q.Get("v")
	}
	for key := range q {
		k := strings.ToLower(key)
		if strings.HasPrefix(k, "utm_") || k == "ref" || k == "ref_src" || k == "source" || k == "fbclid" ||
			k == "gclid" || k == "mc_cid" || k == "mc_eid" || k == "s" || k == "share" || k == "via" || k == "r" {
			q.Del(key)
		}
	}
	path = strings.TrimSuffix(path, "/")
	for _, suffix := range []string{"/index.html", "/index.htm", "/index.php", ".html", ".htm"} {
		path = strings.TrimSuffix(path, suffix)
	}
	key := host + path
	if enc := q.Encode(); enc != "" {
		key += "?" + enc
	}
	return strings.ToLower(key)
}

var arxivID = regexp.MustCompile(`/(?:abs|pdf|html|papers)/(\d{4}\.\d{4,5})(?:v\d+)?`)

// storyID is the stable identifier of a story: a hash of its first key.
func storyID(key string) string {
	h := sha1.Sum([]byte(key))
	return hex.EncodeToString(h[:6])
}

// Words that carry no topic, in English and French.
var stopWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be by for from has have how in into is it its of on or our that the this to was what when why will with you your we not new now can just more about after all
		le la les un une des du de et en est pour par sur dans avec que qui ne pas plus ce cette ses son au aux il elle
		show ask tell hn launch release released announcing introducing using use via vs part`) {
		stopWords[w] = true
	}
}

// titleTokens returns the significant words of a title, lowercased.
func titleTokens(title string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '+' && r != '#'
	}) {
		f = strings.Trim(f, ".")
		if len([]rune(f)) < 3 || stopWords[f] || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

var releasePattern = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+_.-]{1,30})\s+v?(\d+\.\d+(?:\.\d+)?)\b`)

// releaseKey names a release mentioned in a title ("release:talos 1.12"),
// or "" when the title names none.
func releaseKey(title string) string {
	m := releasePattern.FindStringSubmatch(title)
	if m == nil {
		return ""
	}
	name := strings.ToLower(m[1])
	if stopWords[name] || name == "version" || name == "release" {
		return ""
	}
	return "release:" + name + " " + m[2]
}

// sameTitle reports whether two titles describe the same thing: most
// significant words in common.
func sameTitle(a, b []string) bool {
	if len(a) < 3 || len(b) < 3 {
		return false
	}
	set := map[string]bool{}
	for _, t := range a {
		set[t] = true
	}
	common := 0
	for _, t := range b {
		if set[t] {
			common++
		}
	}
	union := len(a) + len(b) - common
	return common >= 3 && float64(common)/float64(union) >= 0.6
}

// clusterItems groups items about the same link (canonical URL), the same
// release, or with nearly the same title, into stories.
func clusterItems(items []rawItem) []*story {
	type group struct {
		items  []rawItem
		keys   map[string]bool
		tokens []string
	}
	var groups []*group
	byKey := map[string]*group{}
	// Vote sources first: their URL is the canonical link of a story, and
	// feed items then join them.
	sorted := append([]rawItem(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return kindRank(sorted[i].Kind) < kindRank(sorted[j].Kind)
	})
	for _, it := range sorted {
		keys := []string{canonicalURL(it.URL)}
		if rk := releaseKey(it.Title); rk != "" {
			keys = append(keys, rk)
		}
		tokens := titleTokens(it.Title)
		var g *group
		for _, k := range keys {
			if found := byKey[k]; found != nil {
				g = found
				break
			}
		}
		if g == nil {
			for _, other := range groups {
				if sameTitle(tokens, other.tokens) {
					g = other
					break
				}
			}
		}
		if g == nil {
			g = &group{keys: map[string]bool{}, tokens: tokens}
			groups = append(groups, g)
		}
		g.items = append(g.items, it)
		for _, k := range keys {
			g.keys[k] = true
			byKey[k] = g
		}
	}
	out := make([]*story, 0, len(groups))
	for _, g := range groups {
		out = append(out, buildStory(g.items, g.keys))
	}
	return out
}

func kindRank(kind string) int {
	switch kind {
	case kindHN:
		return 0
	case kindLobsters:
		return 1
	case kindPapers, kindGitHub:
		return 2
	}
	return 3
}

// buildStory merges the items of one cluster. The title and link come from
// the best feed item when there is one (the author's own words), otherwise
// from the first vote source.
func buildStory(items []rawItem, keys map[string]bool) *story {
	lead := items[0]
	for _, it := range items {
		if it.Kind == kindFeed && (lead.Kind != kindFeed || it.Tier < lead.Tier) {
			lead = it
		}
	}
	s := &story{Title: cleanTitle(lead.Title), URL: lead.URL, Host: hostOf(lead.URL), Section: lead.Section, Lang: lead.Lang}
	keyList := make([]string, 0, len(keys))
	for k := range keys {
		keyList = append(keyList, k)
	}
	sort.Strings(keyList)
	s.Keys = keyList
	s.ID = storyID(canonicalURL(lead.URL))
	seen := map[string]bool{}
	for _, it := range items {
		if s.Published.IsZero() || (!it.Published.IsZero() && it.Published.Before(s.Published)) {
			s.Published = it.Published
		}
		if s.Summary == "" || (it.Kind == kindFeed && len(it.Summary) > len(s.Summary) && lead.Kind != kindFeed) {
			if it.Summary != "" {
				s.Summary = it.Summary
			}
		}
		if s.Section == "" && it.Section != "" {
			s.Section = it.Section
		}
		id := it.Kind + "|" + it.SourceID
		if seen[id] {
			continue
		}
		seen[id] = true
		s.Signals = append(s.Signals, signal{Kind: it.Kind, Name: it.SourceName, SourceID: it.SourceID, Tier: it.Tier,
			Points: it.Points, Comments: it.Comments, Discuss: it.Discuss, DiscussID: it.DiscussID})
	}
	if lead.Kind == kindFeed && lead.Summary != "" {
		s.Summary = lead.Summary
	}
	if s.Section == "" {
		s.Section = classify(s.Title, collectTags(items))
	}
	s.Topics = topTopics(titleTokens(s.Title), 4)
	return s
}

func collectTags(items []rawItem) []string {
	var tags []string
	for _, it := range items {
		tags = append(tags, it.Tags...)
	}
	return tags
}

func topTopics(tokens []string, n int) []string {
	var out []string
	for _, t := range tokens {
		if len(out) == n {
			break
		}
		if _, err := parseIntStrict(t); err == nil {
			continue
		}
		out = append(out, t)
	}
	return out
}

func parseIntStrict(s string) (int, error) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errNotNumber
		}
		n = n*10 + int(r-'0')
	}
	return n, nil
}

var siteSuffix = regexp.MustCompile(`\s+[|–—-]\s+[^|–—-]{2,40}$`)

// cleanTitle drops the site name some feeds append ("Title | LWN.net").
func cleanTitle(t string) string {
	t = strings.TrimSpace(t)
	if cut := siteSuffix.ReplaceAllString(t, ""); len(cut) > 20 {
		return cut
	}
	return t
}

// hostOf returns the host of a link without its "www." prefix.
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}
