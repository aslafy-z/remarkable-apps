package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Endpoints of the vote sources; tests point them at a local server.
type endpoints struct {
	Algolia  string
	Lobsters string
	GitHubAPI string
	GitHub   string
	HF       string
	Arxiv    string
}

var defaultEndpoints = endpoints{
	Algolia:   "https://hn.algolia.com/api/v1",
	Lobsters:  "https://lobste.rs",
	GitHubAPI: "https://api.github.com",
	GitHub:    "https://github.com",
	HF:        "https://huggingface.co",
	Arxiv:     "https://arxiv.org",
}

func getJSON(ctx context.Context, client *http.Client, rawURL string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &pageError{fmt.Sprintf("%s: HTTP %d", req.URL.Host, resp.StatusCode)}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(v)
}

// Hacker News, through Algolia.

type algoliaHit struct {
	ObjectID    string   `json:"objectID"`
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Points      int      `json:"points"`
	NumComments int      `json:"num_comments"`
	CreatedAtI  int64    `json:"created_at_i"`
	Author      string   `json:"author"`
	Tags        []string `json:"_tags"`
}

type algoliaPage struct {
	Hits    []algoliaHit `json:"hits"`
	NbPages int          `json:"nbPages"`
}

func hnDiscussURL(id string) string { return "https://news.ycombinator.com/item?id=" + id }

func hnItem(h algoliaHit, show bool) rawItem {
	link := h.URL
	if link == "" {
		link = hnDiscussURL(h.ObjectID)
	}
	it := rawItem{Title: h.Title, URL: link, Published: time.Unix(h.CreatedAtI, 0).UTC(), Kind: kindHN,
		SourceID: kindHN, SourceName: "Hacker News", Points: h.Points, Comments: h.NumComments,
		Discuss: hnDiscussURL(h.ObjectID), DiscussID: h.ObjectID}
	if show {
		it.Section = "oss"
	}
	return it
}

// fetchHN returns the front page, the stories over 100 points of the last
// 36 hours, and the Show HN posts over 30 points of the last 48 hours.
func fetchHN(ctx context.Context, client *http.Client, ep endpoints, now time.Time) ([]rawItem, error) {
	var out []rawItem
	seen := map[string]bool{}
	add := func(hits []algoliaHit, show bool) {
		for _, h := range hits {
			if seen[h.ObjectID] || h.Title == "" {
				continue
			}
			seen[h.ObjectID] = true
			out = append(out, hnItem(h, show || strings.HasPrefix(h.Title, "Show HN")))
		}
	}
	var front, top, show algoliaPage
	if err := getJSON(ctx, client, ep.Algolia+"/search?tags=front_page&hitsPerPage=60", &front); err != nil {
		return nil, err
	}
	add(front.Hits, false)
	since := now.Add(-36 * time.Hour).Unix()
	q := fmt.Sprintf("%s/search_by_date?tags=story&numericFilters=points%%3E100,created_at_i%%3E%d&hitsPerPage=200", ep.Algolia, since)
	if err := getJSON(ctx, client, q, &top); err == nil {
		add(top.Hits, false)
	}
	since = now.Add(-48 * time.Hour).Unix()
	q = fmt.Sprintf("%s/search_by_date?tags=show_hn&numericFilters=points%%3E30,created_at_i%%3E%d&hitsPerPage=100", ep.Algolia, since)
	if err := getJSON(ctx, client, q, &show); err == nil {
		add(show.Hits, true)
	}
	return out, nil
}

// Lobsters.

type lobstersStory struct {
	ShortID      string   `json:"short_id"`
	Title        string   `json:"title"`
	URL          string   `json:"url"`
	Score        int      `json:"score"`
	CommentCount int      `json:"comment_count"`
	CreatedAt    string   `json:"created_at"`
	CommentsURL  string   `json:"comments_url"`
	Tags         []string `json:"tags"`
	Description  string   `json:"description_plain"`
}

