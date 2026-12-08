package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// No test may reach Spotify: the token endpoint points nowhere unless a
// test sets its fake.
func TestMain(m *testing.M) {
	tokenURL = "http://127.0.0.1:1/token"
	os.Exit(m.Run())
}

type call struct {
	Method string
	Path   string
	Query  string
	Body   string
}

// fake plays the Spotify Web API, its token endpoint, MusicBrainz and
// ListenBrainz on one local server. Handlers are keyed "METHOD /path".
type fake struct {
	t   *testing.T
	srv *httptest.Server
	mu  sync.Mutex
	// Calls received, in order.
	calls    []call
	handlers map[string]http.HandlerFunc
	refresh  int
}

func newFake(t *testing.T) *fake {
	f := &fake{t: t, handlers: map[string]http.HandlerFunc{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	tokenURL = f.srv.URL + "/token"
	t.Cleanup(func() { tokenURL = "http://127.0.0.1:1/token" })
	f.on("POST /token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.refresh++
		n := f.refresh
		f.mu.Unlock()
		fmt.Fprintf(w, `{"access_token":"fresh-%d","refresh_token":"rotated-%d","expires_in":3600}`, n, n)
	})
	return f
}

func (f *fake) on(key string, h http.HandlerFunc) { f.handlers[key] = h }

func (f *fake) json(key string, body string) {
	f.on(key, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	})
}

func (f *fake) status(key string, code int) {
	f.on(key, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) })
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	f.mu.Lock()
	f.calls = append(f.calls, call{r.Method, r.URL.Path, r.URL.RawQuery, string(body)})
	f.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/v1/") && r.Header.Get("Authorization") == "" {
		f.t.Errorf("%s %s without a token", r.Method, r.URL.Path)
	}
	h := f.handlers[r.Method+" "+r.URL.Path]
	if h == nil {
		f.t.Logf("unhandled %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
		return
	}
	h(w, r)
}

func (f *fake) called(method, path string) []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []call
	for _, c := range f.calls {
		if c.Method == method && c.Path == path {
			out = append(out, c)
		}
	}
	return out
}

func (f *fake) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c.Path, prefix) {
			n++
		}
	}
	return n
}

// pairedHome writes a valid token in a fresh data directory.
func pairedHome(t *testing.T, expires time.Time) string {
	t.Helper()
	home := t.TempDir()
	if err := writeToken(filepath.Join(home, "token.json"), &token{Access: "old", Refresh: "r0", ExpiresAt: expires}); err != nil {
		t.Fatal(err)
	}
	return home
}

type recorder struct {
	mu  sync.Mutex
	evs []map[string]any
}

func (r *recorder) emit(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	r.mu.Lock()
	r.evs = append(r.evs, m)
	r.mu.Unlock()
	return nil
}

// wait returns the first event of kind ev with request number req,
// waiting up to 5 s.
func (r *recorder) wait(t *testing.T, ev string, req int) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		for _, e := range r.evs {
			if e["ev"] == ev && int(e["req"].(float64)) == req {
				r.mu.Unlock()
				return e
			}
		}
		r.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t.Fatalf("no %s event for request %d; got %v", ev, req, r.evs)
	return nil
}

func testApp(t *testing.T, f *fake, home string) (*app, *recorder) {
	t.Helper()
	hc := &http.Client{Timeout: 5 * time.Second}
	sp := newClient(f.srv.URL+"/v1", hc, newTokenStore(filepath.Join(home, "token.json"), hc))
	d := newDiscoverer(sp, hc, home)
	d.mb, d.lb = f.srv.URL+"/mb", f.srv.URL+"/lb"
	d.mbGap, d.retryWait = 0, 0
	a := newApp(sp, d)
	a.settle = 0
	rec := &recorder{}
	a.emit = rec.emit
	return a, rec
}

func (a *app) do(op string, req int, fields map[string]any) {
	m := map[string]any{"op": op, "req": req}
	for k, v := range fields {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	a.handle(b)
}
