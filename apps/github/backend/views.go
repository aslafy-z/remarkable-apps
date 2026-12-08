package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// How long a document waits for image sizes before its text is sent.
const imageWait = 2500 * time.Millisecond

// row is one line of a list.
type row struct {
	Key string `json:"key"`
	// Type is pr, issue, repo, release, discussion, commit, other, or one
	// that opens an explore list: user, topic, collection, starlist or
	// section (see opensRequest).
	Type   string   `json:"type"`
	Repo   string   `json:"repo"`
	Number int      `json:"number,omitempty"`
	Title  string   `json:"title"`
	State  string   `json:"state,omitempty"`
	Meta   string   `json:"meta"`
	Labels []string `json:"labels,omitempty"`
	// Inbox rows: unread mark, why it is there and its thread id.
	Unread bool   `json:"unread,omitempty"`
	Reason string `json:"reason,omitempty"`
	Thread string `json:"thread,omitempty"`
	// User rows: the login. Topic, collection, star list and section
	// rows: the topic, slug, list id or filter. Release rows: the tag,
	// when they open the release itself.
	Login string `json:"login,omitempty"`
	Ref   string `json:"ref,omitempty"`
}

type listEvent struct {
	Ev    string `json:"ev"`
	Req   int    `json:"req"`
	List  string `json:"list"`
	Repo  string `json:"repo,omitempty"`
	Page  int    `json:"page"`
	More  bool   `json:"more"`
	Total int    `json:"total"`
	Items []row  `json:"items"`
	// A line about the list (a profile, a description) and its name, for
	// lists of one person, topic, collection or star list.
	Note  string `json:"note,omitempty"`
	Title string `json:"title,omitempty"`
	// Whether the document each row opens is stored, by row key.
	Avail map[string]bool `json:"avail,omitempty"`
	// Rows that are bookmarked, by row key.
	Kept map[string]bool `json:"kept,omitempty"`
	// See docEvent.
	Offline  bool  `json:"offline"`
	SyncedAt int64 `json:"syncedAt,omitempty"`
}

type tile struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	List   string `json:"list"`
	Filter string `json:"filter,omitempty"`
	Count  int    `json:"count"`
	// The count is a lower bound.
	More  bool   `json:"more,omitempty"`
	Error string `json:"error,omitempty"`
}

type homeEvent struct {
	Ev    string `json:"ev"`
	Req   int    `json:"req"`
	Login string `json:"login"`
	Tiles []tile `json:"tiles"`
	// Latest unread notifications.
	Latest []row `json:"latest"`
	// The newest history entries, added when sent (never cached).
	Recent []row  `json:"recent"`
	Time   string `json:"time"`
	// See listEvent; also covers Recent and the Refs of the request.
	Avail map[string]bool `json:"avail,omitempty"`
	Kept  map[string]bool `json:"kept,omitempty"`
	// See docEvent.
	Offline  bool  `json:"offline"`
	SyncedAt int64 `json:"syncedAt,omitempty"`
}

// searchQuery builds the issue search of a list, after the filters of
// GitHub Mobile's Issues and Pull requests screens. Filter is created,
// assigned, mentioned or review; State is open or closed; Repo narrows
// the search to one repository, where no filter applies.
func searchQuery(list, filter, state, repo string) string {
	q := []string{"is:issue"}
	if list == "pulls" {
		q[0] = "is:pr"
	}
	if state == "closed" {
		q = append(q, "is:closed")
	} else {
		q = append(q, "is:open")
	}
	if repo != "" {
		return strings.Join(append(q, "repo:"+repo), " ")
	}
	switch filter {
	case "assigned":
		q = append(q, "assignee:@me")
	case "mentioned":
		q = append(q, "mentions:@me")
	case "review":
		q = append(q, "review-requested:@me")
	default:
		q = append(q, "author:@me")
	}
	return strings.Join(append(q, "archived:false"), " ")
}

// tileLabels are the counts of the home page. A tile opens its list with
// the given filter.
var tileLabels = []struct{ key, label, list, filter string }{
	{"inbox", "Inbox", "inbox", ""},
	{"review", "Review requests", "pulls", "review"},
	{"mine", "My pull requests", "pulls", "created"},
	{"assigned", "Assigned issues", "issues", "assigned"},
}

