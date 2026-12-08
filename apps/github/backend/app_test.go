package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// testToken is distinctive, so that a leak shows wherever it lands.
const testToken = "gho_TESTtoken7Qz"

// fakeGitHub plays api.github.com and github.com for one test.
type fakeGitHub struct {
	t *testing.T

	mu sync.Mutex
	// Requests seen, as "METHOD path?query", and the last body of each.
	calls  []string
	bodies map[string]string
	// Device flow: answers of the token endpoint, in order.
	tokenAnswers []string
	// A path answered 502.
	failPath string
	// Web pages (github.com, raw.githubusercontent.com) requested, and
	// those that carried an Authorization header.
	webCalls, webAuth int
}

// isWebPath tells the paths that play github.com's pages and
// raw.githubusercontent.com, served to anonymous visitors.
func isWebPath(path string) bool {
	return strings.HasPrefix(path, "/trending") || strings.HasPrefix(path, "/raw/")
}

// webPage answers the anonymous web pages.
func (f *fakeGitHub) webPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	switch {
	case strings.HasPrefix(r.URL.Path, "/trending/developers"):
		data, _ := os.ReadFile("testdata/trending-developers.html")
		w.Write(data)
	case r.URL.Path == "/trending/nolang":
		w.WriteHeader(http.StatusNotFound)
	case strings.HasPrefix(r.URL.Path, "/trending"):
		data, _ := os.ReadFile("testdata/trending.html")
		w.Write(data)
	case r.URL.Path == "/raw/github/explore/main/collections/music/index.md":
		io.WriteString(w, "---\nitems:\n - o/r\n - https://github.com/o/lib\n - someorg\n - https://example.com/x\ndisplay_name: Music\ncreated_by: someone\n---\nDrop the code bass.\n")
	case r.URL.Path == "/raw/github/explore/main/collections/made-in-africa/index.md":
		io.WriteString(w, "---\nitems:\n - o/lib\ndisplay_name: Made in Africa\ndescription: \"Local projects\"\n---\n")
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// aliasedRepo reads the lookups of a hydrate query, as JSON-encoded.
var aliasedRepo = regexp.MustCompile(`(r\d+): repository\(owner: \\"([^\\]+)\\", name: \\"([^\\]+)\\"\)`)

// graphqlDiscovery answers the GraphQL queries of the explore lists and
// of the repository counts; ok is false for other queries.
func graphqlDiscovery(body string) (string, bool) {
	repo := func(name string, stars int) string {
		return `{"nameWithOwner":"` + name + `","description":"About ` + name + `","stargazerCount":` + strconv.Itoa(stars) +
			`,"isArchived":false,"isPrivate":false,"pushedAt":"2026-01-01T00:00:00Z","primaryLanguage":{"name":"Go"},
			"repositoryTopics":{"nodes":[{"topic":{"name":"cli"}}]}}`
	}
	switch {
	case strings.Contains(body, "r0: repository("):
		// Repositories named "new" do not exist.
		var parts []string
		for _, m := range aliasedRepo.FindAllStringSubmatch(body, -1) {
			if m[3] == "new" {
				parts = append(parts, `"`+m[1]+`":null`)
			} else {
				parts = append(parts, `"`+m[1]+`":`+repo(m[2]+"/"+m[3], 1234))
			}
		}
		return `{"data":{` + strings.Join(parts, ",") + `},"errors":[{"type":"NOT_FOUND","message":"Could not resolve"}]}`, true
	case strings.Contains(body, "pullRequests(states: OPEN)"):
		return `{"data":{"repository":{"owner":{"login":"o"},"pullRequests":{"totalCount":4},"releases":{"totalCount":2},
			"repositoryTopics":{"nodes":[{"topic":{"name":"go"}},{"topic":{"name":"cli"}}]}}}}`, true
	case strings.Contains(body, "lists(first: 50)"):
		return `{"data":{"viewer":{"lists":{"nodes":[{"id":"L1","name":"Lecture","description":"To read","items":{"totalCount":2}}]}}}}`, true
	case strings.Contains(body, "on UserList"):
		return `{"data":{"node":{"name":"Lecture","description":"To read","items":{"totalCount":2,
			"pageInfo":{"hasNextPage":false,"endCursor":"s1"},"nodes":[` + repo("o/r", 10) + `,` + repo("o/lib", 20) + `]}}}}`, true
	case strings.Contains(body, "search(type: REPOSITORY"):
		if strings.Contains(body, `"after":"c1"`) {
			return `{"data":{"search":{"repositoryCount":106523,"pageInfo":{"hasNextPage":false,"endCursor":"c2"},"nodes":[` + repo("o/lib", 5) + `]}}}`, true
		}
		return `{"data":{"search":{"repositoryCount":106523,"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[` + repo("o/r", 9) + `]}}}`, true
	// The login "kube" is an organization.
	case strings.Contains(body, "pinnedItems") && strings.Contains(body, `"login":"kube"`):
		return `{"data":{"repositoryOwner":{"__typename":"Organization","login":"kube","name":"Kube","description":"Container  things",
			"location":null,"pinnedItems":{"nodes":[` + repo("kube/kube", 10) + `]},
			"repositories":{"nodes":[` + repo("kube/web", 3) + `,` + repo("kube/kube", 10) + `]}}}}`, true
	case strings.Contains(body, "pinnedItems"):
		return `{"data":{"repositoryOwner":{"__typename":"User","login":"octocat","name":"The Octocat","bio":"","company":"@github","location":"San Francisco",
			"followers":{"totalCount":25490},"pinnedItems":{"nodes":[` + repo("o/r", 10) + `]},
			"starredRepositories":{"nodes":[` + repo("o/r", 10) + `,` + repo("o/lib", 20) + `]}}}}`, true
	case strings.Contains(body, "ownerAffiliations") && strings.Contains(body, `"login":"kube"`):
		return `{"data":{"repositoryOwner":{"repositories":{"totalCount":2,"pageInfo":{"hasNextPage":false,"endCursor":"k1"},"nodes":[` +
			repo("kube/web", 3) + `,` + repo("kube/kube", 10) + `]}}}}`, true
	case strings.Contains(body, "ownerAffiliations"):
		return `{"data":{"repositoryOwner":{"repositories":{"totalCount":1,"pageInfo":{"hasNextPage":false,"endCursor":"u1"},"nodes":[` + repo("octocat/hello", 3) + `]}}}}`, true
	case strings.Contains(body, "following(first") && strings.Contains(body, `"login":"kube"`):
		return `{"data":{"repositoryOwner":{"__typename":"Organization"}}}`, true
	case strings.Contains(body, "following(first"):
		return `{"data":{"repositoryOwner":{"__typename":"User","following":{"totalCount":1,"pageInfo":{"hasNextPage":false,"endCursor":"f1"},
			"nodes":[{"login":"ann","name":"Ann","bio":"Builds things"}]}}}}`, true
	}
	return "", false
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	call := r.Method + " " + r.URL.RequestURI()
	f.calls = append(f.calls, call)
	if f.bodies == nil {
		f.bodies = map[string]string{}
	}
	f.bodies[r.Method+" "+r.URL.Path] = string(body)
	fail := f.failPath != "" && r.URL.Path == f.failPath
	if isWebPath(r.URL.Path) {
		f.webCalls++
		if r.Header.Get("Authorization") != "" {
			f.webAuth++
		}
	}
	f.mu.Unlock()
	if fail {
		w.WriteHeader(http.StatusBadGateway)
		io.WriteString(w, `{"message":"Bad gateway"}`)
		return
	}
	if isWebPath(r.URL.Path) {
		f.webPage(w, r)
		return
	}

	if !strings.HasPrefix(r.URL.Path, "/login/") && r.Header.Get("Authorization") != "Bearer "+testToken {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"message":"Bad credentials"}`)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/login/device/code":
		io.WriteString(w, `{"device_code":"dev","user_code":"ABCD-1234","verification_uri":"https://github.com/login/device","expires_in":900,"interval":0}`)
	case r.URL.Path == "/login/oauth/access_token":
		f.mu.Lock()
		answer := f.tokenAnswers[0]
		f.tokenAnswers = f.tokenAnswers[1:]
		f.mu.Unlock()
		io.WriteString(w, answer)
	case r.URL.Path == "/user":
		io.WriteString(w, `{"login":"octo"}`)
	case r.URL.Path == "/notifications" && r.Method == http.MethodGet:
		w.Header().Set("Link", `<x?page=2>; rel="next"`)
		io.WriteString(w, `[
			{"id":"7","unread":true,"reason":"review_requested","updated_at":"2026-01-01T00:00:00Z",
			 "subject":{"title":"Fix it","url":"https://api.github.com/repos/o/r/pulls/12","type":"PullRequest"},
			 "repository":{"full_name":"o/r"}},
			{"id":"8","unread":false,"reason":"subscribed","updated_at":"2026-01-01T00:00:00Z",
			 "subject":{"title":"v1.0","url":"","type":"Release"},"repository":{"full_name":"o/r"}}]`)
	case r.URL.Path == "/search/issues":
		io.WriteString(w, `{"total_count":31,"items":[
			{"number":12,"title":"Fix it","state":"open","draft":true,"comments":2,"updated_at":"2026-01-01T00:00:00Z",
			 "repository_url":"https://api.github.com/repos/o/r","user":{"login":"ann"},
			 "labels":[{"name":"bug"}],"pull_request":{"merged_at":null}}]}`)
	case r.URL.Path == "/graphql" && func() bool { _, ok := graphqlDiscovery(string(body)); return ok }():
		answer, _ := graphqlDiscovery(string(body))
		io.WriteString(w, answer)
	case r.URL.Path == "/users/octo/received_events" && r.URL.Query().Get("per_page") == "100":
		// The feed of Pour toi and Sorties: o/lib starred twice, x/new
		// once but later, a release, and a duplicate star.
		io.WriteString(w, `[
			{"id":"20","type":"WatchEvent","actor":{"login":"cy"},"repo":{"name":"x/new"},"created_at":"2026-01-05T00:00:00Z","payload":{"action":"started"}},
			{"id":"21","type":"ReleaseEvent","actor":{"login":"ann"},"repo":{"name":"o/r"},"created_at":"2026-01-04T00:00:00Z",
			 "payload":{"action":"published","release":{"name":"First","tag_name":"v1.0"}}},
			{"id":"22","type":"WatchEvent","actor":{"login":"bob"},"repo":{"name":"o/lib"},"created_at":"2026-01-03T00:00:00Z","payload":{"action":"started"}},
			{"id":"23","type":"WatchEvent","actor":{"login":"ann"},"repo":{"name":"o/lib"},"created_at":"2026-01-02T00:00:00Z","payload":{"action":"started"}},
			{"id":"24","type":"WatchEvent","actor":{"login":"ann"},"repo":{"name":"o/lib"},"created_at":"2026-01-01T00:00:00Z","payload":{"action":"started"}}]`)
	case r.URL.Path == "/search/topics":
		io.WriteString(w, `{"total_count":2,"items":[{"name":"go","display_name":"Go","short_description":"Go is a language."},
			{"name":"rust","display_name":"Rust","short_description":"Rust is a language."}]}`)
	case r.URL.Path == "/repos/github/explore/git/trees/main":
		io.WriteString(w, `{"truncated":false,"tree":[{"path":"collections"},{"path":"collections/made-in-africa/index.md"},
			{"path":"collections/music/index.md"},{"path":"collections/music/music.png"},{"path":"topics/go/index.md"}]}`)
	case r.URL.Path == "/repos/o/r/releases/tags/v1.0":
		io.WriteString(w, `{"name":"First","tag_name":"v1.0","published_at":"2026-01-04T00:00:00Z","html_url":"https://github.com/o/r/releases/tag/v1.0",
			"body_html":"<p>Notes</p>","author":{"login":"ann"}}`)
	case r.URL.Path == "/repos/o/r/releases":
		io.WriteString(w, `[{"name":"First","tag_name":"v1.0","published_at":"2026-01-04T00:00:00Z","author":{"login":"ann"}},
			{"name":"","tag_name":"v0.9","prerelease":true,"published_at":"2026-01-01T00:00:00Z","author":{"login":"bob"}}]`)
	case r.URL.Path == "/graphql" && strings.Contains(string(body), "t0: repository"):
		io.WriteString(w, `{"data":{"t0":{"issueOrPullRequest":{"title":"Fix it"}}}}`)
	case r.URL.Path == "/users/octo/received_events":
		io.WriteString(w, `[
			{"id":"1","type":"PullRequestReviewCommentEvent","actor":{"login":"cy"},"repo":{"name":"o/r"},"created_at":"2026-01-01T00:00:00Z",
			 "payload":{"action":"created","pull_request":{"number":12,"title":null}}},
			{"id":"2","type":"PullRequestReviewCommentEvent","actor":{"login":"cy"},"repo":{"name":"o/r"},"created_at":"2026-01-01T00:00:00Z",
			 "payload":{"action":"created","pull_request":{"number":12,"title":null}}},
			{"id":"3","type":"WatchEvent","actor":{"login":"ann"},"repo":{"name":"o/lib"},"created_at":"2026-01-01T00:00:00Z","payload":{"action":"started"}},
			{"id":"4","type":"GollumEvent","actor":{"login":"ann"},"repo":{"name":"o/lib"},"created_at":"2026-01-01T00:00:00Z","payload":{}}]`)
	case r.URL.Path == "/search/repositories":
		io.WriteString(w, `{"total_count":2,"items":[{"full_name":"x/new","language":"Go","stargazers_count":900,"created_at":"2026-01-01T00:00:00Z"}]}`)
	case r.URL.Path == "/graphql":
		io.WriteString(w, `{"data":{"viewer":{"login":"octo"},"repository":{
			"viewerPermission":"WRITE","mergeCommitAllowed":false,"squashMergeAllowed":true,"rebaseMergeAllowed":true,
			"issueOrPullRequest":{"__typename":"PullRequest","title":"Fix it","state":"OPEN","isDraft":false,
			 "url":"https://github.com/o/r/pull/12","createdAt":"2026-01-01T00:00:00Z",
			 "bodyHTML":"<p>Body <code>x</code></p><ul><li><input type=\"checkbox\" checked> done</li></ul><p><img src=\"https://img.test/a.png\" alt=\"shot\"></p>",
			 "author":{"login":"ann"},"labels":{"nodes":[{"name":"bug"}]},
			 "baseRefName":"main","headRefName":"fix","additions":3,"deletions":1,"changedFiles":2,
			 "mergeable":"MERGEABLE","reviewDecision":"APPROVED","headRefOid":"abc123",
			 "closingIssuesReferences":{"nodes":[{"number":3,"title":"Bug","repository":{"nameWithOwner":"o/r"}}]},
			 "commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE","contexts":{"nodes":[
			   {"__typename":"CheckRun","name":"test","status":"COMPLETED","conclusion":"FAILURE"},
			   {"__typename":"CheckRun","name":"lint","status":"COMPLETED","conclusion":"SUCCESS"},
			   {"__typename":"StatusContext","context":"ci/old","state":"PENDING"}]}}}}]},
			 "comments":{"totalCount":1,"nodes":[{"author":{"login":"bob"},"createdAt":"2026-01-03T00:00:00Z","bodyHTML":"<p>Later</p>"}]},
			 "reviewThreads":{"nodes":[{"path":"a.go","line":4,"isResolved":true,"isOutdated":false,
			   "comments":{"nodes":[{"author":{"login":"cy"},"createdAt":"2026-01-02T00:00:00Z","bodyHTML":"<p>Why?</p>"},
			                        {"author":{"login":"ann"},"createdAt":"2026-01-02T01:00:00Z","bodyHTML":"<p>Because.</p>"}]}}]},
			 "reviews":{"nodes":[{"author":{"login":"cy"},"state":"APPROVED","submittedAt":"2026-01-04T00:00:00Z","bodyHTML":"","comments":{"totalCount":0}}]}
			}}}}`)
	case r.URL.Path == "/repos/o/r/pulls/12/files":
		io.WriteString(w, `[{"filename":"a.go","status":"modified","additions":1,"deletions":1,
			"patch":"@@ -1,3 +1,3 @@ func main\n ctx\n-old\n+new\n ctx2"},
			{"filename":"logo.png","status":"added","additions":0,"deletions":0}]`)
	case r.URL.Path == "/user/repos":
		io.WriteString(w, `[{"full_name":"o/r","pushed_at":"2026-01-01T00:00:00Z"},{"full_name":"o/lib","pushed_at":"2026-01-01T00:00:00Z"}]`)
	case strings.HasPrefix(r.URL.Path, "/repos/") && strings.Count(r.URL.Path, "/") == 3:
		io.WriteString(w, `{"full_name":"`+r.URL.Path[len("/repos/"):]+`","default_branch":"main","html_url":"https://github.com/x"}`)
	case strings.HasSuffix(r.URL.Path, "/readme"):
		io.WriteString(w, `<p>Read me</p>`)
	case r.URL.Path == "/html":
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html>Sign in to the Wi-Fi</html>`)
	case r.URL.Path == "/repos/o/r/issues/99/comments":
		// The connection drops after the request arrived.
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	case r.URL.Path == "/repos/o/r/pulls/12/reviews":
		io.WriteString(w, `{}`)
	case r.URL.Path == "/repos/o/r/issues/12/comments" && r.Method == http.MethodPost,
		r.URL.Path == "/repos/o/r/pulls/12/merge",
		r.URL.Path == "/notifications/threads/7":
		io.WriteString(w, `{}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"message":"Not Found"}`)
	}
}

