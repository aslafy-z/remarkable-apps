package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	defaultMusicBrainz  = "https://musicbrainz.org/ws/2"
	defaultListenBrainz = "https://labs.api.listenbrainz.org"
	// MusicBrainz asks clients to identify themselves.
	userAgent   = "remarkable-spotify/0.1 ( https://github.com/ )"
	lbAlgorithm = "session_based_days_7500_session_300_contribution_5_threshold_10_limit_100_filter_True_skip_30"

	// Seeds read per run: MusicBrainz allows one request per second, so
	// the first run takes about this many seconds.
	maxSeeds = 40
	// Similar artists kept per seed.
	keepSimilar = 50
	// Candidates resolved to Spotify after each seed, and in the end.
	resolveEach  = 30
	resolveFinal = 80
	maxRows      = 60

	mbidTTL     = 90 * 24 * time.Hour
	mbidMissTTL = 30 * 24 * time.Hour
	similarTTL  = 14 * 24 * time.Hour
	resolveTTL  = 30 * 24 * time.Hour
	// A finished list older than this is recomputed when Découvrir opens.
	discoverTTL = 24 * time.Hour
	// Least time between two partial results sent to the frontend.
	emitEvery = 3 * time.Second
)

// row is one line of any list the frontend shows.
type row struct {
	// track, album, artist, playlist, or head (a section title).
	Kind  string `json:"k"`
	ID    string `json:"id,omitempty"`
	URI   string `json:"uri,omitempty"`
	Title string `json:"t"`
	Sub   string `json:"s,omitempty"`
	Aside string `json:"a,omitempty"`
	// Context to play a track in (album, playlist, liked songs).
	Ctx      string `json:"ctx,omitempty"`
	ArtistID string `json:"ar,omitempty"`
	Artist   string `json:"an,omitempty"`
	AlbumID  string `json:"al,omitempty"`
	Album    string `json:"aln,omitempty"`
	// A playlist whose tracks Spotify does not give (not owned).
	Locked bool `json:"lk,omitempty"`
	// Spotify image URL (about 300 px); the frontend asks the backend
	// for a local grayscale copy.
	Img string `json:"img,omitempty"`
	// Track number in its album or position in its playlist.
	N        int  `json:"n,omitempty"`
	Explicit bool `json:"ex,omitempty"`
}

type mbidEntry struct {
	MBID string    `json:"mbid"`
	At   time.Time `json:"at"`
}

type similarArtist struct {
	MBID  string  `json:"mbid"`
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

type similarEntry struct {
	List []similarArtist `json:"list"`
	At   time.Time       `json:"at"`
}

type resolveEntry struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	URI  string    `json:"uri"`
	Img  string    `json:"img,omitempty"`
	At   time.Time `json:"at"`
	// Entries older than resolveVersion lack fields and are fetched again.
	V int `json:"v,omitempty"`
}

const resolveVersion = 2

type caches struct {
	MBID    map[string]mbidEntry    `json:"mbid"`
	Similar map[string]similarEntry `json:"similar"`
	Resolve map[string]resolveEntry `json:"resolve"`
}

// discoverState is what Découvrir shows: rows so far and the progress.
type discoverState struct {
	Rows    []row     `json:"rows"`
	Done    int       `json:"done"`
	Total   int       `json:"total"`
	Running bool      `json:"running"`
	At      time.Time `json:"at"`
	Error   string    `json:"error,omitempty"`
	// Lists saved with an older resolveVersion lack fields: recomputed.
	V int `json:"v,omitempty"`
}

// discoverer finds artists close to the user's own through MusicBrainz
// (name to MBID) and ListenBrainz (similar artists), then back to Spotify.
type discoverer struct {
	sp   *client
	http *http.Client
	mb   string
	lb   string
	dir  string
	// Spacing of MusicBrainz requests.
	mbGap     time.Duration
	retryWait time.Duration
	now       func() time.Time

	mbMu   sync.Mutex
	mbLast time.Time

	mu      sync.Mutex
	c       caches
	state   discoverState
	running bool
	// Called with each partial and the final result.
	onUpdate func(discoverState)
}

func newDiscoverer(sp *client, hc *http.Client, home string) *discoverer {
	d := &discoverer{
		sp: sp, http: hc, mb: defaultMusicBrainz, lb: defaultListenBrainz,
		dir: filepath.Join(home, "cache"), mbGap: 1100 * time.Millisecond, retryWait: 2 * time.Second, now: time.Now,
		onUpdate: func(discoverState) {},
	}
	d.c = caches{MBID: map[string]mbidEntry{}, Similar: map[string]similarEntry{}, Resolve: map[string]resolveEntry{}}
	readJSON(filepath.Join(d.dir, "caches.json"), &d.c)
	if d.c.MBID == nil {
		d.c.MBID = map[string]mbidEntry{}
	}
	if d.c.Similar == nil {
		d.c.Similar = map[string]similarEntry{}
	}
	if d.c.Resolve == nil {
		d.c.Resolve = map[string]resolveEntry{}
	}
	readJSON(filepath.Join(d.dir, "discover.json"), &d.state)
	d.state.Running = false
	return d
}

