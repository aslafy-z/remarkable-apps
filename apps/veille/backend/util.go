package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// writeJSONFile writes v as JSON through a temporary file and a rename, so
// a reader never sees a half-written file.
func writeJSONFile(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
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

// readJSONFile loads a JSON file into v; false when it is missing or
// unreadable.
func readJSONFile(path string, v any) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, v) == nil
}

// sourceLabel names the source shown on a story's row: its best feed, or
// its host.
func sourceLabel(s *story) string {
	best := signal{Tier: 99}
	for _, sig := range s.Signals {
		if sig.Kind == kindFeed && sig.Tier < best.Tier {
			best = sig
		}
	}
	if best.Name != "" {
		return best.Name
	}
	if s.Host != "" {
		return s.Host
	}
	if len(s.Signals) > 0 {
		return s.Signals[0].Name
	}
	return ""
}