type harness struct {
	app    *app
	fake   *fakeGitHub
	server *httptest.Server
	mu     sync.Mutex
	evs    []map[string]any
}

func newHarness(t *testing.T, signedIn bool) *harness {
	t.Helper()
	fake := &fakeGitHub{t: t}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	st := &store{dir: dir}
	if signedIn {
		if err := st.save(credentials{Token: testToken, Login: "octo"}); err != nil {
			t.Fatal(err)
		}
	}
	h := &harness{fake: fake, server: server}
	h.app = newApp(&github{http: server.Client(), api: server.URL, web: server.URL, raw: server.URL + "/raw"}, st)
	h.app.images = &imageStore{dir: filepath.Join(dir, "img")}
	h.app.emit = func(v any) error {
		body, err := encodeEvent(v)
		if err != nil {
			return err
		}
		var m map[string]any
		json.Unmarshal(body, &m)
		h.mu.Lock()
		h.evs = append(h.evs, m)
		h.mu.Unlock()
		return nil
	}
	return h
}

func (h *harness) run(t *testing.T, r request) {
	t.Helper()
	if err := h.app.run(context.Background(), r); err != nil {
		t.Fatalf("%s: %v", r.Op, err)
	}
}

func (h *harness) last() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.evs[len(h.evs)-1]
}