func readJSON(path string, v any) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if err := json.Unmarshal(b, v); err != nil {
		log.Printf("%s: %v", path, err)
	}
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (d *discoverer) saveCaches() {
	d.mu.Lock()
	b, err := json.Marshal(d.c)
	d.mu.Unlock()
	if err != nil {
		return
	}
	var raw json.RawMessage = b
	if err := writeJSON(filepath.Join(d.dir, "caches.json"), raw); err != nil {
		log.Printf("save caches: %v", err)
	}
}

// snapshot returns the current list and progress.
func (d *discoverer) snapshot() discoverState {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.state
	s.Running = d.running
	s.Rows = append([]row{}, d.state.Rows...)
	return s
}

// stale tells whether Découvrir should compute again on opening.
func (d *discoverer) stale() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state.At.IsZero() || d.state.V < resolveVersion || d.now().Sub(d.state.At) > discoverTTL
}

// start runs a computation in the background unless one is running. It
// reports false when one already was.
func (d *discoverer) start() bool {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return false
	}
	d.running = true
	d.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		err := d.run(ctx)
		d.mu.Lock()
		d.running = false
		if err != nil {
			d.state.Error = err.Error()
			if code, msg := errorCode(err); code != "" {
				d.state.Error = msg
			}
		}
		d.mu.Unlock()
		d.onUpdate(d.snapshot())
	}()
	return true
}

type seed struct {
	ID     string
	Name   string
	Weight float64
}

// seeds lists the user's top artists (medium term) then followed artists.
func (d *discoverer) seeds(ctx context.Context) ([]seed, map[string]bool, error) {
	known := map[string]bool{}
	var out []seed
	var top page[artistObj]
	if err := d.sp.get(ctx, "/me/top/artists", url.Values{"time_range": {"medium_term"}, "limit": {"50"}}, &top); err != nil {
		return nil, nil, err
	}
	n := float64(len(top.Items))
	for i, a := range top.Items {
		known[a.ID] = true
		out = append(out, seed{ID: a.ID, Name: a.Name, Weight: 1 + (n-float64(i))/n})
	}
	after := ""
	for range 20 {
		q := url.Values{"type": {"artist"}, "limit": {"50"}}
		if after != "" {
			q.Set("after", after)
		}
		var f struct {
			Artists struct {
				Items   []artistObj `json:"items"`
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
				Next string `json:"next"`
			} `json:"artists"`
		}
		if err := d.sp.get(ctx, "/me/following", q, &f); err != nil {
			return nil, nil, err
		}
		for _, a := range f.Artists.Items {
			if !known[a.ID] {
				out = append(out, seed{ID: a.ID, Name: a.Name, Weight: 1})
			}
			known[a.ID] = true
		}
		after = f.Artists.Cursors.After
		if f.Artists.Next == "" || after == "" || len(f.Artists.Items) == 0 {
			break
		}
	}
	return out, known, nil
}

type candidate struct {
	mbid  string
	name  string
	score float64
	near  map[string]float64
}

func (c *candidate) nearest(n int) []string {
	names := make([]string, 0, len(c.near))
	for k := range c.near {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		if c.near[names[i]] != c.near[names[j]] {
			return c.near[names[i]] > c.near[names[j]]
		}
		return names[i] < names[j]
	})
	if len(names) > n {
		names = names[:n]
	}
	return names
}

