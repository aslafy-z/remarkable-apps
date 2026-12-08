package main

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// GitHub has no API for its trending pages: they are read as HTML, as an
// anonymous visitor (see github.page).

// trendingSince maps a trending filter to the page's period and the words
// of its "N stars this week" line.
var trendingSince = map[string]struct{ since, label string }{
	"":      {"weekly", "cette semaine"},
	"day":   {"daily", "aujourd'hui"},
	"month": {"monthly", "ce mois-ci"},
}

// trendingURL is the trending page of a language slug ("" for all).
func (g *github) trendingURL(kind, lang, since string) string {
	path := "/trending"
	if kind == "developers" {
		path += "/developers"
	}
	if lang = strings.TrimSpace(lang); lang != "" {
		path += "/" + url.PathEscape(strings.ToLower(lang))
	}
	return g.web + path + "?since=" + since
}

// trending lists the trending repositories of a period. When the page
// cannot be read or parsed (GitHub changed it, an unknown language), the
// repositories created in the period with the most stars stand in.
func (a *app) trending(ctx context.Context, filter, lang string, page, per int, ev *listEvent) error {
	period := trendingSince[filter]
	text, err := a.gh.page(ctx, a.gh.trendingURL("repos", lang, period.since))
	if err != nil {
		if code, _ := describeError(err); code == "network" {
			return err
		}
	}
	var rows []row
	if err == nil {
		rows = parseTrending(text, period.label)
	}
	if len(rows) == 0 {
		days := map[string]int{"": 7, "day": 1, "month": 30}[filter]
		q := "created:>" + time.Now().AddDate(0, 0, -days).Format("2006-01-02")
		if lang != "" {
			q += " language:" + lang
		}
		ev.Items, ev.More, ev.Total, err = a.searchRepos(ctx, q, "stars", page, per)
		return err
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
	return nil
}

// trendingDevelopers lists the trending developers of a period.
func (a *app) trendingDevelopers(ctx context.Context, filter, lang string, page, per int, ev *listEvent) error {
	period := trendingSince[strings.TrimPrefix(strings.TrimPrefix(filter, "developers"), "-")]
	text, err := a.gh.page(ctx, a.gh.trendingURL("developers", lang, period.since))
	if err != nil {
		return err
	}
	rows := parseTrendingDevelopers(text)
	if len(rows) == 0 {
		return &apiError{Code: "api", Message: "Page des développeurs en vue illisible."}
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
	return nil
}

var periodStars = regexp.MustCompile(`([\d,]+) stars? (today|this week|this month)`)

// parseTrending reads the rows of a trending repositories page:
// <article class="Box-row"> each, label naming the period.
func parseTrending(page, label string) []row {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil
	}
	var rows []row
	for _, art := range findAll(doc, func(n *html.Node) bool { return n.DataAtom == atom.Article && hasClass(n, "Box-row") }) {
		h2 := findFirst(art, func(n *html.Node) bool { return n.DataAtom == atom.H2 })
		if h2 == nil {
			continue
		}
		link := findFirst(h2, func(n *html.Node) bool { return n.DataAtom == atom.A && attribute(n, "href") != "" })
		if link == nil {
			continue
		}
		name := strings.Trim(attribute(link, "href"), "/")
		if _, _, err := splitRepo(name); err != nil || strings.Count(name, "/") != 1 {
			continue
		}
		desc := ""
		if p := findFirst(art, func(n *html.Node) bool { return n.DataAtom == atom.P }); p != nil {
			desc = squash(textContent(p))
		}
		lang := ""
		if span := findFirst(art, func(n *html.Node) bool { return attribute(n, "itemprop") == "programmingLanguage" }); span != nil {
			lang = squash(textContent(span))
		}
		stars := 0
		if a := findFirst(art, func(n *html.Node) bool {
			return n.DataAtom == atom.A && strings.HasSuffix(attribute(n, "href"), "/stargazers")
		}); a != nil {
			stars = parseCount(textContent(a))
		}
		gained := ""
		if m := periodStars.FindStringSubmatch(squash(textContent(art))); m != nil {
			gained = "+" + thousands(parseCount(m[1])) + " " + label
		}
		rows = append(rows, repoRow(name, lang, stars, gained, desc, "", nil))
	}
	return rows
}

// parseTrendingDevelopers reads the rows of a trending developers page:
// <article class="Box-row" id="pa-LOGIN"> each, with the name, the login
// and a popular repository.
func parseTrendingDevelopers(page string) []row {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil
	}
	var rows []row
	for _, art := range findAll(doc, func(n *html.Node) bool {
		return n.DataAtom == atom.Article && hasClass(n, "Box-row") && strings.HasPrefix(attribute(n, "id"), "pa-")
	}) {
		login := strings.TrimPrefix(attribute(art, "id"), "pa-")
		name := ""
		if h1 := findFirst(art, func(n *html.Node) bool { return n.DataAtom == atom.H1 && hasClass(n, "h3") }); h1 != nil {
			name = squash(textContent(h1))
		}
		if name == login {
			name = ""
		}
		repo, desc := "", ""
		if inner := findFirst(art, func(n *html.Node) bool { return n.DataAtom == atom.Article }); inner != nil {
			if a := findFirst(inner, func(n *html.Node) bool { return n.DataAtom == atom.A && attribute(n, "href") != "" }); a != nil {
				repo = strings.Trim(attribute(a, "href"), "/")
			}
			if d := findFirst(inner, func(n *html.Node) bool { return n.DataAtom == atom.Div && hasClass(n, "mt-1") }); d != nil {
				desc = squash(textContent(d))
			}
		}
		rows = append(rows, row{Key: "u:" + login, Type: "user", Login: login, Title: login,
			Meta: strings.Join(nonEmpty(name, repo, desc), " · ")})
	}
	return rows
}

