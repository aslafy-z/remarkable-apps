package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// discoverFake: top artists A and B, followed B, C and Old. On
// ListenBrainz, A is close to C (followed), X and Y; B to X and Z.
func discoverFake(t *testing.T) *fake {
	f := newFake(t)
	f.json("GET /v1/me/top/artists", `{"items":[{"id":"sa","name":"Alpha"},{"id":"sb","name":"Beta"}]}`)
	f.on("GET /v1/me/following", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") == "" {
			io.WriteString(w, `{"artists":{"items":[{"id":"sb","name":"Beta"},{"id":"sc","name":"Gamma"}],"next":"more","cursors":{"after":"sc"}}}`)
			return
		}
		io.WriteString(w, `{"artists":{"items":[{"id":"so","name":"Olde"}],"next":null,"cursors":{"after":null}}}`)
	})
	mb := map[string]string{"Alpha": "m-a", "Beta": "m-b", "Gamma": "m-c", "Olde": ""}
	f.on("GET /mb/artist/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != userAgent {
			t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
		}
		q := r.URL.Query().Get("query")
		for name, id := range mb {
			if q == `artist:"`+name+`"` && id != "" {
				io.WriteString(w, `{"artists":[{"id":"wrong","name":"`+name+` Tribute","score":100},{"id":"`+id+`","name":"`+name+`","score":95}]}`)
				return
			}
		}
		io.WriteString(w, `{"artists":[]}`)
	})
	sim := map[string]string{
		"m-a": `[{"artist_mbid":"m-c","name":"Gamma","score":100},{"artist_mbid":"m-x","name":"Xénon","score":80},{"artist_mbid":"m-y","name":"Ypsilon","score":40}]`,
		"m-b": `[{"artist_mbid":"m-x","name":"Xénon","score":50},{"artist_mbid":"m-z","name":"Zeta","score":100},{"artist_mbid":"m-a","name":"Alpha","score":90}]`,
		"m-c": `[]`,
	}
	f.on("GET /lb/similar-artists/json", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Query().Get("algorithm"), "session_based_days_7500") {
			t.Errorf("algorithm %q", r.URL.Query().Get("algorithm"))
		}
		io.WriteString(w, sim[r.URL.Query().Get("artist_mbids")])
	})
	spotify := map[string]string{"Xénon": "sx", "Ypsilon": "sy", "Zeta": "sz", "Gamma": "sc"}
	f.on("GET /v1/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		id := spotify[q]
		io.WriteString(w, `{"artists":{"items":[{"id":"`+id+`","name":"`+q+`","uri":"spotify:artist:`+id+`","images":[{"url":"https://i.scdn.co/`+id+`","width":320}]}]}}`)
	})
	return f
}

func TestDiscover(t *testing.T) {
	f := discoverFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	a, _ := testApp(t, f, home)
	if err := a.disc.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	s := a.disc.snapshot()
	if s.Total != 4 || s.Done != 4 {
		t.Errorf("progress %d/%d", s.Done, s.Total)
	}
	var got []string
	for _, r := range s.Rows {
		got = append(got, r.Title+" | "+r.Sub+" | "+r.Img)
	}
	// Xénon: Alpha 1.5*0.8=1.2 plus Beta 1.0*0.5=0.5. Zeta: Beta 1.0.
	// Ypsilon: Alpha 1.5*0.4=0.6. Gamma is followed, Alpha a seed.
	want := []string{
		"Xénon | proche de Alpha, Beta | https://i.scdn.co/sx",
		"Zeta | proche de Beta | https://i.scdn.co/sz",
		"Ypsilon | proche de Alpha | https://i.scdn.co/sy",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	mbCalls, lbCalls := f.count("/mb/"), f.count("/lb/")
	if mbCalls != 4 || lbCalls != 3 {
		t.Errorf("first run: %d MusicBrainz, %d ListenBrainz calls", mbCalls, lbCalls)
	}

	// A second discoverer on the same home reads the caches and the list.
	a2, _ := testApp(t, f, home)
	if len(a2.disc.snapshot().Rows) != 3 || a2.disc.stale() {
		t.Errorf("saved list not loaded")
	}
	if err := a2.disc.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.count("/mb/") != mbCalls || f.count("/lb/") != lbCalls {
		t.Errorf("second run went to MusicBrainz or ListenBrainz again")
	}
}

func TestDiscoverStreamsThroughApp(t *testing.T) {
	f := discoverFake(t)
	home := pairedHome(t, time.Now().Add(time.Hour))
	a, rec := testApp(t, f, home)
	a.do("discover", 1, nil)
	first := rec.wait(t, "discover", 1)
	if first["running"] != true {
		t.Errorf("first answer: %v", first)
	}
	// The end of the computation is pushed with request 0.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ev := rec.wait(t, "discover", 0)
		rec.mu.Lock()
		last := rec.evs[len(rec.evs)-1]
		rec.mu.Unlock()
		if last["running"] == false && ev != nil {
			if n := len(last["rows"].([]any)); n != 3 {
				t.Errorf("final rows %d", n)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("no final discover event")
}

func TestMusicBrainzSpacing(t *testing.T) {
	d := &discoverer{mbGap: 200 * time.Millisecond, now: time.Now}
	start := time.Now()
	for range 3 {
		if err := d.mbWait(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if el := time.Since(start); el < 400*time.Millisecond {
		t.Errorf("three requests in %s", el)
	}
}

func TestFold(t *testing.T) {
	for in, want := range map[string]string{"The Beatles": "beatles", "Beyoncé": "beyonce", "AC/DC": "acdc", "Simon & Garfunkel": "simonandgarfunkel"} {
		if got := fold(in); got != want {
			t.Errorf("fold(%q) = %q, want %q", in, got, want)
		}
	}
}