func TestStartWithoutTokenAsksForSignIn(t *testing.T) {
	h := newHarness(t, false)
	h.app.store.dir = t.TempDir()
	builtinClientID = ""
	h.run(t, request{Op: "start"})
	ev := h.last()
	if ev["state"] != "none" || ev["noClient"] != true {
		t.Fatalf("got %v", ev)
	}
}

func TestDeviceFlowStoresToken(t *testing.T) {
	h := newHarness(t, false)
	os.WriteFile(filepath.Join(h.app.store.dir, "clientID"), []byte("cid\n"), 0o600)
	h.fake.tokenAnswers = []string{
		`{"error":"authorization_pending"}`,
		`{"access_token":"` + testToken + `","scope":"repo"}`,
	}
	ev := h.app.deviceLogin(context.Background())
	if ev.State != "ok" || ev.Login != "octo" {
		t.Fatalf("got %+v", ev)
	}
	if first := h.evs[0]; first["state"] != "pending" || first["code"] != "ABCD-1234" {
		t.Fatalf("pending event: %v", first)
	}
	if h.app.store.token() != testToken {
		t.Fatal("token not stored")
	}
	info, _ := os.Stat(h.app.store.path())
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode %v", info.Mode())
	}
	if body := h.fake.bodies["POST /login/device/code"]; !strings.Contains(body, "client_id=cid") || !strings.Contains(body, "notifications") {
		t.Fatalf("device code request: %s", body)
	}
}

