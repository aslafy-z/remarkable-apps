package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Stats describes how a scene was generated.
type Stats struct {
	// Milliseconds from the request to the first streamed text, to the
	// first drawable line, and to the end of the scene.
	FirstByteMs int `json:"premier_octet_ms"`
	FirstLineMs int `json:"premiere_ligne_ms"`
	TotalMs     int `json:"total_ms"`
	InTokens    int `json:"jetons_entree"`
	OutTokens   int `json:"jetons_sortie"`
	// Cost in millionths of a dollar.
	CostMicro int       `json:"cout_micro"`
	Model     string    `json:"modele"`
	At        time.Time `json:"date"`
}

// Scene is a drawn view: a place, or one object looked at closely.
type Scene struct {
	Key     string  `json:"cle"`
	Title   string  `json:"titre"`
	Text    string  `json:"texte"`
	Prims   []Prim  `json:"prims"`
	Groups  []Group `json:"groupes"`
	Version int     `json:"version"`
	Stats   Stats   `json:"stats"`
	// The model's raw answer, kept so a later addition can build on it.
	Source string `json:"source"`
}

// sceneKey names the cached scene of a place, or of an object in it.
func sceneKey(placeID, objectID string) string {
	if objectID == "" {
		return placeID
	}
	return placeID + "." + objectID
}

func (s *Store) scenePath(worldID, key string) string {
	return filepath.Join(s.worldDir(worldID), "scenes", key+".json")
}

// LoadScene returns a cached scene, or nil when it was never generated.
func (s *Store) LoadScene(worldID, key string) (*Scene, error) {
	if !validID(worldID) || !validID(strings.ReplaceAll(key, ".", "_")) {
		return nil, errNoWorld
	}
	raw, err := os.ReadFile(s.scenePath(worldID, key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sc Scene
	if err := json.Unmarshal(raw, &sc); err != nil {
		return nil, nil
	}
	return &sc, nil
}

func (s *Store) HasScene(worldID, key string) bool {
	_, err := os.Stat(s.scenePath(worldID, key))
	return err == nil
}

func (s *Store) SaveScene(worldID string, sc *Scene) error {
	raw, err := json.Marshal(sc)
	if err != nil {
		return err
	}
	return writeAtomic(s.scenePath(worldID, sc.Key), raw)
}

// Storage limits. The app's whole budget on the tablet is 100 MB, about
// 12 MB of which is the program; data stops growing at 80 MB. No write
// happens either when /home would keep less than 1.5 GB free, a rule
// shared by every app on the tablet.
const (
	dataBudget = 80 << 20
	minFree    = 1536 << 20
	// Largest scene file seen in tests is about 120 kB; reserve more.
	sceneReserve = 1 << 20
)

var (
	errDataFull = errors.New("data budget reached")
	errDiskLow  = errors.New("disk almost full")
)

// CheckRoom tells whether one more scene may be written.
func (s *Store) CheckRoom() error {
	if dirSize(s.Root)+sceneReserve > dataBudget {
		return errDataFull
	}
	if free, ok := freeBytes(s.Root); ok && free-sceneReserve < minFree {
		return errDiskLow
	}
	return nil
}

func freeBytes(path string) (int64, bool) {
	for {
		var st syscall.Statfs_t
		if err := syscall.Statfs(path, &st); err == nil {
			return int64(st.Bavail) * int64(st.Bsize), true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return 0, false
		}
		path = parent
	}
}
