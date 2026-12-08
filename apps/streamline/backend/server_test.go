package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// upstreamStub plays a Streamline server that knows one API key.
func upstreamStub(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/auth/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"email": "a@example.org", "role": "admin"})
		case "/api/v1/echo":
			_ = json.NewEncoder(w).Encode(map[string]string{"query": r.URL.RawQuery, "method": r.Method})
		case "/api/v1/away":
			http.Redirect(w, r, "http://elsewhere.invalid/", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func call(s *server, method, target, remote string, header map[string]string, form url.Values) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	req.RemoteAddr = remote
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux := http.NewServeMux()
	mux.HandleFunc("/local/state", s.local(s.handleState))
	mux.HandleFunc("/local/unpair", s.local(s.handleUnpair))
	mux.HandleFunc("/api/v1/", s.local(s.handleProxy))
	mux.HandleFunc("/p/", s.handlePair)
	mux.ServeHTTP(rec, req)
	return rec
}

const (
	loopback = "127.0.0.1:40000"
	lan      = "198.51.100.20:40000"
)

var frontend = map[string]string{localHeader: "1"}

func TestLocalEndpointsRefuseEveryoneButTheFrontend(t *testing.T) {
	s := newServer(t.TempDir(), 0)
	cases := []struct {
		name   string
		remote string
		header map[string]string
		want   int
	}{
		{"frontend", loopback, frontend, http.StatusOK},
		{"another device", lan, frontend, http.StatusForbidden},
		{"no marker header", loopback, nil, http.StatusForbidden},
		{"web page on the device", loopback, map[string]string{localHeader: "1", "Origin": "http://evil.example"}, http.StatusForbidden},
	}
	for _, c := range cases {
		if got := call(s, http.MethodGet, "/local/state", c.remote, c.header, nil).Code; got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestPairingStoresAVerifiedKeyAndRetiresTheLink(t *testing.T) {
	up := upstreamStub(t)
	defer up.Close()
	s := newServer(t.TempDir(), 0)
	nonce := s.currentNonce()

	if got := call(s, http.MethodGet, "/p/wrong", lan, nil, nil).Code; got != http.StatusNotFound {
		t.Fatalf("unknown link: got %d", got)
	}
	bad := call(s, http.MethodPost, "/p/"+nonce, lan, nil, url.Values{"server": {up.URL}, "key": {"bad"}})
	if bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("refused key: got %d", bad.Code)
	}
	if _, ok := s.loadCredentials(); ok {
		t.Fatal("a refused key was stored")
	}
	good := call(s, http.MethodPost, "/p/"+nonce, lan, nil, url.Values{"server": {up.URL + "/"}, "key": {" good "}})
	if good.Code != http.StatusOK {
		t.Fatalf("accepted key: got %d", good.Code)
	}
	creds, ok := s.loadCredentials()
	if !ok || creds.Server != up.URL || creds.APIKey != "good" || creds.Role != "admin" {
		t.Fatalf("stored credentials: %+v", creds)
	}
	if got := call(s, http.MethodGet, "/p/"+nonce, lan, nil, nil).Code; got != http.StatusNotFound {
		t.Fatalf("used link still opens: got %d", got)
	}
	if strings.Contains(good.Body.String(), "good") {
		t.Fatal("the success page echoes the key")
	}
}

func TestProxyAddsTheKeyAndFollowsNoRedirect(t *testing.T) {
	up := upstreamStub(t)
	defer up.Close()
	s := newServer(t.TempDir(), 0)

	if got := call(s, http.MethodGet, "/api/v1/echo", loopback, frontend, nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("unpaired: got %d", got)
	}
	if err := s.saveCredentials(credentials{Server: up.URL, APIKey: "good"}); err != nil {
		t.Fatal(err)
	}
	rec := call(s, http.MethodDelete, "/api/v1/echo?a=1&b=2", loopback, frontend, nil)
	var echo map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &echo); err != nil || echo["query"] != "a=1&b=2" || echo["method"] != http.MethodDelete {
		t.Fatalf("relayed call: %d %s", rec.Code, rec.Body.String())
	}
	if got := call(s, http.MethodGet, "/api/v1/away", loopback, frontend, nil).Code; got != http.StatusFound {
		t.Fatalf("redirect: got %d, want it handed back untouched", got)
	}
	if got := call(s, http.MethodGet, "/api/v1/echo", lan, frontend, nil).Code; got != http.StatusForbidden {
		t.Fatalf("relay from another device: got %d", got)
	}

	if got := call(s, http.MethodPost, "/local/unpair", loopback, frontend, nil).Code; got != http.StatusNoContent {
		t.Fatalf("unpair: got %d", got)
	}
	if _, ok := s.loadCredentials(); ok {
		t.Fatal("credentials survive unpair")
	}
}