func TestDeviceFlowRefused(t *testing.T) {
	h := newHarness(t, false)
	builtinClientID = "cid"
	t.Cleanup(func() { builtinClientID = "" })
	h.fake.tokenAnswers = []string{`{"error":"access_denied"}`}
	ev := h.app.deviceLogin(context.Background())
	if ev.State != "none" || !strings.Contains(ev.Message, "refused") {
		t.Fatalf("got %+v", ev)
	}
}

func TestBadTokenIsReportedAsAuth(t *testing.T) {
	h := newHarness(t, false)
	h.app.store.save(credentials{Token: "stale"})
	err := h.app.run(context.Background(), request{Op: "list", List: "inbox"})
	if code, _ := describeError(err); code != "auth" {
		t.Fatalf("got %v", err)
	}
}

func TestHomeCountsAndLatest(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "home", Req: 3})
	ev := h.last()
	tiles := ev["tiles"].([]any)
	inbox := tiles[0].(map[string]any)
	if inbox["count"] != 2.0 || inbox["more"] != true {
		t.Fatalf("inbox tile %v", inbox)
	}
	if tiles[1].(map[string]any)["count"] != 31.0 {
		t.Fatalf("review tile %v", tiles[1])
	}
	latest := ev["latest"].([]any)
	first := latest[0].(map[string]any)
	if first["type"] != "pr" || first["number"] != 12.0 || first["unread"] != true {
		t.Fatalf("latest %v", first)
	}
}