func (a *app) home(ctx context.Context, r request) error {
	ev := homeEvent{Ev: "home", Req: r.Req, Time: time.Now().Format("15:04")}
	if c := a.store.load(); c != nil {
		ev.Login = c.Login
	}
	ev.Tiles = make([]tile, len(tileLabels))
	var wg sync.WaitGroup
	var authErr, netErr error
	var mu sync.Mutex
	for i, t := range tileLabels {
		ev.Tiles[i] = tile{Key: t.key, Label: t.label, List: t.list, Filter: t.filter}
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if t.key == "inbox" {
				var rows []row
				var more bool
				rows, more, err = a.inbox(ctx, 1, 50, "")
				ev.Tiles[i].Count, ev.Tiles[i].More = len(rows), more
				if len(rows) > 6 {
					rows = rows[:6]
				}
				ev.Latest = rows
			} else {
				ev.Tiles[i].Count, err = a.searchCount(ctx, searchQuery(t.list, t.filter, "open", ""))
			}
			if err != nil {
				// A tile in error is not worth keeping over a whole page.
				skipCache(ctx)
				code, message := describeError(err)
				ev.Tiles[i].Error = message
				mu.Lock()
				switch code {
				case "auth":
					authErr = err
				case "network":
					netErr = err
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if authErr != nil {
		return authErr
	}
	if netErr != nil {
		// The last complete home page beats tiles that say "No network".
		if !isQuiet(ctx) && a.replay(r) {
			return nil
		}
		skipCache(ctx)
	}
	if ev.Latest == nil {
		ev.Latest = []row{}
	}
	ev.Latest = drawable(ev.Latest)
	ev.Recent = []row{}
	return a.emitView(ctx, ev)
}

func (a *app) list(ctx context.Context, r request) error {
	page := max(r.Page, 1)
	per := r.Per
	if per <= 0 {
		per = defaultPer
	}
	per = min(per, maxPer)
	ev := listEvent{Ev: "list", Req: r.Req, List: r.List, Repo: r.Repo, Page: page}
	var err error
	switch r.List {
	case "inbox":
		ev.Items, ev.More, err = a.inbox(ctx, page, per, r.Filter)
	case "repos":
		ev.Items, ev.More, err = a.repos(ctx, page, per, r.Filter)
	case "explore":
		if isLocalList(r) {
			a.localList(r, page, per, &ev)
			// Offline only matters for the dimming of rows.
			return a.emit(withSync(a.withAvail(ev, r), a.gh.forcedOffline(), time.Now().Unix()))
		}
		err = a.explore(ctx, r, page, per, &ev)
	case "issues", "pulls":
		ev.Items, ev.Total, err = a.search(ctx, searchQuery(r.List, r.Filter, r.State, r.Repo), page, per)
		ev.More = page*per < min(ev.Total, 1000)
	default:
		return fmt.Errorf("unknown list %q", r.List)
	}
	if err != nil {
		return err
	}
	if ev.Items == nil {
		ev.Items = []row{}
	}
	ev.Items = drawable(ev.Items)
	return a.emitView(ctx, ev)
}

// drawable removes from the text of rows the signs the tablet's fonts
// cannot draw (emoji and pictographs, their variation selectors and
// joiners), which would show as empty boxes.
func drawable(rows []row) []row {
	for i := range rows {
		rows[i].Title = drawableText(rows[i].Title)
		rows[i].Meta = drawableText(rows[i].Meta)
	}
	return rows
}

func drawableText(s string) string {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r >= 0x1F000 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r >= 0x2B00 && r <= 0x2BFF,
			r >= 0xFE00 && r <= 0xFE0F, r == 0x200D, r == 0x20E3:
			return -1
		}
		return r
	}, s)
	if clean == s {
		return s
	}
	return strings.Join(strings.Fields(clean), " ")
}

// notification is the part of a notification thread the inbox shows.
type notification struct {
	ID        string `json:"id"`
	Unread    bool   `json:"unread"`
	Reason    string `json:"reason"`
	UpdatedAt string `json:"updated_at"`
	Subject   struct {
		Title string `json:"title"`
		URL   string `json:"url"`
		Type  string `json:"type"`
	} `json:"subject"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

var reasonLabels = map[string]string{
	"review_requested":   "review requested",
	"mention":            "mentioned",
	"team_mention":       "team mentioned",
	"assign":             "assigned",
	"author":             "author",
	"comment":            "commented",
	"subscribed":         "watching",
	"state_change":       "state changed",
	"ci_activity":        "CI",
	"manual":             "subscribed",
	"security_alert":     "security alert",
	"approval_requested": "approval requested",
}

// inbox lists notification threads. Filter is unread (the default), all
// or participating, the server-side filters of the notifications API.
func (a *app) inbox(ctx context.Context, page, per int, filter string) ([]row, bool, error) {
	path := fmt.Sprintf("/notifications?per_page=%d&page=%d&all=%t&participating=%t", per, page, filter == "all", filter == "participating")
	var items []notification
	h, err := a.gh.do(ctx, http.MethodGet, path, nil, &items, "")
	if err != nil {
		return nil, false, err
	}
	rows := make([]row, 0, len(items))
	for _, n := range items {
		rw := row{
			Key:    "n" + n.ID,
			Repo:   n.Repository.FullName,
			Title:  n.Subject.Title,
			Unread: n.Unread,
			Reason: firstNonEmpty(reasonLabels[n.Reason], strings.ReplaceAll(n.Reason, "_", " ")),
			Thread: n.ID,
		}
		switch n.Subject.Type {
		case "PullRequest":
			rw.Type = "pr"
		case "Issue":
			rw.Type = "issue"
		case "Release":
			rw.Type = "release"
		case "Discussion":
			rw.Type = "discussion"
		case "Commit":
			rw.Type = "commit"
		default:
			rw.Type = "other"
		}
		if rw.Type == "pr" || rw.Type == "issue" {
			rw.Number = trailingNumber(n.Subject.URL)
		}
		rw.Meta = strings.Join(nonEmpty(rw.Reason, ago(n.UpdatedAt)), " · ")
		rows = append(rows, rw)
	}
	return rows, hasNextPage(h), nil
}

type searchItem struct {
	Number        int    `json:"number"`
	Title         string `json:"title"`
	State         string `json:"state"`
	Draft         bool   `json:"draft"`
	Comments      int    `json:"comments"`
	UpdatedAt     string `json:"updated_at"`
	RepositoryURL string `json:"repository_url"`
	User          struct {
		Login string `json:"login"`
	} `json:"user"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest *struct {
		MergedAt *string `json:"merged_at"`
	} `json:"pull_request"`
}