// findAll returns the nodes under n, n included, that match, in document
// order, without looking inside a match.
func findAll(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && match(n) {
			out = append(out, n)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(n)
	return out
}

// findFirst returns the first element under n, in document order, that
// matches.
func findFirst(n *html.Node, match func(*html.Node) bool) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && match(c) {
			return c
		}
		if found := findFirst(c, match); found != nil {
			return found
		}
	}
	return nil
}

func hasClass(n *html.Node, class string) bool {
	for _, c := range strings.Fields(attribute(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

// squash collapses the white space of a text.
func squash(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// parseCount reads a number written with thousands separators.
func parseCount(s string) int {
	n, _ := strconv.Atoi(strings.NewReplacer(",", "", " ", "", " ", "").Replace(squash(s)))
	return n
}

// thousands writes a number with a space every three digits: 12 345.
func thousands(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return "-" + thousands(-n)
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// repoRow renders a repository of a discovery list: meta is the
// language, the stars, extra (what puts it in the list) and the
// description, the parts that are known. State is archived, private or
// empty.
func repoRow(name, lang string, stars int, extra, desc, state string, topics []string) row {
	starText := ""
	if stars == 1 {
		starText = "1 star"
	} else if stars > 1 {
		starText = thousands(stars) + " stars"
	}
	return row{Key: name, Type: "repo", Repo: name, Title: name, State: state, Labels: topics,
		Meta: strings.Join(nonEmpty(lang, starText, extra, desc), " · ")}
}

// pageOf cuts one page out of a list held whole.
func pageOf(rows []row, page, per int) ([]row, bool) {
	start := min((page-1)*per, len(rows))
	end := min(start+per, len(rows))
	return append([]row{}, rows[start:end]...), end < len(rows)
}

// collectionFile is the index.md of a collection of github/explore.
type collectionFile struct {
	DisplayName string
	Description string
	// Repositories, as owner/repo.
	Items []string
}

// collectionURL is the raw index.md of a collection.
func (g *github) collectionURL(slug string) string {
	return fmt.Sprintf("%s/github/explore/main/collections/%s/index.md", g.raw, url.PathEscape(slug))
}

// parseCollection reads the front matter of a collection (display_name,
// description, items) and, without a description there, takes the first
// paragraph after it. Items that are not repositories (organizations,
// other sites) are skipped.
func parseCollection(text string) collectionFile {
	var c collectionFile
	text = strings.ReplaceAll(text, "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return c
	}
	front, body, _ := strings.Cut(rest, "\n---")
	inItems := false
	for _, line := range strings.Split(front, "\n") {
		trimmed := strings.TrimSpace(line)
		if item, ok := strings.CutPrefix(trimmed, "- "); ok && inItems {
			if repo := collectionRepo(strings.TrimSpace(item)); repo != "" {
				c.Items = append(c.Items, repo)
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, " ") {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		inItems = key == "items"
		switch key {
		case "display_name":
			c.DisplayName = value
		case "description":
			c.Description = value
		}
	}
	if c.Description == "" {
		body = strings.TrimPrefix(strings.TrimLeft(body, "-"), "\n")
		for _, para := range strings.Split(body, "\n\n") {
			if para = squash(para); para != "" {
				c.Description = para
				break
			}
		}
	}
	return c
}

var repoName = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// collectionRepo returns the owner/repo of a collection item, or "".
func collectionRepo(item string) string {
	item = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(item, "https://github.com/"), "http://github.com/"), "/")
	if repoName.MatchString(item) {
		return item
	}
	return ""
}
