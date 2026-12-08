package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// diagCase is one fixture of testdata/diag: an object, the warning events
// about it, the last log line, and the line the rules must write.
type diagCase struct {
	Resource string           `json:"resource"`
	Status   string           `json:"status"`
	Object   map[string]any   `json:"object"`
	Events   []map[string]any `json:"events"`
	Log      string           `json:"log"`
	Want     string           `json:"want"`
}

func TestDiagnosticRulesOnFixtures(t *testing.T) {
	files, err := filepath.Glob("testdata/diag/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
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
			// Numbers as the API decoder gives them.
			obj, err := decodeObject(mustJSON(t, c.Object))
			if err != nil {
				t.Fatal(err)
			}
			var events []object
			for _, e := range c.Events {
				eo, _ := decodeObject(mustJSON(t, e))
				events = append(events, eo)
			}
			got := diagnose(diagInput{resource: c.Resource, obj: obj, events: events, logLine: c.Log, status: c.Status, now: now, loc: paris()})
			if got != c.Want {
				t.Errorf("got  %q\nwant %q", got, c.Want)
			}
		})
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEveryDiagnosableKindHasAFixture(t *testing.T) {
	seen := map[string]bool{}
	files, _ := filepath.Glob("testdata/diag/*.json")
	for _, file := range files {
		data, _ := os.ReadFile(file)
		var c diagCase
		_ = json.Unmarshal(data, &c)
		seen[c.Resource] = true
	}
	for resource := range diagRules {
		if !seen[resource] {
			t.Errorf("no fixture for %s", resource)
		}
	}
}

func TestHealthyObjectsGetNoLineOnTheirPage(t *testing.T) {
	now := time.Now()
	cases := map[string]string{
		"deployments": `{"kind":"Deployment","spec":{"replicas":2},"status":{"readyReplicas":2}}`,
		"pods":        `{"kind":"Pod","status":{"phase":"Running","conditions":[{"type":"Ready","status":"True"}],"containerStatuses":[{"name":"a","state":{"running":{}}}]}}`,
		"nodes":       `{"kind":"Node","spec":{},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`,
		"jobs":        `{"kind":"Job","status":{"succeeded":1,"conditions":[{"type":"Complete","status":"True"}]}}`,
	}
	for resource, body := range cases {
		o, _ := decodeObject([]byte(body))
		if line, ok := diagnoseRules(diagInput{resource: resource, obj: o, now: now}); ok {
			t.Errorf("%s: got %q for a healthy object", resource, line)
		}
	}
}

func TestSchedulingSummaryKeepsUnknownFragments(t *testing.T) {
	got := summariseScheduling("0/2 nodes are available: 2 node(s) had something new. preemption: no")
	if got != "0/2 nœuds : 2 had something new" {
		t.Errorf("got %q", got)
	}
}