func (a *app) searchCount(ctx context.Context, q string) (int, error) {
	_, total, err := a.search(ctx, q, 1, 1)
	return total, err
}

func (a *app) search(ctx context.Context, q string, page, per int) ([]row, int, error) {
	if err := pace(ctx); err != nil {
		return nil, 0, err
	}
	path := fmt.Sprintf("/search/issues?q=%s&sort=updated&order=desc&per_page=%d&page=%d", url.QueryEscape(q), per, page)
	var answer struct {
		TotalCount int          `json:"total_count"`
		Items      []searchItem `json:"items"`
	}
	if _, err := a.gh.do(ctx, http.MethodGet, path, nil, &answer, ""); err != nil {
		return nil, 0, err
	}
	rows := make([]row, 0, len(answer.Items))
	for _, it := range answer.Items {
		_, repo, _ := strings.Cut(it.RepositoryURL, "/repos/")
		rw := row{
			Key:    fmt.Sprintf("%s#%d", repo, it.Number),
			Type:   "issue",
			Repo:   repo,
			Number: it.Number,
			Title:  it.Title,
			State:  it.State,
		}
		if it.PullRequest != nil {
			rw.Type = "pr"
			if it.PullRequest.MergedAt != nil {
				rw.State = "merged"
			} else if it.Draft && it.State == "open" {
				rw.State = "draft"
			}
		}
		for _, l := range it.Labels {
			rw.Labels = append(rw.Labels, l.Name)
		}
		comments := ""
		if it.Comments > 0 {
			comments = plural(it.Comments, "comment")
		}
		rw.Meta = strings.Join(nonEmpty(it.User.Login, ago(it.UpdatedAt), comments), " · ")
		rows = append(rows, rw)
	}
	return rows, answer.TotalCount, nil
}

// repos lists the repositories the user works on, or with filter
// "starred" the ones they starred.
func (a *app) repos(ctx context.Context, page, per int, filter string) ([]row, bool, error) {
	path := fmt.Sprintf("/user/repos?sort=pushed&per_page=%d&page=%d&affiliation=owner,collaborator,organization_member", per, page)
	if filter == "starred" {
		path = fmt.Sprintf("/user/starred?sort=updated&per_page=%d&page=%d", per, page)
	}
	var items []repoItem
	h, err := a.gh.do(ctx, http.MethodGet, path, nil, &items, "")
	if err != nil {
		return nil, false, err
	}
	rows := make([]row, 0, len(items))
	for _, it := range items {
		rows = append(rows, it.row("pushed "+ago(it.PushedAt)))
	}
	return rows, hasNextPage(h), nil
}

// threadHead describes an issue or a pull request above its blocks.
type threadHead struct {
	Kind    string   `json:"kind"`
	Repo    string   `json:"repo"`
	Number  int      `json:"number"`
	Title   string   `json:"title"`
	State   string   `json:"state"`
	Author  string   `json:"author"`
	Created string   `json:"created"`
	URL     string   `json:"url"`
	Labels  []string `json:"labels"`
	// Comments and reviews in the document.
	Comments int `json:"comments"`
	// The viewer may comment, close and reopen.
	CanWrite bool `json:"canWrite"`

	// Pull requests only.
	Branches     string   `json:"branches,omitempty"`
	Diffstat     string   `json:"diffstat,omitempty"`
	Files        int      `json:"files,omitempty"`
	Checks       string   `json:"checks,omitempty"`
	ChecksLine   string   `json:"checksLine,omitempty"`
	Review       string   `json:"review,omitempty"`
	Mergeable    string   `json:"mergeable,omitempty"`
	MergeMethods []string `json:"mergeMethods,omitempty"`
	IsAuthor     bool     `json:"isAuthor,omitempty"`
	// Issues the pull request closes when merged.
	Linked []linkRef `json:"linked,omitempty"`
	// Commit at the head of the pull request when it was read; a review
	// sent later from a draft applies to it.
	HeadOid string `json:"headOid,omitempty"`
}

// linkRef names an issue linked to a pull request.
type linkRef struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
}