func TestNormalizeServer(t *testing.T) {
	cases := map[string]string{
		"streamline.example.org":           "https://streamline.example.org",
		" https://streamline.example.org/": "https://streamline.example.org",
		"http://10.0.0.2:8080/base/":       "http://10.0.0.2:8080/base",
	}
	for in, want := range cases {
		if got, err := normalizeServer(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "ftp://example.org", "https://"} {
		if _, err := normalizeServer(in); err == nil {
			t.Errorf("%q: accepted", in)
		}
	}
}

func TestReadsFallBackToTheLastGoodAnswerOffline(t *testing.T) {
	up := upstreamStub(t)
	s := newServer(t.TempDir(), 8377)
	first := time.Unix(1_700_000_000, 0)
	s.now = func() time.Time { return first }
	if err := s.saveCredentials(credentials{Server: up.URL, APIKey: "good"}); err != nil {
		t.Fatal(err)
	}

	online := call(s, http.MethodGet, "/api/v1/echo?a=1", loopback, frontend, nil)
	var fresh map[string]any
	if err := json.Unmarshal(online.Body.Bytes(), &fresh); err != nil || online.Code != http.StatusOK {
		t.Fatalf("online: %d %s", online.Code, online.Body.String())
	}
	if fresh["query"] != "a=1" || fresh["offline"] != false || fresh["syncedAt"] != float64(first.Unix()) {
		t.Fatalf("online answer: %v", fresh)
	}
	if online.Header().Get(offlineHeader) != "false" {
		t.Fatalf("online header: %q", online.Header().Get(offlineHeader))
	}
	files, _ := filepath.Glob(filepath.Join(s.cacheRoot, "8377", "*.json"))
	if len(files) != 1 {
		t.Fatalf("cache files: %v", files)
	}

	up.Close()
	s.now = func() time.Time { return first.Add(time.Hour) }
	offline := call(s, http.MethodGet, "/api/v1/echo?a=1", loopback, frontend, nil)
	var stale map[string]any
	if err := json.Unmarshal(offline.Body.Bytes(), &stale); err != nil || offline.Code != http.StatusOK {
		t.Fatalf("offline: %d %s", offline.Code, offline.Body.String())
	}
	if stale["query"] != "a=1" || stale["offline"] != true || stale["syncedAt"] != float64(first.Unix()) {
		t.Fatalf("offline answer: %v", stale)
	}
	if offline.Header().Get(offlineHeader) != "true" || offline.Header().Get(syncedAtHeader) != "1700000000" {
		t.Fatalf("offline headers: %v", offline.Header())
	}

	if got := call(s, http.MethodGet, "/api/v1/echo?a=2", loopback, frontend, nil).Code; got != http.StatusBadGateway {
		t.Fatalf("uncached read offline: got %d", got)
	}
	if got := call(s, http.MethodPost, "/api/v1/echo?a=1", loopback, frontend, nil).Code; got != http.StatusBadGateway {
		t.Fatalf("write offline: got %d", got)
	}

	if got := call(s, http.MethodPost, "/local/unpair", loopback, frontend, nil).Code; got != http.StatusNoContent {
		t.Fatalf("unpair: got %d", got)
	}
	if _, err := os.Stat(s.cacheRoot); !os.IsNotExist(err) {
		t.Fatalf("cache survives unpair: %v", err)
	}
}

func TestWritesAreNotCached(t *testing.T) {
	up := upstreamStub(t)
	defer up.Close()
	s := newServer(t.TempDir(), 8378)
	if err := s.saveCredentials(credentials{Server: up.URL, APIKey: "good"}); err != nil {
		t.Fatal(err)
	}
	rec := call(s, http.MethodPost, "/api/v1/echo", loopback, frontend, nil)
	if rec.Code != http.StatusOK || rec.Header().Get(offlineHeader) != "" {
		t.Fatalf("write: %d %v", rec.Code, rec.Header())
	}
	if files, _ := filepath.Glob(filepath.Join(s.cacheRoot, "*", "*.json")); len(files) != 0 {
		t.Fatalf("cache files after a write: %v", files)
	}
}

func TestEachPortHasItsOwnCache(t *testing.T) {
	home := t.TempDir()
	a, b := newServer(home, 8377), newServer(home, 8378)
	if a.cacheFile("s", "/p") == b.cacheFile("s", "/p") {
		t.Fatal("two ports share a cache file")
	}
}
