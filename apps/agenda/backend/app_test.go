package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// feedServer plays Google Calendar: it serves googleFeed with an ETag and
// answers 304 when asked with it.
func feedServer(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	hits := 0
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		switch r.URL.Path {
		case "/basic.ics":
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Type", "text/calendar")
			io.WriteString(w, googleFeed)
		case "/html":
			io.WriteString(w, "<!doctype html><title>Sign in</title>")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func newTestApp(t *testing.T) (*app, *store, *[]map[string]any, *sync.Mutex) {
	t.Helper()
	loc := paris(t)
	st := newStore(t.TempDir(), loc)
	p := newPairing(st, 0)
	p.lanAddr = func() string { return "127.0.0.1" }
	a := newApp(st, p, loc)
	var got []map[string]any
	var mu sync.Mutex
	a.emit = func(v any) error {
		b, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		return nil
	}
	return a, st, &got, &mu
}

func TestStoreAddSyncReload(t *testing.T) {
	srv, hits := feedServer(t)
	loc := paris(t)
	st := newStore(t.TempDir(), loc)
	c, err := st.check(t.Context(), "webcal://"+strings.TrimPrefix(srv.URL, "http://")+"/basic.ics")
	if err == nil {
		t.Fatal("webcal is rewritten to https, which the test server does not speak")
	}
	c, err = st.check(t.Context(), " "+srv.URL+"/basic.ics ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.check(t.Context(), srv.URL+"/html"); err == nil || !strings.Contains(err.Error(), "pas une adresse iCal") {
		t.Fatalf("html accepted: %v", err)
	}
	if _, err := st.check(t.Context(), srv.URL+"/gone"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("404: %v", err)
	}
	names, err := st.add([]candidate{c})
	if err != nil || len(names) != 1 || names[0] != "Perso" {
		t.Fatalf("add %v %v", names, err)
	}
	// Adding the same address again keeps one subscription.
	if _, err := st.add([]candidate{c}); err != nil || len(st.calendars()) != 1 {
		t.Fatalf("duplicate: %v %d", err, len(st.calendars()))
	}
	info, err := os.Stat(st.confPath())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("conf mode %v %v", info.Mode(), err)
	}

	before := *hits
	st.syncAll(t.Context())
	cal := st.calendars()[0]
	if *hits != before+1 || cal.meta.Error != "" || cal.count != 6 {
		t.Fatalf("sync: hits %d meta %+v count %d", *hits-before, cal.meta, cal.count)
	}

	// A new process reads everything back from the disk, offline.
	again := newStore(st.home, loc)
	if err := again.load(); err != nil {
		t.Fatal(err)
	}
	cals := again.calendars()
	if len(cals) != 1 || cals[0].name != "Perso" || cals[0].ix == nil || cals[0].meta.ETag != `"v1"` {
		t.Fatalf("reloaded %+v", cals)
	}

	// Server gone: the cached copy stays, the error is kept for display.
	srv.Close()
	again.syncAll(t.Context())
	cals = again.calendars()
	if cals[0].ix == nil || cals[0].meta.Error == "" {
		t.Fatalf("offline %+v", cals[0].meta)
	}

	if err := again.setHidden(cals[0].conf.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := again.remove(cals[0].conf.ID); err != nil || len(again.calendars()) != 0 {
		t.Fatal("remove", err)
	}
	if _, err := os.Stat(filepath.Join(st.home, "cache", cals[0].conf.ID+".ics")); !os.IsNotExist(err) {
		t.Fatal("cache left behind")
	}
}

func TestPairingPage(t *testing.T) {
	srv, _ := feedServer(t)
	a, st, got, mu := newTestApp(t)
	a.handle([]byte(`{"op":"pair","req":3}`))
	mu.Lock()
	ev := (*got)[len(*got)-1]
	mu.Unlock()
	link, _ := ev["url"].(string)
	if ev["ev"] != "pair" || !strings.HasPrefix(link, "http://127.0.0.1:") {
		t.Fatalf("pair event %v", ev)
	}
	defer a.pair.stop()
	// The test asked for port 0; read the real one from the listener.
	a.pair.mu.Lock()
	code := a.pair.code
	a.pair.mu.Unlock()
	base := link[:strings.Index(link, "/p/")]

	resp, err := http.Get(base + "/p/wrong")
	if err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong code: %v %v", resp.Status, err)
	}
	resp, err = http.Get(base + "/p/" + code)
	body, _ := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 || !strings.Contains(string(body), "adresse secrète au format iCal") {
		t.Fatalf("page: %v %s", err, body)
	}

	resp, err = http.PostForm(base+"/p/"+code, url.Values{"urls": {srv.URL + "/html\n" + srv.URL + "/basic.ics"}})
	body, _ = io.ReadAll(resp.Body)
	if err != nil || !strings.Contains(string(body), "Ajouté sur la tablette") || !strings.Contains(string(body), "Perso") || !strings.Contains(string(body), "pas une adresse iCal") {
		t.Fatalf("post: %v %s", err, body)
	}
	if len(st.calendars()) != 1 {
		t.Fatal("not subscribed")
	}
	mu.Lock()
	var paired bool
	for _, e := range *got {
		if e["ev"] == "paired" {
			paired = true
		}
	}
	mu.Unlock()
	if !paired {
		t.Fatal("frontend not told")
	}

	// Ten refused submissions close the link.
	for i := 0; i < maxPairTries; i++ {
		http.PostForm(base+"/p/"+code, url.Values{"urls": {srv.URL + "/html"}})
	}
	resp, _ = http.Get(base + "/p/" + code)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("still open after refusals: %s", resp.Status)
	}
}