func TestSearchList(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "list", List: "pulls", Repo: "o/r", Page: 2, Per: 10})
	h.run(t, request{Op: "list", List: "pulls", Filter: "review", Page: 1, Per: 10})
	ev := h.last()
	item := ev["items"].([]any)[0].(map[string]any)
	if item["repo"] != "o/r" || item["state"] != "draft" || ev["more"] != true {
		t.Fatalf("got %v", ev)
	}
	var searches []string
	for _, c := range h.fake.calls {
		if strings.HasPrefix(c, "GET /search/issues") {
			searches = append(searches, c)
		}
	}
	if !strings.Contains(searches[0], "is%3Apr+is%3Aopen+repo%3Ao%2Fr&") || !strings.Contains(searches[0], "page=2") {
		t.Fatalf("search %s", searches[0])
	}
	if !strings.Contains(searches[1], "is%3Apr+is%3Aopen+review-requested%3A%40me+archived%3Afalse") {
		t.Fatalf("search %s", searches[1])
	}
}

func TestThreadDocument(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "thread", Req: 5, Repo: "o/r", Number: 12})
	var doc map[string]any
	for _, ev := range h.evs {
		if ev["ev"] == "doc" {
			doc = ev
		}
	}
	head := doc["head"].(map[string]any)
	if head["kind"] != "pr" || head["checks"] != "FAILURE" || head["checksLine"] != "1 failed, 1 running, 1 passed" {
		t.Fatalf("head %v", head)
	}
	if methods := head["mergeMethods"].([]any); len(methods) != 2 || methods[0] != "squash" {
		t.Fatalf("methods %v", methods)
	}
	var texts []string
	for _, b := range doc["blocks"].([]any) {
		m := b.(map[string]any)
		texts = append(texts, m["k"].(string)+":"+m["t"].(string))
	}
	joined := strings.Join(texts, "\n")
	for _, want := range []string{
		"c:ann opened",
		"p:Body x",
		"li:• [x] done",
		"c:Checks: 1 failed, 1 running, 1 passed",
		"li:• failed: test (failure)",
		"c:cy on a.go:4",
		"meta:ann replied",
		"c:bob · ",
		"c:cy approved",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in\n%s", want, joined)
		}
	}
	// Timeline in date order: code comment, comment, approval.
	if strings.Index(joined, "cy on a.go") > strings.Index(joined, "bob ·") || strings.Index(joined, "bob ·") > strings.Index(joined, "cy approved") {
		t.Errorf("timeline out of order:\n%s", joined)
	}
	// No image box asked for: the image block is dropped.
	if strings.Contains(joined, "img:") {
		t.Errorf("image block kept without a box")
	}
}

