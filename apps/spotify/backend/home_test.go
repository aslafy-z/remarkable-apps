package main

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHome(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/me", `{"id":"u1","display_name":"Zad"}`)
	f.json("GET /v1/me/player/recently-played", `{"items":[
	  {"track":{"id":"t1","album":{"id":"al1","name":"RAM","uri":"spotify:album:al1","images":[{"url":"https://i.scdn.co/al1","width":300}]}},"context":{"type":"album","uri":"spotify:album:al1"}},
	  {"track":{"id":"t2","album":{"id":"al1","uri":"spotify:album:al1"}},"context":{"type":"album","uri":"spotify:album:al1"}},
	  {"track":{"id":"t3","album":{"id":"al9","uri":"spotify:album:al9"}},"context":{"type":"playlist","uri":"spotify:playlist:p7"}},
	  {"track":{"id":"t4"},"context":{"type":"collection","uri":"spotify:user:u1:collection"}},
	  {"track":{"id":"t5"},"context":{"type":"artist","uri":"spotify:artist:ar5"}}]}`)
	f.json("GET /v1/playlists/p7", `{"id":"p7","name":"Mix","uri":"spotify:playlist:p7","owner":{"id":"other","display_name":"sam"},"images":[{"url":"https://i.scdn.co/p7","width":300}]}`)
	f.json("GET /v1/artists/ar5", `{"id":"ar5","name":"Air","uri":"spotify:artist:ar5"}`)
	f.json("GET /v1/me/top/artists", `{"items":[{"id":"ar1","name":"Daft Punk","uri":"spotify:artist:ar1"}]}`)
	f.json("GET /v1/me/playlists", `{"total":1,"items":[{"id":"p1","name":"Mine","uri":"spotify:playlist:p1","owner":{"id":"u1"},"items":{"total":3}}]}`)
	f.json("GET /v1/me/albums", `{"total":0,"items":[]}`)
	// Découvrir would start: nothing followed, no seeds beyond top.
	f.json("GET /v1/me/following", `{"artists":{"items":[]}}`)
	f.json("GET /mb/artist/", `{"artists":[]}`)
	a, rec := testApp(t, f, home)
	a.do("home", 1, nil)
	ev := rec.wait(t, "home", 1)
	var got []string
	for _, s := range ev["shortcuts"].([]any) {
		r := s.(map[string]any)
		got = append(got, r["k"].(string)+":"+r["t"].(string))
	}
	want := "album:RAM playlist:Mix liked:Titres likés artist:Air playlist:Mine"
	if strings.Join(got, " ") != want {
		t.Errorf("shortcuts %v, want %s", got, want)
	}
	shelves := ev["shelves"].([]any)
	if len(shelves) != 5 || shelves[1].(map[string]any)["title"] != "Découvertes pour toi" {
		t.Errorf("shelves %v", shelves)
	}
	if lk := ev["shortcuts"].([]any)[1].(map[string]any)["lk"]; lk != true {
		t.Errorf("someone else's playlist not marked: %v", lk)
	}
}

func TestSearch(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/me", `{"id":"u1"}`)
	f.on("GET /v1/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("type") != "artist,track,album,playlist" || q.Get("limit") != "10" || q.Get("q") != "daft p" {
			t.Errorf("search query %v", q)
		}
		io.WriteString(w, `{"artists":{"items":[{"id":"ar1","name":"Daft Punk","uri":"spotify:artist:ar1"}]},
		  "tracks":{"items":[{"id":"t1","name":"One More Time","uri":"spotify:track:t1","explicit":true,"artists":[{"id":"ar1","name":"Daft Punk"}],"album":{"id":"al","name":"Discovery"}}]},
		  "albums":{"items":[]},"playlists":{"items":[null,{"id":"p1","name":"Daft","uri":"spotify:playlist:p1","owner":{"id":"x"}}]}}`)
	})
	a, rec := testApp(t, f, home)
	a.do("search", 1, map[string]any{"id": " daft p "})
	ev := rec.wait(t, "search", 1)
	if len(ev["artists"].([]any)) != 1 || len(ev["playlists"].([]any)) != 1 || ev["tracks"].([]any)[0].(map[string]any)["ex"] != true {
		t.Errorf("search %v", ev)
	}
}

func TestArtistPage2(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/artists/ar1", `{"id":"ar1","name":"Daft Punk","uri":"spotify:artist:ar1","images":[{"url":"https://i.scdn.co/big","width":640},{"url":"https://i.scdn.co/small","width":160}]}`)
	f.json("GET /v1/me/following", `{"artists":{"items":[{"id":"ar1","name":"Daft Punk"}]}}`)
	f.on("GET /v1/artists/ar1/albums", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("include_groups") == "album" {
			io.WriteString(w, `{"items":[{"id":"old","name":"Homework","album_type":"album","release_date":"1997-01-20"},{"id":"ram","name":"RAM","album_type":"album","release_date":"2013-05-17"}]}`)
			return
		}
		io.WriteString(w, `{"items":[{"id":"s1","name":"Infinity Repeating","uri":"spotify:album:s1","album_type":"single","release_date":"2023-05-12"}]}`)
	})
	f.json("GET /v1/albums/s1/tracks", `{"items":[{"id":"t1","name":"Infinity Repeating","uri":"spotify:track:t1","track_number":1}]}`)
	f.json("GET /mb/artist/", `{"artists":[]}`)
	a, rec := testApp(t, f, home)
	a.do("artistpage", 1, map[string]any{"id": "ar1"})
	ev := rec.wait(t, "artist", 1)
	albums := ev["albums"].([]any)
	if ev["img"] != "https://i.scdn.co/big" || ev["followed"] != true || albums[0].(map[string]any)["t"] != "RAM" {
		t.Errorf("artist %v", ev)
	}
	if albums[0].(map[string]any)["s"] != "2013 · Album" || albums[0].(map[string]any)["ctx"] != nil {
		t.Errorf("album row %v", albums[0])
	}
	latest := ev["latest"].(map[string]any)
	lr := ev["latestRows"].([]any)
	if latest["t"] != "Infinity Repeating" || len(lr) != 1 || lr[0].(map[string]any)["ctx"] != "spotify:album:s1" {
		t.Errorf("latest %v %v", latest, lr)
	}
	if sim := rec.wait(t, "similar", 1); len(sim["rows"].([]any)) != 0 {
		t.Errorf("similar %v", sim)
	}
}

