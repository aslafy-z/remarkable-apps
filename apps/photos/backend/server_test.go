package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testKey = "test-key"

// fakeImmich answers the routes the companion uses, with the shapes of
// Immich 3.4 and the API key check.
func fakeImmich(t *testing.T, permissions []string) *httptest.Server {
	t.Helper()
	photo := testJPEG(t, 640, 480)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/api-keys/me", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"name": "reMarkable", "permissions": permissions})
	})
	mux.HandleFunc("/api/users/me", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"name": "Ada", "email": "ada@example.org"})
	})
	mux.HandleFunc("/api/timeline/buckets", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("albumId") == "" && r.URL.Query().Get("visibility") != "timeline" {
			t.Errorf("main timeline asked without visibility: %s", r.URL.RawQuery)
		}
		json.NewEncoder(w).Encode([]map[string]any{
			{"timeBucket": "2026-11-01", "count": 2},
			{"timeBucket": "2026-10-01", "count": 1},
		})
	})
	mux.HandleFunc("/api/timeline/bucket", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"id":               []string{"aaaaaaaa-0000-0000-0000-000000000001", "aaaaaaaa-0000-0000-0000-000000000002"},
			"isImage":          []bool{true, false},
			"isFavorite":       []bool{false, true},
			"fileCreatedAt":    []string{"2026-11-03T10:00:00.000Z", "2026-11-02T23:30:00.000Z"},
			"localOffsetHours": []float64{1, 2},
			"duration":         []any{nil, 12000},
		})
	})
	mux.HandleFunc("/api/albums", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("shared") == "true" {
			json.NewEncoder(w).Encode([]map[string]any{
				{"id": "bbbbbbbb-0000-0000-0000-000000000001", "albumName": "Holidays", "assetCount": 10, "updatedAt": "2026-01-01T00:00:00Z"},
				{"id": "bbbbbbbb-0000-0000-0000-000000000003", "albumName": "Shared", "assetCount": 3, "shared": true, "updatedAt": "2026-06-01T00:00:00Z"},
			})
			return
		}
		json.NewEncoder(w).Encode([]map[string]any{
			{"id": "bbbbbbbb-0000-0000-0000-000000000001", "albumName": "Holidays", "assetCount": 10, "updatedAt": "2026-01-01T00:00:00Z", "startDate": "2025-07-01T00:00:00Z"},
			{"id": "bbbbbbbb-0000-0000-0000-000000000002", "albumName": "Garden", "assetCount": 4, "lastModifiedAssetTimestamp": "2026-11-01T00:00:00Z"},
		})
	})
	mux.HandleFunc("/api/people", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"people": []map[string]any{
				{"id": "cccccccc-0000-0000-0000-000000000001", "name": ""},
				{"id": "cccccccc-0000-0000-0000-000000000002", "name": "Ada"},
				{"id": "cccccccc-0000-0000-0000-000000000003", "name": "Hidden", "isHidden": true},
			},
			"total": 3, "hidden": 1, "hasNextPage": false,
		})
	})
	mux.HandleFunc("/api/search/smart", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["query"] != "cat" {
			t.Errorf("smart search query %v", body["query"])
		}
		next := "2"
		json.NewEncoder(w).Encode(map[string]any{"assets": map[string]any{
			"items":    []map[string]any{{"id": "aaaaaaaa-0000-0000-0000-000000000009", "type": "VIDEO", "duration": 75000, "localDateTime": "2024-05-01T12:00:00.000Z"}},
			"nextPage": next,
		}, "albums": map[string]any{}})
	})
	mux.HandleFunc("/api/assets/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/thumbnail") {
			if r.URL.Query().Get("size") == "fullsize" {
				http.Error(w, "nope", http.StatusNotFound)
				return
			}
			w.Write(photo)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"originalFileName": "IMG_0001.JPG", "duration": nil, "localDateTime": "2024-05-01T12:00:00.000Z", "type": "IMAGE",
			"width": 4000, "height": 3000, "people": []map[string]any{{"name": "Ada"}, {"name": ""}},
			"exifInfo": map[string]any{"make": "Canon", "model": "Canon EOS R6", "fNumber": 2.8, "iso": 400, "exposureTime": "1/250", "focalLength": 35, "city": "Paris", "country": "France"},
		})
	})
	mux.HandleFunc("/api/people/", func(w http.ResponseWriter, r *http.Request) { w.Write(photo) })
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]any{"message": "Invalid API key"})
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func testJPEG(t *testing.T, w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(255 * x / w), uint8(255 * y / h), 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newTestServer(t *testing.T) (*server, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	s := newServer(filepath.Join(dir, "home"), filepath.Join(dir, "cache"), filepath.Join(dir, "pins"), 0)
	s.sleep.target = filepath.Join(dir, "suspended.png")
	ts := httptest.NewServer(s.routes())
	t.Cleanup(ts.Close)
	return s, ts
}

func get(t *testing.T, url string, local bool) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if local {
		req.Header.Set(localHeader, "1")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, body
}

func pair(t *testing.T, s *server, ts *httptest.Server, server, key string) (int, string) {
	t.Helper()
	resp, err := http.PostForm(ts.URL+"/p/"+s.currentNonce(), url.Values{"server": {server}, "key": {key}})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestLocalRoutesNeedHeader(t *testing.T) {
	_, ts := newTestServer(t)
	if resp, _ := get(t, ts.URL+"/local/state", false); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("state without header: %d", resp.StatusCode)
	}
	resp, body := get(t, ts.URL+"/local/state", true)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"paired":false`) {
		t.Fatalf("state: %d %s", resp.StatusCode, body)
	}
	if resp, _ := get(t, ts.URL+"/local/months", true); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("months before pairing: %d", resp.StatusCode)
	}
}

func TestPairingChecksKeyAndPermissions(t *testing.T) {
	restricted := fakeImmich(t, []string{"asset.read", "asset.view"})
	full := fakeImmich(t, []string{"asset.read", "asset.view", "album.read", "person.read", "user.read"})
	s, ts := newTestServer(t)

	if resp, _ := get(t, ts.URL+"/p/wrong", false); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("wrong nonce: %d", resp.StatusCode)
	}
	if code, body := pair(t, s, ts, full.URL, "bad"); code != http.StatusUnprocessableEntity || !strings.Contains(body, "refused") {
		t.Fatalf("bad key: %d %s", code, body)
	}
	if code, body := pair(t, s, ts, restricted.URL, testKey); code != http.StatusUnprocessableEntity || !strings.Contains(body, "album.read, person.read") {
		t.Fatalf("restricted key: %d %s", code, body)
	}
	nonce := s.currentNonce()
	if code, body := pair(t, s, ts, full.URL+"/api/", testKey); code != http.StatusOK || !strings.Contains(body, "Ada") {
		t.Fatalf("good key: %d %s", code, body)
	}
	if s.currentNonce() == nonce {
		t.Fatal("pairing link still valid after use")
	}
	c, ok := s.loadCredentials()
	if !ok || c.Server != full.URL || c.User != "Ada" {
		t.Fatalf("credentials %+v", c)
	}
	info, _ := os.Stat(s.credentialsPath())
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("credentials mode %v", info.Mode())
	}
}

func pairedServer(t *testing.T) (*server, *httptest.Server) {
	immich := fakeImmich(t, []string{"all"})
	s, ts := newTestServer(t)
	if err := s.saveCredentials(credentials{Server: immich.URL, APIKey: testKey, User: "Ada"}); err != nil {
		t.Fatal(err)
	}
	return s, ts
}

func decodeBody(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return out
}

func TestListings(t *testing.T) {
	_, ts := pairedServer(t)

	_, body := get(t, ts.URL+"/local/months", true)
	months := decodeBody(t, body)
	if months["total"].(float64) != 3 || len(months["months"].([]any)) != 2 {
		t.Fatalf("months %s", body)
	}

	_, body = get(t, ts.URL+"/local/bucket?b=2026-11-01", true)
	items := decodeBody(t, body)["items"].([]any)
	second := items[1].(map[string]any)
	if second["video"] != true || second["fav"] != true || second["length"] != "0:12" || second["date"] != "2026-11-03 01:30" {
		t.Fatalf("bucket %s", body)
	}

	_, body = get(t, ts.URL+"/local/albums", true)
	albums := decodeBody(t, body)["albums"].([]any)
	if len(albums) != 3 || albums[0].(map[string]any)["name"] != "Garden" {
		t.Fatalf("albums not merged or sorted: %s", body)
	}

	_, body = get(t, ts.URL+"/local/people", true)
	people := decodeBody(t, body)
	if len(people["people"].([]any)) != 2 || people["people"].([]any)[0].(map[string]any)["name"] != "Ada" {
		t.Fatalf("people %s", body)
	}

	_, body = get(t, ts.URL+"/local/search?q=cat&page=1", true)
	search := decodeBody(t, body)
	if search["more"] != true || len(search["items"].([]any)) != 1 || search["items"].([]any)[0].(map[string]any)["length"] != "1:15" {
		t.Fatalf("search %s", body)
	}

	_, body = get(t, ts.URL+"/local/info?id=aaaaaaaa-0000-0000-0000-000000000001", true)
	text := string(body)
	for _, want := range []string{"Canon EOS R6", "f/2.8", "ISO 400", "Paris, France", "4000 x 3000"} {
		if !strings.Contains(text, want) {
			t.Errorf("info lacks %q: %s", want, text)
		}
	}
	if resp, _ := get(t, ts.URL+"/local/info?id=../../x", true); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad id accepted: %d", resp.StatusCode)
	}
}

func decodePNG(t *testing.T, body []byte) *image.Gray {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("not a PNG: %v (%s)", err, body[:min(len(body), 200)])
	}
	switch m := img.(type) {
	case *image.Gray:
		return m
	case *image.Paletted:
		g := image.NewGray(m.Rect)
		for i, c := range m.Pix {
			g.Pix[i] = color.GrayModel.Convert(m.Palette[c]).(color.Gray).Y
		}
		return g
	}
	t.Fatalf("PNG is %T, not grey", img)
	return nil
}

func TestImagesAreDitheredAtTheAskedSize(t *testing.T) {
	s, ts := pairedServer(t)
	id := "aaaaaaaa-0000-0000-0000-000000000001"

	resp, body := get(t, ts.URL+"/img/thumb/"+id+"?w=191&h=191", false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("thumb %d %s", resp.StatusCode, body)
	}
	g := decodePNG(t, body)
	if g.Rect.Dx() != 191 || g.Rect.Dy() != 191 {
		t.Fatalf("thumb size %v", g.Rect)
	}
	for _, v := range g.Pix {
		if v%17 != 0 {
			t.Fatalf("grey %d is not one of the 16 levels", v)
		}
	}

	_, body = get(t, ts.URL+"/img/view/"+id+"?w=1204&h=1872", false)
	if g := decodePNG(t, body); g.Rect.Dx() != 1204 || g.Rect.Dy() != 903 {
		t.Fatalf("fitted size %v", g.Rect)
	}
	// Zoom falls back to the preview when there is no full-size image.
	_, body = get(t, ts.URL+"/img/view/"+id+"?w=1204&h=1872&z=2&cx=0&cy=0", false)
	if g := decodePNG(t, body); g.Rect.Dx() != 1204 {
		t.Fatalf("zoomed size %v", g.Rect)
	}
	_, body = get(t, ts.URL+"/img/person/cccccccc-0000-0000-0000-000000000002?w=120&h=120", false)
	decodePNG(t, body)

	// The second request is served from the disk cache.
	if _, ok := s.cache.get("thumb/" + id + "/fill/191x191"); !ok {
		t.Fatal("thumbnail not cached")
	}
	if resp, _ := get(t, ts.URL+"/img/thumb/nothex?w=1", false); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("bad id: %d", resp.StatusCode)
	}
}

func post(t *testing.T, url, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set(localHeader, "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, decodeBody(t, raw)
}

func TestSleepScreenIsReversible(t *testing.T) {
	s, ts := pairedServer(t)
	original := []byte("original sleep screen")
	if err := os.WriteFile(s.sleep.target, original, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := post(t, ts.URL+"/local/sleep", `{"action":"restore"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("restore without backup: %d", code)
	}
	code, out := post(t, ts.URL+"/local/sleep", `{"action":"set","id":"aaaaaaaa-0000-0000-0000-000000000001"}`)
	if code != http.StatusOK || out["sleep"].(map[string]any)["custom"] != true {
		t.Fatalf("set: %d %v", code, out)
	}
	raw, _ := os.ReadFile(s.sleep.target)
	if g := decodePNG(t, raw); g.Rect.Dx() != screenWidth || g.Rect.Dy() != screenHeight {
		t.Fatalf("sleep screen size %v", g.Rect)
	}
	// A second photo keeps the first backup, which is the original.
	post(t, ts.URL+"/local/sleep", `{"action":"set","id":"aaaaaaaa-0000-0000-0000-000000000002"}`)
	code, out = post(t, ts.URL+"/local/sleep", `{"action":"restore"}`)
	if code != http.StatusOK || out["sleep"].(map[string]any)["custom"] != false {
		t.Fatalf("restore: %d %v", code, out)
	}
	if raw, _ := os.ReadFile(s.sleep.target); !bytes.Equal(raw, original) {
		t.Fatalf("restored %q", raw)
	}
}