func lobstersItem(s lobstersStory) rawItem {
	link := s.URL
	if link == "" {
		link = s.CommentsURL
	}
	return rawItem{Title: s.Title, URL: link, Summary: summarize(s.Description), Published: parseDate(s.CreatedAt),
		Kind: kindLobsters, SourceID: kindLobsters, SourceName: "Lobsters", Points: s.Score,
		Comments: s.CommentCount, Discuss: s.CommentsURL, DiscussID: s.ShortID, Tags: s.Tags}
}

// fetchLobsters returns the two first pages of the hottest stories and the
// newest page: five requests at most per refresh.
func fetchLobsters(ctx context.Context, client *http.Client, ep endpoints) ([]rawItem, error) {
	var out []rawItem
	seen := map[string]bool{}
	var firstErr error
	for _, path := range []string{"/hottest.json", "/page/2.json", "/page/3.json", "/newest.json"} {
		var page []lobstersStory
		if err := getJSON(ctx, client, ep.Lobsters+path, &page); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, s := range page {
			if seen[s.ShortID] {
				continue
			}
			seen[s.ShortID] = true
			out = append(out, lobstersItem(s))
		}
	}
	if len(out) == 0 {
		return nil, firstErr
	}
	return out, nil
}

// Hugging Face daily papers.

type hfPaper struct {
	Paper struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Summary  string `json:"summary"`
		Upvotes  int    `json:"upvotes"`
		AISummary string `json:"ai_summary"`
	} `json:"paper"`
	PublishedAt string `json:"publishedAt"`
	NumComments int    `json:"numComments"`
}

// fetchPapers returns the AI papers of the Hugging Face daily list with at
// least 5 upvotes; they link to arXiv.
func fetchPapers(ctx context.Context, client *http.Client, ep endpoints) ([]rawItem, error) {
	var list []hfPaper
	if err := getJSON(ctx, client, ep.HF+"/api/daily_papers?limit=60", &list); err != nil {
		return nil, err
	}
	var out []rawItem
	for _, p := range list {
		if p.Paper.Upvotes < 5 || p.Paper.ID == "" {
			continue
		}
		summary := p.Paper.AISummary
		if summary == "" {
			summary = p.Paper.Summary
		}
		out = append(out, rawItem{Title: cleanText(p.Paper.Title), URL: ep.Arxiv + "/abs/" + p.Paper.ID,
			Summary: summarize(summary), Published: parseDate(p.PublishedAt), Kind: kindPapers, SourceID: kindPapers,
			SourceName: "HF Papers", Section: "ia", Points: p.Paper.Upvotes, Comments: p.NumComments,
			Discuss: ep.HF + "/papers/" + p.Paper.ID})
	}
	return out, nil
}

// GitHub: new repositories that gather stars fast, filtered by the taste
// profile of the user's OSS picks routine.

type ghRepo struct {
	FullName    string    `json:"full_name"`
	HTMLURL     string    `json:"html_url"`
	Description string    `json:"description"`
	Stars       int       `json:"stargazers_count"`
	Language    string    `json:"language"`
	Topics      []string  `json:"topics"`
	CreatedAt   time.Time `json:"created_at"`
	PushedAt    time.Time `json:"pushed_at"`
	Fork        bool      `json:"fork"`
	Archived    bool      `json:"archived"`
	License     *struct {
		SPDX string `json:"spdx_id"`
	} `json:"license"`
	// Stars gained today, from the trending page.
	StarsToday int `json:"-"`
}

// Licenses that are not open source.
var nonOSSLicense = map[string]bool{"": true, "NOASSERTION": true, "NONE": true, "BUSL-1.1": true, "SSPL-1.0": true, "Elastic-2.0": true}

var junkRepo = regexp.MustCompile(`(?i)awesome|roadmap|interview|cheat|crack|casino|airdrop|trading.?bot|crypto.?(bot|signal)|free-?(api|vpn)|hack.?tool|keygen|tutorial|course|leetcode|resume`)

