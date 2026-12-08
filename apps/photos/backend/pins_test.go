package main

import (
	"encoding/json"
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

const (
	albumID = "bbbbbbbb-0000-0000-0000-00000000000a"
	otherID = "bbbbbbbb-0000-0000-0000-00000000000b"
)

func asset(n string) string { return "aaaaaaaa-0000-0000-0000-00000000000" + n }

// albumImmich is an Immich with one album whose photos the test changes.
// It fails the test on any request that could write.
type albumImmich struct {
	*httptest.Server
	mu     sync.Mutex
	assets []string
	// status, when set, answers every API call with it.
	status int
	images int
}

func newAlbumImmich(t *testing.T, assets ...string) *albumImmich {
	t.Helper()
	f := &albumImmich{assets: assets}
	photo := testJPEG(t, 400, 300)
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("write to Immich: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		f.mu.Lock()
		ids := append([]string(nil), f.assets...)
		status := f.status
		f.mu.Unlock()
		if status == http.StatusFound {
			http.Redirect(w, r, "http://portal.example/login", status)
			return
		}
		if status != 0 {
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]string{"message": "nope"})
			return
		}
		p := r.URL.Path
		switch {
		case p == "/api/timeline/buckets":
			if r.URL.Query().Get("albumId") != albumID || len(ids) == 0 {
				json.NewEncoder(w).Encode([]any{})
				return
			}
			json.NewEncoder(w).Encode([]map[string]any{{"timeBucket": "2026-11-01", "count": len(ids)}})
		case p == "/api/timeline/bucket":
			dates := make([]string, len(ids))
			for i := range dates {
				dates[i] = "2026-11-03T10:00:00.000Z"
			}
			json.NewEncoder(w).Encode(map[string]any{"id": ids, "isImage": make([]bool, len(ids)), "fileCreatedAt": dates})
		case p == "/api/albums":
			if r.URL.Query().Get("shared") == "true" {
				json.NewEncoder(w).Encode([]any{})
				return
			}
			json.NewEncoder(w).Encode([]map[string]any{
				{"id": albumID, "albumName": "Plane", "assetCount": len(ids), "albumThumbnailAssetId": asset("9")},
				{"id": otherID, "albumName": "Other", "assetCount": 5},
			})
		case strings.HasSuffix(p, "/thumbnail"):
			f.mu.Lock()
			f.images++
			f.mu.Unlock()
			if strings.Contains(p, asset("7")) {
				w.Write([]byte("not an image"))
				return
			}
			w.Write(photo)
		case strings.HasPrefix(p, "/api/assets/"):
			json.NewEncoder(w).Encode(map[string]any{"originalFileName": "IMG.JPG", "type": "IMAGE", "localDateTime": "2026-11-03T10:00:00.000Z"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *albumImmich) set(status int, assets ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = status
	if assets != nil {
		f.assets = assets
	}
}

func (f *albumImmich) imageCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.images
}

var testSizes = pinSizes{Cell: 64, ViewW: 200, ViewH: 300, Cover: 50}

// pinServer is a paired companion with its prefetch running.
func pinServer(t *testing.T, f *albumImmich) (*server, *httptest.Server) {
	t.Helper()
	idleGap = 50 * time.Millisecond
	retryDelay = time.Hour
	s, ts := newTestServer(t)
	if err := s.saveCredentials(credentials{Server: f.URL, APIKey: testKey, User: "Ada"}); err != nil {
		t.Fatal(err)
	}
	go s.prefetchLoop()
	return s, ts
}

func pinAction(t *testing.T, ts *httptest.Server, body map[string]any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/local/pins", strings.NewReader(string(raw)))
	req.Header.Set(localHeader, "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%v: %d %s", body, resp.StatusCode, out)
	}
	return decodeBody(t, out)
}

func pinOf(t *testing.T, s *server, key string) pinStatus {
	t.Helper()
	for _, p := range s.pins.status()["pins"].([]pinStatus) {
		if p.Key == key {
			return p
		}
	}
	t.Fatalf("%s is not pinned", key)
	return pinStatus{}
}

// waitState waits until the pin reaches one of the states.
func waitState(t *testing.T, s *server, key string, states ...string) pinStatus {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		p := pinOf(t, s, key)
		for _, st := range states {
			if p.State == st {
				return p
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s stays %s (%s), want %v", key, p.State, p.Error, states)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func pinAlbum(t *testing.T, ts *httptest.Server) {
	pinAction(t, ts, map[string]any{"action": "pin", "kind": "album", "id": albumID, "title": "Plane", "cover": asset("9"), "sizes": testSizes})
}

func TestPinnedAlbumOpensOffline(t *testing.T) {
	f := newAlbumImmich(t, asset("1"), asset("2"), asset("3"))
	s, ts := pinServer(t, f)
	pinAlbum(t, ts)
	p := waitState(t, s, "album:"+albumID, pinDone)
	if p.Count != 3 || p.Thumbs != 3 || p.Done != 3 || p.Bytes == 0 || p.Synced == "" {
		t.Fatalf("pinned %+v", p)
	}

	// Everything the album needs answers without Immich.
	f.set(http.StatusServiceUnavailable)
	for _, path := range []string{"/local/albums", "/local/months?album=" + albumID,
		"/local/bucket?b=2026-11-01&album=" + albumID, "/local/info?id=" + asset("2")} {
		resp, body := get(t, ts.URL+path, true)
		if resp.StatusCode != http.StatusOK || decodeBody(t, body)["offline"] != true {
			t.Fatalf("%s offline: %d %s", path, resp.StatusCode, body)
		}
	}
	for _, path := range []string{"/img/thumb/" + asset("3") + "?w=64&h=64", "/img/view/" + asset("3") + "?w=200&h=300",
		"/img/thumb/" + asset("9") + "?w=50&h=50"} {
		if resp, body := get(t, ts.URL+path, false); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s offline: %d %s", path, resp.StatusCode, body)
		} else {
			decodePNG(t, body)
		}
	}
	// What was never pinned is not there.
	if resp, _ := get(t, ts.URL+"/local/months?album="+otherID, true); resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("unpinned album offline: %d", resp.StatusCode)
	}
	if resp, _ := get(t, ts.URL+"/img/view/"+asset("3")+"?w=400&h=300", false); resp.StatusCode == http.StatusOK {
		t.Fatal("an image at another size came from nowhere")
	}
	// The pinned files are apart from the LRU cache, which stays empty.
	if entries, _ := os.ReadDir(s.cache.dir); len(entries) != 0 {
		t.Fatalf("prefetch wrote to the LRU cache: %v", entries)
	}
}

func TestCaptivePortalServesThePinnedCopy(t *testing.T) {
	f := newAlbumImmich(t, asset("1"))
	s, ts := pinServer(t, f)
	pinAlbum(t, ts)
	waitState(t, s, "album:"+albumID, pinDone)
	f.set(http.StatusFound)
	resp, body := get(t, ts.URL+"/local/months?album="+albumID, true)
	if resp.StatusCode != http.StatusOK || decodeBody(t, body)["offline"] != true {
		t.Fatalf("behind a portal: %d %s", resp.StatusCode, body)
	}
}

func TestSimulatedOfflineFlag(t *testing.T) {
	f := newAlbumImmich(t, asset("1"))
	s, ts := pinServer(t, f)
	pinAlbum(t, ts)
	waitState(t, s, "album:"+albumID, pinDone)
	if err := os.WriteFile(s.simulateFlag(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	resp, body := get(t, ts.URL+"/local/months?album="+albumID, true)
	if resp.StatusCode != http.StatusOK || decodeBody(t, body)["offline"] != true {
		t.Fatalf("simulated offline: %d %s", resp.StatusCode, body)
	}
	if st := decodeBody(t, func() []byte { _, b := get(t, ts.URL+"/local/pins", true); return b }()); st["simulated"] != true {
		t.Fatalf("simulation not reported: %v", st)
	}
	// A flag left behind for more than an hour is ignored.
	old := time.Now().Add(-2 * time.Hour)
	os.Chtimes(s.simulateFlag(), old, old)
	if s.simulatingOffline() {
		t.Fatal("stale flag still simulates")
	}
}

func TestResyncAddsNewAndDropsDeletedPhotos(t *testing.T) {
	f := newAlbumImmich(t, asset("1"), asset("2"))
	s, ts := pinServer(t, f)
	pinAlbum(t, ts)
	waitState(t, s, "album:"+albumID, pinDone)
	gone, _ := newImagePlan("view", asset("1"), testSizes.ViewW, testSizes.ViewH, 1, .5, .5)
	if !s.pins.hasImage(gone.key) {
		t.Fatal("photo 1 not stored")
	}

	f.set(0, asset("2"), asset("4"))
	// Opened again moments later: no new check unless forced.
	if s.pins.sync("album:"+albumID, testSizes, false) {
		t.Fatal("synced again within minResync")
	}
	pinAction(t, ts, map[string]any{"action": "sync", "kind": "album", "id": albumID, "sizes": testSizes, "force": true})
	p := waitState(t, s, "album:"+albumID, pinDone)
	if p.Count != 2 || p.Done != 2 {
		t.Fatalf("after resync %+v", p)
	}
	if s.pins.hasImage(gone.key) || s.pins.hasAnswer(infoAnswerKey(asset("1"))) {
		t.Fatal("deleted photo kept")
	}
	added, _ := newImagePlan("view", asset("4"), testSizes.ViewW, testSizes.ViewH, 1, .5, .5)
	if !s.pins.hasImage(added.key) {
		t.Fatal("new photo not stored")
	}
	// New sizes (another layout) render every image again.
	bigger := testSizes
	bigger.Cell = 80
	if !s.pins.sync("album:"+albumID, bigger, false) {
		t.Fatal("new sizes did not trigger a sync")
	}
	waitState(t, s, "album:"+albumID, pinDone)
	thumb, _ := newImagePlan("thumb", asset("4"), 80, 80, 1, .5, .5)
	old, _ := newImagePlan("thumb", asset("4"), 64, 64, 1, .5, .5)
	if !s.pins.hasImage(thumb.key) || s.pins.hasImage(old.key) {
		t.Fatal("thumbnails not re-rendered at the new size")
	}
}

func TestEmptiedOrDeletedAlbumKeepsTheCopy(t *testing.T) {
	f := newAlbumImmich(t, asset("1"))
	s, ts := pinServer(t, f)
	pinAlbum(t, ts)
	waitState(t, s, "album:"+albumID, pinDone)
	before := s.pins.total

	f.set(0, []string{}...)
	f.mu.Lock()
	f.assets = nil
	f.mu.Unlock()
	pinAction(t, ts, map[string]any{"action": "sync", "kind": "album", "id": albumID, "force": true})
	p := waitState(t, s, "album:"+albumID, pinError)
	if p.Count != 1 || s.pins.total != before {
		t.Fatalf("emptied album: %+v, %d bytes, was %d", p, s.pins.total, before)
	}

	f.set(http.StatusBadRequest)
	pinAction(t, ts, map[string]any{"action": "sync", "kind": "album", "id": albumID, "force": true})
	p = waitState(t, s, "album:"+albumID, pinError)
	if p.Count != 1 || s.pins.total != before {
		t.Fatalf("deleted album: %+v", p)
	}
}

func TestPinCapAndFreeSpaceStopThePrefetch(t *testing.T) {
	f := newAlbumImmich(t, asset("1"), asset("2"), asset("3"), asset("4"))
	s, ts := pinServer(t, f)
	s.pins.cap = 6 << 10
	pinAlbum(t, ts)
	p := waitState(t, s, "album:"+albumID, pinFull)
	if s.pins.total > s.pins.cap || p.Done == 4 || p.Error != "limite hors ligne de 0 Mo atteinte" {
		t.Fatalf("cap passed: %d > %d, %+v", s.pins.total, s.pins.cap, p)
	}
	// Under the free space floor nothing more is written, and the user is
	// told why.
	s.pins.cap = 50 << 20
	floor := minFree
	t.Cleanup(func() { minFree = floor })
	minFree = 1 << 62
	pinAction(t, ts, map[string]any{"action": "sync", "kind": "album", "id": albumID, "force": true})
	if p := waitState(t, s, "album:"+albumID, pinFull); !strings.HasPrefix(p.Error, "moins de ") {
		t.Fatalf("disk floor: %+v", p)
	}
	minFree = 0
	pinAction(t, ts, map[string]any{"action": "pin", "kind": "album", "id": otherID, "title": "Other", "sizes": testSizes})
	waitState(t, s, "album:"+otherID, pinDone, pinError)
	pinAction(t, ts, map[string]any{"action": "remove", "kind": "album", "id": otherID})
	waitState(t, s, "album:"+albumID, pinDone)
}

func TestPrefetchWaitsForTheUser(t *testing.T) {
	f := newAlbumImmich(t, asset("1"), asset("2"))
	s, ts := pinServer(t, f)
	s.activity.begin()
	pinAlbum(t, ts)
	time.Sleep(400 * time.Millisecond)
	if n := f.imageCalls(); n != 0 {
		t.Fatalf("%d images fetched while the user waited", n)
	}
	s.activity.end()
	waitState(t, s, "album:"+albumID, pinDone)
}

func TestPauseResumeAndRemove(t *testing.T) {
	f := newAlbumImmich(t, asset("1"), asset("2"))
	s, ts := pinServer(t, f)
	pinAction(t, ts, map[string]any{"action": "pause"})
	pinAlbum(t, ts)
	time.Sleep(300 * time.Millisecond)
	if p := pinOf(t, s, "album:"+albumID); p.State != pinQueued || f.imageCalls() != 0 {
		t.Fatalf("paused but %+v, %d images", p, f.imageCalls())
	}
	out := pinAction(t, ts, map[string]any{"action": "resume"})
	if out["paused"] != false {
		t.Fatalf("resume: %v", out)
	}
	waitState(t, s, "album:"+albumID, pinDone)

	pinAction(t, ts, map[string]any{"action": "remove", "kind": "album", "id": albumID})
	if len(s.pins.status()["pins"].([]pinStatus)) != 0 || s.pins.total != 0 {
		t.Fatalf("after removal: %v", s.pins.status())
	}
	if n, _ := filepath.Glob(filepath.Join(s.pins.dir, "img", "*", "*.png")); len(n) != 0 {
		t.Fatalf("images left: %v", n)
	}
}

func TestPinsSurviveARestartAndUnpairingDeletesThem(t *testing.T) {
	f := newAlbumImmich(t, asset("1"))
	s, ts := pinServer(t, f)
	pinAlbum(t, ts)
	waitState(t, s, "album:"+albumID, pinDone)

	again := newPinStore(s.pins.dir, s.pins.cap)
	if st := again.status(); len(st["pins"].([]pinStatus)) != 1 || st["total"].(int64) != s.pins.total {
		t.Fatalf("reloaded %v", st)
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/local/unpair", nil)
	req.Header.Set(localHeader, "1")
	if _, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.pins.dir); !os.IsNotExist(err) {
		t.Fatalf("pins kept after unpairing: %v", err)
	}
}

func TestPinRequestsAreChecked(t *testing.T) {
	f := newAlbumImmich(t)
	_, ts := pinServer(t, f)
	for _, body := range []string{
		`{"action":"pin","kind":"album","id":"../x","sizes":{"cell":64,"view_w":200,"view_h":300,"cover":50}}`,
		`{"action":"pin","kind":"timeline","id":"` + albumID + `","sizes":{"cell":64,"view_w":200,"view_h":300,"cover":50}}`,
		`{"action":"pin","kind":"album","id":"` + albumID + `","sizes":{"cell":0}}`,
		`{"action":"explode"}`,
	} {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/local/pins", strings.NewReader(body))
		req.Header.Set(localHeader, "1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", body, resp.StatusCode)
		}
	}
	// Without the frontend's header, nothing.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/local/pins", strings.NewReader(`{"action":"pause"}`))
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("pins without header: %v %v", resp, err)
	}
}

func TestUnreadablePhotoIsSkipped(t *testing.T) {
	f := newAlbumImmich(t, asset("1"), asset("7"), asset("2"))
	s, ts := pinServer(t, f)
	pinAlbum(t, ts)
	p := waitState(t, s, "album:"+albumID, pinDone)
	if p.Count != 3 || p.Done != 2 {
		t.Fatalf("with an unreadable photo: %+v", p)
	}
}

func TestAnswerFromImmichEndsTheOfflineWindow(t *testing.T) {
	f := newAlbumImmich(t, asset("1"))
	s, ts := pinServer(t, f)
	pinAlbum(t, ts)
	waitState(t, s, "album:"+albumID, pinDone)
	f.set(http.StatusServiceUnavailable)
	get(t, ts.URL+"/local/albums", true)
	if !s.recentlyOffline() {
		t.Fatal("failure not recorded")
	}
	// Pinned answers come from the tablet at once during the window...
	_, body := get(t, ts.URL+"/local/months?album="+albumID, true)
	if decodeBody(t, body)["offline"] != true {
		t.Fatalf("not served from the copy: %s", body)
	}
	f.set(0)
	// ...and the first answer from Immich ends it.
	_, body = get(t, ts.URL+"/local/people", true)
	if s.recentlyOffline() {
		t.Fatalf("still offline after %s", body)
	}
	_, body = get(t, ts.URL+"/local/months?album="+albumID, true)
	if decodeBody(t, body)["offline"] != false {
		t.Fatalf("pinned copy served while online: %s", body)
	}
}

func TestStorageBudgetDefaults(t *testing.T) {
	t.Setenv("PHOTOS_RM_PIN_CAP_MB", "")
	if pinCap() != 600<<20 {
		t.Fatalf("default cap %d", pinCap())
	}
	if minFree != 1536<<20 {
		t.Fatalf("free space floor %d", minFree)
	}
	if sizeLabel(600<<20) != "600 Mo" || sizeLabel(1536<<20) != "1,5 Go" {
		t.Fatalf("labels %q %q", sizeLabel(600<<20), sizeLabel(1536<<20))
	}
}

func TestPinRefusedWithoutRoom(t *testing.T) {
	f := newAlbumImmich(t, asset("1"))
	s, ts := pinServer(t, f)
	floor := minFree
	t.Cleanup(func() { minFree = floor })
	minFree = 1 << 62
	body := `{"action":"pin","kind":"album","id":"` + albumID + `","title":"Plane","sizes":{"cell":64,"view_w":200,"view_h":300,"cover":50}}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/local/pins", strings.NewReader(body))
	req.Header.Set(localHeader, "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusInsufficientStorage || !strings.Contains(string(raw), "libres sur la tablette") {
		t.Fatalf("pin without room: %d %s", resp.StatusCode, raw)
	}
	if len(s.pins.status()["pins"].([]pinStatus)) != 0 {
		t.Fatal("pinned anyway")
	}
	// The image cache does not grow under the floor either.
	if resp, _ := get(t, ts.URL+"/img/thumb/"+asset("1")+"?w=64&h=64", false); resp.StatusCode != http.StatusOK {
		t.Fatalf("image not served: %d", resp.StatusCode)
	}
	if entries, _ := os.ReadDir(s.cache.dir); len(entries) != 0 {
		t.Fatal("image cached under the free space floor")
	}
}