func (d *discoverer) run(ctx context.Context) error {
	seeds, known, err := d.seeds(ctx)
	if err != nil {
		return err
	}
	if len(seeds) > maxSeeds {
		seeds = seeds[:maxSeeds]
	}
	d.mu.Lock()
	d.state.Total = len(seeds)
	d.state.Done = 0
	d.state.Error = ""
	d.mu.Unlock()

	knownNames := map[string]bool{}
	seedMBIDs := map[string]bool{}
	for _, s := range seeds {
		knownNames[fold(s.Name)] = true
	}
	cands := map[string]*candidate{}
	lastEmit := time.Time{}
	for i, s := range seeds {
		mbid, err := d.mbidFor(ctx, s.ID, s.Name)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("musicbrainz %q: %v", s.Name, err)
		}
		if mbid != "" {
			seedMBIDs[mbid] = true
			sim, err := d.similar(ctx, mbid)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				log.Printf("listenbrainz %q: %v", s.Name, err)
			}
			maxScore := 0.0
			for _, a := range sim {
				maxScore = max(maxScore, a.Score)
			}
			for _, a := range sim {
				if maxScore <= 0 {
					break
				}
				c := cands[a.MBID]
				if c == nil {
					c = &candidate{mbid: a.MBID, name: a.Name, near: map[string]float64{}}
					cands[a.MBID] = c
				}
				w := s.Weight * a.Score / maxScore
				c.score += w
				c.near[s.Name] += w
			}
		}
		last := i == len(seeds)-1
		if last || d.now().Sub(lastEmit) >= emitEvery {
			n := resolveEach
			if last {
				n = resolveFinal
			}
			rows := d.rank(ctx, cands, seedMBIDs, knownNames, known, n)
			d.mu.Lock()
			d.state.Rows = rows
			d.state.Done = i + 1
			if last {
				d.state.At = d.now()
				d.state.V = resolveVersion
			}
			d.mu.Unlock()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			d.saveCaches()
			if last {
				if err := writeJSON(filepath.Join(d.dir, "discover.json"), d.snapshot()); err != nil {
					log.Printf("save discover: %v", err)
				}
			} else {
				d.onUpdate(d.snapshot())
			}
			lastEmit = d.now()
		} else {
			d.mu.Lock()
			d.state.Done = i + 1
			d.mu.Unlock()
		}
	}
	if len(seeds) == 0 {
		d.mu.Lock()
		d.state.Rows = nil
		d.state.At = d.now()
		d.state.V = resolveVersion
		d.mu.Unlock()
	}
	return nil
}

// rank orders the candidates, resolves the best n to Spotify and returns
// the rows of those that are playable and not already the user's.
func (d *discoverer) rank(ctx context.Context, cands map[string]*candidate, seedMBIDs, knownNames, knownIDs map[string]bool, n int) []row {
	list := make([]*candidate, 0, len(cands))
	for _, c := range cands {
		if seedMBIDs[c.mbid] || knownNames[fold(c.name)] {
			continue
		}
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].name < list[j].name
	})
	var rows []row
	for i, c := range list {
		if len(rows) >= maxRows || i >= n {
			break
		}
		r, err := d.resolve(ctx, c.mbid, c.name)
		if err != nil {
			if ctx.Err() != nil {
				return rows
			}
			log.Printf("resolve %q: %v", c.name, err)
			continue
		}
		if r.ID == "" || knownIDs[r.ID] {
			continue
		}
		rows = append(rows, row{Kind: "artist", ID: r.ID, URI: r.URI, Title: r.Name, Sub: "proche de " + strings.Join(c.nearest(2), ", "), Img: r.Img})
	}
	return rows
}

// mbidFor finds the MusicBrainz id of a Spotify artist by name. An empty
// id without error means no confident match.
func (d *discoverer) mbidFor(ctx context.Context, spotifyID, name string) (string, error) {
	key := spotifyID
	if key == "" {
		key = "name:" + fold(name)
	}
	d.mu.Lock()
	e, ok := d.c.MBID[key]
	d.mu.Unlock()
	if ok {
		ttl := mbidTTL
		if e.MBID == "" {
			ttl = mbidMissTTL
		}
		if d.now().Sub(e.At) < ttl {
			return e.MBID, nil
		}
	}
	if err := d.mbWait(ctx); err != nil {
		return "", err
	}
	q := url.Values{"query": {`artist:"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`}, "fmt": {"json"}, "limit": {"5"}}
	var res struct {
		Artists []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Score   int    `json:"score"`
			Aliases []struct {
				Name string `json:"name"`
			} `json:"aliases"`
		} `json:"artists"`
	}
	if err := d.getJSON(ctx, d.mb+"/artist/?"+q.Encode(), &res); err != nil {
		return "", err
	}
	want := fold(name)
	mbid := ""
	for _, a := range res.Artists {
		match := fold(a.Name) == want
		for _, al := range a.Aliases {
			match = match || fold(al.Name) == want
		}
		if match && a.Score >= 80 {
			mbid = a.ID
			break
		}
	}
	d.mu.Lock()
	d.c.MBID[key] = mbidEntry{MBID: mbid, At: d.now()}
	d.mu.Unlock()
	return mbid, nil
}

func (d *discoverer) mbWait(ctx context.Context) error {
	d.mbMu.Lock()
	defer d.mbMu.Unlock()
	wait := d.mbGap - d.now().Sub(d.mbLast)
	if wait > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	d.mbLast = d.now()
	return nil
}

