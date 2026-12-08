package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// diagCase is one fixture of testdata/diag: a row's source data as the
// service returns it, and the line the rules must write.
type diagCase struct {
	Kind  string          `json:"kind"`
	Input json.RawMessage `json:"input"`
	Want  string          `json:"want"`
}

func TestDiagnosticRulesOnFixtures(t *testing.T) {
	files, err := filepath.Glob("testdata/diag/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	l := newLab(openStore(t.TempDir()))
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	seen := map[string]bool{}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".json"), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var c diagCase
			if err := json.Unmarshal(data, &c); err != nil {
				t.Fatal(err)
			}
			seen[c.Kind] = true
			var got string
			switch c.Kind {
			case "argocd":
				var a argoApp
				must(t, json.Unmarshal(c.Input, &a))
				got = l.argoDiag(a)
			case "goalert":
				var a gaAlert
				must(t, json.Unmarshal(c.Input, &a))
				got = l.alertDiag(a)
			case "kener":
				var m kenerMonitor
				must(t, json.Unmarshal(c.Input, &m))
				got = l.kenerDiag(m)
			default:
				t.Fatalf("unknown kind %q", c.Kind)
			}
			if got != c.Want {
				t.Errorf("got  %q\nwant %q", got, c.Want)
			}
		})
	}
	for _, kind := range []string{"argocd", "goalert", "kener"} {
		if !seen[kind] {
			t.Errorf("no fixture for %s", kind)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
