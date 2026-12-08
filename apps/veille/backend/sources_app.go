package main

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"sort"
	"time"
)

// Candidates sent to the frontend.
const maxCandidates = 120

// candFeed is the feed found for a mined site.
type candFeed struct {
	Feed string `json:"feed"`
	Name string `json:"name"`
}

// ranking is a computed list of candidates: shipped with the app
// (data/discover-candidates.json.gz) or written by the tablet's own
// mining run.
type ranking struct {
	MinedAt    int64       `json:"minedAt"`
	Posts      int         `json:"posts"`
	Candidates []candidate `json:"candidates"`
}

// Candidates kept in a ranking.
const rankingSize = 400

//go:embed data/discover-candidates.json.gz
var shippedRanking []byte

// loadRanking returns the tablet's own ranking, else the shipped one.
func (a *app) loadRanking() *ranking {
	a.mineMu.Lock()
	defer a.mineMu.Unlock()
	if a.rank != nil {
		return a.rank
	}
	var r ranking
	if !readJSONFile(a.paths.cache("candidates.json"), &r) || len(r.Candidates) == 0 {
		r = ranking{}
		if zr, err := gzip.NewReader(bytes.NewReader(shippedRanking)); err == nil {
			_ = json.NewDecoder(zr).Decode(&r)
		}
	}
	a.rank = &r
	return a.rank
}

// rankingOf ranks a mined window and keeps the feeds found for it.
func rankingOf(st *mineState) *ranking {
	cands := rankCandidates(st, nil)
	if len(cands) > rankingSize {
		cands = cands[:rankingSize]
	}
	for i := range cands {
		if f, ok := st.Feeds[cands[i].Site]; ok {
			cands[i].Feed, cands[i].Name = f.Feed, f.Name
		}
	}
	return &ranking{MinedAt: st.At, Posts: len(st.Posts), Candidates: cands}
}

// loadMine returns the mined links: the tablet's own copy, else the seed
// shipped with the app. Only a mining run needs them.
func (a *app) loadMine() *mineState {
	var st mineState
	if readJSONFile(a.paths.cache("mine.json"), &st) && len(st.Posts) > 0 {
		return &st
	}
	if seed, err := loadSeed(); err == nil {
		return seed
	}
	return &mineState{}
}

// candidatesLocked lists the ranked candidates without those followed or
// dismissed.
func (a *app) candidatesLocked(r *ranking) []candidate {
	followed := followedSites(a.cfg.active(a.base))
	var out []candidate
	for _, c := range r.Candidates {
		if followed[c.Site] || a.cfg.Dismissed[c.Site] {
			continue
		}
		out = append(out, c)
	}
	return out
}

type discoverEvent struct {
	Ev         string      `json:"ev"`
	Req        int         `json:"req"`
	MinedAt    int64       `json:"minedAt"`
	Posts      int         `json:"posts"`
	Mining     bool        `json:"mining"`
	MineMsg    string      `json:"mineMsg,omitempty"`
	Candidates []candidate `json:"candidates"`
	// Sites added from this list, shown as "Ajoutée".
	Added []string `json:"added"`
}

func (a *app) discoverEvent(req int) discoverEvent {
	st := a.loadRanking()
	a.mu.Lock()
	defer a.mu.Unlock()
	ev := discoverEvent{Ev: "discover", Req: req, MinedAt: st.MinedAt, Posts: st.Posts, Mining: a.mining,
		MineMsg: a.mineMsg, Added: []string{}}
	// Sites added keep their row, marked, until the list is recomputed.
	added := map[string]bool{}
	for _, s := range a.cfg.Added {
		if s.Origin == "discovered" && !a.cfg.Removed[s.Feed] {
			added[s.Site] = true
			ev.Added = append(ev.Added, s.Site)
		}
	}
	saved := a.cfg.Added
	a.cfg.Added = nil
	cands := a.candidatesLocked(st)
	a.cfg.Added = saved
	for _, c := range cands {
		if len(ev.Candidates) >= maxCandidates {
			break
		}
		if len(c.Top) > 3 {
			c.Top = c.Top[:3]
		}
		ev.Candidates = append(ev.Candidates, c)
	}
	if ev.Candidates == nil {
		ev.Candidates = []candidate{}
	}
	return ev
}

type followedRow struct {
	Name    string `json:"name"`
	Feed    string `json:"feed"`
	Section string `json:"section"`
	Tier    int    `json:"tier"`
	Kind    string `json:"kind"`
	Origin  string `json:"origin"`
	Muted   bool   `json:"muted"`
	Hidden  bool   `json:"hidden"`
	Error   string `json:"error,omitempty"`
	Since   int64  `json:"since,omitempty"`
	Last    int64  `json:"last,omitempty"`
	Items   int    `json:"items"`
}