// similar returns the artists ListenBrainz finds close to mbid, best first.
func (d *discoverer) similar(ctx context.Context, mbid string) ([]similarArtist, error) {
	d.mu.Lock()
	e, ok := d.c.Similar[mbid]
	d.mu.Unlock()
	if ok && d.now().Sub(e.At) < similarTTL {
		return e.List, nil
	}
	var res []struct {
		MBID  string  `json:"artist_mbid"`
		Name  string  `json:"name"`
		Score float64 `json:"score"`
	}
	u := d.lb + "/similar-artists/json?artist_mbids=" + url.QueryEscape(mbid) + "&algorithm=" + lbAlgorithm
	if err := d.getJSON(ctx, u, &res); err != nil {
		return nil, err
	}
	list := make([]similarArtist, 0, len(res))
	for _, r := range res {
		if r.MBID == "" || r.MBID == mbid {
			continue
		}
		list = append(list, similarArtist{MBID: r.MBID, Name: r.Name, Score: r.Score})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Score > list[j].Score })
	if len(list) > keepSimilar {
		list = list[:keepSimilar]
	}
	d.mu.Lock()
	d.c.Similar[mbid] = similarEntry{List: list, At: d.now()}
	d.mu.Unlock()
	return list, nil
}

// resolve finds the Spotify artist for a MusicBrainz artist, by exact name
// through search. An empty ID means none.
func (d *discoverer) resolve(ctx context.Context, mbid, name string) (resolveEntry, error) {
	d.mu.Lock()
	e, ok := d.c.Resolve[mbid]
	d.mu.Unlock()
	if ok && e.V >= resolveVersion && d.now().Sub(e.At) < resolveTTL {
		return e, nil
	}
	var res struct {
		Artists page[artistObj] `json:"artists"`
	}
	// Search returns at most 10 results since February 2026.
	q := url.Values{"q": {name}, "type": {"artist"}, "limit": {"5"}}
	if err := d.sp.get(ctx, "/search", q, &res); err != nil {
		return resolveEntry{}, err
	}
	e = resolveEntry{At: d.now(), V: resolveVersion}
	want := fold(name)
	for _, a := range res.Artists.Items {
		if fold(a.Name) == want {
			e.ID, e.Name, e.URI, e.Img = a.ID, a.Name, a.URI, cover(a.Images)
			break
		}
	}
	d.mu.Lock()
	d.c.Resolve[mbid] = e
	d.mu.Unlock()
	return e, nil
}

// similarTo lists the Spotify artists close to one artist, for its page.
func (d *discoverer) similarTo(ctx context.Context, spotifyID, name string) ([]row, error) {
	mbid, err := d.mbidFor(ctx, spotifyID, name)
	if err != nil {
		return nil, err
	}
	if mbid == "" {
		return nil, nil
	}
	sim, err := d.similar(ctx, mbid)
	if err != nil {
		return nil, err
	}
	var rows []row
	for _, a := range sim {
		if len(rows) >= 15 {
			break
		}
		r, err := d.resolve(ctx, a.MBID, a.Name)
		if err != nil {
			return rows, err
		}
		if r.ID == "" || r.ID == spotifyID {
			continue
		}
		rows = append(rows, row{Kind: "artist", ID: r.ID, URI: r.URI, Title: r.Name, Img: r.Img})
	}
	d.saveCaches()
	return rows, nil
}

// getJSON reads a MusicBrainz or ListenBrainz answer. Both answer 503 or
// 429 when a client goes too fast; that is retried twice, 2 s apart.
func (d *discoverer) getJSON(ctx context.Context, u string, out any) error {
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/json")
		res, err := d.http.Do(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		res.Body.Close()
		if err != nil {
			return err
		}
		busy := res.StatusCode == http.StatusServiceUnavailable || res.StatusCode == http.StatusTooManyRequests
		if busy && attempt < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d.retryWait):
			}
			continue
		}
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: HTTP %d", req.URL.Host, res.StatusCode)
		}
		if err := json.Unmarshal(body, out); err != nil {
			return errors.New(req.URL.Host + ": " + err.Error())
		}
		return nil
	}
}

var foldMap = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ä", "a", "ã", "a", "å", "a",
	"ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ñ", "n",
	"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ø", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ý", "y", "ÿ", "y",
	"&", "and", "œ", "oe", "æ", "ae", "ß", "ss",
)

// fold reduces a name for comparison: lower case, no accents, letters and
// digits only, a leading "the" dropped.
func fold(s string) string {
	s = foldMap.Replace(strings.ToLower(strings.TrimSpace(s)))
	s = strings.TrimPrefix(s, "the ")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
