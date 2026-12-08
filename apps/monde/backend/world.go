package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Directions of travel. Places sit on a grid: north is y-1, east is x+1.
var dirs = []string{"n", "e", "s", "o"}

var dirDelta = map[string][2]int{"n": {0, -1}, "e": {1, 0}, "s": {0, 1}, "o": {-1, 0}}

var dirOpposite = map[string]string{"n": "s", "s": "n", "e": "o", "o": "e"}

var dirName = map[string]string{"n": "nord", "e": "est", "s": "sud", "o": "ouest"}

// Thing is a named, described part of a scene.
type Thing struct {
	ID   string `json:"id"`
	Name string `json:"nom,omitempty"`
	Desc string `json:"desc,omitempty"`
}

// Place is one location of a world, at a grid position.
type Place struct {
	ID    string `json:"id"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Title string `json:"titre"`
	Text  string `json:"texte"`
	// Exits by direction: a short teaser of what lies that way. A
	// direction without an entry is closed.
	Exits map[string]string `json:"sorties"`
	// Objects that can be looked at closely.
	Objects []Thing `json:"objets"`
	// Things the visitor added with the pen, in their own words.
	Additions []string `json:"ajouts,omitempty"`
	// Scene version, bumped when an addition redraws the place.
	Version int       `json:"version"`
	Visited time.Time `json:"visite"`
}

// World is the persistent state of one generated world.
type World struct {
	ID      string            `json:"id"`
	Name    string            `json:"nom"`
	Theme   string            `json:"theme"`
	Seed    string            `json:"graine"`
	Created time.Time         `json:"cree"`
	Lore    []string          `json:"lore"`
	Places  map[string]*Place `json:"lieux"`
	Current string            `json:"ici"`
	// Tokens spent on this world, all days together.
	Tokens int `json:"jetons"`
}

// Lore is kept short: it goes into every prompt.
const maxLore = 24

func placeID(x, y int) string { return fmt.Sprintf("p%d_%d", x, y) }

func newWorldID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return time.Now().Format("20060102") + "-" + hex.EncodeToString(b[:])
}

// NewWorld returns an empty world; its first place is generated on open.
func NewWorld(theme, seed string) *World {
	name := seed
	if t, ok := themeByID(theme); ok && strings.TrimSpace(seed) == "" {
		name, seed = t.Name, t.Seed
	}
	return &World{
		ID:      newWorldID(),
		Name:    clip(name, 60),
		Theme:   theme,
		Seed:    seed,
		Created: time.Now(),
		Places:  map[string]*Place{},
		Current: placeID(0, 0),
	}
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// Here returns the current place, nil before the first scene.
func (w *World) Here() *Place { return w.Places[w.Current] }

// Neighbour returns the id of the cell next to p in direction d.
func Neighbour(p *Place, d string) string {
	dd := dirDelta[d]
	return placeID(p.X+dd[0], p.Y+dd[1])
}

// Constraints lists, for a cell about to be generated, the directions that
// must stay open (a known neighbour has a way here, or the visitor arrives
// from there) and those that must stay closed (a known neighbour has no
// way here).
func (w *World) Constraints(x, y int) (open, closed map[string]string) {
	open, closed = map[string]string{}, map[string]string{}
	for _, d := range dirs {
		dd := dirDelta[d]
		n := w.Places[placeID(x+dd[0], y+dd[1])]
		if n == nil {
			continue
		}
		if _, ok := n.Exits[dirOpposite[d]]; ok {
			open[d] = n.Title
		} else {
			closed[d] = n.Title
		}
	}
	return open, closed
}

// AddLore appends a fact, dropping duplicates and the oldest facts past the
// cap.
func (w *World) AddLore(fact string) {
	fact = clip(fact, 160)
	if fact == "" {
		return
	}
	for _, f := range w.Lore {
		if strings.EqualFold(f, fact) {
			return
		}
	}
	w.Lore = append(w.Lore, fact)
	if len(w.Lore) > maxLore {
		w.Lore = w.Lore[len(w.Lore)-maxLore:]
	}
}

// SetExits applies the exits the model chose, then enforces the grid
// constraints: a way into a known neighbour that has a way back is always
// open, a way into a known neighbour without one is always closed.
func (w *World) SetExits(p *Place, proposed map[string]string, arrivedFrom string) {
	exits := map[string]string{}
	for d, hint := range proposed {
		if _, ok := dirDelta[d]; ok && strings.TrimSpace(hint) != "" {
			exits[d] = clip(hint, 80)
		}
	}
	open, closed := w.Constraints(p.X, p.Y)
	for d, title := range open {
		if _, ok := exits[d]; !ok {
			exits[d] = title
		}
	}
	for d := range closed {
		delete(exits, d)
	}
	if arrivedFrom != "" {
		if _, ok := exits[arrivedFrom]; !ok {
			exits[arrivedFrom] = "le chemin du retour"
		}
	}
	p.Exits = exits
}

// MapEntry is one cell of the discovered map.
type MapEntry struct {
	ID      string   `json:"id"`
	X       int      `json:"x"`
	Y       int      `json:"y"`
	Title   string   `json:"titre"`
	Exits   []string `json:"sorties"`
	Here    bool     `json:"ici"`
	Cached  bool     `json:"cache"`
	Visited bool     `json:"visite"`
}

// Map lists visited places and the unexplored cells their exits lead to.
func (w *World) Map(cached func(id string) bool) []MapEntry {
	var out []MapEntry
	seen := map[string]bool{}
	ids := make([]string, 0, len(w.Places))
	for id := range w.Places {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := w.Places[id]
		var ex []string
		for _, d := range dirs {
			if _, ok := p.Exits[d]; ok {
				ex = append(ex, d)
			}
		}
		out = append(out, MapEntry{ID: id, X: p.X, Y: p.Y, Title: p.Title, Exits: ex,
			Here: id == w.Current, Cached: cached(id), Visited: true})
		seen[id] = true
	}
	for _, id := range ids {
		p := w.Places[id]
		for _, d := range dirs {
			hint, ok := p.Exits[d]
			n := Neighbour(p, d)
			if !ok || seen[n] {
				continue
			}
			seen[n] = true
			dd := dirDelta[d]
			out = append(out, MapEntry{ID: n, X: p.X + dd[0], Y: p.Y + dd[1], Title: hint})
		}
	}
	return out
}

// Store keeps worlds and their scenes under one directory:
//
//	<root>/worlds/<id>/world.json
//	<root>/worlds/<id>/scenes/<key>.json
type Store struct {
	Root string
}

func (s *Store) worldDir(id string) string { return filepath.Join(s.Root, "worlds", id) }

var errNoWorld = errors.New("unknown world")

func validID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return !strings.HasPrefix(id, ".") && !strings.Contains(id, "..")
}

func (s *Store) Load(id string) (*World, error) {
	if !validID(id) {
		return nil, errNoWorld
	}
	raw, err := os.ReadFile(filepath.Join(s.worldDir(id), "world.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNoWorld
	}
	if err != nil {
		return nil, err
	}
	var w World
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, fmt.Errorf("world %s: %w", id, err)
	}
	if w.Places == nil {
		w.Places = map[string]*Place{}
	}
	return &w, nil
}

func (s *Store) Save(w *World) error {
	raw, err := json.MarshalIndent(w, "", " ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.worldDir(w.ID), "world.json"), raw)
}

// Delete removes a world and every scene of it.
func (s *Store) Delete(id string) error {
	if !validID(id) {
		return errNoWorld
	}
	return os.RemoveAll(s.worldDir(id))
}

// WorldSummary is a row of the world list.
type WorldSummary struct {
	ID      string    `json:"id"`
	Name    string    `json:"nom"`
	Places  int       `json:"lieux"`
	Here    string    `json:"ici"`
	Tokens  int       `json:"jetons"`
	Bytes   int64     `json:"octets"`
	Updated time.Time `json:"maj"`
}

// List returns every world, most recently used first.
func (s *Store) List() ([]WorldSummary, error) {
	entries, err := os.ReadDir(filepath.Join(s.Root, "worlds"))
	if errors.Is(err, os.ErrNotExist) {
		return []WorldSummary{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []WorldSummary{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		w, err := s.Load(e.Name())
		if err != nil {
			continue
		}
		info, err := os.Stat(filepath.Join(s.worldDir(w.ID), "world.json"))
		if err != nil {
			continue
		}
		here := ""
		if p := w.Here(); p != nil {
			here = p.Title
		}
		out = append(out, WorldSummary{ID: w.ID, Name: w.Name, Places: len(w.Places), Here: here,
			Tokens: w.Tokens, Bytes: dirSize(s.worldDir(w.ID)), Updated: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

// writeAtomic writes through a temporary file and a rename, so a crash
// never leaves a half-written state file.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}
