package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const playerJSON = `{
  "device": {"id": "d1", "name": "Pixel", "type": "Smartphone", "is_active": true, "volume_percent": 40, "supports_volume": true},
  "shuffle_state": false, "repeat_state": "context", "progress_ms": 83400, "is_playing": true, "timestamp": 1,
  "context": {"type": "album", "uri": "spotify:album:al1"},
  "item": {"id": "t1", "name": "Get Lucky", "uri": "spotify:track:t1", "type": "track", "duration_ms": 248000,
    "artists": [{"id": "ar1", "name": "Daft Punk"}, {"id": "ar2", "name": "Pharrell Williams"}],
    "album": {"id": "al1", "name": "Random Access Memories", "images": [
      {"url": "https://i.scdn.co/image/640", "width": 640}, {"url": "https://i.scdn.co/image/300", "width": 300}, {"url": "https://i.scdn.co/image/64", "width": 64}]}}
}`

func TestHelloUnpaired(t *testing.T) {
	f := newFake(t)
	a, rec := testApp(t, f, t.TempDir())
	a.do("hello", 1, nil)
	ev := rec.wait(t, "hello", 1)
	if ev["paired"] != false {
		t.Fatalf("paired without a token: %v", ev)
	}
	if n := f.count("/v1/"); n != 0 {
		t.Errorf("%d API calls without a token", n)
	}
	a.do("player", 2, nil)
	if e := rec.wait(t, "error", 2); e["code"] != "unpaired" {
		t.Errorf("player without a token: %v", e)
	}
}

func TestHelloRefreshesAndRotates(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(-time.Hour))
	f.json("GET /v1/me", `{"id":"u1","display_name":"Zad"}`)
	a, rec := testApp(t, f, home)
	a.do("hello", 1, nil)
	ev := rec.wait(t, "hello", 1)
	if ev["paired"] != true || ev["user"] != "Zad" {
		t.Fatalf("hello: %v", ev)
	}
	b, _ := os.ReadFile(filepath.Join(home, "token.json"))
	var tok token
	_ = json.Unmarshal(b, &tok)
	if tok.Refresh != "rotated-1" || tok.Access != "fresh-1" {
		t.Errorf("rotated token not saved: %+v", tok)
	}
	if st, _ := os.Stat(filepath.Join(home, "token.json")); st.Mode().Perm() != 0o600 {
		t.Errorf("token mode %v", st.Mode())
	}
}

func TestUnauthorizedRetriesOnce(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.on("GET /v1/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer old" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		io.WriteString(w, `{"id":"u1"}`)
	})
	a, rec := testApp(t, f, home)
	a.do("hello", 1, nil)
	if ev := rec.wait(t, "hello", 1); ev["user"] != "u1" {
		t.Fatalf("hello: %v", ev)
	}
	if f.refresh != 1 || len(f.called("GET", "/v1/me")) != 2 {
		t.Errorf("refreshes %d, /me calls %d", f.refresh, len(f.called("GET", "/v1/me")))
	}
}

func TestRateLimit(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	n := 0
	f.on("GET /v1/me/player", func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, playerJSON)
	})
	f.on("GET /v1/me/player/devices", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	a, rec := testApp(t, f, home)
	a.do("player", 1, nil)
	if p := rec.wait(t, "player", 1)["p"].(map[string]any); p["title"] != "Get Lucky" {
		t.Errorf("after a short Retry-After: %v", p)
	}
	a.do("devices", 2, nil)
	e := rec.wait(t, "error", 2)
	if e["code"] != "ratelimit" || !strings.Contains(e["message"].(string), "120 s") {
		t.Errorf("long Retry-After: %v", e)
	}
}