func TestLikeAndContains(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/me/player", playerJSON)
	f.on("GET /v1/me/library/contains", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[true]`)
	})
	f.status("PUT /v1/me/library", http.StatusOK)
	f.status("DELETE /v1/me/library", http.StatusOK)
	a, rec := testApp(t, f, home)
	a.do("player", 1, nil)
	p := rec.wait(t, "player", 1)["p"].(map[string]any)
	if p["liked"] != true || p["img"] != "https://i.scdn.co/image/640" || p["ctxName"] != "Random Access Memories" {
		t.Errorf("player %v", p)
	}
	a.do("like", 2, map[string]any{"uri": "spotify:track:t1", "val": "false"})
	if ev := rec.wait(t, "liked", 2); ev["on"] != false || ev["message"] != "Retiré des titres likés" {
		t.Errorf("unlike %v", ev)
	}
	if c := f.called("DELETE", "/v1/me/library"); len(c) != 1 || c[0].Query != "uris=spotify%3Atrack%3At1" {
		t.Errorf("delete calls %v", c)
	}
	// The cached state follows the change: no second contains call.
	a.do("player", 3, nil)
	if p := rec.wait(t, "player", 3)["p"].(map[string]any); p["liked"] != false {
		t.Errorf("after unlike %v", p)
	}
	if n := len(f.called("GET", "/v1/me/library/contains")); n != 1 {
		t.Errorf("%d contains calls", n)
	}
	a.do("like", 4, map[string]any{"uri": "spotify:artist:ar9"})
	if ev := rec.wait(t, "liked", 4); ev["message"] != "Abonné" {
		t.Errorf("follow %v", ev)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, e := range rec.evs {
		if e["ev"] == "done" {
			t.Errorf("like also sent %v", e)
		}
	}
}

func TestPlayShuffled(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	f.json("GET /v1/me/player", playerJSON)
	f.status("PUT /v1/me/player/shuffle", http.StatusNoContent)
	f.status("PUT /v1/me/player/play", http.StatusNoContent)
	a, rec := testApp(t, f, home)
	a.do("play", 1, map[string]any{"ctx": "spotify:playlist:p1", "shuffle": true})
	rec.wait(t, "player", 1)
	if s := f.called("PUT", "/v1/me/player/shuffle"); len(s) != 1 || s[0].Query != "state=true" {
		t.Errorf("shuffle %v", s)
	}
}

// Two backends share the token file: only one spends the refresh token.
func TestTokenSharedByTwoBackends(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(-time.Hour))
	hc := &http.Client{Timeout: 5 * time.Second}
	path := filepath.Join(home, "token.json")
	stores := []*tokenStore{newTokenStore(path, hc), newTokenStore(path, hc)}
	var wg sync.WaitGroup
	got := make([]string, 2)
	for i, s := range stores {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := s.access(t.Context())
			if err != nil {
				t.Error(err)
			}
			got[i] = tok
		}()
	}
	wg.Wait()
	if f.refresh != 1 || got[0] != got[1] {
		t.Errorf("%d refreshes, tokens %v", f.refresh, got)
	}
	// After a 401 on one side, that side refreshes; the other then takes
	// the new token from the file instead of refreshing again.
	stores[0].invalidate()
	t0, _ := stores[0].access(t.Context())
	stores[1].invalidate()
	t1, _ := stores[1].access(t.Context())
	if f.refresh != 2 || t0 == got[0] || t1 != t0 {
		t.Errorf("refreshes %d, tokens %q then %q", f.refresh, t0, t1)
	}
}

func TestInvalidGrantRereadsFile(t *testing.T) {
	f := newFake(t)
	home := pairedHome(t, time.Now().Add(-time.Hour))
	path := filepath.Join(home, "token.json")
	f.on("POST /token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("refresh_token") != "r-new" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":"invalid_grant","error_description":"Refresh token revoked"}`)
			return
		}
		io.WriteString(w, `{"access_token":"a2","refresh_token":"r3","expires_in":3600}`)
	})
	hc := &http.Client{Timeout: 5 * time.Second}
	s := newTokenStore(path, hc)
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	// An older backend, without the lock, rotated the token meanwhile.
	writeToken(path, &token{Access: "a1", Refresh: "r-new", ExpiresAt: time.Now().Add(-time.Minute)})
	s.tok.ExpiresAt = time.Time{}
	tok, err := s.access(t.Context())
	if err != nil || tok != "a2" {
		t.Errorf("got %q, %v", tok, err)
	}
}