func (a *app) sourcesEvent(req int) map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	var rows []followedRow
	for _, s := range a.cfg.active(a.base) {
		r := followedRow{Name: s.Name, Feed: s.Feed, Section: s.Section, Tier: s.Tier, Kind: s.Kind, Origin: s.Origin,
			Muted: a.cfg.Muted[s.Feed], Hidden: a.fb.Hidden[s.Feed]}
		if fs := a.feeds[s.Feed]; fs != nil {
			r.Error = fs.Error
			if fs.Error != "" {
				r.Since = fs.ErrorSince.Unix()
			}
			r.Items = len(fs.Items)
			if len(fs.Items) > 0 {
				r.Last = fs.Items[0].Published.Unix()
			}
		}
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Tier != rows[j].Tier {
			return rows[i].Tier < rows[j].Tier
		}
		return rows[i].Name < rows[j].Name
	})
	return map[string]any{"ev": "sources", "req": req, "sources": rows}
}

// addSource follows a discovered site (On) or stops following it. The
// feed comes from the mined data, or is looked up on the site.
func (a *app) addSource(r request) {
	st := a.loadRanking()
	a.mu.Lock()
	if !r.On {
		kept := a.cfg.Added[:0]
		for _, s := range a.cfg.Added {
			if s.Site != r.Site {
				kept = append(kept, s)
			}
		}
		a.cfg.Added = kept
		a.saveUserLocked()
		a.mu.Unlock()
		a.send(map[string]any{"ev": "source", "req": r.Req, "site": r.Site, "added": false})
		return
	}
	var cand *candidate
	for _, c := range a.candidatesLocked(st) {
		if c.Site == r.Site {
			cand = &c
			break
		}
	}
	a.mu.Unlock()
	if cand == nil {
		a.send(map[string]any{"ev": "source", "req": r.Req, "site": r.Site, "added": false, "message": "candidat inconnu"})
		return
	}
	if cand.Feed == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		feed, f, err := discoverFeed(ctx, a.http, "https://"+cand.Site+"/")
		cancel()
		if err != nil {
			msg := "flux introuvable"
			if isNetworkDown(err) {
				msg = "hors ligne : flux introuvable"
			}
			a.send(map[string]any{"ev": "source", "req": r.Req, "site": r.Site, "added": false, "message": msg})
			return
		}
		cand.Feed = feed
		if f.Title != "" {
			cand.Name = truncateRunes(f.Title, 60)
		}
	}
	a.mu.Lock()
	section := cand.Section
	if section == "" {
		section = "dev"
	}
	a.cfg.Added = append(a.cfg.Added, source{Name: cand.Name, Feed: cand.Feed, Site: cand.Site, Section: section,
		Tier: 3, Kind: cand.Kind, Origin: "discovered"})
	delete(a.cfg.Removed, cand.Feed)
	a.saveUserLocked()
	a.mu.Unlock()
	a.send(map[string]any{"ev": "source", "req": r.Req, "site": r.Site, "added": true, "feed": cand.Feed})
}

// setSource changes the tier of a followed source, mutes it, removes it
// (Kind "remove", On false restores it) or dismisses a candidate
// ("dismiss").
func (a *app) setSource(r request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch r.Kind {
	case "tier":
		if r.Tier >= 1 && r.Tier <= 3 {
			a.cfg.Tiers[r.Feed] = r.Tier
		}
	case "mute":
		if r.On {
			a.cfg.Muted[r.Feed] = true
		} else {
			delete(a.cfg.Muted, r.Feed)
		}
	case "remove":
		if r.On {
			a.cfg.Removed[r.Feed] = true
		} else {
			delete(a.cfg.Removed, r.Feed)
		}
	case "dismiss":
		a.cfg.Dismissed[r.Site] = r.On
		if !r.On {
			delete(a.cfg.Dismissed, r.Site)
		}
	case "unhide":
		delete(a.fb.Hidden, r.Feed)
	}
	a.saveUserLocked()
}

// runMine extends the mined window to today, then finds the feeds of the
// new best candidates.
func (a *app) runMine(ctx context.Context) {
	a.mu.Lock()
	if a.mining || a.offline {
		a.mu.Unlock()
		return
	}
	a.mining, a.mineMsg = true, "Analyse de HN et Lobsters…"
	a.mu.Unlock()
	st := a.loadMine()
	m := &miner{http: a.http, ep: a.ep, lobPause: 1500 * time.Millisecond, progress: func(done, total int, what string) {
		a.mu.Lock()
		a.mineMsg = what + " " + itoa(done) + "/" + itoa(total)
		a.mu.Unlock()
	}}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	err := m.updateMine(ctx, st, a.now())
	r := rankingOf(st)
	findFeeds(ctx, a.http, r.Candidates, 60)
	if st.Feeds == nil {
		st.Feeds = map[string]candFeed{}
	}
	for _, c := range r.Candidates {
		if c.Feed != "" {
			st.Feeds[c.Site] = candFeed{Feed: c.Feed, Name: c.Name}
		}
	}
	_ = writeJSONFile(a.paths.cache("mine.json"), st)
	_ = writeJSONFile(a.paths.cache("candidates.json"), r)
	a.mineMu.Lock()
	a.rank = r
	a.mineMu.Unlock()
	a.mu.Lock()
	a.mining = false
	a.mineMsg = ""
	if err != nil {
		a.mineMsg = "Analyse incomplète : " + friendlyError(err)
	}
	a.mu.Unlock()
	a.side(a.discoverEvent(0))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