const threadQuery = `query($owner: String!, $name: String!, $number: Int!) {
  viewer { login }
  repository(owner: $owner, name: $name) {
    viewerPermission
    mergeCommitAllowed squashMergeAllowed rebaseMergeAllowed
    issueOrPullRequest(number: $number) {
      __typename
      ... on Issue {
        title state url createdAt bodyHTML
        author { login }
        labels(first: 10) { nodes { name } }
        comments(last: 100) { totalCount nodes { author { login } createdAt bodyHTML } }
      }
      ... on PullRequest {
        title state isDraft url createdAt bodyHTML
        author { login }
        labels(first: 10) { nodes { name } }
        baseRefName headRefName additions deletions changedFiles
        mergeable reviewDecision headRefOid
        closingIssuesReferences(first: 10) { nodes { number title repository { nameWithOwner } } }
        commits(last: 1) { nodes { commit { statusCheckRollup {
          state
          contexts(first: 100) { nodes {
            __typename
            ... on CheckRun { name status conclusion }
            ... on StatusContext { context state }
          } }
        } } } }
        comments(last: 100) { totalCount nodes { author { login } createdAt bodyHTML } }
        reviews(last: 50) { nodes { author { login } state submittedAt bodyHTML comments { totalCount } } }
        reviewThreads(last: 50) { nodes {
          path line isResolved isOutdated
          comments(first: 20) { nodes { author { login } createdAt bodyHTML } }
        } }
      }
    }
  }
}`

type gqlLogin struct {
	Login string `json:"login"`
}

type gqlComment struct {
	Author    *gqlLogin `json:"author"`
	CreatedAt string    `json:"createdAt"`
	BodyHTML  string    `json:"bodyHTML"`
}

type gqlCommit struct {
	Commit struct {
		Rollup *struct {
			State    string `json:"state"`
			Contexts struct {
				Nodes []struct {
					Typename   string `json:"__typename"`
					Name       string `json:"name"`
					Status     string `json:"status"`
					Conclusion string `json:"conclusion"`
					Context    string `json:"context"`
					State      string `json:"state"`
				} `json:"nodes"`
			} `json:"contexts"`
		} `json:"statusCheckRollup"`
	} `json:"commit"`
}

type gqlThread struct {
	Viewer     gqlLogin `json:"viewer"`
	Repository *struct {
		ViewerPermission   string `json:"viewerPermission"`
		MergeCommitAllowed bool   `json:"mergeCommitAllowed"`
		SquashMergeAllowed bool   `json:"squashMergeAllowed"`
		RebaseMergeAllowed bool   `json:"rebaseMergeAllowed"`
		Item               *struct {
			Typename  string    `json:"__typename"`
			Title     string    `json:"title"`
			State     string    `json:"state"`
			IsDraft   bool      `json:"isDraft"`
			URL       string    `json:"url"`
			CreatedAt string    `json:"createdAt"`
			BodyHTML  string    `json:"bodyHTML"`
			Author    *gqlLogin `json:"author"`
			Labels    struct {
				Nodes []struct {
					Name string `json:"name"`
				} `json:"nodes"`
			} `json:"labels"`
			BaseRefName    string `json:"baseRefName"`
			HeadRefName    string `json:"headRefName"`
			Additions      int    `json:"additions"`
			Deletions      int    `json:"deletions"`
			ChangedFiles   int    `json:"changedFiles"`
			Mergeable      string `json:"mergeable"`
			ReviewDecision string `json:"reviewDecision"`
			HeadRefOid     string `json:"headRefOid"`
			Closing        struct {
				Nodes []struct {
					Number     int    `json:"number"`
					Title      string `json:"title"`
					Repository struct {
						NameWithOwner string `json:"nameWithOwner"`
					} `json:"repository"`
				} `json:"nodes"`
			} `json:"closingIssuesReferences"`
			Commits struct {
				Nodes []gqlCommit `json:"nodes"`
			} `json:"commits"`
			Comments struct {
				TotalCount int          `json:"totalCount"`
				Nodes      []gqlComment `json:"nodes"`
			} `json:"comments"`
			ReviewThreads struct {
				Nodes []struct {
					Path       string `json:"path"`
					Line       int    `json:"line"`
					IsResolved bool   `json:"isResolved"`
					IsOutdated bool   `json:"isOutdated"`
					Comments   struct {
						Nodes []gqlComment `json:"nodes"`
					} `json:"comments"`
				} `json:"nodes"`
			} `json:"reviewThreads"`
			Reviews struct {
				Nodes []struct {
					Author      *gqlLogin `json:"author"`
					State       string    `json:"state"`
					SubmittedAt string    `json:"submittedAt"`
					BodyHTML    string    `json:"bodyHTML"`
					Comments    struct {
						TotalCount int `json:"totalCount"`
					} `json:"comments"`
				} `json:"nodes"`
			} `json:"reviews"`
		} `json:"issueOrPullRequest"`
	} `json:"repository"`
}

func splitRepo(repo string) (string, string, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return "", "", fmt.Errorf("bad repository name %q", repo)
	}
	return owner, name, nil
}