func TestPlayerState(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/me/player", playerJSON)
	a, rec := testApp(t, f, home)
	a.do("player", 1, nil)
	p := rec.wait(t, "player", 1)["p"].(map[string]any)
	want := map[string]any{"title": "Get Lucky", "artist": "Daft Punk, Pharrell Williams", "album": "Random Access Memories",
		"cover": "https://i.scdn.co/image/300", "progress": 83.0, "duration": 248.0, "device": "Pixel", "volume": 40.0,
		"repeat": "context", "playing": true, "artistId": "ar1", "albumId": "al1", "ctx": "spotify:album:al1"}
	for k, v := range want {
		if p[k] != v {
			t.Errorf("%s: got %v, want %v", k, p[k], v)
		}
	}
	if q := f.called("GET", "/v1/me/player")[0].Query; q != "additional_types=episode" {
		t.Errorf("query %q", q)
	}

	f.status("GET /v1/me/player", http.StatusNoContent)
	a.do("player", 2, nil)
	if ev := rec.wait(t, "player", 2); ev["p"] != nil {
		t.Errorf("nothing playing: %v", ev)
	}
}

func TestCommands(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/me/player", playerJSON)
	for _, k := range []string{"PUT /v1/me/player/play", "PUT /v1/me/player/pause", "POST /v1/me/player/next", "POST /v1/me/player/previous",
		"PUT /v1/me/player/volume", "PUT /v1/me/player/shuffle", "PUT /v1/me/player/repeat", "PUT /v1/me/player", "POST /v1/me/player/queue", "PUT /v1/me/library"} {
		f.status(k, http.StatusNoContent)
	}
	a, rec := testApp(t, f, home)
	steps := []struct {
		op     string
		fields map[string]any
		method string
		path   string
		query  string
		body   string
	}{
		{"ctl", map[string]any{"act": "pause"}, "PUT", "/v1/me/player/pause", "", ""},
		{"ctl", map[string]any{"act": "play"}, "PUT", "/v1/me/player/play", "", ""},
		{"ctl", map[string]any{"act": "next"}, "POST", "/v1/me/player/next", "", ""},
		{"ctl", map[string]any{"act": "previous"}, "POST", "/v1/me/player/previous", "", ""},
		{"ctl", map[string]any{"act": "volume", "val": "130"}, "PUT", "/v1/me/player/volume", "volume_percent=100", ""},
		{"ctl", map[string]any{"act": "shuffle", "val": "true"}, "PUT", "/v1/me/player/shuffle", "state=true", ""},
		{"ctl", map[string]any{"act": "repeat", "val": "track"}, "PUT", "/v1/me/player/repeat", "state=track", ""},
		{"play", map[string]any{"ctx": "spotify:album:al1", "uri": "spotify:track:t2"}, "PUT", "/v1/me/player/play", "", `{"context_uri":"spotify:album:al1","offset":{"uri":"spotify:track:t2"}}`},
		{"play", map[string]any{"uri": "spotify:track:t3"}, "PUT", "/v1/me/player/play", "", `{"uris":["spotify:track:t3"]}`},
		{"transfer", map[string]any{"id": "d2"}, "PUT", "/v1/me/player", "", `{"device_ids":["d2"],"play":true}`},
	}
	for i, s := range steps {
		before := len(f.called(s.method, s.path))
		a.do(s.op, 10+i, s.fields)
		rec.wait(t, "player", 10+i)
		got := f.called(s.method, s.path)
		if len(got) != before+1 {
			t.Fatalf("%s %v: %d calls to %s %s", s.op, s.fields, len(got)-before, s.method, s.path)
		}
		c := got[len(got)-1]
		if c.Query != s.query || c.Body != s.body {
			t.Errorf("%s %v: query %q body %q", s.op, s.fields, c.Query, c.Body)
		}
	}
	a.do("enqueue", 30, map[string]any{"uri": "spotify:track:t9"})
	if ev := rec.wait(t, "done", 30); ev["message"] != "Ajouté à la file" {
		t.Errorf("enqueue: %v", ev)
	}
	if q := f.called("POST", "/v1/me/player/queue")[0].Query; q != "uri=spotify%3Atrack%3At9" {
		t.Errorf("queue query %q", q)
	}
	a.do("save", 31, map[string]any{"uri": "spotify:artist:ar9"})
	if ev := rec.wait(t, "done", 31); ev["message"] != "Artiste suivi" {
		t.Errorf("save: %v", ev)
	}
	if q := f.called("PUT", "/v1/me/library")[0].Query; q != "uris=spotify%3Aartist%3Aar9" {
		t.Errorf("library query %q", q)
	}
}

