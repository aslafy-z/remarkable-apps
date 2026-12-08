package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Requests and events of the Spotify-style frontend (variants/app). The
// first frontend ignores them.

type shelf struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Rows  []row  `json:"rows"`
}

type homeEvent struct {
	Ev        string  `json:"ev"`
	Req       int     `json:"req"`
	Shortcuts []row   `json:"shortcuts"`
	Shelves   []shelf `json:"shelves"`
}

type searchEvent struct {
	Ev        string `json:"ev"`
	Req       int    `json:"req"`
	Q         string `json:"q"`
	Artists   []row  `json:"artists"`
	Tracks    []row  `json:"tracks"`
	Albums    []row  `json:"albums"`
	Playlists []row  `json:"playlists"`
}

type artistEvent struct {
	Ev       string `json:"ev"`
	Req      int    `json:"req"`
	Key      string `json:"key"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	URI      string `json:"uri"`
	Img      string `json:"img,omitempty"`
	Followed bool   `json:"followed"`
	Albums   []row  `json:"albums"`
	Singles  []row  `json:"singles"`
	// The newest album or single and its tracks, in place of the removed
	// top tracks.
	Latest     *row  `json:"latest,omitempty"`
	LatestRows []row `json:"latestRows"`
}

type imgEvent struct {
	Ev    string `json:"ev"`
	U     string `json:"u"`
	Z     int    `json:"z"`
	H     int    `json:"h,omitempty"`
	Round bool   `json:"r,omitempty"`
	Path  string `json:"path"`
}

type likeEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	URI     string `json:"uri"`
	On      bool   `json:"on"`
	Message string `json:"message"`
}

type imgWant struct {
	U     string `json:"u"`
	Z     int    `json:"z"`
	H     int    `json:"h,omitempty"`
	Round bool   `json:"r,omitempty"`
}

// handle2 answers the requests only the Spotify-style frontend sends. It
// reports false for an unknown op.
func (a *app) handle2(r request, body []byte) bool {
	switch r.Op {
	case "home":
		a.read("home", r, 60*time.Second, func(ctx context.Context) error { return a.home(ctx, r) })
	case "search":
		a.read("search", r, 30*time.Second, func(ctx context.Context) error { return a.search(ctx, r) })
	case "artistpage":
		a.read("list", r, 60*time.Second, func(ctx context.Context) error { return a.artistPage(ctx, r) })
	case "like":
		go a.write(r, false, func(ctx context.Context) error { return a.like(ctx, r) })
	case "img":
		var req struct {
			Items []imgWant `json:"items"`
		}
		if err := json.Unmarshal(body, &req); err != nil || a.img == nil {
			return true
		}
		for _, w := range req.Items {
			w := w
			a.img.get(w.U, w.Z, w.H, w.Round, func(path string, err error) {
				if err == nil {
					a.send(imgEvent{Ev: "img", U: w.U, Z: w.Z, H: w.H, Round: w.Round, Path: path})
				}
			})
		}
	default:
		return false
	}
	return true
}

// isLiked tells whether a URI is in the library, asking Spotify once per
// URI. Errors count as not liked.
func (a *app) isLiked(ctx context.Context, uri string) bool {
	a.mu.Lock()
	v, ok := a.liked[uri]
	a.mu.Unlock()
	if ok {
		return v
	}
	var res []bool
	if err := a.sp.get(ctx, "/me/library/contains", url.Values{"uris": {uri}}, &res); err != nil || len(res) != 1 {
		if err != nil && ctx.Err() == nil {
			log.Printf("contains %s: %v", uri, err)
		}
		return false
	}
	a.mu.Lock()
	a.liked[uri] = res[0]
	a.mu.Unlock()
	return res[0]
}

// followedSet returns the IDs of the followed artists, read once.
func (a *app) followedSet(ctx context.Context) map[string]bool {
	a.mu.Lock()
	f := a.followed
	a.mu.Unlock()
	if f != nil {
		return f
	}
	arts, err := a.following(ctx, 200)
	if err != nil {
		return map[string]bool{}
	}
	f = map[string]bool{}
	for _, ar := range arts {
		f[ar.ID] = true
	}
	a.mu.Lock()
	a.followed = f
	a.mu.Unlock()
	return f
}

func (a *app) following(ctx context.Context, limit int) ([]artistObj, error) {
	var out []artistObj
	after := ""
	for len(out) < limit {
		q := url.Values{"type": {"artist"}, "limit": {"50"}}
		if after != "" {
			q.Set("after", after)
		}
		var f struct {
			Artists struct {
				Items   []artistObj `json:"items"`
				Next    string      `json:"next"`
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
			} `json:"artists"`
		}
		if err := a.sp.get(ctx, "/me/following", q, &f); err != nil {
			return out, err
		}
		out = append(out, f.Artists.Items...)
		after = f.Artists.Cursors.After
		if f.Artists.Next == "" || after == "" || len(f.Artists.Items) == 0 {
			break
		}
	}
	return out, nil
}

// contextName names what is playing from, for "Lecture depuis …".
func (a *app) contextName(ctx context.Context, uri string, np *nowPlaying) string {
	if uri == "" {
		return ""
	}
	parts := strings.Split(uri, ":")
	if strings.HasSuffix(uri, ":collection") {
		return "Titres likés"
	}
	if len(parts) == 3 && parts[1] == "album" && np.AlbumID == parts[2] {
		return np.Album
	}
	a.mu.Lock()
	name, ok := a.ctxNames[uri]
	a.mu.Unlock()
	if ok {
		return name
	}
	if len(parts) != 3 {
		return ""
	}
	var obj struct {
		Name string `json:"name"`
	}
	var err error
	switch parts[1] {
	case "playlist":
		err = a.sp.get(ctx, "/playlists/"+url.PathEscape(parts[2]), url.Values{"fields": {"name"}}, &obj)
	case "artist":
		err = a.sp.get(ctx, "/artists/"+url.PathEscape(parts[2]), nil, &obj)
	case "album":
		err = a.sp.get(ctx, "/albums/"+url.PathEscape(parts[2]), nil, &obj)
	default:
		return ""
	}
	if err != nil {
		return ""
	}
	a.mu.Lock()
	a.ctxNames[uri] = obj.Name
	a.mu.Unlock()
	return obj.Name
}

func artistRow(ar artistObj) row {
	return row{Kind: "artist", ID: ar.ID, URI: ar.URI, Title: ar.Name, Sub: "Artiste", Img: cover(ar.Images)}
}

func playlistRow(pl playlistObj, me *userObj) row {
	locked := me != nil && pl.Owner.ID != me.ID && !pl.Collaborative
	return row{Kind: "playlist", ID: pl.ID, URI: pl.URI, Title: pl.Name, Sub: pl.Owner.DisplayName, Aside: count(pl.total(), "titre"), Locked: locked, Img: cover(pl.Images)}
}

// home reads, in parallel: recently played contexts, top artists,
// playlists and saved albums. Découvrir comes from the discoverer.
func (a *app) home(ctx context.Context, r request) error {
	me, err := a.user(ctx)
	if err != nil {
		return err
	}
	var (
		wg        sync.WaitGroup
		recent    []row
		top       []row
		playlists []row
		albums    []row
		firstErr  error
		errMu     sync.Mutex
	)
	keep := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}
	wg.Add(4)
	go func() {
		defer wg.Done()
		var err error
		recent, err = a.recent(ctx, me)
		keep(err)
	}()
	go func() {
		defer wg.Done()
		var p page[artistObj]
		err := a.sp.get(ctx, "/me/top/artists", url.Values{"time_range": {"medium_term"}, "limit": {"20"}}, &p)
		keep(err)
		for _, ar := range p.Items {
			top = append(top, artistRow(ar))
		}
	}()
	go func() {
		defer wg.Done()
		var p page[playlistObj]
		err := a.sp.get(ctx, "/me/playlists", url.Values{"limit": {"30"}}, &p)
		keep(err)
		for _, pl := range p.Items {
			playlists = append(playlists, playlistRow(pl, me))
		}
	}()
	go func() {
		defer wg.Done()
		var p page[struct {
			Album albumObj `json:"album"`
		}]
		err := a.sp.get(ctx, "/me/albums", url.Values{"limit": {"30"}}, &p)
		keep(err)
		for _, it := range p.Items {
			albums = append(albums, albumRow(it.Album))
		}
	}()
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if recent == nil && top == nil && playlists == nil && albums == nil && firstErr != nil {
		return firstErr
	}
	if firstErr != nil {
		log.Printf("home: %v", firstErr)
	}
	shortcuts := []row{}
	seen := map[string]bool{}
	for _, list := range [][]row{recent, playlists, albums} {
		for _, rw := range list {
			if len(shortcuts) == 8 {
				break
			}
			if !seen[rw.URI] {
				seen[rw.URI] = true
				shortcuts = append(shortcuts, rw)
			}
		}
	}
	if a.disc.stale() {
		a.disc.start()
	}
	disc := a.disc.snapshot().Rows
	if len(disc) > 20 {
		disc = disc[:20]
	}
	ev := homeEvent{Ev: "home", Req: r.Req, Shortcuts: shortcuts}
	for _, s := range []shelf{
		{"recent", "Écoutés récemment", recent},
		{"discover", "Découvertes pour toi", disc},
		{"top", "Tes artistes préférés", top},
		{"playlists", "Tes playlists", playlists},
		{"albums", "Tes albums", albums},
	} {
		if s.Rows == nil {
			s.Rows = []row{}
		}
		ev.Shelves = append(ev.Shelves, s)
	}
	a.send(ev)
	return nil
}

// recent lists the contexts (album, playlist, artist, liked tracks) of
// the recently played tracks, newest first, without repeats.
func (a *app) recent(ctx context.Context, me *userObj) ([]row, error) {
	var p struct {
		Items []struct {
			Track   trackObj `json:"track"`
			Context *struct {
				Type string `json:"type"`
				URI  string `json:"uri"`
			} `json:"context"`
		} `json:"items"`
	}
	if err := a.sp.get(ctx, "/me/player/recently-played", url.Values{"limit": {"50"}}, &p); err != nil {
		return nil, err
	}
	var out []row
	seen := map[string]bool{}
	for _, it := range p.Items {
		if len(out) == 12 {
			break
		}
		uri := ""
		if it.Context != nil {
			uri = it.Context.URI
		}
		if uri == "" && it.Track.Album != nil {
			uri = it.Track.Album.URI
		}
		if uri == "" || seen[uri] {
			continue
		}
		seen[uri] = true
		parts := strings.Split(uri, ":")
		switch {
		case strings.HasSuffix(uri, ":collection"):
			out = append(out, row{Kind: "liked", URI: uri, Title: "Titres likés", Sub: "Playlist"})
		case len(parts) == 3 && parts[1] == "album" && it.Track.Album != nil && it.Track.Album.ID == parts[2]:
			out = append(out, albumRow(*it.Track.Album))
		case len(parts) == 3 && parts[1] == "playlist":
			out = append(out, row{Kind: "playlist", ID: parts[2], URI: uri})
		case len(parts) == 3 && parts[1] == "artist":
			out = append(out, row{Kind: "artist", ID: parts[2], URI: uri})
		case len(parts) == 3 && parts[1] == "album":
			out = append(out, row{Kind: "album", ID: parts[2], URI: uri})
		}
	}
	// Names and covers of playlists and artists, in parallel.
	var wg sync.WaitGroup
	for i := range out {
		rw := &out[i]
		if rw.Title != "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch rw.Kind {
			case "playlist":
				var pl playlistObj
				if a.sp.get(ctx, "/playlists/"+url.PathEscape(rw.ID), url.Values{"fields": {"id,name,uri,images,collaborative,owner(id,display_name)"}}, &pl) == nil {
					*rw = playlistRow(pl, me)
				}
			case "artist":
				var ar artistObj
				if a.sp.get(ctx, "/artists/"+url.PathEscape(rw.ID), nil, &ar) == nil {
					*rw = artistRow(ar)
				}
			case "album":
				var al albumObj
				if a.sp.get(ctx, "/albums/"+url.PathEscape(rw.ID), nil, &al) == nil {
					*rw = albumRow(al)
				}
			}
		}()
	}
	wg.Wait()
	clean := out[:0]
	for _, rw := range out {
		if rw.Title != "" {
			clean = append(clean, rw)
		}
	}
	return clean, nil
}

func (a *app) search(ctx context.Context, r request) error {
	q := strings.TrimSpace(r.ID)
	ev := searchEvent{Ev: "search", Req: r.Req, Q: q, Artists: []row{}, Tracks: []row{}, Albums: []row{}, Playlists: []row{}}
	if q == "" {
		a.send(ev)
		return nil
	}
	var res struct {
		Artists   page[*artistObj]   `json:"artists"`
		Tracks    page[*trackObj]    `json:"tracks"`
		Albums    page[*albumObj]    `json:"albums"`
		Playlists page[*playlistObj] `json:"playlists"`
	}
	// The limit applies per type; 10 is the maximum since February 2026.
	if err := a.sp.get(ctx, "/search", url.Values{"q": {q}, "type": {"artist,track,album,playlist"}, "limit": {"10"}}, &res); err != nil {
		return err
	}
	me, _ := a.user(ctx)
	for _, ar := range res.Artists.Items {
		if ar != nil {
			ev.Artists = append(ev.Artists, artistRow(*ar))
		}
	}
	for _, t := range res.Tracks.Items {
		if t != nil {
			ev.Tracks = append(ev.Tracks, trackRow(*t, "", nil))
		}
	}
	for _, al := range res.Albums.Items {
		if al != nil {
			ev.Albums = append(ev.Albums, albumRow(*al))
		}
	}
	for _, pl := range res.Playlists.Items {
		if pl != nil {
			ev.Playlists = append(ev.Playlists, playlistRow(*pl, me))
		}
	}
	a.send(ev)
	return nil
}

// artistPage sends the header, discography and newest release, then the
// similar artists as a "similar" event.
func (a *app) artistPage(ctx context.Context, r request) error {
	var ar artistObj
	if err := a.sp.get(ctx, "/artists/"+url.PathEscape(r.ID), nil, &ar); err != nil {
		return err
	}
	ev := artistEvent{Ev: "artist", Req: r.Req, Key: "artist:" + ar.ID, ID: ar.ID, Name: ar.Name, URI: ar.URI, Img: largest(ar.Images), Albums: []row{}, Singles: []row{}, LatestRows: []row{}}
	ev.Followed = a.followedSet(ctx)[ar.ID]
	for _, g := range []struct {
		group string
		out   *[]row
	}{{"album", &ev.Albums}, {"single", &ev.Singles}} {
		// Ten per request since February 2026.
		for offset := 0; offset < 30; offset += 10 {
			var p page[albumObj]
			q := url.Values{"include_groups": {g.group}, "limit": {"10"}, "offset": {strconv.Itoa(offset)}, "market": {"from_token"}}
			if err := a.sp.get(ctx, "/artists/"+url.PathEscape(ar.ID)+"/albums", q, &p); err != nil {
				return err
			}
			for _, al := range p.Items {
				rw := albumRow(al)
				rw.Sub = joinNonEmpty(" · ", rw.Aside, albumKind(al.AlbumType))
				rw.Ctx = al.ReleaseDate
				*g.out = append(*g.out, rw)
			}
			if p.Next == "" || len(p.Items) < 10 {
				break
			}
		}
		sort.SliceStable(*g.out, func(i, j int) bool { return (*g.out)[i].Ctx > (*g.out)[j].Ctx })
	}
	var latest *row
	for _, list := range [][]row{ev.Albums, ev.Singles} {
		if len(list) > 0 && (latest == nil || list[0].Ctx > latest.Ctx) {
			l := list[0]
			latest = &l
		}
	}
	for _, list := range [][]row{ev.Albums, ev.Singles} {
		for i := range list {
			list[i].Ctx = ""
		}
	}
	if latest != nil {
		latest.Ctx = ""
		ev.Latest = latest
		var p page[trackObj]
		if err := a.sp.get(ctx, "/albums/"+url.PathEscape(latest.ID)+"/tracks", url.Values{"limit": {"10"}}, &p); err != nil {
			return err
		}
		al := albumObj{ID: latest.ID, Name: latest.Title, URI: latest.URI}
		for _, t := range p.Items {
			tr := trackRow(t, latest.URI, &al)
			tr.Img = latest.Img
			ev.LatestRows = append(ev.LatestRows, tr)
		}
	}
	a.send(ev)
	a.read("similar", r, 90*time.Second, func(ctx context.Context) error {
		sim, err := a.disc.similarTo(ctx, ar.ID, ar.Name)
		if err != nil && len(sim) == 0 && ctx.Err() == nil {
			log.Printf("similar %q: %v", ar.Name, err)
		}
		if sim == nil {
			sim = []row{}
		}
		a.send(rowsEvent{Ev: "similar", Req: r.Req, Key: ev.Key, Rows: sim})
		return nil
	})
	return nil
}

// like adds a URI to the library (On) or removes it. Artists are followed
// the same way since February 2026.
func (a *app) like(ctx context.Context, r request) error {
	on := r.Val != "false"
	method := http.MethodPut
	if !on {
		method = http.MethodDelete
	}
	if err := a.sp.call(ctx, method, "/me/library", url.Values{"uris": {r.URI}}, nil, nil); err != nil {
		return err
	}
	a.mu.Lock()
	a.liked[r.URI] = on
	if id, ok := strings.CutPrefix(r.URI, "spotify:artist:"); ok && a.followed != nil {
		a.followed[id] = on
	}
	a.mu.Unlock()
	msg := map[bool]string{true: "Ajouté à ta bibliothèque", false: "Retiré de ta bibliothèque"}[on]
	switch {
	case strings.HasPrefix(r.URI, "spotify:track:"):
		msg = map[bool]string{true: "Ajouté aux titres likés", false: "Retiré des titres likés"}[on]
	case strings.HasPrefix(r.URI, "spotify:artist:"):
		msg = map[bool]string{true: "Abonné", false: "Désabonné"}[on]
	}
	a.send(likeEvent{Ev: "liked", Req: r.Req, URI: r.URI, On: on, Message: msg})
	return nil
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func albumKind(t string) string {
	switch t {
	case "single":
		return "Single"
	case "compilation":
		return "Compilation"
	case "album":
		return "Album"
	}
	return ""
}

func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// durationIf appends ", 61 min" when every track was read.
func durationIf(ms int, complete bool) string {
	if !complete || ms <= 0 {
		return ""
	}
	m := (ms + 30000) / 60000
	if m >= 60 {
		return fmt.Sprintf(", %d h %02d min", m/60, m%60)
	}
	return fmt.Sprintf(", %d min", m)
}
