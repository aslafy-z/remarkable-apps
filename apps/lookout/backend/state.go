package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	maxRecents = 8
	maxPins    = 4
)

// ref names one object.
type ref struct {
	Kind string `json:"kind"`
	NS   string `json:"ns"`
	Name string `json:"name"`
}

type recentRef struct {
	ref
	At time.Time `json:"at"`
}

// savedState is what the app remembers between sessions: a few hundred
// bytes in ~/.config/lookout/state.json.
type savedState struct {
	Pins    []ref       `json:"pins"`
	Recents []recentRef `json:"recents"`
}

type stateStore struct {
	path string
	mu   sync.Mutex
}

func (s *stateStore) load() savedState {
	var st savedState
	raw, err := os.ReadFile(s.path)
	if err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	return st
}

func (s *stateStore) save(st savedState) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *stateStore) update(f func(*savedState)) savedState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.load()
	f(&st)
	_ = s.save(st)
	return st
}

// opened moves an object to the head of the recents.
func (s *stateStore) opened(r ref, at time.Time) {
	s.update(func(st *savedState) {
		out := []recentRef{{ref: r, At: at}}
		for _, x := range st.Recents {
			if x.ref != r && len(out) < maxRecents {
				out = append(out, x)
			}
		}
		st.Recents = out
	})
}

type pinsEvent struct {
	Ev   string `json:"ev"`
	Req  int    `json:"req"`
	Pins []ref  `json:"pins"`
}

func (a *app) pin(r request) (any, error) {
	target := ref{Kind: r.Kind, NS: r.NS, Name: r.Name}
	st := a.state.update(func(st *savedState) {
		var out []ref
		if r.On {
			out = append(out, target)
		}
		for _, p := range st.Pins {
			if p != target && len(out) < maxPins {
				out = append(out, p)
			}
		}
		st.Pins = out
	})
	return pinsEvent{Ev: "pins", Req: r.Req, Pins: st.Pins}, nil
}
