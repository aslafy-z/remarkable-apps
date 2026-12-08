package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// repoItem is a repository as the REST API lists it.
type repoItem struct {
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
	Archived    bool   `json:"archived"`
	Language    string `json:"language"`
	Stars       int    `json:"stargazers_count"`
	PushedAt    string `json:"pushed_at"`
	CreatedAt   string `json:"created_at"`
}

// row renders a repository; when is the date part of its details.
func (it repoItem) row(when string) row {
	state := "public"
	if it.Private {
		state = "private"
	}
	if it.Archived {
		state = "archived"
	}
	stars := ""
	if it.Stars > 0 {
		stars = plural(it.Stars, "star")
	}
	return row{
		Key:   it.FullName,
		Type:  "repo",
		Repo:  it.FullName,
		Title: it.FullName,
		State: state,
		Meta:  strings.Join(nonEmpty(it.Language, stars, when, it.Description), " · "),
	}
}

// explore fills the discovery lists, by filter (Query narrows some):
//
//	""/day/month       trending repositories of the week, day or month
//	                   (Query: language slug)
//	developers[-day|-month]  trending developers (Query: language slug)
//	foryou             repositories starred by the people the user follows
//	releases           releases in the same feed
//	activity           the feed itself
//	topics, topic      featured topics; repositories of topic Query
//	collections, collection  GitHub's collections; repositories of one
//	lists, starlist    the user's star lists; repositories of list Query
//	user, user-repos, user-following  a person (Query: login)
//	repo-releases      releases of repository Query
//	search             repositories matching Query
//
// The local lists (hub, saved, history, mostviewed) are served by
// localList.
func (a *app) explore(ctx context.Context, r request, page, per int, ev *listEvent) error {
	query := strings.TrimSpace(r.Query)
	var err error
	switch r.Filter {
	case "", "day", "month":
		return a.trending(ctx, r.Filter, query, page, per, ev)
	case "week":
		return a.trending(ctx, "", query, page, per, ev)
	case "developers", "developers-day", "developers-month":
		return a.trendingDevelopers(ctx, r.Filter, query, page, per, ev)
	case "activity":
		ev.Items, ev.More, err = a.activity(ctx, page, per)
	case "foryou":
		return a.forYou(ctx, page, per, ev)
	case "releases":
		return a.feedReleases(ctx, page, per, ev)
	case "topics":
		return a.topics(ctx, page, per, ev)
	case "topic":
		return a.topic(ctx, query, page, per, ev)
	case "collections":
		return a.collections(ctx, page, per, ev)
	case "collection":
		return a.collection(ctx, query, page, per, ev)
	case "lists":
		return a.starLists(ctx, page, per, ev)
	case "starlist":
		return a.starList(ctx, query, page, per, ev)
	case "user":
		return a.person(ctx, query, page, per, ev)
	case "user-repos":
		return a.personRepos(ctx, query, page, per, ev)
	case "user-following":
		return a.personFollowing(ctx, query, page, per, ev)
	case "repo-releases":
		return a.repoReleases(ctx, query, page, per, ev)
	case "search":
		if query == "" {
			return nil
		}
		ev.Items, ev.More, ev.Total, err = a.searchRepos(ctx, query, "", page, per)
	default:
		return fmt.Errorf("unknown explore filter %q", r.Filter)
	}
	return err
}

func (a *app) searchRepos(ctx context.Context, q, sort string, page, per int) ([]row, bool, int, error) {
	path := fmt.Sprintf("/search/repositories?q=%s&per_page=%d&page=%d", url.QueryEscape(q), per, page)
	if sort != "" {
		path += "&sort=" + sort + "&order=desc"
	}
	var answer struct {
		TotalCount int        `json:"total_count"`
		Items      []repoItem `json:"items"`
	}
	if _, err := a.gh.do(ctx, http.MethodGet, path, nil, &answer, ""); err != nil {
		return nil, false, 0, err
	}
	rows := make([]row, 0, len(answer.Items))
	for _, it := range answer.Items {
		rows = append(rows, it.row("created "+ago(it.CreatedAt)))
	}
	return rows, page*per < min(answer.TotalCount, 1000), answer.TotalCount, nil
}

// event is the part of an activity event the feed shows.
type event struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Actor struct {
		Login string `json:"login"`
	} `json:"actor"`
	Repo struct {
		Name string `json:"name"`
	} `json:"repo"`
	CreatedAt string `json:"created_at"`
	Payload   struct {
		Action  string `json:"action"`
		RefType string `json:"ref_type"`
		Ref     string `json:"ref"`
		Size    int    `json:"size"`
		Issue   *struct {
			Number      int       `json:"number"`
			Title       string    `json:"title"`
			PullRequest *struct{} `json:"pull_request"`
		} `json:"issue"`
		PullRequest *struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
			Merged bool   `json:"merged"`
		} `json:"pull_request"`
		Release *struct {
			Name    string `json:"name"`
			TagName string `json:"tag_name"`
		} `json:"release"`
		Forkee *struct {
			FullName string `json:"full_name"`
		} `json:"forkee"`
	} `json:"payload"`
}