func login(l *gqlLogin) string {
	if l == nil || l.Login == "" {
		return "ghost"
	}
	return l.Login
}

// timelineEntry is a comment or a review, sorted by date.
type timelineEntry struct {
	at     string
	header string
	note   string
	html   string
	// Replies of a code comment thread, under the first comment.
	replies []gqlComment
}

func (a *app) thread(ctx context.Context, r request) error {
	owner, name, err := splitRepo(r.Repo)
	if err != nil {
		return err
	}
	var data gqlThread
	err = a.gh.graphql(ctx, threadQuery, map[string]any{"owner": owner, "name": name, "number": r.Number}, &data)
	if err != nil {
		return err
	}
	if data.Repository == nil || data.Repository.Item == nil {
		return &apiError{Code: "notfound", Message: "Not found, or not visible with this sign-in."}
	}
	repo, it := data.Repository, data.Repository.Item
	head := threadHead{
		Kind:     "issue",
		Repo:     r.Repo,
		Number:   r.Number,
		Title:    it.Title,
		State:    strings.ToLower(it.State),
		Author:   login(it.Author),
		Created:  ago(it.CreatedAt),
		URL:      it.URL,
		Labels:   []string{},
		CanWrite: repo.ViewerPermission != "" && repo.ViewerPermission != "READ",
	}
	for _, l := range it.Labels.Nodes {
		head.Labels = append(head.Labels, l.Name)
	}
	base, _ := url.Parse(it.URL)
	w := newDocWriter(base)
	w.add(block{Kind: kindComment, Text: head.Author + " opened " + head.Created})
	if strings.TrimSpace(it.BodyHTML) == "" {
		w.add(block{Kind: kindMeta, Depth: 1, Text: "No description."})
	} else {
		w.fragment(it.BodyHTML, 1)
	}

	var entries []timelineEntry
	for _, c := range it.Comments.Nodes {
		entries = append(entries, timelineEntry{at: c.CreatedAt, header: login(c.Author) + " · " + ago(c.CreatedAt), html: c.BodyHTML})
	}
	head.Comments = it.Comments.TotalCount

	if it.Typename == "PullRequest" {
		head.Kind = "pr"
		head.IsAuthor = login(it.Author) == data.Viewer.Login
		switch {
		case it.State == "MERGED":
			head.State = "merged"
		case it.IsDraft && it.State == "OPEN":
			head.State = "draft"
		}
		head.Branches = it.HeadRefName + " → " + it.BaseRefName
		head.Diffstat = fmt.Sprintf("+%d −%d in %s", it.Additions, it.Deletions, plural(it.ChangedFiles, "file"))
		head.Files = it.ChangedFiles
		head.Review = it.ReviewDecision
		head.Mergeable = it.Mergeable
		head.HeadOid = it.HeadRefOid
		for _, n := range it.Closing.Nodes {
			head.Linked = append(head.Linked, linkRef{Repo: n.Repository.NameWithOwner, Number: n.Number, Title: n.Title})
		}
		if repo.MergeCommitAllowed {
			head.MergeMethods = append(head.MergeMethods, "merge")
		}
		if repo.SquashMergeAllowed {
			head.MergeMethods = append(head.MergeMethods, "squash")
		}
		if repo.RebaseMergeAllowed {
			head.MergeMethods = append(head.MergeMethods, "rebase")
		}
		for _, rv := range it.Reviews.Nodes {
			verb := reviewVerb(rv.State)
			if verb == "" {
				continue
			}
			text := login(rv.Author) + " " + verb
			if rv.Comments.TotalCount > 0 {
				text += " (" + plural(rv.Comments.TotalCount, "code comment") + ")"
			}
			if strings.TrimSpace(rv.BodyHTML) == "" && rv.State == "COMMENTED" && rv.Comments.TotalCount == 0 {
				continue
			}
			entries = append(entries, timelineEntry{at: rv.SubmittedAt, header: text + " · " + ago(rv.SubmittedAt), html: rv.BodyHTML})
			head.Comments++
		}
		for _, t := range it.ReviewThreads.Nodes {
			if len(t.Comments.Nodes) == 0 {
				continue
			}
			first := t.Comments.Nodes[0]
			where := t.Path
			if t.Line > 0 {
				where += ":" + strconv.Itoa(t.Line)
			}
			var flags []string
			if t.IsResolved {
				flags = append(flags, "resolved")
			}
			if t.IsOutdated {
				flags = append(flags, "outdated")
			}
			e := timelineEntry{
				at:      first.CreatedAt,
				header:  login(first.Author) + " on " + where + " · " + ago(first.CreatedAt),
				html:    first.BodyHTML,
				replies: t.Comments.Nodes[1:],
			}
			if len(flags) > 0 {
				e.header += " · " + strings.Join(flags, ", ")
			}
			if n := len(t.Comments.Nodes) - 1; n > 0 {
				e.note = plural(n, "reply")
			}
			entries = append(entries, e)
		}
		checkBlocks(w, &head, it.Commits.Nodes)
	}

	sort.SliceStable(entries, func(i, j int) bool { return entries[i].at < entries[j].at })
	for _, e := range entries {
		w.add(block{Kind: kindComment, Text: e.header, Note: e.note})
		if strings.TrimSpace(e.html) != "" {
			w.fragment(e.html, 1)
		}
		for _, reply := range e.replies {
			w.add(block{Kind: kindMeta, Depth: 1, Text: login(reply.Author) + " replied · " + ago(reply.CreatedAt)})
			w.fragment(reply.BodyHTML, 1)
		}
	}
	if head.Comments > len(entries) {
		w.add(block{Kind: kindMeta, Text: fmt.Sprintf("Only the latest %d comments are shown.", len(entries))})
	}
	return a.sendWithImages(ctx, r, head, w)
}