// tasteBoost rates a repository against the profile: Go then Rust,
// Kubernetes-native, CLI/TUI, security, self-hosted, agents as
// infrastructure. 0 means off-profile.
func tasteBoost(r ghRepo) float64 {
	text := strings.ToLower(r.FullName + " " + r.Description + " " + strings.Join(r.Topics, " "))
	boost := 0.0
	switch r.Language {
	case "Go":
		boost += 1
	case "Rust":
		boost += 0.8
	case "Zig", "C":
		boost += 0.4
	case "JavaScript", "TypeScript", "Vue", "HTML", "CSS":
		boost -= 0.5
	case "Python", "Jupyter Notebook":
		boost -= 0.3
	}
	for _, kw := range []string{"kubernetes", "k8s", "operator", "gitops", "helm", "cli", "tui", "terminal",
		"self-hosted", "selfhosted", "homelab", "security", "sandbox", "ebpf", "observability", "prometheus",
		"opentelemetry", "dns", "network", "proxy", "vpn", "wireguard", "agent", "mcp", "workflow", "database",
		"backup", "container", "firecracker", "microvm", "supply-chain", "sbom", "policy"} {
		if strings.Contains(text, kw) {
			boost += 0.5
		}
	}
	return boost
}

// acceptRepo applies the rejection filter: open source license, not
// archived, not a fork, has a description, not a bookmark or spam repo.
func acceptRepo(r ghRepo) bool {
	if r.Fork || r.Archived || strings.TrimSpace(r.Description) == "" || !readableDescription(r.Description) {
		return false
	}
	if r.License == nil || nonOSSLicense[r.License.SPDX] {
		return false
	}
	return !junkRepo.MatchString(r.FullName + " " + r.Description)
}

// readableDescription rejects descriptions mostly in scripts the reader
// does not read (CJK, Cyrillic...): the reader reads French and English.
func readableDescription(d string) bool {
	latin, other := 0, 0
	for _, r := range d {
		switch {
		case r < 0x250:
			if r > ' ' {
				latin++
			}
		case r >= 0x2000 && r < 0x2100:
		default:
			other++
		}
	}
	return other*4 < latin
}

// starFarm finds clusters of repositories created within the same two
// minutes with nearly the same star count: farmed stars.
func starFarm(repos []ghRepo) map[string]bool {
	farmed := map[string]bool{}
	for i, a := range repos {
		n := 0
		for j, b := range repos {
			if i == j {
				continue
			}
			dt := a.CreatedAt.Sub(b.CreatedAt)
			if dt < 0 {
				dt = -dt
			}
			ds := a.Stars - b.Stars
			if ds < 0 {
				ds = -ds
			}
			if dt <= 2*time.Minute && float64(ds) <= 0.05*float64(max(a.Stars, 1)) {
				n++
			}
		}
		if n >= 2 {
			farmed[a.FullName] = true
		}
	}
	return farmed
}

func repoItem(r ghRepo, now time.Time) rawItem {
	points := r.Stars
	if r.StarsToday > 0 {
		points = r.StarsToday * 7
	}
	published := r.CreatedAt
	if now.Sub(published) > 48*time.Hour {
		// An older repository trending today is news today.
		published = now.Add(-6 * time.Hour)
	}
	lang := r.Language
	if lang != "" {
		lang = " (" + lang + ")"
	}
	return rawItem{Title: r.FullName + lang + " : " + truncateRunes(r.Description, 90), URL: r.HTMLURL,
		Summary: r.Description, Published: published, Kind: kindGitHub, SourceID: kindGitHub, SourceName: "GitHub",
		Section: "oss", Points: points}
}