func TestCommandErrors(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.on("PUT /v1/me/player/pause", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":{"status":404,"message":"Player command failed: No active device found","reason":"NO_ACTIVE_DEVICE"}}`)
	})
	f.on("POST /v1/me/player/next", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"error":{"status":403,"message":"Player command failed: Premium required","reason":"PREMIUM_REQUIRED"}}`)
	})
	a, rec := testApp(t, f, home)
	a.do("ctl", 1, map[string]any{"act": "pause"})
	if e := rec.wait(t, "error", 1); e["code"] != "nodevice" || e["message"] != "Rien ne joue : ouvre Spotify sur le téléphone" {
		t.Errorf("no device: %v", e)
	}
	a.do("ctl", 2, map[string]any{"act": "next"})
	if e := rec.wait(t, "error", 2); e["code"] != "premium" {
		t.Errorf("premium: %v", e)
	}
}

func TestLibraryAndPlaylists(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/me", `{"id":"u1","display_name":"Zad"}`)
	f.json("GET /v1/me/playlists", `{"total":2,"items":[
	  {"id":"p1","name":"Mine","uri":"spotify:playlist:p1","owner":{"id":"u1","display_name":"Zad"},"items":{"total":12}},
	  {"id":"p2","name":"Daily Mix","uri":"spotify:playlist:p2","owner":{"id":"spotify","display_name":"Spotify"},"tracks":{"total":50}}]}`)
	f.json("GET /v1/me/tracks", `{"total":120,"items":[{"track":{"id":"t1","name":"One","uri":"spotify:track:t1","duration_ms":61000,"artists":[{"id":"a","name":"A"}],"album":{"id":"al","name":"Al"}}}]}`)
	f.json("GET /v1/playlists/p1/items", `{"total":1,"items":[{"item":{"id":"t5","name":"Five","uri":"spotify:track:t5","duration_ms":1000,"artists":[{"id":"a","name":"A"}]}},{"item":{"name":"local","uri":"","is_local":true}}]}`)
	f.json("GET /v1/playlists/p2", `{"name":"Daily Mix 1","uri":"spotify:playlist:p2","owner":{"display_name":"Spotify"}}`)
	f.on("GET /v1/playlists/p2/items", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"error":{"status":403,"message":"Forbidden"}}`)
	})
	a, rec := testApp(t, f, home)

	a.do("library", 1, map[string]any{"kind": "playlists"})
	ev := rec.wait(t, "list", 1)
	rows := ev["rows"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["lk"] != nil || rows[1].(map[string]any)["lk"] != true {
		t.Errorf("playlists: %v", rows)
	}
	if rows[0].(map[string]any)["a"] != "12 titres" || rows[1].(map[string]any)["a"] != "50 titres" {
		t.Errorf("counts: %v", rows)
	}

	a.do("library", 2, map[string]any{"kind": "tracks"})
	ev = rec.wait(t, "list", 2)
	r0 := ev["rows"].([]any)[0].(map[string]any)
	if r0["ctx"] != "spotify:user:u1:collection" || r0["a"] != "1:01" || ev["next"] != 1.0 {
		t.Errorf("liked: %v", ev)
	}

	a.do("playlist", 3, map[string]any{"id": "p1"})
	ev = rec.wait(t, "list", 3)
	if rs := ev["rows"].([]any); len(rs) != 1 || rs[0].(map[string]any)["ctx"] != "spotify:playlist:p1" {
		t.Errorf("own playlist: %v", ev)
	}
	a.do("playlist", 4, map[string]any{"id": "p2"})
	ev = rec.wait(t, "list", 4)
	if ev["note"] != lockedNote || ev["ctx"] != "spotify:playlist:p2" || ev["title"] != "Daily Mix 1" || ev["sub"] != "Spotify" {
		t.Errorf("locked playlist: %v", ev)
	}
	if n := len(f.called("GET", "/v1/playlists/p1/tracks")); n != 0 {
		t.Errorf("removed endpoint called")
	}
}

