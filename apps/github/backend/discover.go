package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// gqlRepoFields are the fields of a repository row, see gqlRepo.
const gqlRepoFields = `nameWithOwner description stargazerCount isArchived isPrivate pushedAt
  primaryLanguage { name } repositoryTopics(first: 5) { nodes { topic { name } } }`

// gqlRepo is a repository as gqlRepoFields reads it.
type gqlRepo struct {
	NameWithOwner   string `json:"nameWithOwner"`
	Description     string `json:"description"`
	StargazerCount  int    `json:"stargazerCount"`
	IsArchived      bool   `json:"isArchived"`
	IsPrivate       bool   `json:"isPrivate"`
	PushedAt        string `json:"pushedAt"`
	PrimaryLanguage *struct {
		Name string `json:"name"`
	} `json:"primaryLanguage"`
	RepositoryTopics struct {
		Nodes []struct {
			Topic struct {
				Name string `json:"name"`
			} `json:"topic"`
		} `json:"nodes"`
	} `json:"repositoryTopics"`
}

// row renders the repository; extra says what puts it in the list.
func (g gqlRepo) row(extra string) row {
	state := ""
	if g.IsPrivate {
		state = "private"
	}
	if g.IsArchived {
		state = "archived"
	}
	lang := ""
	if g.PrimaryLanguage != nil {
		lang = g.PrimaryLanguage.Name
	}
	var topics []string
	for _, n := range g.RepositoryTopics.Nodes {
		topics = append(topics, n.Topic.Name)
	}
	return repoRow(g.NameWithOwner, lang, g.StargazerCount, extra, g.Description, state, topics)
}

// gqlPage is the paging part of a GraphQL connection.
type gqlPage struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

// Cursors of GraphQL lists, by list and page, so that page N starts after
// page N-1 without reading the pages before it again.
const maxCursors = 2000

// cursorPage reads page of a cursor-paged GraphQL list named key. fetch
// reads the page after a cursor ("" for the first) and returns its rows,
// its end cursor and whether more follow. Without the cursor of the page
// before, the list is read from the nearest known page.
func (a *app) cursorPage(key string, page int, fetch func(after string) ([]row, string, bool, error)) ([]row, bool, error) {
	a.cursorMu.Lock()
	if a.cursors == nil || len(a.cursors) > maxCursors {
		a.cursors = map[string]string{}
	}
	start, after := 1, ""
	for p := page - 1; p >= 1; p-- {
		if c, ok := a.cursors[key+"#"+strconv.Itoa(p)]; ok {
			start, after = p+1, c
			break
		}
	}
	a.cursorMu.Unlock()
	for p := start; ; p++ {
		rows, end, more, err := fetch(after)
		if err != nil {
			return nil, false, err
		}
		a.cursorMu.Lock()
		a.cursors[key+"#"+strconv.Itoa(p)] = end
		a.cursorMu.Unlock()
		if p >= page {
			return rows, more, nil
		}
		if !more || end == "" {
			return []row{}, false, nil
		}
		after = end
	}
}

// nilIfEmpty turns "" into a null GraphQL variable.
func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Pages of the following feed read for "Pour toi" and "Sorties": the
// events API answers 422 past 300 events.
const feedPages = 3

// feed reads the events of the people and repositories the user follows,
// newest first.
func (a *app) feed(ctx context.Context) ([]event, error) {
	login, err := a.viewerLogin(ctx)
	if err != nil {
		return nil, err
	}
	var all []event
	for page := 1; page <= feedPages; page++ {
		var events []event
		path := fmt.Sprintf("/users/%s/received_events?per_page=100&page=%d", url.PathEscape(login), page)
		h, err := a.gh.do(ctx, http.MethodGet, path, nil, &events, "")
		if err != nil {
			if page == 1 {
				return nil, err
			}
			break
		}
		all = append(all, events...)
		if len(events) < 100 || !hasNextPage(h) {
			break
		}
	}
	return all, nil
}

