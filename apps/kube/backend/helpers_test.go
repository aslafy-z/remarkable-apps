package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type tableColumn struct {
	Name     string
	Priority int
	Format   string
}

type tableRow struct {
	NS    string
	Name  string
	Cells []any
}

// tableJSON builds the body the API server returns for a Table request.
func tableJSON(columns []tableColumn, rows []tableRow) string {
	type colDef struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		Format   string `json:"format"`
		Priority int    `json:"priority"`
	}
	type rowDef struct {
		Cells  []any          `json:"cells"`
		Object map[string]any `json:"object"`
	}
	out := struct {
		Kind    string   `json:"kind"`
		Columns []colDef `json:"columnDefinitions"`
		Rows    []rowDef `json:"rows"`
	}{Kind: "Table"}
	for _, c := range columns {
		out.Columns = append(out.Columns, colDef{Name: c.Name, Type: "string", Format: c.Format, Priority: c.Priority})
	}
	for _, r := range rows {
		meta := map[string]any{"name": r.Name}
		if r.NS != "" {
			meta["namespace"] = r.NS
		}
		out.Rows = append(out.Rows, rowDef{
			Cells:  r.Cells,
			Object: map[string]any{"kind": "PartialObjectMetadata", "metadata": meta},
		})
	}
	body, err := json.Marshal(out)
	if err != nil {
		panic(err)
	}
	return string(body)
}

// podTable builds a pod Table; each row is namespace, name, ready, status,
// restarts, age, ip, node.
func podTable(rows ...[]string) string {
	columns := []tableColumn{
		{"Name", 0, "name"}, {"Ready", 0, ""}, {"Status", 0, ""}, {"Restarts", 0, ""}, {"Age", 0, ""},
		{"IP", 1, ""}, {"Node", 1, ""},
	}
	var out []tableRow
	for _, r := range rows {
		cells := []any{r[1]}
		for _, c := range r[2:] {
			cells = append(cells, c)
		}
		out = append(out, tableRow{NS: r[0], Name: r[1], Cells: cells})
	}
	return tableJSON(columns, out)
}

type fakeRoute struct {
	status      int
	body        string
	contentType string
}

type fakeCall struct {
	Method      string
	Path        string
	Query       url.Values
	Accept      string
	ContentType string
	Body        string
}

// fakeAPI is a scripted Kubernetes API server that records what it is asked.
type fakeAPI struct {
	mu     sync.Mutex
	routes map[string]fakeRoute
	calls  []fakeCall
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{routes: map[string]fakeRoute{}}
}

// on scripts the answer to a "METHOD /path" request.
func (f *fakeAPI) on(key, body string) {
	f.onStatus(key, http.StatusOK, body)
}

func (f *fakeAPI) onStatus(key string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[key] = fakeRoute{status: status, body: body, contentType: "application/json"}
}

func (f *fakeAPI) onText(key, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[key] = fakeRoute{status: http.StatusOK, body: body, contentType: "text/plain"}
}

func (f *fakeAPI) callsTo(key string) []fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeCall
	for _, c := range f.calls {
		if c.Method+" "+c.Path == key {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeAPI) allCalls() []fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeCall(nil), f.calls...)
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.calls = append(f.calls, fakeCall{
		Method:      r.Method,
		Path:        r.URL.Path,
		Query:       r.URL.Query(),
		Accept:      r.Header.Get("Accept"),
		ContentType: r.Header.Get("Content-Type"),
		Body:        string(body),
	})
	route, ok := f.routes[r.Method+" "+r.URL.Path]
	f.mu.Unlock()
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, `{"kind":"Status","status":"Failure","message":"no route for %s %s","code":404}`, r.Method, r.URL.Path)
		return
	}
	w.Header().Set("Content-Type", route.contentType)
	w.WriteHeader(route.status)
	io.WriteString(w, route.body)
}

type testApp struct {
	*app
	t      *testing.T
	mu     sync.Mutex
	events []any
}

// newTestApp returns an app whose kubeconfig has the contexts "test"
// (current, namespace media) and "other", both pointing at api.
func newTestApp(t *testing.T, api http.Handler) *testApp {
	t.Helper()
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	kubeconfig := filepath.Join(dir, "config")
	content := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: test
clusters:
- name: lab
  cluster:
    server: %s
users:
- name: admin
  user:
    token: secret
contexts:
- name: test
  context:
    cluster: lab
    user: admin
    namespace: media
- name: other
  context:
    cluster: lab
    user: admin
`, server.URL)
	if err := os.WriteFile(kubeconfig, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	ta := &testApp{t: t}
	ta.app = newApp(kubeconfig, filepath.Join(dir, "state.json"))
	// No key: the briefing is off unless a test sets one.
	ta.app.brief.dir = filepath.Join(dir, "brief")
	ta.app.brief.keyFile = filepath.Join(dir, "no-key")
	ta.app.emit = func(v any) error {
		ta.mu.Lock()
		defer ta.mu.Unlock()
		ta.events = append(ta.events, v)
		return nil
	}
	return ta
}

// do serves one request and returns the events it produced.
func (ta *testApp) do(r request) []any {
	ta.t.Helper()
	ta.mu.Lock()
	ta.events = nil
	ta.mu.Unlock()
	ta.app.serve(context.Background(), r)
	ta.mu.Lock()
	defer ta.mu.Unlock()
	return append([]any(nil), ta.events...)
}

// one serves a request that must produce exactly one event of type T.
func one[T any](ta *testApp, r request) T {
	ta.t.Helper()
	events := ta.do(r)
	if len(events) != 1 {
		ta.t.Fatalf("got %d events, want 1: %+v", len(events), events)
	}
	ev, ok := events[0].(T)
	if !ok {
		ta.t.Fatalf("got event %+v, want a %T", events[0], ev)
	}
	return ev
}

// docLines serves a "get" request and returns the joined document.
func docLines(ta *testApp, r request) (docEvent, []string) {
	ta.t.Helper()
	events := ta.do(r)
	if len(events) == 0 {
		ta.t.Fatal("no events")
	}
	var first docEvent
	var lines []string
	for i, e := range events {
		d, ok := e.(docEvent)
		if !ok {
			ta.t.Fatalf("got event %+v, want a doc slice", e)
		}
		if d.Seq != i {
			ta.t.Fatalf("slice %d has seq %d", i, d.Seq)
		}
		if d.Last != (i == len(events)-1) {
			ta.t.Fatalf("slice %d has last=%v", i, d.Last)
		}
		if i == 0 {
			first = d
		}
		lines = append(lines, d.Lines...)
	}
	return first, lines
}

var podsKind = kindRef{Version: "v1", Resource: "pods", Kind: "Pod", Namespaced: true}
var deploymentsKind = kindRef{Group: "apps", Version: "v1", Resource: "deployments", Kind: "Deployment", Namespaced: true}