func TestArtistPage(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/artists/ar1", `{"id":"ar1","name":"Daft Punk","uri":"spotify:artist:ar1","genres":["french house","electro"]}`)
	f.on("GET /v1/artists/ar1/albums", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "10" {
			t.Errorf("albums limit %s", r.URL.Query().Get("limit"))
		}
		if r.URL.Query().Get("offset") == "0" {
			io.WriteString(w, `{"total":12,"next":"x","items":[`+strings.Repeat(`{"id":"al","name":"Discovery","release_date":"2001-03-12","artists":[{"id":"ar1","name":"Daft Punk"}]},`, 9)+`{"id":"al","name":"Homework","release_date":"1997"}]}`)
			return
		}
		io.WriteString(w, `{"total":12,"items":[{"id":"al2","name":"Alive"},{"id":"al3","name":"TRON"}]}`)
	})
	f.json("GET /mb/artist/", `{"artists":[{"id":"mb-dp","name":"Daft Punk","score":100}]}`)
	f.json("GET /lb/similar-artists/json", `[{"artist_mbid":"mb-j","name":"Justice","score":900},{"artist_mbid":"mb-x","name":"Nobody On Spotify","score":800}]`)
	f.on("GET /v1/search", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "Justice" {
			io.WriteString(w, `{"artists":{"items":[{"id":"ju","name":"Justice","uri":"spotify:artist:ju","genres":["electro"]}]}}`)
			return
		}
		io.WriteString(w, `{"artists":{"items":[{"id":"zz","name":"Someone Else"}]}}`)
	})
	a, rec := testApp(t, f, home)
	a.do("artist", 1, map[string]any{"id": "ar1"})
	ev := rec.wait(t, "list", 1)
	rows := ev["rows"].([]any)
	if ev["title"] != "Daft Punk" || ev["sub"] != "french house, electro" || len(rows) != 13 || ev["next"] != -1.0 {
		t.Fatalf("artist: %v rows %d", ev, len(rows))
	}
	if h := rows[0].(map[string]any); h["k"] != "head" || h["t"] != "Albums et singles (12)" {
		t.Errorf("head: %v", h)
	}
	if al := rows[1].(map[string]any); al["a"] != "2001" || al["k"] != "album" {
		t.Errorf("album row: %v", al)
	}
	sim := rec.wait(t, "similar", 1)
	srows := sim["rows"].([]any)
	if sim["key"] != "artist:ar1" || len(srows) != 2 || srows[1].(map[string]any)["t"] != "Justice" {
		t.Errorf("similar: %v", sim)
	}
	if ua := f.called("GET", "/mb/artist/"); len(ua) != 1 || !strings.Contains(ua[0].Query, "Daft+Punk") {
		t.Errorf("musicbrainz calls: %v", ua)
	}
}

func TestSearchLimitIsAtMostTen(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.on("GET /v1/search", func(w http.ResponseWriter, r *http.Request) {
		if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err != nil || l < 1 || l > 10 {
			t.Errorf("search limit %d", l)
		}
		io.WriteString(w, `{"artists":{"items":[]}}`)
	})
	a, _ := testApp(t, f, home)
	if _, err := a.disc.resolve(t.Context(), "m", "Name"); err != nil {
		t.Fatal(err)
	}
}