// fetchGitHub runs three searches (new repositories of the week, Go and
// Rust of the last two weeks) and reads the trending page, then keeps the
// repositories that pass the filter and fit the profile. Unauthenticated
// search allows 10 requests a minute; this is 3 per refresh.
func fetchGitHub(ctx context.Context, client *http.Client, ep endpoints, now time.Time) ([]rawItem, error) {
	week := now.Add(-7 * 24 * time.Hour).Format("2006-01-02")
	fortnight := now.Add(-14 * 24 * time.Hour).Format("2006-01-02")
	queries := []string{
		"created:>" + week + " stars:>150",
		"created:>" + fortnight + " stars:>40 language:Go",
		"created:>" + fortnight + " stars:>40 language:Rust",
	}
	var repos []ghRepo
	var firstErr error
	for _, q := range queries {
		var res struct {
			Items []ghRepo `json:"items"`
		}
		u := ep.GitHubAPI + "/search/repositories?sort=stars&order=desc&per_page=50&q=" + url.QueryEscape(q)
		if err := getJSON(ctx, client, u, &res); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		repos = append(repos, res.Items...)
	}
	trending, err := fetchTrending(ctx, client, ep)
	if err != nil && firstErr == nil {
		firstErr = err
	}
	if len(repos) == 0 && len(trending) == 0 {
		return nil, firstErr
	}
	unique := repos[:0]
	byName := map[string]bool{}
	for _, r := range repos {
		if !byName[r.FullName] {
			byName[r.FullName] = true
			unique = append(unique, r)
		}
	}
	repos = unique
	farmed := starFarm(repos)
	seen := map[string]bool{}
	type scored struct {
		r     ghRepo
		boost float64
	}
	var keep []scored
	for _, r := range repos {
		if seen[r.FullName] || farmed[r.FullName] || !acceptRepo(r) {
			continue
		}
		seen[r.FullName] = true
		if b := tasteBoost(r); b >= 1 {
			keep = append(keep, scored{r, b})
		}
	}
	for _, r := range trending {
		if seen[r.FullName] || junkRepo.MatchString(r.FullName+" "+r.Description) || r.Description == "" || !readableDescription(r.Description) {
			continue
		}
		seen[r.FullName] = true
		if b := tasteBoost(r); b >= 1 {
			keep = append(keep, scored{r, b})
		}
	}
	sort.SliceStable(keep, func(i, j int) bool {
		return float64(keep[i].r.Stars)*(1+keep[i].boost) > float64(keep[j].r.Stars)*(1+keep[j].boost)
	})
	var out []rawItem
	for i, k := range keep {
		if i == 20 {
			break
		}
		out = append(out, repoItem(k.r, now))
	}
	return out, nil
}

var starsToday = regexp.MustCompile(`([\d,]+)\s+stars?\s+today`)

// fetchTrending reads github.com/trending, which has no API. Its markup
// changes now and then; a page without rows returns nothing, not an error.
func fetchTrending(ctx context.Context, client *http.Client, ep endpoints) ([]ghRepo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.GitHub+"/trending?since=daily", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &pageError{fmt.Sprintf("github trending: HTTP %d", resp.StatusCode)}
	}
	doc, err := html.Parse(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseTrending(doc, ep.GitHub), nil
}

func parseTrending(doc *html.Node, base string) []ghRepo {
	var out []ghRepo
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "article" && strings.Contains(attribute(n, "class"), "Box-row") {
			if r, ok := trendingRow(n, base); ok {
				out = append(out, r)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

func trendingRow(row *html.Node, base string) (ghRepo, bool) {
	var r ghRepo
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch {
			case n.Data == "h2" && r.FullName == "":
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.ElementNode && c.Data == "a" {
						r.FullName = strings.Trim(attribute(c, "href"), "/")
					}
				}
			case n.Data == "p" && r.Description == "":
				r.Description = strings.Join(strings.Fields(textContent(n)), " ")
			case attribute(n, "itemprop") == "programmingLanguage":
				r.Language = strings.TrimSpace(textContent(n))
			case n.Data == "a" && strings.HasSuffix(attribute(n, "href"), "/stargazers"):
				r.Stars, _ = strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(textContent(n)), ",", ""))
			case n.Data == "span":
				if m := starsToday.FindStringSubmatch(textContent(n)); m != nil {
					r.StarsToday, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(row)
	if strings.Count(r.FullName, "/") != 1 {
		return r, false
	}
	r.HTMLURL = base + "/" + r.FullName
	return r, true
}