func TestFilesDiff(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "files", Repo: "o/r", Number: 12})
	doc := h.last()
	var kinds []string
	for _, b := range doc["blocks"].([]any) {
		kinds = append(kinds, b.(map[string]any)["k"].(string))
	}
	want := "file hunk ctx del add ctx file meta"
	if strings.Join(kinds, " ") != want {
		t.Fatalf("kinds %v, want %s", kinds, want)
	}
	if doc["head"].(map[string]any)["diffstat"] != "+1 −1 in 2 files" {
		t.Fatalf("head %v", doc["head"])
	}
}

func TestActions(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "act", Action: "comment", Repo: "o/r", Number: 12, Body: "LGTM"})
	if h.fake.bodies["POST /repos/o/r/issues/12/comments"] != `{"body":"LGTM"}` {
		t.Fatalf("comment body %q", h.fake.bodies["POST /repos/o/r/issues/12/comments"])
	}
	h.run(t, request{Op: "act", Action: "merge", Repo: "o/r", Number: 12, Method: "squash"})
	if h.fake.bodies["PUT /repos/o/r/pulls/12/merge"] != `{"merge_method":"squash"}` {
		t.Fatalf("merge body %q", h.fake.bodies["PUT /repos/o/r/pulls/12/merge"])
	}
	if err := h.app.run(context.Background(), request{Op: "act", Action: "request", Repo: "o/r", Number: 12}); err == nil {
		t.Fatal("change request without a comment accepted")
	}
	h.run(t, request{Op: "act", Action: "read", Thread: "7", Req: 9})
	if ev := h.last(); ev["ev"] != "done" || ev["action"] != "read" || ev["req"] != 9.0 {
		t.Fatalf("got %v", ev)
	}
	if err := h.app.run(context.Background(), request{Op: "act", Action: "comment", Repo: "o/r", Number: 12, Body: "  "}); err == nil {
		t.Fatal("empty comment accepted")
	}
}