// viewerLogin returns the signed-in login, asking GitHub once when the
// stored credentials predate it.
func (a *app) viewerLogin(ctx context.Context) (string, error) {
	c := a.store.load()
	if c != nil && c.Login != "" {
		return c.Login, nil
	}
	var user struct {
		Login string `json:"login"`
	}
	if _, err := a.gh.do(ctx, http.MethodGet, "/user", nil, &user, ""); err != nil {
		return "", err
	}
	if c != nil {
		c.Login = user.Login
		a.store.save(*c)
	}
	return user.Login, nil
}

// activity lists what the people and repositories the user follows did,
// like the feed of GitHub's home page.
func (a *app) activity(ctx context.Context, page, per int) ([]row, bool, error) {
	login, err := a.viewerLogin(ctx)
	if err != nil {
		return nil, false, err
	}
	var events []event
	path := fmt.Sprintf("/users/%s/received_events?per_page=%d&page=%d", url.PathEscape(login), per, page)
	h, err := a.gh.do(ctx, http.MethodGet, path, nil, &events, "")
	if err != nil {
		return nil, false, err
	}
	rows := make([]row, 0, len(events))
	for _, e := range events {
		r, ok := eventRow(e)
		// A review leaves one event per code comment: keep the first.
		if !ok || (len(rows) > 0 && rows[len(rows)-1].Meta == r.Meta && rows[len(rows)-1].Number == r.Number && rows[len(rows)-1].Repo == r.Repo) {
			continue
		}
		rows = append(rows, r)
	}
	a.fillTitles(ctx, rows)
	// The events API stops after 300 events.
	return rows, hasNextPage(h) && page*per < 300, nil
}

// eventRow describes an event as a row that opens what it is about.
func eventRow(e event) (row, bool) {
	p := e.Payload
	r := row{Key: "e" + e.ID, Type: "repo", Repo: e.Repo.Name, Title: e.Repo.Name}
	verb := ""
	switch e.Type {
	case "WatchEvent":
		verb = "starred"
	case "ForkEvent":
		verb = "forked"
		if p.Forkee != nil {
			verb += " to " + p.Forkee.FullName
		}
	case "CreateEvent":
		if p.RefType == "repository" {
			verb = "created the repository"
		} else {
			verb = "created " + p.RefType + " " + p.Ref
		}
	case "PublicEvent":
		verb = "made public"
	case "ReleaseEvent":
		verb = "released"
		if p.Release != nil {
			r.Type, r.Title = "release", firstNonEmpty(p.Release.Name, p.Release.TagName)
		}
	case "PushEvent":
		verb = "pushed " + plural(max(p.Size, 1), "commit") + " to " + strings.TrimPrefix(p.Ref, "refs/heads/")
	case "PullRequestEvent":
		if p.PullRequest == nil {
			return row{}, false
		}
		verb = p.Action + " a pull request"
		if p.Action == "closed" && p.PullRequest.Merged {
			verb = "merged a pull request"
		}
		r.Type, r.Number, r.Title = "pr", p.PullRequest.Number, p.PullRequest.Title
	case "IssuesEvent", "IssueCommentEvent":
		if p.Issue == nil {
			return row{}, false
		}
		r.Type, r.Number, r.Title = "issue", p.Issue.Number, p.Issue.Title
		if p.Issue.PullRequest != nil {
			r.Type = "pr"
		}
		verb = p.Action + " an issue"
		if e.Type == "IssueCommentEvent" {
			verb = "commented"
		}
	case "PullRequestReviewEvent", "PullRequestReviewCommentEvent":
		if p.PullRequest == nil {
			return row{}, false
		}
		verb = "reviewed"
		r.Type, r.Number, r.Title = "pr", p.PullRequest.Number, p.PullRequest.Title
	default:
		return row{}, false
	}
	r.Meta = strings.Join(nonEmpty(e.Actor.Login+" "+verb, ago(e.CreatedAt)), " · ")
	return r, true
}

// fillTitles names the issues and pull requests of rows that have no
// title: the events API leaves it out of recent payloads. One GraphQL
// query covers the page; on failure the reference stays as the title.
func (a *app) fillTitles(ctx context.Context, rows []row) {
	var refs []string
	at := map[string][]int{}
	var parts []string
	for i, r := range rows {
		if r.Number == 0 || r.Title != "" {
			continue
		}
		ref := fmt.Sprintf("%s#%d", r.Repo, r.Number)
		rows[i].Title = ref
		owner, name, err := splitRepo(r.Repo)
		if err != nil {
			continue
		}
		if _, seen := at[ref]; !seen {
			parts = append(parts, fmt.Sprintf("t%d: repository(owner: %q, name: %q) { issueOrPullRequest(number: %d) { ... on Issue { title } ... on PullRequest { title } } }",
				len(refs), owner, name, r.Number))
			refs = append(refs, ref)
		}
		at[ref] = append(at[ref], i)
	}
	if len(refs) == 0 {
		return
	}
	var data map[string]*struct {
		Item *struct {
			Title string `json:"title"`
		} `json:"issueOrPullRequest"`
	}
	if err := a.gh.graphql(ctx, "query {\n"+strings.Join(parts, "\n")+"\n}", nil, &data); err != nil {
		return
	}
	for n, ref := range refs {
		repo := data[fmt.Sprintf("t%d", n)]
		if repo == nil || repo.Item == nil || repo.Item.Title == "" {
			continue
		}
		for _, i := range at[ref] {
			rows[i].Title = repo.Item.Title
		}
	}
}