// checkBlocks summarises the checks of the last commit: failures and
// pending ones by name, successes as a count.
func checkBlocks(w *blockWriter, head *threadHead, commits []gqlCommit) {
	if len(commits) == 0 || commits[0].Commit.Rollup == nil {
		return
	}
	rollup := commits[0].Commit.Rollup
	head.Checks = rollup.State
	var failed, pending []string
	passed, skipped := 0, 0
	for _, c := range rollup.Contexts.Nodes {
		name, outcome := c.Name, c.Conclusion
		if c.Typename == "StatusContext" {
			name, outcome = c.Context, c.State
		} else if c.Status != "COMPLETED" {
			outcome = "PENDING"
		}
		switch outcome {
		case "SUCCESS":
			passed++
		case "SKIPPED", "NEUTRAL":
			skipped++
		case "PENDING", "EXPECTED", "":
			pending = append(pending, name)
		default:
			failed = append(failed, name+" ("+strings.ToLower(strings.ReplaceAll(outcome, "_", " "))+")")
		}
	}
	head.ChecksLine = strings.Join(nonEmpty(
		countOf(len(failed), "failed"), countOf(len(pending), "running"),
		countOf(passed, "passed"), countOf(skipped, "skipped")), ", ")
	if len(failed)+len(pending) == 0 {
		return
	}
	w.add(block{Kind: kindComment, Text: "Checks: " + head.ChecksLine})
	for _, f := range failed {
		w.add(block{Kind: kindListItem, Depth: 1, Text: "• failed: " + f})
	}
	for _, p := range pending {
		w.add(block{Kind: kindListItem, Depth: 1, Text: "• running: " + p})
	}
}

func countOf(n int, word string) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n) + " " + word
}

func reviewVerb(state string) string {
	switch state {
	case "APPROVED":
		return "approved"
	case "CHANGES_REQUESTED":
		return "requested changes"
	case "COMMENTED":
		return "reviewed"
	case "DISMISSED":
		return "review dismissed"
	}
	return ""
}

// sendWithImages waits briefly for the sizes of the document's images,
// sends the text with a box reserved for each image, then renders them.
func (a *app) sendWithImages(ctx context.Context, r request, head any, w *blockWriter) error {
	blocks := w.finish()
	maxW, maxH := r.ImgW, r.ImgH
	if len(w.images) == 0 || maxW <= 0 || maxH <= 0 {
		var kept []block
		for _, b := range blocks {
			if b.Kind != kindImage {
				kept = append(kept, b)
			}
		}
		return a.sendDoc(ctx, r.Req, head, kept)
	}
	jobs := downloadImages(ctx, a.imageClient(), "", w.images)
	waitForImages(ctx, jobs, imageWait)
	blocks = placeImages(blocks, jobs, maxW, maxH)
	if err := a.sendDoc(ctx, r.Req, head, blocks); err != nil {
		return err
	}
	a.deliverImages(ctx, r.Req, jobs)
	return nil
}

// imageClient downloads images. GitHub hands out signed URLs for private
// attachments in bodyHTML, so no credentials are sent with them.
func (a *app) imageClient() *http.Client {
	return a.gh.http
}

type pullFile struct {
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch"`
	Previous  string `json:"previous_filename"`
}