func TestDocIsSlicedUnderRecordSize(t *testing.T) {
	h := newHarness(t, true)
	var blocks []block
	for range 400 {
		blocks = append(blocks, block{Kind: kindParagraph, Text: strings.Repeat("é\"", 300)})
	}
	if err := h.app.sendDoc(context.Background(), 1, map[string]string{"kind": "x"}, blocks); err != nil {
		t.Fatal(err)
	}
	total := 0
	for i, ev := range h.evs {
		body, _ := encodeEvent(ev)
		if len(body) > maxRecordLength {
			t.Fatalf("slice %d is %d bytes", i, len(body))
		}
		total += len(ev["blocks"].([]any))
		if (ev["head"] != nil) != (i == 0) {
			t.Fatalf("head on slice %d", i)
		}
	}
	if total != 400 || h.last()["last"] != true {
		t.Fatalf("got %d blocks", total)
	}
}

func TestExploreActivity(t *testing.T) {
	h := newHarness(t, true)
	h.run(t, request{Op: "list", List: "explore", Filter: "activity", Per: 10})
	items := h.last()["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("want the duplicate review and the unknown event dropped, got %v", items)
	}
	pr := items[0].(map[string]any)
	if pr["type"] != "pr" || pr["number"] != 12.0 || pr["title"] != "Fix it" || !strings.HasPrefix(pr["meta"].(string), "cy reviewed") {
		t.Fatalf("got %v", pr)
	}
	if star := items[1].(map[string]any); star["type"] != "repo" || !strings.HasPrefix(star["meta"].(string), "ann starred") {
		t.Fatalf("got %v", star)
	}
}

func TestExploreTrendingAndSearch(t *testing.T) {
	h := newHarness(t, true)
	// An unknown language answers 404: the search of the month stands in.
	h.run(t, request{Op: "list", List: "explore", Filter: "month", Query: "nolang", Per: 10})
	if item := h.last()["items"].([]any)[0].(map[string]any); item["repo"] != "x/new" {
		t.Fatalf("got %v", item)
	}
	h.run(t, request{Op: "list", List: "explore", Filter: "search", Query: "kube tui", Per: 10})
	var calls []string
	for _, c := range h.fake.calls {
		if strings.HasPrefix(c, "GET /search/repositories") {
			calls = append(calls, c)
		}
	}
	if !strings.Contains(calls[0], "created%3A%3E") || !strings.Contains(calls[0], "language%3Anolang") || !strings.Contains(calls[0], "sort=stars") {
		t.Fatalf("trending fallback %s", calls[0])
	}
	if !strings.Contains(calls[1], "q=kube+tui") || strings.Contains(calls[1], "sort=") {
		t.Fatalf("search %s", calls[1])
	}
	h.run(t, request{Op: "list", List: "explore", Filter: "search", Query: " "})
	if len(h.last()["items"].([]any)) != 0 {
		t.Fatal("empty search sent")
	}
}

func TestAgo(t *testing.T) {
	stamp := time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)
	if got := ago(stamp); got != "3h ago" {
		t.Fatalf("got %q", got)
	}
}