// forYou ranks the repositories the people the user follows starred: by
// how many of them starred it, then by the latest star.
func (a *app) forYou(ctx context.Context, page, per int, ev *listEvent) error {
	events, err := a.feed(ctx)
	if err != nil {
		return err
	}
	type pick struct {
		repo   string
		actors []string
		latest string
	}
	at := map[string]*pick{}
	var picks []*pick
	for _, e := range events {
		if e.Type != "WatchEvent" || e.Repo.Name == "" {
			continue
		}
		p := at[e.Repo.Name]
		if p == nil {
			p = &pick{repo: e.Repo.Name, latest: e.CreatedAt}
			at[e.Repo.Name] = p
			picks = append(picks, p)
		}
		if !containsString(p.actors, e.Actor.Login) {
			p.actors = append(p.actors, e.Actor.Login)
		}
		if e.CreatedAt > p.latest {
			p.latest = e.CreatedAt
		}
	}
	sort.SliceStable(picks, func(i, j int) bool {
		if len(picks[i].actors) != len(picks[j].actors) {
			return len(picks[i].actors) > len(picks[j].actors)
		}
		return picks[i].latest > picks[j].latest
	})
	rows := make([]row, 0, len(picks))
	for _, p := range picks {
		by := "starred by " + strings.Join(p.actors[:min(2, len(p.actors))], ", ")
		if len(p.actors) > 2 {
			by += fmt.Sprintf(" (+%d)", len(p.actors)-2)
		}
		rows = append(rows, row{Key: p.repo, Type: "repo", Repo: p.repo, Title: p.repo, Meta: by})
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
	a.hydrate(ctx, ev.Items)
	return nil
}

// feedReleases lists the releases of the following feed, newest first.
func (a *app) feedReleases(ctx context.Context, page, per int, ev *listEvent) error {
	events, err := a.feed(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var rows []row
	for _, e := range events {
		rel := e.Payload.Release
		if e.Type != "ReleaseEvent" || rel == nil || rel.TagName == "" {
			continue
		}
		key := e.Repo.Name + "@" + rel.TagName
		if seen[key] {
			continue
		}
		seen[key] = true
		tag := rel.TagName
		if rel.Name == "" || rel.Name == tag {
			tag = ""
		}
		rows = append(rows, row{Key: key, Type: "release", Repo: e.Repo.Name, Ref: rel.TagName,
			Title: firstNonEmpty(rel.Name, rel.TagName), Meta: strings.Join(nonEmpty(tag, e.Actor.Login, ago(e.CreatedAt)), " · ")})
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
	return nil
}

// hydrate completes repository rows that only carry their name with their
// language, stars, description and topics, in one GraphQL query. Rows
// keep their meta as the extra part. On failure the rows stay as they
// are and the answer is not cached.
func (a *app) hydrate(ctx context.Context, rows []row) {
	var parts []string
	var at []int
	for i, rw := range rows {
		owner, name, err := splitRepo(rw.Repo)
		if err != nil || !repoName.MatchString(rw.Repo) {
			continue
		}
		parts = append(parts, fmt.Sprintf("r%d: repository(owner: %q, name: %q) { %s }", len(at), owner, name, gqlRepoFields))
		at = append(at, i)
	}
	if len(parts) == 0 {
		return
	}
	var data map[string]*gqlRepo
	if err := a.gh.graphqlPartial(ctx, "query {\n"+strings.Join(parts, "\n")+"\n}", nil, &data); err != nil {
		skipCache(ctx)
		return
	}
	for n, i := range at {
		if repo := data[fmt.Sprintf("r%d", n)]; repo != nil && repo.NameWithOwner != "" {
			rows[i] = repo.row(rows[i].Meta)
		}
	}
}

// topics lists GitHub's featured topics: one search request, cut in pages.
func (a *app) topics(ctx context.Context, page, per int, ev *listEvent) error {
	if err := pace(ctx); err != nil {
		return err
	}
	var answer struct {
		Items []struct {
			Name             string `json:"name"`
			DisplayName      string `json:"display_name"`
			ShortDescription string `json:"short_description"`
		} `json:"items"`
	}
	if _, err := a.gh.do(ctx, http.MethodGet, "/search/topics?q=is:featured&per_page=50", nil, &answer, ""); err != nil {
		return err
	}
	rows := make([]row, 0, len(answer.Items))
	for _, it := range answer.Items {
		rows = append(rows, row{Key: "t:" + it.Name, Type: "topic", Ref: it.Name,
			Title: firstNonEmpty(it.DisplayName, it.Name), Meta: it.ShortDescription})
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
	return nil
}

// topic lists the repositories of a topic by stars, through GraphQL's
// search (1 point, outside the REST search bucket).
func (a *app) topic(ctx context.Context, name string, page, per int, ev *listEvent) error {
	if name == "" {
		return nil
	}
	ev.Title = name
	q := "topic:" + name + " sort:stars"
	var err error
	ev.Items, ev.More, err = a.cursorPage(fmt.Sprintf("topic:%s:%d", name, per), page, func(after string) ([]row, string, bool, error) {
		var data struct {
			Search struct {
				RepositoryCount int       `json:"repositoryCount"`
				PageInfo        gqlPage   `json:"pageInfo"`
				Nodes           []gqlRepo `json:"nodes"`
			} `json:"search"`
		}
		query := `query($q: String!, $first: Int!, $after: String) {
  search(type: REPOSITORY, query: $q, first: $first, after: $after) {
    repositoryCount pageInfo { hasNextPage endCursor }
    nodes { ... on Repository { ` + gqlRepoFields + ` } }
  }
}`
		if err := a.gh.graphql(ctx, query, map[string]any{"q": q, "first": per, "after": nilIfEmpty(after)}, &data); err != nil {
			return nil, "", false, err
		}
		ev.Total = data.Search.RepositoryCount
		return gqlRows(data.Search.Nodes, ""), data.Search.PageInfo.EndCursor, data.Search.PageInfo.HasNextPage, nil
	})
	if ev.Total > 0 {
		ev.Note = repositories(ev.Total) + ", par étoiles"
	}
	return err
}

func gqlRows(nodes []gqlRepo, extra string) []row {
	rows := make([]row, 0, len(nodes))
	for _, n := range nodes {
		if n.NameWithOwner != "" {
			rows = append(rows, n.row(extra))
		}
	}
	return rows
}

// collections lists GitHub's curated collections (github/explore): one
// tree request for the names, then the index.md of the rows shown.
func (a *app) collections(ctx context.Context, page, per int, ev *listEvent) error {
	var tree struct {
		Tree []struct {
			Path string `json:"path"`
		} `json:"tree"`
	}
	if _, err := a.gh.do(ctx, http.MethodGet, "/repos/github/explore/git/trees/main?recursive=1", nil, &tree, ""); err != nil {
		return err
	}
	var slugs []row
	for _, t := range tree.Tree {
		rest, ok := strings.CutPrefix(t.Path, "collections/")
		slug, ok2 := strings.CutSuffix(rest, "/index.md")
		if ok && ok2 && slug != "" && !strings.Contains(slug, "/") {
			slugs = append(slugs, row{Key: "c:" + slug, Type: "collection", Ref: slug, Title: slug})
		}
	}
	ev.Items, ev.More = pageOf(slugs, page, per)
	ev.Total = len(slugs)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var netErr error
	limit := make(chan struct{}, 4)
	for i := range ev.Items {
		wg.Add(1)
		go func() {
			defer wg.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			text, err := a.gh.page(ctx, a.gh.collectionURL(ev.Items[i].Ref))
			if err != nil {
				skipCache(ctx)
				if code, _ := describeError(err); code == "network" {
					mu.Lock()
					netErr = err
					mu.Unlock()
				}
				return
			}
			c := parseCollection(text)
			ev.Items[i].Title = firstNonEmpty(c.DisplayName, ev.Items[i].Ref)
			ev.Items[i].Meta = cutUTF8(c.Description, 200)
		}()
	}
	wg.Wait()
	return netErr
}

// collection lists the repositories of a collection, completed by one
// GraphQL query per page.
func (a *app) collection(ctx context.Context, slug string, page, per int, ev *listEvent) error {
	if slug == "" {
		return nil
	}
	text, err := a.gh.page(ctx, a.gh.collectionURL(slug))
	if err != nil {
		return err
	}
	c := parseCollection(text)
	ev.Title = firstNonEmpty(c.DisplayName, slug)
	ev.Note = cutUTF8(c.Description, 300)
	rows := make([]row, 0, len(c.Items))
	for _, name := range c.Items {
		rows = append(rows, row{Key: name, Type: "repo", Repo: name, Title: name})
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
	a.hydrate(ctx, ev.Items)
	return nil
}

// starLists lists the user's star lists.
func (a *app) starLists(ctx context.Context, page, per int, ev *listEvent) error {
	var data struct {
		Viewer struct {
			Lists struct {
				Nodes []struct {
					ID          string `json:"id"`
					Name        string `json:"name"`
					Description string `json:"description"`
					Items       struct {
						TotalCount int `json:"totalCount"`
					} `json:"items"`
				} `json:"nodes"`
			} `json:"lists"`
		} `json:"viewer"`
	}
	if err := a.gh.graphql(ctx, `query { viewer { lists(first: 50) { nodes { id name description items { totalCount } } } } }`, nil, &data); err != nil {
		return err
	}
	var rows []row
	for _, l := range data.Viewer.Lists.Nodes {
		rows = append(rows, row{Key: "l:" + l.ID, Type: "starlist", Ref: l.ID, Title: l.Name,
			Meta: strings.Join(nonEmpty(repositories(l.Items.TotalCount), l.Description), " · ")})
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
	return nil
}

// starList lists the repositories of one star list.
func (a *app) starList(ctx context.Context, id string, page, per int, ev *listEvent) error {
	if id == "" {
		return nil
	}
	var err error
	ev.Items, ev.More, err = a.cursorPage(fmt.Sprintf("starlist:%s:%d", id, per), page, func(after string) ([]row, string, bool, error) {
		var data struct {
			Node *struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Items       struct {
					TotalCount int       `json:"totalCount"`
					PageInfo   gqlPage   `json:"pageInfo"`
					Nodes      []gqlRepo `json:"nodes"`
				} `json:"items"`
			} `json:"node"`
		}
		query := `query($id: ID!, $first: Int!, $after: String) {
  node(id: $id) { ... on UserList { name description
    items(first: $first, after: $after) { totalCount pageInfo { hasNextPage endCursor }
      nodes { ... on Repository { ` + gqlRepoFields + ` } } } } }
}`
		if err := a.gh.graphql(ctx, query, map[string]any{"id": id, "first": per, "after": nilIfEmpty(after)}, &data); err != nil {
			return nil, "", false, err
		}
		if data.Node == nil {
			return nil, "", false, &apiError{Code: "notfound", Message: "Cette liste n'existe plus."}
		}
		ev.Title, ev.Note, ev.Total = data.Node.Name, data.Node.Description, data.Node.Items.TotalCount
		return gqlRows(data.Node.Items.Nodes, ""), data.Node.Items.PageInfo.EndCursor, data.Node.Items.PageInfo.HasNextPage, nil
	})
	return err
}

// person lists an account's pinned repositories, then the ones a user
// starred recently or an organization pushed to recently; the note sums
// up the profile.
func (a *app) person(ctx context.Context, login string, page, per int, ev *listEvent) error {
	if login == "" {
		return nil
	}
	var data struct {
		Owner *struct {
			Typename    string `json:"__typename"`
			Login       string `json:"login"`
			Name        string `json:"name"`
			Bio         string `json:"bio"`
			Description string `json:"description"`
			Location    string `json:"location"`
			Followers   struct {
				TotalCount int `json:"totalCount"`
			} `json:"followers"`
			PinnedItems struct {
				Nodes []gqlRepo `json:"nodes"`
			} `json:"pinnedItems"`
			StarredRepositories struct {
				Nodes []gqlRepo `json:"nodes"`
			} `json:"starredRepositories"`
			Repositories struct {
				Nodes []gqlRepo `json:"nodes"`
			} `json:"repositories"`
		} `json:"repositoryOwner"`
	}
	query := `query($login: String!) {
  repositoryOwner(login: $login) {
    __typename login
    ... on User { name bio company location followers { totalCount }
      pinnedItems(first: 6, types: REPOSITORY) { nodes { ... on Repository { ` + gqlRepoFields + ` } } }
      starredRepositories(first: 20, orderBy: {field: STARRED_AT, direction: DESC}) { nodes { ` + gqlRepoFields + ` } } }
    ... on Organization { name description location
      pinnedItems(first: 6, types: REPOSITORY) { nodes { ... on Repository { ` + gqlRepoFields + ` } } }
      repositories(first: 20, orderBy: {field: PUSHED_AT, direction: DESC}) { nodes { ` + gqlRepoFields + ` } } }
  }
}`
	if err := a.gh.graphql(ctx, query, map[string]any{"login": login}, &data); err != nil {
		return err
	}
	u := data.Owner
	if u == nil {
		return &apiError{Code: "notfound", Message: "Not found, or not visible with this sign-in."}
	}
	ev.Title = u.Login
	rows := gqlRows(u.PinnedItems.Nodes, "épinglé")
	more := gqlRows(u.StarredRepositories.Nodes, "étoilé")
	if u.Typename == "Organization" {
		ev.Note = cutUTF8(strings.Join(nonEmpty(u.Name, squash(u.Description), u.Location), " · "), 300)
		more = make([]row, 0, len(u.Repositories.Nodes))
		for _, n := range u.Repositories.Nodes {
			if n.NameWithOwner != "" {
				more = append(more, n.row(nonEmptyPrefix("pushed ", ago(n.PushedAt))))
			}
		}
	} else {
		ev.Note = cutUTF8(strings.Join(nonEmpty(u.Name, squash(u.Bio), followers(u.Followers.TotalCount), u.Location), " · "), 300)
	}
	seen := map[string]bool{}
	for _, rw := range rows {
		seen[rw.Key] = true
	}
	for _, rw := range more {
		if !seen[rw.Key] {
			rows = append(rows, rw)
		}
	}
	ev.Items, ev.More = pageOf(rows, page, per)
	ev.Total = len(rows)
	return nil
}

// personRepos lists the repositories an account owns, most recently
// pushed first.
func (a *app) personRepos(ctx context.Context, login string, page, per int, ev *listEvent) error {
	if login == "" {
		return nil
	}
	ev.Title = login
	var err error
	ev.Items, ev.More, err = a.cursorPage(fmt.Sprintf("user-repos:%s:%d", login, per), page, func(after string) ([]row, string, bool, error) {
		var data struct {
			Owner *struct {
				Repositories struct {
					TotalCount int       `json:"totalCount"`
					PageInfo   gqlPage   `json:"pageInfo"`
					Nodes      []gqlRepo `json:"nodes"`
				} `json:"repositories"`
			} `json:"repositoryOwner"`
		}
		query := `query($login: String!, $first: Int!, $after: String) {
  repositoryOwner(login: $login) {
    repositories(first: $first, after: $after, orderBy: {field: PUSHED_AT, direction: DESC}, ownerAffiliations: OWNER) {
      totalCount pageInfo { hasNextPage endCursor } nodes { ` + gqlRepoFields + ` } }
  }
}`
		if err := a.gh.graphql(ctx, query, map[string]any{"login": login, "first": per, "after": nilIfEmpty(after)}, &data); err != nil {
			return nil, "", false, err
		}
		if data.Owner == nil {
			return nil, "", false, &apiError{Code: "notfound", Message: "Not found, or not visible with this sign-in."}
		}
		repos := data.Owner.Repositories
		ev.Total = repos.TotalCount
		rows := make([]row, 0, len(repos.Nodes))
		for _, n := range repos.Nodes {
			rows = append(rows, n.row(nonEmptyPrefix("pushed ", ago(n.PushedAt))))
		}
		return rows, repos.PageInfo.EndCursor, repos.PageInfo.HasNextPage, nil
	})
	return err
}

// personFollowing lists the people a user follows; an organization
// follows no one.
func (a *app) personFollowing(ctx context.Context, login string, page, per int, ev *listEvent) error {
	if login == "" {
		return nil
	}
	ev.Title = login
	org := false
	var err error
	ev.Items, ev.More, err = a.cursorPage(fmt.Sprintf("user-following:%s:%d", login, per), page, func(after string) ([]row, string, bool, error) {
		var data struct {
			Owner *struct {
				Typename  string `json:"__typename"`
				Following struct {
					TotalCount int     `json:"totalCount"`
					PageInfo   gqlPage `json:"pageInfo"`
					Nodes      []struct {
						Login string `json:"login"`
						Name  string `json:"name"`
						Bio   string `json:"bio"`
					} `json:"nodes"`
				} `json:"following"`
			} `json:"repositoryOwner"`
		}
		query := `query($login: String!, $first: Int!, $after: String) {
  repositoryOwner(login: $login) {
    __typename
    ... on User { following(first: $first, after: $after) { totalCount pageInfo { hasNextPage endCursor } nodes { login name bio } } }
  }
}`
		if err := a.gh.graphql(ctx, query, map[string]any{"login": login, "first": per, "after": nilIfEmpty(after)}, &data); err != nil {
			return nil, "", false, err
		}
		if data.Owner == nil {
			return nil, "", false, &apiError{Code: "notfound", Message: "Not found, or not visible with this sign-in."}
		}
		if data.Owner.Typename == "Organization" {
			org = true
			return []row{}, "", false, nil
		}
		f := data.Owner.Following
		ev.Total = f.TotalCount
		rows := make([]row, 0, len(f.Nodes))
		for _, n := range f.Nodes {
			rows = append(rows, row{Key: "u:" + n.Login, Type: "user", Login: n.Login, Title: n.Login,
				Meta: cutUTF8(strings.Join(nonEmpty(n.Name, squash(n.Bio)), " · "), 300)})
		}
		return rows, f.PageInfo.EndCursor, f.PageInfo.HasNextPage, nil
	})
	if org {
		ev.Note = "Une organisation ne suit personne."
	}
	return err
}

// releaseItem is a release as the REST API lists it.
type releaseItem struct {
	Name        string `json:"name"`
	TagName     string `json:"tag_name"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
	BodyHTML    string `json:"body_html"`
	Author      struct {
		Login string `json:"login"`
	} `json:"author"`
}

// repoReleases lists the releases of a repository, newest first.
func (a *app) repoReleases(ctx context.Context, repo string, page, per int, ev *listEvent) error {
	if _, _, err := splitRepo(repo); err != nil {
		return err
	}
	ev.Repo, ev.Title = repo, repo
	var items []releaseItem
	h, err := a.gh.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/releases?per_page=%d&page=%d", repo, per, page), nil, &items, "")
	if err != nil {
		return err
	}
	for _, it := range items {
		state := ""
		if it.Prerelease {
			state = "prerelease"
		}
		if it.Draft {
			state = "draft"
		}
		tag := it.TagName
		if it.Name == "" || it.Name == tag {
			tag = ""
		}
		ev.Items = append(ev.Items, row{Key: repo + "@" + it.TagName, Type: "release", Repo: repo, Ref: it.TagName,
			Title: firstNonEmpty(it.Name, it.TagName), State: state,
			Meta: strings.Join(nonEmpty(tag, it.Author.Login, ago(it.PublishedAt)), " · ")})
	}
	ev.More = hasNextPage(h)
	return nil
}

// releaseHead describes a release above its notes.
type releaseHead struct {
	Kind      string `json:"kind"`
	Repo      string `json:"repo"`
	Title     string `json:"title"`
	Tag       string `json:"tag"`
	Author    string `json:"author"`
	Published string `json:"published"`
	URL       string `json:"url"`
}

// release sends the notes of a release; Query is its tag.
func (a *app) release(ctx context.Context, r request) error {
	if _, _, err := splitRepo(r.Repo); err != nil {
		return err
	}
	if r.Query == "" {
		return fmt.Errorf("no release tag")
	}
	var it releaseItem
	path := "/repos/" + r.Repo + "/releases/tags/" + url.PathEscape(r.Query)
	if _, err := a.gh.do(ctx, http.MethodGet, path, nil, &it, "application/vnd.github.html+json"); err != nil {
		return err
	}
	head := releaseHead{Kind: "release", Repo: r.Repo, Title: firstNonEmpty(it.Name, it.TagName), Tag: it.TagName,
		Author: it.Author.Login, Published: ago(it.PublishedAt), URL: it.HTMLURL}
	base, _ := url.Parse(it.HTMLURL)
	w := newDocWriter(base)
	if strings.TrimSpace(it.BodyHTML) == "" {
		w.add(block{Kind: kindMeta, Text: "Pas de notes pour cette version."})
	} else {
		w.fragment(it.BodyHTML, 0)
	}
	return a.sendWithImages(ctx, r, head, w)
}

func repositories(n int) string {
	if n == 1 {
		return "1 dépôt"
	}
	return thousands(n) + " dépôts"
}

func followers(n int) string {
	if n == 1 {
		return "1 follower"
	}
	return thousands(n) + " followers"
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// nonEmptyPrefix is prefix+s, or "" when s is empty.
func nonEmptyPrefix(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}