// filesHead describes a diff above its blocks.
type filesHead struct {
	Kind     string `json:"kind"`
	Repo     string `json:"repo"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	Files    int    `json:"files"`
	Diffstat string `json:"diffstat"`
}

var fileStatus = map[string]string{
	"added": "A", "removed": "D", "modified": "M", "renamed": "R", "copied": "C", "changed": "M", "unchanged": "=",
}

func (a *app) files(ctx context.Context, r request) error {
	var files []pullFile
	for page := 1; page <= 3; page++ {
		var batch []pullFile
		h, err := a.gh.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d/files?per_page=100&page=%d", r.Repo, r.Number, page), nil, &batch, "")
		if err != nil {
			return err
		}
		files = append(files, batch...)
		if !hasNextPage(h) {
			break
		}
	}
	head := filesHead{Kind: "files", Repo: r.Repo, Number: r.Number, Title: fmt.Sprintf("Files of #%d", r.Number), Files: len(files)}
	adds, dels := 0, 0
	w := newDocWriter(nil)
	for _, f := range files {
		adds += f.Additions
		dels += f.Deletions
		name := f.Filename
		if f.Previous != "" {
			name = f.Previous + " → " + f.Filename
		}
		w.add(block{Kind: kindFile, Text: firstNonEmpty(fileStatus[f.Status], "M") + " " + name, Note: fmt.Sprintf("+%d −%d", f.Additions, f.Deletions)})
		if f.Patch == "" {
			w.add(block{Kind: kindMeta, Depth: 1, Text: "No textual diff (binary or too large)."})
			continue
		}
		diffBlocks(w, f.Patch)
	}
	head.Diffstat = fmt.Sprintf("+%d −%d in %s", adds, dels, plural(len(files), "file"))
	return a.sendDoc(ctx, r.Req, head, w.finish())
}

// diffBlocks turns a unified diff into blocks, one per run of lines of the
// same kind.
func diffBlocks(w *blockWriter, patch string) {
	w.depth = 1
	kind := ""
	var run []string
	flush := func() {
		if len(run) > 0 {
			w.emit(kind, strings.Join(run, "\n"))
		}
		run = run[:0]
	}
	for _, line := range strings.Split(strings.ReplaceAll(patch, "\t", "    "), "\n") {
		k := kindContext
		switch {
		case strings.HasPrefix(line, "@@"):
			k = kindHunk
			// Keep the function name GitHub puts after the range.
			if i := strings.Index(line[2:], "@@"); i >= 0 {
				line = strings.TrimSpace(line[:i+4]) + strings.TrimRight(line[i+4:], " ")
			}
		case strings.HasPrefix(line, "+"):
			k = kindAdded
		case strings.HasPrefix(line, "-"):
			k = kindRemoved
		case strings.HasPrefix(line, `\`):
			k = kindMeta
		}
		if k != kind || k == kindHunk {
			flush()
			kind = k
		}
		run = append(run, line)
	}
	flush()
}

// repoHead describes a repository above its README.
type repoHead struct {
	Kind        string `json:"kind"`
	Repo        string `json:"repo"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Meta        string `json:"meta"`
	Issues      int    `json:"issues"`
	Pulls       int    `json:"pulls"`
	Releases    int    `json:"releases"`
	// Login of the owner, and the topics.
	Owner  string   `json:"owner"`
	Topics []string `json:"topics"`
	URL    string   `json:"url"`
}

// repoCounts is what one GraphQL query adds to a repository's REST
// answer: 1 point, where the open pull requests were a paced search.
type repoCounts struct {
	Owner struct {
		Login string `json:"login"`
	} `json:"owner"`
	PullRequests struct {
		TotalCount int `json:"totalCount"`
	} `json:"pullRequests"`
	Releases struct {
		TotalCount int `json:"totalCount"`
	} `json:"releases"`
	RepositoryTopics struct {
		Nodes []struct {
			Topic struct {
				Name string `json:"name"`
			} `json:"topic"`
		} `json:"nodes"`
	} `json:"repositoryTopics"`
}

func (a *app) repoExtra(ctx context.Context, repo string) (repoCounts, error) {
	var data struct {
		Repository *repoCounts `json:"repository"`
	}
	owner, name, err := splitRepo(repo)
	if err != nil {
		return repoCounts{}, err
	}
	query := `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    owner { login } pullRequests(states: OPEN) { totalCount } releases { totalCount }
    repositoryTopics(first: 20) { nodes { topic { name } } }
  }
}`
	if err := a.gh.graphql(ctx, query, map[string]any{"owner": owner, "name": name}, &data); err != nil {
		return repoCounts{}, err
	}
	if data.Repository == nil {
		return repoCounts{}, errors.New("no repository")
	}
	return *data.Repository, nil
}

func (a *app) repo(ctx context.Context, r request) error {
	var info struct {
		FullName      string `json:"full_name"`
		Description   string `json:"description"`
		Private       bool   `json:"private"`
		Archived      bool   `json:"archived"`
		Language      string `json:"language"`
		Stars         int    `json:"stargazers_count"`
		Forks         int    `json:"forks_count"`
		OpenIssues    int    `json:"open_issues_count"`
		DefaultBranch string `json:"default_branch"`
		PushedAt      string `json:"pushed_at"`
		HTMLURL       string `json:"html_url"`
	}
	if _, err := a.gh.do(ctx, http.MethodGet, "/repos/"+r.Repo, nil, &info, ""); err != nil {
		return err
	}
	extra, err := a.repoExtra(ctx, r.Repo)
	if err != nil {
		skipCache(ctx)
	}
	pulls := extra.PullRequests.TotalCount
	visibility := "public"
	if info.Private {
		visibility = "private"
	}
	if info.Archived {
		visibility += ", archived"
	}
	head := repoHead{
		Kind:        "repo",
		Repo:        r.Repo,
		Title:       info.FullName,
		Description: info.Description,
		Meta: strings.Join(nonEmpty(visibility, info.Language, plural(info.Stars, "star"), plural(info.Forks, "fork"),
			info.DefaultBranch, "pushed "+ago(info.PushedAt)), " · "),
		Issues:   max(0, info.OpenIssues-pulls),
		Pulls:    pulls,
		Releases: extra.Releases.TotalCount,
		Owner:    extra.Owner.Login,
		Topics:   []string{},
		URL:      info.HTMLURL,
	}
	if head.Owner == "" {
		head.Owner, _, _ = splitRepo(r.Repo)
	}
	for _, n := range extra.RepositoryTopics.Nodes {
		head.Topics = append(head.Topics, n.Topic.Name)
	}
	base, _ := url.Parse(info.HTMLURL + "/blob/" + info.DefaultBranch + "/")
	w := newDocWriter(base)
	var readme string
	_, err = a.gh.do(ctx, http.MethodGet, "/repos/"+r.Repo+"/readme", nil, &readme, "application/vnd.github.html+json")
	var ae *apiError
	switch {
	case errors.As(err, &ae) && ae.Code == "notfound":
		w.add(block{Kind: kindMeta, Text: "This repository has no README."})
	case err != nil:
		return err
	default:
		w.fragment(readme, 0)
	}
	return a.sendWithImages(ctx, r, head, w)
}

