package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Stroke is one pen or finger stroke, in canvas pixels.
type Stroke struct {
	Pts []float64 `json:"pts"` // x0,y0,x1,y1,...
	T   []int     `json:"t"`   // ms since the first point, one per point
	At  int64     `json:"at"`  // unix ms of the first point
}

// Element is one AI line-art element, flattened, in canvas pixels.
type Element struct {
	ID     int         `json:"id"`
	H      bool        `json:"h,omitempty"` // hatching: thinner and lighter
	Polys  [][]float64 `json:"polys"`
	Closed []bool      `json:"closed"`
	Src    string      `json:"src,omitempty"` // the SVG element, model space, without id
}

// Layer is the proposal on screen: SVG elements (engine A) or an image
// (engine B).
type Layer struct {
	Engine   string    `json:"engine"`
	Subject  string    `json:"subject,omitempty"`
	Elements []Element `json:"elements,omitempty"`
	Image    string    `json:"image,omitempty"` // file name in the session directory
	// Strokes counts the user's strokes when the proposal was asked for;
	// later strokes are "new" for the next request.
	Strokes int `json:"strokes"`
}

// Session is one drawing: the user's strokes, the proposals they accepted
// (drawn as part of the drawing), and the proposal on screen, if any.
type Session struct {
	ID             string    `json:"id"`
	Created        int64     `json:"created"`
	Updated        int64     `json:"updated"`
	Width          int       `json:"width"`
	Height         int       `json:"height"`
	Strokes        []Stroke  `json:"strokes"`
	Accepted       []Element `json:"accepted"`
	AcceptedImages []string  `json:"acceptedImages,omitempty"`
	Pending        *Layer    `json:"pending,omitempty"`
	Subject        string    `json:"subject,omitempty"`  // last subject guess
	Rejected       string    `json:"rejected,omitempty"` // subject of the proposal just rejected
	NextID         int       `json:"nextId"`
}

func (s *store) file(id, name string) string { return filepath.Join(s.dir(id), name) }

// store keeps sessions as directories under root: session.json, a
// thumbnail and the images of engine B. Exports count in the same budget.
type store struct {
	root      string
	exports   string
	maxBytes  int64 // all sessions and exports together
	minFreeFS uint64
}

var (
	errStoreFull = errors.New("storage budget reached")
	errDiskFull  = errors.New("not enough free space on /home")
)

func newStore(base, exports string) *store {
	return &store{
		root:      filepath.Join(base, "sessions"),
		exports:   exports,
		maxBytes:  dataBudgetBytes,
		minFreeFS: minFreeHomeBytes,
	}
}

func (s *store) dir(id string) string { return filepath.Join(s.root, id) }

func newID(now time.Time) string { return now.Format("20060102-150405.000") }

func validID(id string) bool {
	return id != "" && !strings.ContainsAny(id, "/\\") && id != "." && id != ".."
}

// used returns the bytes under the sessions and exports directories.
func (s *store) used() int64 {
	var n int64
	for _, d := range []string{s.root, s.exports} {
		filepath.WalkDir(d, func(_ string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				if info, err := e.Info(); err == nil {
					n += info.Size()
				}
			}
			return nil
		})
	}
	return n
}

// room refuses a write of extra bytes past the app budget or when /home
// would keep less than the shared minimum free.
func (s *store) room(extra int64) error {
	if extra <= 0 {
		// A write that does not grow the data is always allowed: refusing
		// it would block every save once the floor is reached.
		return nil
	}
	if s.used()+extra > s.maxBytes {
		return errStoreFull
	}
	if s.minFreeFS > 0 {
		var st syscall.Statfs_t
		if err := syscall.Statfs(filepath.Dir(s.root), &st); err == nil {
			free := st.Bavail * uint64(st.Bsize)
			if free < s.minFreeFS+uint64(max(extra, 0)) {
				return errDiskFull
			}
		}
	}
	return nil
}

// writeFile writes atomically through a temporary file.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(path), ".tmp-"+filepath.Base(path))
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func (s *store) save(ss *Session) error {
	data, err := json.Marshal(ss)
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir(ss.ID), "session.json")
	old := int64(0)
	if info, err := os.Stat(path); err == nil {
		old = info.Size()
	}
	if err := s.room(int64(len(data)) - old); err != nil {
		return err
	}
	return writeFile(path, data)
}

func (s *store) load(id string) (*Session, error) {
	if !validID(id) {
		return nil, fmt.Errorf("bad session id %q", id)
	}
	data, err := os.ReadFile(filepath.Join(s.dir(id), "session.json"))
	if err != nil {
		return nil, err
	}
	var ss Session
	if err := json.Unmarshal(data, &ss); err != nil {
		return nil, err
	}
	ss.ID = id
	return &ss, nil
}

// SessionInfo is one row of the session list.
type SessionInfo struct {
	ID      string `json:"id"`
	Updated int64  `json:"updated"`
	Strokes int    `json:"strokes"`
	Subject string `json:"subject"`
	Thumb   string `json:"thumb"`
	Bytes   int64  `json:"bytes"`
}

func (s *store) list() []SessionInfo {
	entries, _ := os.ReadDir(s.root)
	var out []SessionInfo
	for _, e := range entries {
		if !e.IsDir() || !validID(e.Name()) {
			continue
		}
		ss, err := s.load(e.Name())
		if err != nil {
			continue
		}
		var bytes int64
		filepath.WalkDir(s.dir(e.Name()), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if info, err := d.Info(); err == nil {
					bytes += info.Size()
				}
			}
			return nil
		})
		out = append(out, SessionInfo{ID: ss.ID, Updated: ss.Updated, Strokes: len(ss.Strokes), Subject: ss.Subject, Thumb: s.file(ss.ID, "thumb.png"), Bytes: bytes})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out
}

func (s *store) remove(id string) error {
	if !validID(id) {
		return fmt.Errorf("bad session id %q", id)
	}
	return os.RemoveAll(s.dir(id))
}

// latest returns the most recently updated session, or nil.
func (s *store) latest() *Session {
	l := s.list()
	if len(l) == 0 {
		return nil
	}
	ss, err := s.load(l[0].ID)
	if err != nil {
		return nil
	}
	return ss
}