func TestProtocol(t *testing.T) {
	srv, _ := feedServer(t)
	a, st, _, _ := newTestApp(t)
	c, _ := st.check(t.Context(), srv.URL+"/basic.ics")
	if _, err := st.add([]candidate{c}); err != nil {
		t.Fatal(err)
	}
	backend, peer := socketPair(t)
	a.emit = func(v any) error {
		body, err := encodeEvent(v)
		if err != nil {
			return err
		}
		return backend.send(msgApp, body)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			typ, body, err := backend.recv()
			if err != nil || typ == msgTerminate {
				return
			}
			switch typ {
			case msgNewCoordinator:
				a.connected()
			case msgApp:
				a.handle(body)
			}
		}
	}()
	read := func() map[string]any {
		t.Helper()
		buf := make([]byte, 200<<10)
		n, err := syscall.Read(peer, buf)
		if err != nil || n != headerSize {
			t.Fatalf("header %d %v", n, err)
		}
		n, err = syscall.Read(peer, buf)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(buf[:n], &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	if ev := read(); ev["ev"] != "ready" {
		t.Fatalf("first %v", ev)
	}
	// Synced just now by add(): no download on connect.
	sendLikeAppLoad(t, peer, msgApp, `{"op":"state","req":1}`)
	ev := read()
	cals := ev["cals"].([]any)
	if ev["ev"] != "state" || len(cals) != 1 || cals[0].(map[string]any)["name"] != "Perso" {
		t.Fatalf("state %v", ev)
	}
	sendLikeAppLoad(t, peer, msgApp, `{"op":"range","req":2,"from":"2026-10-12","days":7}`)
	ev = read()
	days := ev["days"].([]any)
	first := days[0].(map[string]any)["i"].([]any)[0].(map[string]any)
	if ev["req"].(float64) != 2 || len(days) != 7 || first["t"] != "Point d, équipe" || first["s"] != "09:30" {
		t.Fatalf("range %v", ev)
	}
	sendLikeAppLoad(t, peer, msgApp, `{"op":"detail","req":3,"k":"`+first["k"].(string)+`"}`)
	ev = read()
	if ev["ev"] != "detail" || ev["detail"].(map[string]any)["loc"] != "Salle 2" {
		t.Fatalf("detail %v", ev)
	}
	sendLikeAppLoad(t, peer, msgApp, `{"op":"detail","req":4,"k":"nope"}`)
	if ev = read(); ev["ev"] != "error" {
		t.Fatalf("unknown key %v", ev)
	}
	sendLikeAppLoad(t, peer, msgTerminate, "")
	<-done
	a.disconnected()
}

func TestBackendNeverExits(t *testing.T) {
	for name, script := range map[string]func(t *testing.T, peer int){
		"frontend left": func(t *testing.T, peer int) {
			sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
			drain(t, peer)
			sendLikeAppLoad(t, peer, msgLostCoordinator, "0")
		},
		"terminate message": func(t *testing.T, peer int) {
			sendLikeAppLoad(t, peer, msgTerminate, "")
		},
		"socket closed": func(t *testing.T, peer int) {
			syscall.Shutdown(peer, syscall.SHUT_RDWR)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, _, _, _ := newTestApp(t)
			c, peer := socketPair(t)
			done := make(chan struct{})
			go func() { serveConn(a, c); close(done) }()
			script(t, peer)
			select {
			case <-done:
				t.Fatal("backend returned")
			case <-time.After(300 * time.Millisecond):
			}
		})
	}
}

// drain reads the "ready" event the backend sends to a new frontend.
func drain(t *testing.T, peer int) {
	t.Helper()
	buf := make([]byte, 64<<10)
	for i := 0; i < 2; i++ {
		if _, err := syscall.Read(peer, buf); err != nil {
			t.Fatal(err)
		}
	}
}