func (a *app) act(ctx context.Context, r request) error {
	message, err := a.perform(ctx, r)
	if err != nil && isWriting(r.Action) && isUnreachable(err) {
		// Nothing reached GitHub: keep the text as a draft to send by hand
		// later.
		if _, derr := a.drafts.put(a.draftOf(r)); derr != nil {
			return derr
		}
		a.emit(a.draftsEvent(0))
		return a.emit(doneEvent{Ev: "done", Req: r.Req, Action: "draft", Message: "Hors ligne : gardé dans Brouillons, rien n'est envoyé."})
	}
	if err != nil {
		return err
	}
	return a.emit(doneEvent{Ev: "done", Req: r.Req, Action: r.Action, Message: message})
}

// isWriting tells the actions whose text can become a draft.
func isWriting(action string) bool {
	return action == "comment" || action == "approve" || action == "request"
}

// perform sends one change to GitHub and returns the sentence that
// confirms it.
func (a *app) perform(ctx context.Context, r request) (string, error) {
	issue := fmt.Sprintf("/repos/%s/issues/%d", r.Repo, r.Number)
	pull := fmt.Sprintf("/repos/%s/pulls/%d", r.Repo, r.Number)
	var err error
	message := ""
	switch r.Action {
	case "comment":
		if strings.TrimSpace(r.Body) == "" {
			return "", errors.New("the comment is empty")
		}
		_, err = a.gh.do(ctx, http.MethodPost, issue+"/comments", map[string]string{"body": r.Body}, nil, "")
		message = "Comment posted."
	case "approve", "request":
		// The two verdicts of GitHub's "Review changes" sheet; requesting
		// changes needs a comment.
		body := map[string]string{"event": "APPROVE"}
		message = "Approved."
		if r.Action == "request" {
			if strings.TrimSpace(r.Body) == "" {
				return "", errors.New("say which changes you request")
			}
			body["event"], message = "REQUEST_CHANGES", "Changes requested."
		}
		if strings.TrimSpace(r.Body) != "" {
			body["body"] = r.Body
		}
		if r.Commit != "" {
			body["commit_id"] = r.Commit
		}
		_, err = a.gh.do(ctx, http.MethodPost, pull+"/reviews", body, nil, "")
	case "close", "reopen":
		state := "closed"
		message = "Closed."
		if r.Action == "reopen" {
			state, message = "open", "Reopened."
		}
		_, err = a.gh.do(ctx, http.MethodPatch, issue, map[string]string{"state": state}, nil, "")
	case "merge":
		method := firstNonEmpty(r.Method, "merge")
		_, err = a.gh.do(ctx, http.MethodPut, pull+"/merge", map[string]string{"merge_method": method}, nil, "")
		message = "Merged."
	case "read":
		_, err = a.gh.do(ctx, http.MethodPatch, "/notifications/threads/"+url.PathEscape(r.Thread), nil, nil, "")
		message = "Marked as read."
	case "done":
		_, err = a.gh.do(ctx, http.MethodDelete, "/notifications/threads/"+url.PathEscape(r.Thread), nil, nil, "")
		message = "Marked as done."
	case "readall":
		_, err = a.gh.do(ctx, http.MethodPut, "/notifications", map[string]bool{"read": true}, nil, "")
		message = "Inbox marked as read."
	default:
		return "", fmt.Errorf("unknown action %q", r.Action)
	}
	return message, err
}

// ago renders a GitHub timestamp as a short age: 5m, 3h, 2d, 4mo, 2y.
func ago(stamp string) string {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%dy ago", int(d.Hours()/24/365))
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// trailingNumber reads the number at the end of an API URL such as
// .../issues/12 or .../pulls/12.
func trailingNumber(u string) int {
	n, _ := strconv.Atoi(u[strings.LastIndexByte(u, '/')+1:])
	return n
}
